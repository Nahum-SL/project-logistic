# Two roles, both assumed by ECS tasks:
#   - execution: used by ECS itself to read the secret and write logs;
#   - task: used by the application code to reach S3.

data "aws_iam_policy_document" "ecs_tasks_assume" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

# --- Execution role: one secret and one log group, nothing else ---

data "aws_iam_policy_document" "execution_runtime" {
  statement {
    effect    = "Allow"
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [aws_secretsmanager_secret.db_app.arn]
  }

  statement {
    effect    = "Allow"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.api.arn}:*"]
  }
}

resource "aws_iam_role" "execution" {
  name               = "project-logistic-ecs-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks_assume.json
}

resource "aws_iam_role_policy" "execution_runtime" {
  name   = "project-logistic-runtime"
  role   = aws_iam_role.execution.id
  policy = data.aws_iam_policy_document.execution_runtime.json
}

# --- Task role: what the application itself may do ---

# PutObject is needed because presigned PUT URLs inherit the signer's
# permissions. ListBucket makes S3 answer 404 instead of 403 for a missing key,
# which the API maps to "file has not been uploaded".
data "aws_iam_policy_document" "task_s3_documents" {
  statement {
    sid       = "ObjectsUnderDocuments"
    effect    = "Allow"
    actions   = ["s3:PutObject", "s3:GetObject"]
    resources = ["${aws_s3_bucket.documents.arn}/documents/*"]
  }

  statement {
    sid       = "ListToGetNotFoundInsteadOfForbidden"
    effect    = "Allow"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.documents.arn]

    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["documents/*"]
    }
  }
}

resource "aws_iam_role" "task" {
  name               = "project-logistic-api-task"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks_assume.json
}

resource "aws_iam_role_policy" "task_s3_documents" {
  name   = "project-logistic-s3-documents"
  role   = aws_iam_role.task.id
  policy = data.aws_iam_policy_document.task_s3_documents.json
}