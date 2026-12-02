```bash
# Reiniciar Floci con la variable nueva (el estado es persistente; el servicio ECS recrea la tarea)
cd ~/projects/yonda/project-logistic/deploy/floci && ./up.sh
docker ps --format '{{.Names}}\t{{.Status}}' | grep floci          # espera "healthy"
eval "$(floci env --host localhost)"

# Roles y task definition
cd ../ecs && ./bootstrap-iam.sh

# Imagen con el código S3 (HEAD ya lo contiene); tags IMMUTABLE: uno nuevo por commit
cd ~/projects/yonda/project-logistic
TAG=$(git rev-parse --short HEAD)
REPO_URI=$(aws ecr describe-repositories --repository-names project-logistic-api \
  --query 'repositories[0].repositoryUri' --output text)
docker build -t "$REPO_URI:$TAG" backend && docker push "$REPO_URI:$TAG"

IMAGE_TAG=$TAG deploy/ecs/register-taskdef.sh
aws ecs update-service --cluster project-logistic --service project-logistic-api \
  --task-definition project-logistic-api --query 'service.taskDefinition'
```

### Comprobar el estado
```bash
docker ps -a --format '{{.Names}}\t{{.Status}}' | grep -E 'floci|network-helper'
docker images | grep network-helper
aws logs tail /ecs/project-logistic-api --since 5m
```

### Smoke contra la tarea
```bash
CONTAINER=$(docker ps --format '{{.Names}}' | grep -E '^floci-aws-ecs-.*-api$' | head -1)
IP=$(docker inspect -f '{{(index .NetworkSettings.Networks "floci-net").IPAddress}}' "$CONTAINER")
BASE_URL=http://$IP:8080 scripts/smoke-documents.sh | tail -15
```

### ¿Floci aplica la policy? (opcional pero útil)
```bash
ROLE=arn:aws:iam::000000000000:role/project-logistic-api-task
CREDS=$(aws sts assume-role --role-arn "$ROLE" --role-session-name probe --query Credentials --output json)
export_creds() { AWS_ACCESS_KEY_ID=$(jq -r .AccessKeyId <<<"$CREDS") AWS_SECRET_ACCESS_KEY=$(jq -r .SecretAccessKey <<<"$CREDS") AWS_SESSION_TOKEN=$(jq -r .SessionToken <<<"$CREDS") "$@"; }

echo x > /tmp/probe.txt
export_creds aws s3api put-object --bucket project-logistic-documents-local --key documents/probe.txt --body /tmp/probe.txt   # debe pasar
export_creds aws s3api put-object --bucket project-logistic-documents-local --key other/probe.txt --body /tmp/probe.txt      # AWS real: AccessDenied
```
Si el segundo funciona, Floci acepta las policies pero no las evalúa para S3. Eso va a la nota de diferencias Floci/AWS, y la validación real de esta policy tendrá que hacerse con IAM Policy Simulator o en una cuenta de pruebas de AWS.