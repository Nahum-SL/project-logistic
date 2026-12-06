## Experimento: tarea suelta con 8080 abierto
No toca el servicio. Crea un grupo, lanza una tarea aparte con él y la prueba junto a la del servicio:

```bash
VPC=vpc-default-us-east-1; SUBNET=subnet-default-us-east-1-a

SG_OPEN=$(aws ec2 create-security-group --group-name pl-exp-open \
  --description 'experiment: 8080 open to any source' --vpc-id "$VPC" \
  --query GroupId --output text)
aws ec2 authorize-security-group-ingress --group-id "$SG_OPEN" \
  --protocol tcp --port 8080 --cidr 0.0.0.0/0 >/dev/null

TD=$(aws ecs describe-task-definition --task-definition project-logistic-api \
  --query 'taskDefinition.taskDefinitionArn' --output text)
RUN=$(aws ecs run-task --cluster project-logistic --task-definition "$TD" \
  --launch-type FARGATE --count 1 \
  --network-configuration "awsvpcConfiguration={subnets=[$SUBNET],securityGroups=[$SG_OPEN],assignPublicIp=DISABLED}" \
  --output json)
EXP_ID=$(jq -r '.tasks[0].taskArn' <<<"$RUN" | awk -F/ '{print $NF}')
echo "tarea experimental: $EXP_ID"
sleep 20
```

Ahora las dos pruebas, mostrando el código de salida de curl:
```bash
probe() { # NAME HELPER_CONTAINER
  local ip
  ip=$(docker inspect -f '{{(index .NetworkSettings.Networks "floci-net").IPAddress}}' "$2" 2>/dev/null)
  printf '%-28s %s -> ' "$1" "$ip"
  curl -sS -m 5 -o /dev/null -w 'HTTP %{http_code}' "http://$ip:8080/health/live" 2>&1 | tail -1
  echo "  (curl exit=${PIPESTATUS[0]})"
}

SVC_SG=$(docker ps --format '{{.Names}}' | grep '^floci-aws-sg-' | grep -v "$EXP_ID" | head -1)
probe "servicio (grupo por defecto)" "$SVC_SG"
probe "experimental (8080 abierto)"  "floci-aws-sg-$EXP_ID"

docker exec "floci-aws-sg-$EXP_ID" nft list ruleset 2>&1 | head -40
aws logs tail /ecs/project-logistic-api --since 1h | tail -3
```

## Cómo leer el resultado

| Servicio (sin regla) | Experimental (8080 abierto) | Conclusión |
| :--- | :--- | :--- |
| `timeout (exit 28)` | `HTTP 200` | El filtrado de entrada funciona y evalúa reglas: el diseño de security groups se puede ensayar en Floci. |
| `timeout (exit 28)` | `timeout` | El filtrado bloquea todo, o el host no es un origen válido; habría que probar con un origen dentro de la red y revisar `nft`. |
| `HTTP 200` | `HTTP 200` | El filtrado no se aplica a este tipo de tráfico y el `000` anterior tuvo otra causa. |
| `000 con exit 7` | cualquiera | La conexión se rechaza en vez de descartarse: es otro mecanismo y hay que investigar. |

Cuando acabes, limpia lo experimental (no afecta al servicio):
```bash
aws ecs stop-task --cluster project-logistic --task "$EXP_ID" >/dev/null
sleep 5
aws ec2 delete-security-group --group-id "$SG_OPEN"
```