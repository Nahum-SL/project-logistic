variable "region" {
  description = "AWS region."
  type        = string
  default     = "us-east-1"
}

variable "floci_endpoint" {
  description = "URL of the Floci emulator, as seen from the machine running Terraform."
  type        = string
  default     = "http://localhost:4566"
}

variable "documents_bucket" {
  description = "Name of the bucket that stores the uploaded documents."
  type        = string
  default     = "project-logistic-documents-local"
}

variable "rds_app_username" {
  description = "Database user of the application, stored in the secret. Pass it with TF_VAR_rds_app_username."
  type        = string
}

variable "rds_app_password" {
  description = "Database password of the application, stored in the secret. Pass it with TF_VAR_rds_app_password; never write it in a .tf or .tfvars file."
  type        = string
  sensitive   = true
}

variable "secret_recovery_window_days" {
  description = "Days Secrets Manager keeps a deleted secret. 0 deletes it at once, which the emulator needs to be rebuilt under the same name; use the default (30) on AWS."
  type        = number
  default     = 0
}