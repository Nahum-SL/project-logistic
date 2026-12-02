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

# --- Task role: what the application itself may do (assumed by the app code) ---
task_role_name=project-logistic-api-task
bucket="${S3_BUCKET:-project-logistic-documents-local}"

# PutObject is needed because presigned PUT URLs inherit the signer's
# permissions. ListBucket makes S3 answer 404 instead of 403 for a missing key,
# which the API maps to "file has not been uploaded".
task_permissions=$(jq -n --arg bucket "$bucket" '{
  Version: "2012-10-17",
  Statement: [
    {
      Sid: "ObjectsUnderDocuments",
      Effect: "Allow",
      Action: ["s3:PutObject", "s3:GetObject"],
      Resource: ("arn:aws:s3:::" + $bucket + "/documents/*")
    },
    {
      Sid: "ListToGetNotFoundInsteadOfForbiddexn",
      Effect: "Allow",
      Action: "s3:ListBucket",
      Resource: ("arn:aws:s3:::" + $bucket),
      Condition: {StringLike: {"s3:prefix": "documents/*"}}
    }
  ]
}')

if aws iam get-role --role-name "$task_role_name" >/dev/null 2>&1; then
  echo "role $task_role_name already exists; updating its policy"
else
  aws iam create-role --role-name "$task_role_name" \
    --assume-role-policy-document "$trust_policy" \
    --query 'Role.Arn' --output text
fi

aws iam put-role-policy --role-name "$task_role_name" \
  --policy-name project-logistic-s3-documents \
  --policy-document "$task_permissions"

echo "ok: arn:aws:iam::${account}:role/${task_role_name}"

echo "ok: arn:aws:iam::${account}:role/${role_name}"