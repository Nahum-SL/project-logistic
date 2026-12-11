# Base resources the rest of the deployment assumes. Replaces
# deploy/ecs/bootstrap-base.sh.

locals {
  project = "project-logistic"
}

resource "aws_ecs_cluster" "main" {
  name = local.project
}

# deploy.sh tags images with the commit hash and relies on immutable tags.
resource "aws_ecr_repository" "api" {
  name                 = "${local.project}-api"
  image_tag_mutability = "IMMUTABLE"

  image_scanning_configuration {
    scan_on_push = false
  }
}

resource "aws_s3_bucket" "documents" {
  bucket = var.documents_bucket
}

resource "aws_s3_bucket_versioning" "documents" {
  bucket = aws_s3_bucket.documents.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_public_access_block" "documents" {
  bucket = aws_s3_bucket.documents.id

  block_public_acls       = true
  ignore_public_acls      = true
  block_public_policy     = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "documents" {
  bucket = aws_s3_bucket.documents.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "documents" {
  bucket = aws_s3_bucket.documents.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# The task definition logs here with the awslogs driver, which does not create
# the group unless asked to.
resource "aws_cloudwatch_log_group" "api" {
  name              = "/ecs/${local.project}-api"
  retention_in_days = 14
}