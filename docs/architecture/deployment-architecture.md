# Deployment Architecture

## Scope

This document describes where `project-logistic` runs, which resources each environment contains, how a new version reaches the running service, and which identities and secrets are involved.

Network topology (VPC, subnets, security groups, exposure of the API) is described in `networking-architecture.md`. Setup commands and troubleshooting are in `docs/infraestructure/`.

Status terms follow `README.md` (`Implemented`, `Verified`, `Deployed`, `Planned`). Verification always names the environment.

Reviewed against `main` on 2026-12-02. The visual overview is `diagram/deployment.mmd`.

## Environments

| Environment | Purpose | State |
|---|---|---|
| Local | Day-to-day development: the API container from `compose.yaml` with a MariaDB 11.8 container | Implemented, Verified (health check, `scripts/smoke-documents.sh`) |
| Floci | Rehearsal of the AWS deployment on an AWS emulator: ECR, ECS, RDS, Secrets Manager, IAM, CloudWatch Logs, S3 | Implemented, Deployed, Verified (same smoke test against the ECS task) |
| AWS | Real infrastructure | **Planned.** Nothing has been deployed or validated |

A resource that works in Floci is not evidence that it behaves the same on AWS. Known differences are in `docs/infraestructure/floci-vs-aws.md`.

## Application artifact

| Aspect | Detail | Implementation |
|---|---|---|
| Build | Multi-stage: Go builder, static binary (`CGO_ENABLED=0`, `-trimpath`) | `backend/Dockerfile` |
| Runtime image | `scratch` with CA certificates and the `/api` binary; no shell and no OS packages | `backend/Dockerfile` |
| Health | `/api healthcheck` subcommand probes `/health/live`; readiness is `/health/ready` and checks the database | `backend/cmd/api/healthcheck.go` |
| Tag | The short git commit hash; the ECR repository rejects overwriting a tag | `deploy/ecs/deploy.sh` |
| Configuration | Environment variables; secrets are injected, never baked into the image | `backend/.env.example` |

Status: Implemented, Verified (Local, Floci).

## Local environment

`compose.yaml` runs one container, `project-logistic-api`, on the external Docker network `yonda-net`, published only on `127.0.0.1:8080`. It reads `backend/.env` and connects to a MariaDB container named `project-logistic-db`.

