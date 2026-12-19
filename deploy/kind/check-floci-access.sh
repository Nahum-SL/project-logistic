#!/usr/bin/env bash
# Checks that a pod in the kind cluster can reach Floci, by name and by address:
# the database proxy answers with a MySQL greeting on 7001 and the S3 endpoint
# answers an HTTP request on 4566. Run deploy/kind/connect-floci.sh first.
#
# Requires: kubectl pointing at a kind cluster, docker. Exit status: 0 if every
# check passes, 1 otherwise.
set -euo pipefail

pod=floci-probe
status=0

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

for tool in kubectl docker; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done
context=$(kubectl config current-context)
[[ "$context" == kind-* ]] || die "context '$context' is not a kind cluster; refusing to run"

floci_ip=$(docker network inspect floci-net \
  -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{"\n"}}{{end}}' |
  awk '$1=="floci"{sub("/.*","",$2); print $2}')
[[ "$floci_ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "cannot find the 'floci' container on floci-net"

trap 'kubectl delete pod "$pod" --ignore-not-found --wait=false >/dev/null 2>&1 || true' EXIT
kubectl delete pod "$pod" --ignore-not-found >/dev/null
kubectl run "$pod" --image=busybox:1.37 --restart=Never --command -- sleep 300 >/dev/null
kubectl wait --for=condition=Ready "pod/$pod" --timeout=120s >/dev/null

# The checks read protocol content, not just a connection: a MySQL server sends
# its greeting first, and wget only succeeds if the HTTP server answers (busybox
# nc closes the connection at the end of its input, before the answer arrives).
# shellcheck disable=SC2016  # $1 and $2 belong to the shell that runs inside the pod
db_greeting='nc -w 3 "$1" "$2" </dev/null | head -c 1 | wc -c'
# shellcheck disable=SC2016  # same: expanded inside the pod, not here
s3_answer='wget -q -T 3 -O /dev/null "http://$1:$2/" && echo ok'

check() { # LABEL HOST PORT COMMAND EXPECTED
  local got
  got=$(kubectl exec "$pod" -- sh -c "$4" _ "$2" "$3" 2>/dev/null | tr -d '[:space:]' || true)
  if [[ "$got" == "$5" ]]; then
    printf 'PASS %-14s %-16s %s\n' "$1" "$2" "$3"
  else
    printf 'FAIL %-14s %-16s %s\n' "$1" "$2" "$3"
    status=1
  fi
}

log "probing from pod $pod (floci address: $floci_ip)"
check "database" floci "7001" "$db_greeting" 1
check "database" "$floci_ip" "7001" "$db_greeting" 1
check "s3 endpoint" floci "4566" "$s3_answer" ok
check "s3 endpoint" "$floci_ip" "4566" "$s3_answer" ok

exit "$status"
