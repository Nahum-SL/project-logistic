#!/usr/bin/env bash
# Stores the application's database credentials in Secrets Manager as
# {"username": ..., "password": ...}, the shape register-taskdef.sh reads.
# Idempotent: creates the secret, or writes a new version only if the value
# changed. Run it after bootstrap-database.sh and before bootstrap-iam.sh.
#
# Requires: eval "$(floci env --host localhost)"; tools: aws, jq.
# Credentials, exported by the caller: RDS_APP_USER RDS_APP_PASSWORD
# The secret travels as a command-line argument, so it is visible to local
# processes while `aws` runs: fine for the emulator only.
set -euo pipefail

secret_id="${DB_SECRET_ID:-project-logistic/db-app}"

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

: "${RDS_APP_USER:?set RDS_APP_USER}" "${RDS_APP_PASSWORD:?set RDS_APP_PASSWORD}"
for tool in aws jq; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done
aws sts get-caller-identity >/dev/null 2>&1 ||
  die "AWS CLI cannot reach the emulator; run: eval \"\$(floci env --host localhost)\""

desired=$(jq -cS -n '{username: env.RDS_APP_USER, password: env.RDS_APP_PASSWORD}')

if aws secretsmanager describe-secret --secret-id "$secret_id" >/dev/null 2>&1; then
  current=$(aws secretsmanager get-secret-value --secret-id "$secret_id" \
    --query SecretString --output text)
  if [[ "$(jq -cS . <<<"$current" 2>/dev/null || true)" == "$desired" ]]; then
    log "secret $secret_id is up to date"
  else
    aws secretsmanager put-secret-value --secret-id "$secret_id" \
      --secret-string "$desired" >/dev/null
    log "wrote a new version of $secret_id"
  fi
else
  aws secretsmanager create-secret --name "$secret_id" \
    --secret-string "$desired" >/dev/null
  log "created $secret_id"
fi