That MariaDB instance, its accounts and its volume are **managed outside this repository** (under the developer's home directory). Anything the application needs from it is documented in `docs/infraestructure/execute_migrations.md`, but the instance itself is not reproducible from this repo.

The API is also attached to `floci-net` so it can reach the Floci S3 endpoint.

Migrations are applied manually with `golang-migrate` using a dedicated migrator account; the application account has only `SELECT`, `INSERT` and `UPDATE`.

## Floci environment

### Emulator

`deploy/floci/compose.yaml` starts Floci (image tag pinned, `2.5.0`) on the Docker network `floci-net` and publishes the AWS API on `127.0.0.1:4566` and the RDS proxy ports `7001-7099` on loopback only. State is persistent (volume `floci-data`). `deploy/floci/up.sh` supplies the version and the group of the Docker socket.

Floci mounts the Docker socket to create the RDS and ECS containers. That is equivalent to root on the host, so this setup must stay on a development machine.

### Resources

| Resource | Detail | Created by | Status |
|---|---|---|---|
| ECR repository | `project-logistic-api`, immutable tags | Manual CLI (see `docs/infraestructure/`) | Deployed (Floci) |
| ECS cluster and service | Cluster `project-logistic`, service `project-logistic-api`, one task, Fargate launch type | Manual CLI | Deployed (Floci) |
| Task definition | Family `project-logistic-api`, `awsvpc`, 256 CPU units, 512 MiB, read-only root filesystem, container health check, `awslogs` | `deploy/ecs/register-taskdef.sh` | Implemented, Deployed (Floci) |
| RDS | MariaDB 11.8 (the series Amazon RDS supports), reached through the Floci proxy port `7001` | Manual CLI | Deployed (Floci) |
| Secret | `project-logistic/db-app` with `username` and `password` for the application account | Manual CLI | Deployed (Floci) |
| Log group | `/ecs/project-logistic-api` | Manual CLI | Deployed (Floci) |
| IAM roles | Execution role and task role | `deploy/ecs/bootstrap-iam.sh` | Implemented, Deployed (Floci) |
| S3 bucket | `project-logistic-documents-local` | Manual CLI | Deployed (Floci) |

Only the task definition and the IAM roles are versioned as scripts. The other resources were created by hand and there is no infrastructure as code yet (see Known limitations).

### Identities

The two roles have different jobs and must not be merged.

| Role | Assumed by | Permissions |
|---|---|---|
| `project-logistic-ecs-execution` | The ECS agent, to start the task | Read one secret (`secretsmanager:GetSecretValue`) and write to one log group |
| `project-logistic-api-task` | The application code, at runtime | `s3:PutObject` and `s3:GetObject` on `documents/*`; `s3:ListBucket` with prefix `documents/*` |

The task role is delivered to the container by Floci's task-role credentials endpoint (`FLOCI_SERVICES_ECS_TASK_ROLE_CREDENTIALS_ENABLED=true`), so the task definition contains no access keys. The policy is Verified with the IAM simulator in Floci (`deploy/ecs/verify-iam.sh`); Floci does not enforce S3 identity policies on real requests, so it is **not verified on AWS**.

### Configuration and secrets

- Non-secret settings (database host and port, bucket, endpoints) are plain `environment` entries of the task definition.
- The database user and password come from Secrets Manager through `valueFrom` with a JSON key, resolved by the execution role at task start.
- The application database account is separate from the migrator account and from the RDS master account.

## Deployment flow

`deploy/ecs/deploy.sh` is the only supported way to roll out a version to Floci. It requires the AWS CLI to point at the emulator.

1. Refuse to continue if `backend/` has uncommitted changes, so the image tag matches the code.
2. Use the commit hash as the tag. Build and push the image, or reuse it if the tag already exists.
3. Register a new task definition revision for that tag.
4. Update the service to the new revision.
5. Wait until every running task uses the new revision and the running count equals the desired count.
6. Resolve the new task's container address and wait for `/health/ready` to answer `200`.
7. Run `scripts/smoke-documents.sh` against that task.
8. On failure, print the command that restores the previous task definition. Rollback is manual.

Status: Implemented, Verified (Floci).

The script does not rely on the ECS `healthStatus` or the service `deployments` fields, because Floci does not report them faithfully.

## Continuous integration

`.github/workflows/ci.yml` runs on every pull request and on pushes to `main`:

| Job | Checks |
|---|---|
| Format, vet and unit tests | `gofmt`, `go mod tidy`, `go vet` (with and without the integration tag), unit tests with the race detector |
| Integration tests (MariaDB) | Repository tests against a MariaDB container |
| Vulnerability scan | `govulncheck` |
| Lint shell scripts | `bash -n` and ShellCheck over `deploy/` and `scripts/` |
| Docker image build | `docker build` of `backend/` |
| Migrations round-trip (MariaDB) | `up`, `down -all`, `up` |

`main` is protected by a GitHub ruleset that requires a pull request and passing status checks. That ruleset lives in the repository settings and is not versioned here.

CI validates the code and the image. It does **not** deploy: promotion to Floci is the manual `deploy.sh`.

## Known limitations

- **No infrastructure as code.** Most Floci resources were created by hand. They cannot be rebuilt from the repository, and AWS would need the same work again.
- **No load balancer.** The task is reached directly by its container address, which changes on every deployment. `deploy.sh` looks it up through Docker.
- **A single task.** There is no redundancy, so a deployment briefly replaces the only running copy.
- **No continuous deployment.** Deployment is a manual command.
- **Manual rollback.** On AWS, ECS deployment circuit breakers should be evaluated instead of reproducing this.
- **No TLS to the database.** Required before a production deployment.
- **The local MariaDB is outside the repository.**
- **Observability is limited** to container logs in CloudWatch Logs. There are no metrics, alarms or tracing.

## Planned

AWS deployment is **Planned**. It requires, at least: a VPC design with private subnets for the database, an ALB, security groups, real Secrets Manager and IAM, S3 bucket hardening, and infrastructure as code. These items are tracked in `networking-architecture.md` and `docs/infraestructure/s3-documents-production.md`.

## Related documents

- `diagram/deployment.mmd`: deployment overview.
- `document-storage-architecture.md`: the S3 flow and the task role permissions in context.
- `docs/infraestructure/floci-vs-aws.md`: differences found between Floci and AWS.
- `docs/infraestructure/foci-rds-maridb.md`, `docs/infraestructure/execute_migrations.md`: database setup and migrations.