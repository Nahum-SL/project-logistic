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

Not tested yet: signed Content-Length, `If-None-Match` on PUT, bucket policy, security groups, SSE.

---

## Floci 2.5.0 vs AWS: presigned PUT
- Checksum SHA-256 firmado: enforced (400 BadDigest), igual que AWS.
- Content-Type firmado: NO enforced (AWS: 403 SignatureDoesNotMatch). El backend lo verifica con HeadObject y una lista de tipos permitidos.
- Pendiente de probar: Content-Length firmado, If-None-Match, bucket policy, security groups.

# No hay AWS_ACCESS_KEY_ID en el task definition, a propósito. En AWS real, S3_ENDPOINT y S3_PUBLIC_ENDPOINT van vacíos y S3_USE_PATH_STYLE en false, y el bucket real sale de la configuración del entorno.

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