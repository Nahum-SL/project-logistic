# ADR-003: Infrastructure as code with Terraform

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-11 |
| Scope | How the cloud resources of `project-logistic` are defined and created |

## Context

The deployment on Floci was created by imperative, idempotent scripts (`deploy/ecs/bootstrap-*.sh`). They work and were rehearsed from an empty environment, but they have limits that matter before moving to AWS:

- They say how to create things, not what should exist. There is no plan before a change and no way to see drift.
- Floci stores a repeated security group rule twice; the scripts had to check for existence by hand, one resource at a time.
- The same definitions will have to run on AWS, with a different set of differences (no `floci-only` rules, real VPC endpoints or NAT).

## Decision

1. **Terraform** with the `hashicorp/aws` provider (`~> 6.0`) defines the AWS resources. OpenTofu reads the same configuration and is an acceptable substitute; the HCL does not change.
2. **One root configuration per environment**, starting with `infra/floci/`. There are no modules until a second environment (AWS) needs to reuse something; before that they would only add indirection.
3. **Emulator specifics are isolated.** The provider block of `infra/floci/providers.tf` (test credentials, per-service endpoints, skipped validations) is the only place that knows about Floci today. Resources that exist only because of the emulator (the `floci-only` security group rules) will live in a single file, `floci_only.tf`, so they can be removed in one step.
4. **State is local and not versioned** while the target is Floci (`.gitignore` excludes `*.tfstate*` and `tfplan`). It belongs to one emulator instance and is deleted together with it by `deploy/floci/reset.sh`. On AWS it moves to a remote backend with locking.
5. **Out of Terraform's scope:** database users and migrations (they are not AWS resources; `migrate` applies them), building and pushing the image, the task definition revision of each deployment, and the ECS service. The service is the deployment unit: it needs an image already pushed and a registered task definition, and `deploy.sh` replaces its revision on every release. Terraform could only create it once and then ignore every attribute that changes, and it would need a flag to skip it before the first image exists (otherwise a later `plan` without the flag proposes to destroy it). `bootstrap-service.sh` keeps that role, next to `register-taskdef.sh` and `deploy.sh`, which form the deployment path. Decided on 2026-12-12; revisit it when a pipeline owns deployments on AWS.
6. **Migration is stage by stage.** A stage moves when Terraform builds the same environment as its script and the comparison proves it; the script is then removed. Order: base resources, secret and IAM, database, network.

## How a stage is verified

`deploy/ecs/describe-environment.sh` prints a normalized description of the environment (no IDs, ARNs or revisions). A stage is accepted when, on an empty Floci: `terraform apply` succeeds, a second `terraform plan` reports no changes, and the description matches the one produced by the scripts. A difference is either fixed or documented.

## Alternatives considered

- **Keep the scripts.** No plan, no drift detection, one hand-written existence check per resource. Rejected.
- **CloudFormation or CDK.** Floci emulates CloudFormation, but the result would be tied to one cloud's tooling and the learning value for the roadmap is lower. Rejected.
- **OpenTofu.** Same language and provider; Terraform was chosen for ecosystem familiarity and because Floci documents its setup with it. The change is a binary swap if the licence matters later.

## Consequences

- Changes are reviewed as a plan before they are applied; the CI can check formatting and validity without any emulator.
- Any secret that Terraform creates ends up in the state. The database master password must not be passed as a plain argument on AWS: RDS can manage it in Secrets Manager (`manage_master_user_password`). This matters when the database stage is migrated.
- The provider reads many attributes of each resource; Floci may not implement every one. Each gap found is recorded in `docs/infraestructure/floci-vs-aws.md` and decides whether that resource stays in a script.
- Until every stage is migrated there are two mechanisms. The runbook states which one owns each step.

## Status of the work

| Stage | Environment | Status |
|---|---|---|
| Base resources (cluster, repository, bucket and its controls, log group) | Floci | Verified (2026-12-11): applied on an empty Floci, second plan without changes, environment description identical except one default value (`BucketKeyEnabled: false` is sent explicitly) |
| Secret and IAM (secret `project-logistic/db-app`, execution and task roles) | Floci | Verified (2026-12-11): applied on an empty Floci (14 resources with the base ones), second plan without changes, policies read back as written, `verify-iam.sh` 6/6, secret and role names identical to the reference |
| Database instance (users and migrations stay in `bootstrap-database.sh`) | Floci | Verified (2026-12-11): applied on an empty Floci (15 resources), second plan without changes, `rds.instance` identical to the reference |
| Network (security groups, load balancer, target group, listener; emulator rules in `floci_only.tf`) | Floci | Verified (2026-12-12): applied on an empty Floci, second plan without changes, environment description identical, service healthy behind the load balancer and smoke test 109/109 |
| ECS service | Floci | Not migrated by decision (see Decision, point 5): it stays in `bootstrap-service.sh` |
| Any stage | AWS | Planned. Not verified on AWS |