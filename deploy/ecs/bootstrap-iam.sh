#!/usr/bin/env bash
# Creates the ECS task execution role used to pull the image, read the database
# secret and write logs. Idempotent: safe to run more than once.
#
# Requires the AWS CLI to point at the emulator: eval "$(floci env --host localhost)"
set -euo pipefail

role_name=project-logistic-ecs-execution
secret_id=project-logistic/db-app
log_group=/ecs/project-logistic-api

secret_arn=$(aws secretsmanager describe-secret --secret-id "$secret_id" --query ARN --output text)
account=$(aws sts get-caller-identity --query Account --output text)

trust_policy=$(jq -n '{
  Version: "2012-10-17",
  Statement: [{
    Effect: "Allow",
    Principal: {Service: "ecs-tasks.amazonaws.com"},
    Action: "sts:AssumeRole"
  }]
}')

# Least privilege: one secret and one log group, nothing else.
permissions=$(jq -n --arg secret "$secret_arn" --arg logs "arn:aws:logs:*:${account}:log-group:${log_group}:*" '{
  Version: "2012-10-17",
  Statement: [
    {Effect: "Allow", Action: "secretsmanager:GetSecretValue", Resource: $secret},
    {Effect: "Allow", Action: ["logs:CreateLogStream", "logs:PutLogEvents"], Resource: $logs}
  ]
}')

if aws iam get-role --role-name "$role_name" >/dev/null 2>&1; then
  echo "role $role_name already exists; updating its policy"
else
  aws iam create-role --role-name "$role_name" \
    --assume-role-policy-document "$trust_policy" \
    --query 'Role.Arn' --output text
fi

aws iam put-role-policy --role-name "$role_name" \
  --policy-name project-logistic-runtime \
  --policy-document "$permissions"

echo "ok: arn:aws:iam::${account}:role/${role_name}"