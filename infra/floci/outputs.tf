output "cluster_name" {
  value = aws_ecs_cluster.main.name
}

output "repository_url" {
  value = aws_ecr_repository.api.repository_url
}

output "documents_bucket" {
  value = aws_s3_bucket.documents.bucket
}

output "log_group" {
  value = aws_cloudwatch_log_group.api.name
}