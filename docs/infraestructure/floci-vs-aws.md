# Floci 2.5.0 vs AWS: differences found

Each row was observed, not assumed. Validate the "AWS" column again before production.

| Area | AWS | Floci 2.5.0 | Consequence |
|---|---|---|---|
| Presigned PUT, signed SHA-256 | 400 BadDigest | 400 BadDigest | Same behavior |
| Presigned PUT, signed Content-Type | 403 SignatureDoesNotMatch | Accepted (200), stores the sent type | API verifies the stored type against an allow-list |
| S3 identity policies | Enforced | Not enforced (put outside `documents/*` succeeds) | Validate with `deploy/ecs/verify-iam.sh` and, finally, on AWS |
| HeadObject on a missing key without `s3:ListBucket` | 403 | 404 | Missing `ListBucket` is invisible locally |
| Task role credentials | Always available | Off by default; needs `FLOCI_SERVICES_ECS_TASK_ROLE_CREDENTIALS_ENABLED=true` | Set in `deploy/floci/compose.yaml` |
| ECS `healthStatus` | HEALTHY/UNHEALTHY | UNKNOWN | `deploy.sh` checks `/health/ready` itself |
| ECS service deployment state | Reliable `deployments` | Not relied upon | `deploy.sh` compares running tasks with the new task definition |
| IAM simulator | Available | Available (`simulate-principal-policy`) | Used for the S3 task-role policy |
| Security group enforcement | Always on | Off by default; `FLOCI_NETWORK_SECURITY_GROUP_ENFORCEMENT_ENABLED=true` filters awsvpc tasks with nftables (`inet floci_sg`) | Must be enabled to rehearse the network design |
| Default security group | Allows traffic between its members | No ingress rules at all | A task with the default group is unreachable when enforcement is on |
| Task address with enforcement on | ENI address inside the VPC | The task shares the namespace of a `floci-aws-sg-<id>` container; reachable at that container's `floci-net` address, not at the ENI address (`172.31.x`) | `deploy.sh` must resolve the task differently |
| ALB security groups | Evaluated | Stored only; the proxy and health checker ignore them | The ALB-to-app rule cannot be validated end to end; the app sees Floci's address as the source |
| ALB listener ports | 80 / 443 on the ALB | Bound on the Floci host; must be published in `deploy/floci/compose.yaml` | A non-privileged port is used locally |
| Security group source = another group, peer task started later | Evaluated by group membership | Evaluated. Verified 2026-12-08: a client task started after the API task was admitted | Group-to-group rules can be rehearsed in any start order |
| Security group CIDR rule, source is another task | Union of rules: any matching rule admits the peer | Per-peer drop rules are placed before CIDR rules: a CIDR narrower than 0.0.0.0/0 that contains the peer (a /16) does not admit it, 0.0.0.0/0 does. Verified 2026-12-08 | Between tasks use group references; CIDR rules only reach sources that are not tasks (ALB proxy, host, plain containers) |
| Security group egress to destinations that are not tasks | Evaluated | Evaluated by IP and port. Verified 2026-12-08: with egress limited to Floci:4566 and the RDS endpoint, another port on the same IP and another IP were dropped; the allowed ones connected | "The API only talks to S3 and the database" can be rehearsed |
| RDS endpoint | A dedicated address in the VPC | The same address as Floci (`172.20.0.2`), port 7001 | An egress rule to Floci's /32 covers both S3 (4566) and the database (7001) |
| RDS security groups | Evaluated on the DB instance | Not modelled: `describe-db-instances` returns a placeholder `sg-00000000` that does not exist. Not verified with traffic | The DB tier rule can only be designed, not rehearsed |
| Repeating a security group rule | InvalidPermission.Duplicate error | The rule is stored twice. Found 2026-12-09 | Scripts must check whether a rule exists before adding it (bootstrap-network.sh does) |

Not tested yet: signed Content-Length, `If-None-Match` on PUT, bucket policy, security groups, SSE.

---

## Floci 2.5.0 vs AWS: presigned PUT
- Checksum SHA-256 firmado: enforced (400 BadDigest), igual que AWS.
- Content-Type firmado: NO enforced (AWS: 403 SignatureDoesNotMatch). El backend lo verifica con HeadObject y una lista de tipos permitidos.
- Pendiente de probar: Content-Length firmado, If-None-Match, bucket policy, security groups.

### No hay AWS_ACCESS_KEY_ID en el task definition, a propósito. En AWS real, S3_ENDPOINT y S3_PUBLIC_ENDPOINT van vacíos y S3_USE_PATH_STYLE en false, y el bucket real sale de la configuración del entorno.

-----

Si el segundo funciona, Floci acepta las policies pero no las evalúa para S3. Eso va a la nota de diferencias Floci/AWS, y la validación real de esta policy tendrá que hacerse con IAM Policy Simulator o en una cuenta de pruebas de AWS.
```bash
ROLE=arn:aws:iam::000000000000:role/project-logistic-api-task
CREDS=$(aws sts assume-role --role-arn "$ROLE" --role-session-name probe --query Credentials --output json)
export_creds() { AWS_ACCESS_KEY_ID=$(jq -r .AccessKeyId <<<"$CREDS") AWS_SECRET_ACCESS_KEY=$(jq -r .SecretAccessKey <<<"$CREDS") AWS_SESSION_TOKEN=$(jq -r .SessionToken <<<"$CREDS") "$@"; }

echo x > /tmp/probe.txt
export_creds aws s3api put-object --bucket project-logistic-documents-local --key documents/probe.txt --body /tmp/probe.txt   # debe pasar
export_creds aws s3api put-object --bucket project-logistic-documents-local --key other/probe.txt --body /tmp/probe.txt      # AWS real: AccessDenied
```


----

```bash
# ¿Floci implementa el simulador de IAM? Con él sí podríamos validar la policy aquí.
aws iam simulate-principal-policy \
  --policy-source-arn arn:aws:iam::000000000000:role/project-logistic-api-task \
  --action-names s3:PutObject \
  --resource-arns arn:aws:s3:::project-logistic-documents-local/other/x \
  --query 'EvaluationResults[].{action:EvalActionName,decision:EvalDecision}'
```

- S3 IAM: Floci 2.5.0 vends task-role credentials but does not evaluate identity policies on S3
  (put outside `documents/*` succeeds). Validate the policy with IAM Policy Simulator on AWS.
- Real S3 returns 403 (not 404) on HeadObject for a missing key without s3:ListBucket; Floci
  returns 404 regardless, so a missing ListBucket permission is invisible locally.

---

Verificacion de :
```bash
docs/infraestructure/experiments/references-beetwen-groups.md
```