

# Una nota de diseño para tus apuntes de redes: 
usamos una sola subred (us-east-1a). En AWS real se indican al menos dos zonas de disponibilidad, para sobrevivir a la caída de una. Lo retomaremos al diseñar tu VPC.

# S3
Primer paso, solo infraestructura (con el entorno cargado). Algunas de estas operaciones pueden no estar implementadas en Floci; si alguna falla, pega el mensaje y no insistas:

```bash
B=project-logistic-documents-local
aws s3api create-bucket --bucket "$B"
aws s3api put-public-access-block --bucket "$B" --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
aws s3api put-bucket-ownership-controls --bucket "$B" \
  --ownership-controls 'Rules=[{ObjectOwnership=BucketOwnerEnforced}]'
aws s3api put-bucket-versioning --bucket "$B" --versioning-configuration Status=Enabled
aws s3api put-bucket-encryption --bucket "$B" --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}'
```

Y el experimento del host de la URL prefirmada:

```bash
echo "hola" > /tmp/hola.txt
aws s3 cp /tmp/hola.txt "s3://$B/prueba/hola.txt"
URL=$(aws s3 presign "s3://$B/prueba/hola.txt" --expires-in 300)
echo "$URL" | sed 's/Signature=[^&]*/Signature=<oculto>/; s/Credential=[^&]*/Credential=<oculto>/'
curl -s "$URL"                                                     # desde tu WSL
docker run --rm --network floci-net curlimages/curl -s "$URL"      # desde un contenedor
```
# claude
Espero que el primero devuelva hola y el segundo falle, porque localhost dentro del contenedor es el propio contenedor.

Pega las salidas, y dime si el diseño de *claves* generadas por el *servidor* y *subida directa* te parece bien. Si prefieres que la *API* reciba el *archivo* y lo *guarde* ella misma 
(más *simple* para el *cliente*, **pero consume el ancho de banda y la memoria de la API**), lo diseñamos así.

====================================
## Estado actual
====================================
```bash
# project-logistic
eval "$(floci env --host localhost)"
```

====================================
# CI - Procedimiento para cada PR
====================================
```bash
git switch -c ci/docker-build
# editar .github/workflows/ci.yml
git add .github/workflows/ci.yml
git commit -m 'ci: verify that the Docker image builds'
git push -u origin HEAD
gh pr create --fill 
sleep 15 && gh pr checks --watch
gh pr merge --squash --delete-branch
```

### SI se a hecho un `add` sin commit y no en la rama `main`
```bash
git fetch origin
git switch -c feat/bootstrap-base-secret-runbook   # el commit 6eb0dd7 viaja con la rama
git branch -f main origin/main                     # main local vuelve al remoto
git status --short                                 # debe mostrar el runbook sin versionar
```
Y luego volver al procedimiento del CI


Con --squash, el título del PR se convierte en el mensaje del commit en main. Escríbelo con tu convención (fix(scripts): ...), porque ese es el que queda en el historial.

================================
## docs/architecture - Diagrams
================================
Formato	Úsalo para	Por qué
Mermaid (.mmd)	Secuencias, flujos, dependencias entre módulos	Es texto: los diffs se leen en un PR y los puedo generar y validar yo
draw.io (.drawio.svg)	Topología: VPC, subnets, security groups, ALB, iconos de AWS	Mermaid no sabe dibujar anidamiento de red con claridad; draw.io tiene librerías de iconos AWS


## Muestra las tareas
```bash
task=$(aws ecs list-tasks --cluster project-logistic --service-name project-logistic-api \
  --query 'taskArns[0]' --output text)
docker inspect "floci-aws-ecs-${task##*/}-api" --format '{{json .Config.Env}}' |
  jq -r '.[]' | grep -Ei '^(AWS_|DB_|S3_|DATABASE|MYSQL)' |
  sed -E 's/((PASS|SECRET|TOKEN)[^=]*)=.*/\1=<redacted>/I'
```


## Diccionario
Prefijos AWS:

"acls" Access Control List


# TERRAFORM
Eso es justo lo que la etapa de red con Terraform evita: cada regla es un recurso con nombre, y no se puede declarar dos veces sin que el validate falle.


## Cómo está organizado
- `network.tf` define lo que también existirá en AWS: los grupos pl-alb y pl-app, la regla de entrada del ALB en el puerto 8088, la regla de la app desde el ALB por referencia de grupo, el ALB pl-api, el target group y el listener. Los parámetros de salud son los del script (/health/live, intervalo 5, umbrales 2/2).

- `floci_only.tf` reúne solo lo que existe por el emulador: la regla de entrada del proxy del ALB (el CIDR de floci-net) y las dos reglas de salida hacia Floci en 4566 y 7001. Al pasar a AWS se borra ese archivo y se sustituye por las reglas reales (3306 al grupo de la base, 443 a S3).
Variables nuevas: listener_port (8088), floci_network_cidr (172.20.0.0/16) y floci_address (172.20.0.2). El script los leía de Docker al ejecutarse; en Terraform son valores explícitos, con el comando para comprobarlos en la descripción. Si tu red de Docker cambiara, el plan te lo diría.

### Dos decisiones que conviene conocer
`pl-alb` declara su egress `allow-all`. Terraform elimina por sí mismo la regla `allow-all` por defecto de un grupo que crea (así lo hace `AWS`), y tu referencia la mantiene en `pl-alb`. La declaro para conservar el comportamiento actual. En `AWS` lo natural será acotarla al puerto 8080 de `pl-app`, pero eso es un cambio de diseño y no de equivalencia, así que va aparte.

`pl-app` no tiene egress `allow-all`: Terraform la revoca al crearlo, y solo quedan las dos reglas de Floci. Es lo que ya tenías, y ya probamos que el revoke no genera duplicados.