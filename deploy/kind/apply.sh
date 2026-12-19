#!/usr/bin/env bash
# Builds the API image, loads it into the kind cluster and applies the manifests
# of deploy/k8s. Idempotent.
#
# Requires: kubectl pointing at a kind cluster, docker, kind, a clean backend/
# tree (the image tag is the commit hash) and the database credentials exported
# by the caller: RDS_APP_USER RDS_APP_PASSWORD (backend/floci-rds.env).
# The secrets are sent to the cluster through stdin, never as arguments. The AWS
# credentials are the fixed values Floci accepts: this script is for the emulator.
set -euo pipefail

cd "$(dirname "$0")/../.."

cluster="${KIND_CLUSTER:-project-logistic}"
namespace=project-logistic

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

: "${RDS_APP_USER:?set RDS_APP_USER}" "${RDS_APP_PASSWORD:?set RDS_APP_PASSWORD}"
for tool in kubectl docker kind git; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done
context=$(kubectl config current-context)
[[ "$context" == "kind-${cluster}" ]] || die "context '$context' is not kind-${cluster}; refusing to run"
[[ -z "$(git status --porcelain backend)" ]] || die "backend/ has uncommitted changes; commit first"

tag=$(git rev-parse --short HEAD)
image="project-logistic-api:${tag}"

log "building $image"
docker build -q -t "$image" backend >/dev/null
log "loading $image into the cluster"
kind load docker-image "$image" --name "$cluster"

kubectl apply -f deploy/k8s/00-namespace.yaml

# --dry-run piped to apply makes the command idempotent (create fails if the
# secret exists). The values travel through stdin as an env file.
apply_secret() { # NAME, KEY=VALUE lines on stdin
  kubectl -n "$namespace" create secret generic "$1" --from-env-file=/dev/stdin \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}
printf 'DB_USER=%s\nDB_PASSWORD=%s\n' "$RDS_APP_USER" "$RDS_APP_PASSWORD" | apply_secret api-db
printf 'AWS_ACCESS_KEY_ID=test\nAWS_SECRET_ACCESS_KEY=test\n' | apply_secret api-aws

for manifest in deploy/k8s/10-*.yaml deploy/k8s/20-*.yaml deploy/k8s/30-*.yaml; do
  kubectl apply -f "$manifest"
done
# The image tag is rendered here so the committed manifest stays free of it.
sed "s#image: project-logistic-api:.*#image: ${image}#" deploy/k8s/40-deployment.yaml |
  kubectl apply -f -

log "waiting for the rollout"
kubectl -n "$namespace" rollout status deployment/api --timeout=180s
kubectl -n "$namespace" get pods -o wide
