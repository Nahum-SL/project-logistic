#!/usr/bin/env bash
# Registers the project-logistic-api task definition for an image already pushed
# to ECR.
#
#   IMAGE_TAG=<tag> ./register-taskdef.sh
#
# Requires the AWS CLI to point at the emulator: eval "$(floci env --host localhost)"
set -euo pipefail

: "${IMAGE_TAG:?set IMAGE_TAG to a tag that exists in the ECR repository}"

repo=project-logistic-api
region="${AWS_DEFAULT_REGION:-us-east-1}"

account=$(aws sts get-caller-identity --query Account --output text)
repository_uri=$(aws ecr describe-repositories --repository-names "$repo" \
  --query 'repositories[0].repositoryUri' --output text)
secret_arn=$(aws secretsmanager describe-secret --secret-id project-logistic/db-app \
  --query ARN --output text)
role_arn="arn:aws:iam::${account}:role/project-logistic-ecs-execution"
task_role_arn="arn:aws:iam::${account}:role/project-logistic-api-task"
bucket="${S3_BUCKET:-project-logistic-documents-local}"

# Fail early, with a clear message, if the tag was never pushed.
aws ecr describe-images --repository-name "$repo" \
  --image-ids "imageTag=${IMAGE_TAG}" >/dev/null

definition=$(jq -n \
  --arg image "${repository_uri}:${IMAGE_TAG}" \
  --arg secret "$secret_arn" \
  --arg role "$role_arn" \
  --arg task_role "$task_role_arn" \
  --arg bucket "$bucket" \
  --arg region "$region" '{
  family: "project-logistic-api",
  requiresCompatibilities: ["FARGATE"],
  networkMode: "awsvpc",
  cpu: "256",
  memory: "512",
  executionRoleArn: $role,
  taskRoleArn: $task_role,
  containerDefinitions: [{
    name: "api",
    image: $image,
    essential: true,
    readonlyRootFilesystem: true,
    portMappings: [{containerPort: 8080, protocol: "tcp"}],
    environment: [
      {name: "APP_ENV",   value: "development"},
      {name: "HTTP_PORT", value: "8080"},
      {name: "DB_HOST",   value: "floci"},
      {name: "DB_PORT",   value: "7001"},
      {name: "DB_NAME",   value: "project_logistic"},
      {name: "S3_BUCKET", value: $bucket},
      {name: "S3_REGION", value: $region},
      {name: "S3_ENDPOINT", value: "http://floci:4566"},
      {name: "S3_PUBLIC_ENDPOINT", value: "http://localhost:4566"},
      {name: "S3_USE_PATH_STYLE", value: "true"},
      {name: "S3_PRESIGN_TTL", value: "15m"}
    ],
    secrets: [
      {name: "DB_USER",     valueFrom: ($secret + ":username::")},
      {name: "DB_PASSWORD", valueFrom: ($secret + ":password::")}
    ],
    healthCheck: {
      command: ["CMD", "/api", "healthcheck"],
      interval: 15,
      timeout: 5,
      retries: 3,
      startPeriod: 10
    },
    logConfiguration: {
      logDriver: "awslogs",
      options: {
        "awslogs-group": "/ecs/project-logistic-api",
        "awslogs-region": $region,
        "awslogs-stream-prefix": "api"
      }
    }
  }]
}')

aws ecs register-task-definition --cli-input-json "$definition" \
  --query 'taskDefinition.{family:family,revision:revision,status:status}'