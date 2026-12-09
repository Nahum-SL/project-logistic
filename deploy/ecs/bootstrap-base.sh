#!/usr/bin/env bash
# Creates the base resources the other deploy scripts assume: the ECS cluster,
# the ECR repository, the documents bucket and the API log group. Idempotent.
#
# Requires: eval "$(floci env --host localhost)"
#   STRICT=1  fail if a control (bucket settings, log retention) cannot be applied;
#             use this on AWS
set -euo pipefail

cluster="${CLUSTER:-project-logistic}"
repo="${ECR_REPO:-project-logistic-api}"
bucket="${S3_BUCKET:-project-logistic-documents-local}"
log_group="${LOG_GROUP:-/ecs/project-logistic-api}"
retention_days="${LOG_RETENTION_DAYS:-14}"

log() { printf '==> %s\n' "$*"; }
warn() { printf 'WARN: %s\n' "$*" >&2; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

aws sts get-caller-identity >/dev/null 2>&1 ||
  die "AWS CLI cannot reach the emulator; run: eval \"\$(floci env --host localhost)\""

# --- ECS cluster -----------------------------------------------------------
status=$(aws ecs describe-clusters --clusters "$cluster" \
  --query 'clusters[0].status' --output text 2>/dev/null || true)
if [[ "$status" == ACTIVE ]]; then
  log "cluster $cluster exists"
else
  aws ecs create-cluster --cluster-name "$cluster" >/dev/null
  log "created cluster $cluster"
fi

# --- ECR repository --------------------------------------------------------
# deploy.sh tags images with the commit hash and relies on immutable tags.
mutability=$(aws ecr describe-repositories --repository-names "$repo" \
  --query 'repositories[0].imageTagMutability' --output text 2>/dev/null || true)
if [[ -z "$mutability" || "$mutability" == None ]]; then
  aws ecr create-repository --repository-name "$repo" \
    --image-tag-mutability IMMUTABLE >/dev/null
  log "created repository $repo (immutable tags)"
elif [[ "$mutability" != IMMUTABLE ]]; then
  die "repository $repo exists with $mutability tags; deploy.sh relies on IMMUTABLE"
else
  log "repository $repo exists"
fi

# --- Documents bucket ------------------------------------------------------
if aws s3api head-bucket --bucket "$bucket" >/dev/null 2>&1; then
  log "bucket $bucket exists"
else
  aws s3api create-bucket --bucket "$bucket" >/dev/null
  log "created bucket $bucket"
fi

failed=0
# control NAME COMMAND...: a control the emulator does not implement is reported,
# not fatal, unless STRICT=1.
control() {
  local name=$1 out
  shift
  if ! out=$("$@" 2>&1); then
    warn "control not applied: $name (${out//$'\n'/ })"
    failed=1
  fi
}

control "public access block" aws s3api put-public-access-block --bucket "$bucket" \
  --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
control "ownership controls" aws s3api put-bucket-ownership-controls --bucket "$bucket" \
  --ownership-controls 'Rules=[{ObjectOwnership=BucketOwnerEnforced}]'
control "versioning" aws s3api put-bucket-versioning --bucket "$bucket" \
  --versioning-configuration Status=Enabled
control "default encryption" aws s3api put-bucket-encryption --bucket "$bucket" \
  --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}'

# --- Log group -------------------------------------------------------------
# The task definition logs to it with the awslogs driver, which does not create
# the group unless asked to.
found=$(aws logs describe-log-groups --log-group-name-prefix "$log_group" \
  --query "logGroups[?logGroupName=='$log_group'].logGroupName|[0]" --output text 2>/dev/null || true)
if [[ -z "$found" || "$found" == None ]]; then
  aws logs create-log-group --log-group-name "$log_group"
  log "created log group $log_group"
else
  log "log group $log_group exists"
fi
control "log retention ${retention_days} days" aws logs put-retention-policy \
  --log-group-name "$log_group" --retention-in-days "$retention_days"

if ((failed)); then
  [[ "${STRICT:-0}" == 1 ]] && die "some controls were not applied (STRICT=1)"
  warn "acceptable only if the emulator does not implement them; never on AWS"
fi
log "base resources ready"