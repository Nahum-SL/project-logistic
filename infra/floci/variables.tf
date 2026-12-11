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