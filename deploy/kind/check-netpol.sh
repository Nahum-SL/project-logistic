#!/usr/bin/env bash
# Checks whether the cluster's network plugin enforces NetworkPolicy: a pod must
# become unreachable after a default-deny ingress policy is applied to its
# namespace. A plugin that does not enforce policies accepts the object and
# ignores it, so the isolation of phase 3 would pass without protecting anything.
#
# Requires: kubectl pointing at a kind cluster. Exit status: 0 enforced, 1 not.
set -euo pipefail

ns=netpol-check

log() { printf '==> %s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

command -v kubectl >/dev/null || die "missing dependency: kubectl"
context=$(kubectl config current-context)
[[ "$context" == kind-* ]] || die "context '$context' is not a kind cluster; refusing to run"

cleanup() { kubectl delete namespace "$ns" --ignore-not-found --wait=false >/dev/null 2>&1 || true; }
trap cleanup EXIT
kubectl delete namespace "$ns" --ignore-not-found >/dev/null

log "creating pods in namespace $ns"
kubectl create namespace "$ns" >/dev/null
kubectl -n "$ns" run web --image=nginx:1.27-alpine --port=80 >/dev/null
kubectl -n "$ns" run client --image=busybox:1.37 --restart=Never --command -- sleep 600 >/dev/null
kubectl -n "$ns" wait --for=condition=Ready pod/web pod/client --timeout=180s >/dev/null

web_ip=$(kubectl -n "$ns" get pod web -o jsonpath='{.status.podIP}')
[[ -n "$web_ip" ]] || die "the web pod has no IP"

# The pod IP is used directly so DNS plays no part in the result.
reach() { kubectl -n "$ns" exec client -- wget -q -T 3 -O /dev/null "http://${web_ip}" >/dev/null 2>&1; }

reach || die "baseline failed: the client cannot reach the web pod before any policy"
log "baseline: reachable"

kubectl -n "$ns" apply -f - >/dev/null <<'POLICY'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-ingress
spec:
  podSelector: {}
  policyTypes:
    - Ingress
POLICY
log "applied default-deny-ingress"

# Programming the rules takes a moment: allow up to ~20 seconds.
for _ in $(seq 1 10); do
  if ! reach; then
    log "after the policy: NOT reachable"
    echo "VERDICT: NetworkPolicy is enforced"
    exit 0
  fi
  sleep 2
done

log "after the policy: still reachable"
echo "VERDICT: NetworkPolicy is NOT enforced by this cluster's network plugin"
exit 1
