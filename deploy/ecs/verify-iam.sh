#!/usr/bin/env bash
# Checks the task role policy with the IAM simulator, since the emulator does
# not enforce identity policies on S3 requests.
set -euo pipefail

role=arn:aws:iam::000000000000:role/project-logistic-api-task
bucket="${S3_BUCKET:-project-logistic-documents-local}"
status=0

check() { # EXPECTED ACTION RESOURCE
  local got
  got="$(aws iam simulate-principal-policy --policy-source-arn "$role" \
    --action-names "$2" --resource-arns "$3" \
    --query 'EvaluationResults[0].EvalDecision' --output text)"
  if [[ "$got" == "$1" ]]; then
    printf 'PASS %-12s %-18s %s\n' "$got" "$2" "$3"
  else
    printf 'FAIL expected %s, got %s: %s %s\n' "$1" "$got" "$2" "$3"
    status=1
  fi
}

check allowed      s3:PutObject    "arn:aws:s3:::$bucket/documents/x"
check allowed      s3:GetObject    "arn:aws:s3:::$bucket/documents/x"
check implicitDeny s3:PutObject    "arn:aws:s3:::$bucket/other/x"
check implicitDeny s3:GetObject    "arn:aws:s3:::$bucket/other/x"
check implicitDeny s3:DeleteObject "arn:aws:s3:::$bucket/documents/x"
check implicitDeny s3:PutObject    "arn:aws:s3:::another-bucket/documents/x"

exit "$status"