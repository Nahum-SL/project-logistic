# The database instance. The application user and the schema migrations are not
# AWS resources: deploy/ecs/bootstrap-database.sh applies them (ADR-003).
#
# The master password reaches Terraform through a sensitive variable and is
# stored in the state (local and not versioned on Floci). On AWS, use
# manage_master_user_password instead, so RDS keeps it in Secrets Manager.
resource "aws_db_instance" "main" {
  identifier     = "project-logistic-db"
  engine         = "mariadb"
  engine_version = "11.4.5"
  instance_class = "db.t3.micro"

  allocated_storage = 20
  db_name           = "project_logistic"
  port              = var.database_port

  username = var.rds_master_username
  password = var.rds_master_password

  # Emulator only: there is no snapshot to keep when Floci is reset.
  skip_final_snapshot = true
}