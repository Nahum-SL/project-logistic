#!/usr/bin/env bash
# Attaches the kind nodes to floci-net so pods can reach the emulator: the
# database proxy (7001) and the S3 endpoint (4566). Docker keeps networks apart,
# so without this the cluster cannot see Floci. Idempotent.
#
# Run it again after recreating the cluster, or after deploy/floci/reset.sh
# (which removes the attachments when it removes the network).
#
# Requires: kind, docker, a running Floci (deploy/floci/up.sh).
set -euo pipefail

cluster="${KIND_CLUSTER:-project-logistic}"
network=floci-net

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

for tool in kind docker; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done
docker network inspect "$network" >/dev/null 2>&1 ||
  die "network $network does not exist; start Floci first (deploy/floci/up.sh)"

mapfile -t nodes < <(kind get nodes --name "$cluster" 2>/dev/null)
((${#nodes[@]} > 0)) || die "no nodes for kind cluster '$cluster'"

for node in "${nodes[@]}"; do
  attached=$(docker inspect "$node" \
    -f '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}')
  if grep -qw "$network" <<<"$attached"; then
    log "$node is already on $network"
  else
    docker network connect "$network" "$node"
    log "attached $node to $network"
  fi
done
