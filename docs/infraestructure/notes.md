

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
gh pr create --fill && gh pr checks --watch
gh pr merge --squash --delete-branch
```
Con --squash, el título del PR se convierte en el mensaje del commit en main. Escríbelo con tu convención (fix(scripts): ...), porque ese es el que queda en el historial.

```

================================
## docs/architecture - Diagrams
================================
Formato	Úsalo para	Por qué
Mermaid (.mmd)	Secuencias, flujos, dependencias entre módulos	Es texto: los diffs se leen en un PR y los puedo generar y validar yo
draw.io (.drawio.svg)	Topología: VPC, subnets, security groups, ALB, iconos de AWS	Mermaid no sabe dibujar anidamiento de red con claridad; draw.io tiene librerías de iconos AWS