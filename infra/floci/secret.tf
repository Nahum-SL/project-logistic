# Database credentials of the application, in the shape register-taskdef.sh
# reads: {"username": ..., "password": ...}.
#
# The password reaches Terraform only through a sensitive variable and is stored
# in the state, which is local and not versioned (ADR-003). On AWS this secret
# must not be written this way: see the consequences in ADR-003.
resource "aws_secretsmanager_secret" "db_app" {
  name        = "project-logistic/db-app"
  description = "Credentials of the application's database user"

  # The emulator is reset often; a recovery window would block recreating the
  # secret under the same name. Keep the default window on AWS.
  recovery_window_in_days = var.secret_recovery_window_days
}

resource "aws_secretsmanager_secret_version" "db_app" {
  secret_id = aws_secretsmanager_secret.db_app.id
  secret_string = jsonencode({
    username = var.rds_app_username
    password = var.rds_app_password
  })
}