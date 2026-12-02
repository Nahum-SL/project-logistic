## Limpieza y verificación opcional
```bash
aws s3 rm s3://project-logistic-documents-local/documents/probe.txt
aws s3 rm s3://project-logistic-documents-local/other/probe.txt

# ¿Floci implementa el simulador de IAM? Con él sí podríamos validar la policy aquí.
aws iam simulate-principal-policy \
  --policy-source-arn arn:aws:iam::000000000000:role/project-logistic-api-task \
  --action-names s3:PutObject \
  --resource-arns arn:aws:s3:::project-logistic-documents-local/other/x \
  --query 'EvaluationResults[].{action:EvalActionName,decision:EvalDecision}'
```