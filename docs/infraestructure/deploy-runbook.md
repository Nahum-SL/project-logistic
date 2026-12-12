# Deploy runbook (Floci)

How to bring the API up on the Floci AWS emulator from an empty environment, and how to ship a change afterwards.

| | |
|---|---|
| Environment | Local, Floci 2.5.0 (`deploy/floci/up.sh`) |
| Status of the automation | Implemented and Verified (Floci). The base resources are managed with Terraform (`infra/floci/`, see ADR-003); the secret, the IAM roles and the database instance too; the rest is still scripts under `deploy/ecs/` |
| Rehearsed from scratch | **Yes**, 2026-12-09 on Floci 2.5.0: steps 1 to 10 ran on an empty Floci with no manual intervention, the smoke test passed (109/109), `deploy.sh` rolled a second revision, and `describe-environment.sh` matched the environment that had been built by hand. The base resources were rebuilt with Terraform on 2026-12-11: `apply` on an empty Floci, a second `plan` with no changes, and the environment description identical except for one default value (`BucketKeyEnabled: false`, which Terraform sends explicitly) |
| AWS | Not applicable yet. Differences are listed in `floci-vs-aws.md` |

## Prerequisites

- `docker`, `aws` (CLI v2), `terraform` (>= 1.6; `tofu` works the same), `jq`, `git`, and [`migrate`](https://github.com/golang-migrate/migrate) with the MySQL driver.
- An env file with the database credentials, not versioned (`backend/floci-rds.env`). It must export:
  `RDS_MASTER_USER`, `RDS_MASTER_PASSWORD`, `RDS_APP_USER`, `RDS_APP_PASSWORD`.
- A clean `backend/` tree for `deploy.sh` (the image tag is the commit hash).

Terraform and every script below are idempotent: running it again on a ready environment changes nothing.

## From an empty environment

Run from the repository root.

| # | Command | Creates | Check |
|---|---|---|---|
| 1 | `deploy/floci/up.sh` | The Floci container (ports 4566, 7001-7099, 8088) | `docker ps` shows `floci` as healthy |
| 2 | `eval "$(floci env --host localhost)"` | Points the AWS CLI at the emulator | `aws sts get-caller-identity` answers |
| 3 | `set -a; source backend/floci-rds.env; set +a`<br>`export TF_VAR_rds_app_username="$RDS_APP_USER" TF_VAR_rds_app_password="$RDS_APP_PASSWORD" TF_VAR_rds_master_username="$RDS_MASTER_USER" TF_VAR_rds_master_password="$RDS_MASTER_PASSWORD"`<br>`cd infra/floci`<br>`terraform init` (first time only)<br>`terraform apply`<br>`terraform plan`<br>`cd ../..` | ECS cluster, ECR repository (immutable tags), documents bucket with its controls, log group; secret `project-logistic/db-app` with `{username, password}`; execution role `project-logistic-ecs-execution` and task role `project-logistic-api-task` with their inline policies; RDS instance `project-logistic-db` (MariaDB 11.4.5, port 7001), which makes `apply` wait until it is available | `apply` ends with `Apply complete!`; the second `plan` says `No changes` |
| 4 | `deploy/ecs/bootstrap-database.sh` (same shell as step 3: it reads the `RDS_*` variables) | The application user (`SELECT, INSERT, UPDATE` only) and the schema migrations, in the instance Terraform created | Ends with `database ready on 127.0.0.1:7001`; `migrate ... version` prints the latest migration |
| 5 | `deploy/ecs/verify-iam.sh` | Nothing: checks the task role policy with the IAM simulator (the emulator does not enforce identity policies on S3) | All 6 checks print `PASS` |
| 6 | `deploy/ecs/bootstrap-network.sh` | Security groups `pl-alb` and `pl-app` (egress limited to Floci), ALB `pl-api`, target group `pl-api-tg`, listener 8088 | Prints the group, load balancer and target group IDs |
| 7 | `tag=$(git rev-parse --short HEAD)`<br>`uri=$(aws ecr describe-repositories --repository-names project-logistic-api --query 'repositories[0].repositoryUri' --output text)`<br>`docker build -t "$uri:$tag" backend && docker push "$uri:$tag"`<br>`IMAGE_TAG=$tag deploy/ecs/register-taskdef.sh` | First image and task definition | `register-taskdef.sh` prints a revision with status `ACTIVE` |
| 8 | `deploy/ecs/bootstrap-service.sh` | ECS service behind the target group | Prints `service is healthy` |
| 9 | `curl -s http://127.0.0.1:8088/health/ready`<br>`BASE_URL=http://127.0.0.1:8088 scripts/smoke-documents.sh` | Nothing | `{"status":"ok"}`; `109 passed, 0 failed` |

Step 7 is only needed the first time: `deploy.sh` needs an existing service and `bootstrap-service.sh` needs a registered task definition.

## Resetting Floci to empty

```bash
deploy/floci/reset.sh
deploy/floci/up.sh        # must print "Container floci Started"; "Running" means the reset did not happen
```

Floci keeps its state in Docker volumes and recreates the containers it manages while it is running, so deleting containers is not enough: the script stops Floci first, then removes what it created, and fails if any Floci volume is left. It also deletes the Terraform state in `infra/floci/`, which describes resources that no longer exist.

This deletes everything in Floci: the emulated database, the bucket contents and the images. The local MariaDB on port 3307 is a different stack and is not touched. After it, start again at step 1 (and `docker compose up -d api` to reattach the local API to the new network).

## Comparing environments

`deploy/ecs/describe-environment.sh` prints one normalized line per resource (names, settings and rules; no IDs, ARNs or revision numbers). Save it before a change and compare afterwards:

```bash
deploy/ecs/describe-environment.sh > /tmp/before.txt
# ... change something, or rebuild the environment ...
deploy/ecs/describe-environment.sh > /tmp/after.txt
diff /tmp/before.txt /tmp/after.txt
```

A value the emulator cannot return is printed as `n/a`; a missing resource shows up as a difference. This is how the rehearsal proved that the scripts rebuild the same environment.

## Shipping a change

```bash
git status --short backend      # must be empty: commit first
deploy/ecs/deploy.sh
```

`deploy.sh` builds and pushes the image tagged with the commit, registers a task definition, rolls the service, waits for a `healthy` target in the load balancer (the emulated ALB forwards to every target when none is healthy, so a response alone proves nothing), checks `/health/ready` through the listener and runs the smoke test. On failure it prints the command to roll back to the previous task definition.

## When something fails

| Symptom | Likely cause | What to do |
|---|---|---|
| `AWS CLI cannot reach the emulator` | The shell lost the Floci environment | `eval "$(floci env --host localhost)"` |
| `bootstrap-service.sh` waits and shows `targets: none` | The task did not start | `aws ecs describe-tasks` for the stop reason; `aws logs tail /ecs/project-logistic-api --since 5m` |
| `no healthy target` after the task is running | Liveness check failing | Logs as above; the target group checks `/health/live`, not `/health/ready` |
| `/health/ready` fails but `/health/live` passes | The API cannot reach the database or S3 | Logs; confirm `pl-app` egress still allows `floci:4566` and `floci:7001` (`aws ec2 describe-security-groups --group-names pl-app --query 'SecurityGroups[0].IpPermissionsEgress'`) |
| `no active task definition` | Step 7 was skipped | Register one with `register-taskdef.sh` |
| Terraform fails with `AlreadyExists` | Floci still holds resources the Terraform state does not know about (the reset did not happen, or the state was deleted on its own) | `deploy/floci/reset.sh`, then `deploy/floci/up.sh` and start again; never delete the state alone |
| Terraform asks for `rds_app_*` or `rds_master_*` variables | The variables were not exported in this shell | Repeat the first two commands of step 3 |

## Notes

- Floci stores a repeated security group rule twice instead of rejecting it as AWS does, so `bootstrap-network.sh` checks whether a rule exists before adding it. Running it again is safe.
- The security group rules marked `floci-only` (ALB proxy ingress and the egress to Floci's address) exist because of how the emulator behaves. Remove them when moving to AWS; see `floci-vs-aws.md`.
- `bootstrap-database.sh` and `bootstrap-secret.sh` pass passwords as command-line arguments. That is acceptable against a local emulator and not on AWS.
- Terraform keeps its state in `infra/floci/terraform.tfstate`, which is not versioned and belongs to one Floci instance: `reset.sh` deletes both together. The state can hold secrets, so it is never committed.
- The scripts under `deploy/ecs/` are being replaced by Terraform stage by stage (ADR-003). Until a stage is migrated, its script remains the source of truth.