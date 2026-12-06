## Fase 1: Limpieza de restos

```bash
eval "$(floci env --host localhost)"
aws ec2 describe-security-groups \
  --query "SecurityGroups[?starts_with(GroupName,'pl-exp-')].{id:GroupId,name:GroupName}" --output table
for g in $(aws ec2 describe-security-groups \
  --query "SecurityGroups[?starts_with(GroupName,'pl-exp-')].GroupId" --output text); do
  aws ec2 delete-security-group --group-id "$g"
done
```

### 2. Creación con comprobación de cada identificador (si alguno falta, el comando se detiene y lo ves):
```bash
VPC=vpc-default-us-east-1; SUBNET=subnet-default-us-east-1-a
mk() {
  local id
  id=$(aws ec2 create-security-group --group-name "$1" --description "$2" --vpc-id "$VPC" \
    --query GroupId --output text) || return 1
  [[ -n "$id" && "$id" != None ]] || { echo "ID vacío al crear $1" >&2; return 1; }
  echo "$id"
}
SG_CLIENT=$(mk pl-exp-client 'experiment: allowed client');   echo "client=$SG_CLIENT"
SG_OTHER=$(mk pl-exp-other   'experiment: not allowed client'); echo "other=$SG_OTHER"
SG_APP=$(mk pl-exp-app       'experiment: 8080 only from the client group'); echo "app=$SG_APP"
: "${SG_CLIENT:?vacío}" "${SG_OTHER:?vacío}" "${SG_APP:?vacío}"

aws ec2 authorize-security-group-ingress --group-id "$SG_APP" \
  --protocol tcp --port 8080 --source-group "$SG_CLIENT" >/dev/null
# La regla debe mostrar el grupo de origen:
aws ec2 describe-security-groups --group-ids "$SG_APP" --query 'SecurityGroups[0].IpPermissions'
```

### 3. Lanzar las tareas
esta vez con los clientes antes que la aplicación. Si Floci calcula la pertenencia a un grupo solo cuando arranca la tarea, este orden evita confundirlo con un fallo de la referencia:
```bash
CLIENT_TD=$(aws ecs register-task-definition --cli-input-json "$(jq -n '{
  family: "pl-exp-client", requiresCompatibilities: ["FARGATE"], networkMode: "awsvpc",
  cpu: "256", memory: "512",
  containerDefinitions: [{name: "c", image: "busybox:1.37", essential: true, command: ["sleep", "900"]}]
}')" --query 'taskDefinition.taskDefinitionArn' --output text)
APP_TD=$(aws ecs describe-task-definition --task-definition project-logistic-api \
  --query 'taskDefinition.taskDefinitionArn' --output text)

run() { # TASKDEF SG
  : "${2:?security group vacío}"
  aws ecs run-task --cluster project-logistic --task-definition "$1" --launch-type FARGATE --count 1 \
    --network-configuration "awsvpcConfiguration={subnets=[$SUBNET],securityGroups=[$2],assignPublicIp=DISABLED}" \
    --query 'tasks[0].taskArn' --output text | awk -F/ '{print $NF}'
}
CLIENT_ID=$(run "$CLIENT_TD" "$SG_CLIENT")
OTHER_ID=$(run "$CLIENT_TD" "$SG_OTHER")
sleep 12
APP_ID=$(run "$APP_TD" "$SG_APP")
echo "client=$CLIENT_ID other=$OTHER_ID app=$APP_ID"
sleep 25
```

### Pruebas
```bash
APP_IP=$(docker inspect -f '{{(index .NetworkSettings.Networks "floci-net").IPAddress}}' "floci-aws-sg-$APP_ID")
echo "app en $APP_IP"
try() { # LABEL CONTAINER
  printf '%-30s -> ' "$1"
  docker exec "$2" wget -qO- -T 5 "http://$APP_IP:8080/health/live" 2>&1 | tail -1
  echo "   (exit=${PIPESTATUS[0]})"
}
try "cliente (SG permitido)"  "floci-aws-ecs-$CLIENT_ID-c"
try "otro cliente (SG ajeno)" "floci-aws-ecs-$OTHER_ID-c"
printf '%-30s -> ' "host"
curl -sS -m 5 -o /dev/null -w 'HTTP %{http_code}' "http://$APP_IP:8080/health/live" 2>&1 | tail -1; echo "   (exit=${PIPESTATUS[0]})"
for n in client other; do
  v=$([ $n = client ] && echo "$CLIENT_ID" || echo "$OTHER_ID")
  echo "IP de $n: $(docker inspect -f '{{(index .NetworkSettings.Networks "floci-net").IPAddress}}' "floci-aws-sg-$v")"
done
docker exec "floci-aws-sg-$APP_ID" nft list chain inet floci_sg ingress
```

Qué esperar:
Prueba	                        Resultado correcto
Cliente en el grupo permitido	  {"status":"ok"}, exit 0
Cliente en otro grupo	          timeout, exit 1
Host	                          timeout, exit 28
Cadena nft	                    ip saddr <IP del cliente> tcp dport 8080 accept antes de los drop

### Limpieza (con comprobación para no repetir el fallo):
```bash
for t in "$APP_ID" "$CLIENT_ID" "$OTHER_ID"; do aws ecs stop-task --cluster project-logistic --task "$t" >/dev/null; done
sleep 10
for g in "$SG_APP" "$SG_CLIENT" "$SG_OTHER"; do [ -n "$g" ] && aws ec2 delete-security-group --group-id "$g"; done
aws ecs deregister-task-definition --task-definition pl-exp-client:1 >/dev/null
```