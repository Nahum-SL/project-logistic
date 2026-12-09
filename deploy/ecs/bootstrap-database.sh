#!/usr/bin/env bash
# Creates the RDS instance, the least-privilege application user and applies the
# migrations (with the master user: they run DDL). Idempotent.
#
# Requires: eval "$(floci env --host localhost)"; tools: aws, jq, docker, migrate.
# SQL runs through a mariadb client container on floci-net, so no host client is needed.
# Credentials, exported by the caller (do not hard-code them):
#   RDS_MASTER_USER RDS_MASTER_PASSWORD RDS_APP_USER RDS_APP_PASSWORD
# The master password is passed to `aws` and `migrate` as an argument, so it is
# visible to local processes while they run: fine for the emulator only.
set -euo pipefail

cd "$(dirname "$0")/../.."

instance="${DB_INSTANCE:-project-logistic-db}"
db_name=project_logistic
timeout="${DB_TIMEOUT:-300}"
client_image="${MARIADB_IMAGE:-mariadb:11.8}"

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

: "${RDS_MASTER_USER:?set RDS_MASTER_USER}" "${RDS_MASTER_PASSWORD:?set RDS_MASTER_PASSWORD}"
: "${RDS_APP_USER:?set RDS_APP_USER}" "${RDS_APP_PASSWORD:?set RDS_APP_PASSWORD}"
[[ "$RDS_APP_USER" =~ ^[A-Za-z0-9_]+$ ]] || die "RDS_APP_USER may only contain letters, digits and _"

for tool in aws jq docker migrate; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done
aws sts get-caller-identity >/dev/null 2>&1 ||
  die "AWS CLI cannot reach the emulator; run: eval \"\$(floci env --host localhost)\""

sql_quote() { # VALUE -> value escaped for use inside a single-quoted SQL string
  local v=$1
  v=${v//\\/\\\\}
  v=${v//\'/\'\'}
  printf '%s' "$v"
}

# --- Instance --------------------------------------------------------------
state=$(aws rds describe-db-instances --db-instance-identifier "$instance" \
  --query 'DBInstances[0].DBInstanceStatus' --output text 2>/dev/null || true)
if [[ -z "$state" || "$state" == None ]]; then
  log "creating $instance"
  aws rds create-db-instance --db-instance-identifier "$instance" \
    --engine mariadb --engine-version 11.4.5 --db-instance-class db.t3.micro \
    --allocated-storage 20 --db-name "$db_name" --port 7001 \
    --master-username "$RDS_MASTER_USER" --master-user-password "$RDS_MASTER_PASSWORD" >/dev/null
else
  log "$instance exists ($state)"
fi

deadline=$((SECONDS + timeout))
while ((SECONDS < deadline)); do
  state=$(aws rds describe-db-instances --db-instance-identifier "$instance" \
    --query 'DBInstances[0].DBInstanceStatus' --output text)
  [[ "$state" == available ]] && break
  sleep 3
done
[[ "$state" == available ]] || die "$instance is '$state' after ${timeout}s"

port=$(aws rds describe-db-instances --db-instance-identifier "$instance" \
  --query 'DBInstances[0].Endpoint.Port' --output text)
db_host=$(aws rds describe-db-instances --db-instance-identifier "$instance" \
  --query 'DBInstances[0].Endpoint.Address' --output text)
[[ "$port" =~ ^[0-9]+$ ]] || die "no endpoint port for $instance ($port)"
[[ -n "$db_host" && "$db_host" != None ]] || die "no endpoint address for $instance"

# The password reaches the container through the environment, not the command line.
admin_sql() { MYSQL_PWD="$RDS_MASTER_PASSWORD" docker run --rm --network floci-net \
  -e MYSQL_PWD "$client_image" mariadb -h"$db_host" -P"$port" \
  -u"$RDS_MASTER_USER" "$db_name" "$@"; }

deadline=$((SECONDS + 60))
until admin_sql -e 'SELECT 1' >/dev/null 2>&1; do
  ((SECONDS < deadline)) || die "the database does not accept connections on ${db_host}:${port}"
  sleep 2
done

# --- Application user: no ALTER, no DELETE --------------------------------
log "ensuring the application user $RDS_APP_USER"
app_pw=$(sql_quote "$RDS_APP_PASSWORD")
admin_sql -e "CREATE USER IF NOT EXISTS '${RDS_APP_USER}'@'%' IDENTIFIED BY '${app_pw}';
ALTER USER '${RDS_APP_USER}'@'%' IDENTIFIED BY '${app_pw}';
GRANT SELECT, INSERT, UPDATE ON \`${db_name}\`.* TO '${RDS_APP_USER}'@'%';"

# --- Migrations ------------------------------------------------------------
log "applying migrations"
master_user_enc=$(jq -rn --arg v "$RDS_MASTER_USER" '$v|@uri')
master_pw_enc=$(jq -rn --arg v "$RDS_MASTER_PASSWORD" '$v|@uri')
url="mysql://${master_user_enc}:${master_pw_enc}@tcp(127.0.0.1:${port})/${db_name}"
migrate -path backend/migrations -database "$url" up
migrate -path backend/migrations -database "$url" version
log "database ready on 127.0.0.1:$port"