# ADR-005: Kubernetes as a second runtime for the API

| | |
|---|---|
| Status | Proposed |
| Date | 2026-12-13 |
| Scope | How the API will be run on Kubernetes, and in what order |

## Context

The API runs on ECS Fargate semantics inside the Floci emulator, with the base resources, secret, IAM roles, database and network managed by Terraform (ADR-003). The next goal is to learn Kubernetes and apply its good practices on the same application, without cloud cost, before considering EKS.

The application is already suited to it: one stateless container image, configuration through environment variables, liveness (`/health/live`) and readiness (`/health/ready`) endpoints, a read-only root filesystem and graceful shutdown.

## Decision

1. **Learn on kind**, a local multi-node cluster that runs in Docker. It is the standard tool for this, it matches upstream Kubernetes, and it can be deleted and recreated in a minute. Floci can also create EKS clusters backed by k3s, but that is useful to test the AWS-shaped API (phase 6), not to learn Kubernetes itself.
2. **ECS stays the reference deployment** until the Kubernetes one passes the same checks: the smoke test (109 cases) and the zero-downtime rollout test of `deploy.sh`. Nothing is removed before that.
3. **Same image, same endpoints, same configuration keys.** No Kubernetes-specific change in the application code unless a phase proves it necessary.
4. **Plain manifests first, then Kustomize.** Writing each object by hand teaches what Helm would hide. Helm is only considered for third-party charts (ingress controller, metrics-server).
5. **The database and S3 stay in Floci**, outside the cluster, reached over the network. This keeps the comparison with ECS fair and avoids running a stateful database in Kubernetes before the stateless part is solid.
6. **Each phase has an exit criterion** that is a command, not an impression.

## How the concepts map

| ECS and AWS (today) | Kubernetes |
|---|---|
| Task definition | Pod template inside a Deployment |
| ECS service, desired count, rolling update | Deployment, replicas, `RollingUpdate` strategy |
| ALB, listener, target group | Ingress (or Gateway API) and Service |
| Target group health check | Readiness probe (plus liveness and startup probes) |
| Security groups | NetworkPolicy (needs a CNI that enforces it) |
| Execution role (pull image, read secret) | Image pull credentials and the secret delivery mechanism |
| Task role (S3 access) | ServiceAccount with IRSA or EKS Pod Identity on AWS |
| Secrets Manager injected as env vars | Secret; on AWS, External Secrets or the Secrets Store CSI driver |
| CloudWatch log group | Container stdout collected by the cluster |
| Migrations run by a script | A Job |

## Phases

| # | Phase | Practices applied | Exit criterion |
|---|---|---|---|
| 0 | Tools and cluster | kind cluster with 1 control-plane and 1 worker (the machine has 4 GB of RAM), default network plugin checked for NetworkPolicy enforcement, `kubectl`, `kubeconform` | `kubectl get nodes` shows 2 ready nodes and `deploy/kind/check-netpol.sh` reports enforcement |
| 1 | Run the API | Namespace, Deployment, ClusterIP Service, ConfigMap, Secret, resource requests and limits, startup, liveness and readiness probes, non-root user, `readOnlyRootFilesystem`, all capabilities dropped, `seccompProfile: RuntimeDefault`, `automountServiceAccountToken: false` | Smoke test passes through `kubectl port-forward` |
| 2 | Traffic and rollouts | Ingress controller, two replicas, `maxUnavailable: 0`, PodDisruptionBudget, topology spread, graceful shutdown | The relay loop of `deploy.sh` sees no failed request during a rollout |
| 3 | Isolation | Default-deny NetworkPolicy plus explicit allows (ingress controller to API; API to Floci on 4566 and 7001), Pod Security Admission `restricted`, minimal RBAC | A pod without the allow rule cannot reach the API or Floci |
| 4 | Configuration and delivery | Kustomize base and overlays, migrations as a Job, HorizontalPodAutoscaler with metrics-server, images pinned by digest, manifest checks in CI | `kubectl apply -k` rebuilds the namespace from empty; CI rejects an invalid manifest |
| 5 | Operations | Rollback with `rollout undo`, resource usage review, logs and events as the first debugging tools | A broken release is rolled back without manual edits |
| 6 | EKS | `aws_eks_cluster` in Terraform against Floci (API shape), then the AWS-side replacements from the table above | Planned; decided after phase 5 |

## Open risks

- A kind node is a Docker container, so reaching Floci (database proxy on 7001, S3 on 4566) depends on attaching the nodes to the `floci-net` network or on host addresses. Phase 1 has to prove this before anything else.
- Whether the default kind network plugin enforces NetworkPolicy depends on its version, so it is measured with `deploy/kind/check-netpol.sh` instead of assumed. It was checked on kind v0.33.0 and enforces; the check must be repeated after upgrading kind.
- Two runtimes mean double maintenance until ECS is retired. The checks in decision 2 limit how long that lasts.

## Out of scope

Service mesh, operators, multi-cluster, GitOps tooling and running the database inside the cluster. Each can be proposed in its own ADR once the phases above are done.

## Status of the work

| Phase | Status |
|---|---|
| 0 | Verified (2026-12-16): kind v0.33.0, node image v1.37.0, `kubectl` v1.38.0 (one minor version ahead of the server). Two nodes ready. The default network plugin enforces NetworkPolicy (`check-netpol.sh`). With the Floci stack running, the machine used about 2.0 GB of 4.9 GB; the control-plane node takes about 850 MiB and the worker about 256 MiB |
| 1 | Verified (2026-12-19): the API runs in namespace `project-logistic` under Pod Security `restricted`, reaches Floci by name, has 0 restarts and QoS class Burstable, and the smoke test passes 109/109 through `kubectl port-forward`. The very first smoke run reported one failed case that was not captured and did not reproduce in the next run; it stays open until it either reappears with logs or is ruled out by repeated runs |
| 2 to 6 | Planned. Nothing implemented or verified |
