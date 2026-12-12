# Security groups, load balancer, target group and listener of the API.
#
# Security chain: the internet reaches the load balancer on the listener port;
# only the load balancer reaches the tasks on 8080. The tasks' egress is limited
# in floci_only.tf for the emulator; on AWS it will point at the database group
# and at S3 (see the network section of the architecture docs).

data "aws_vpc" "default" {
  default = true
}

data "aws_subnets" "default" {
  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default.id]
  }
}

locals {
  # Two subnets, sorted so the choice does not change between runs.
  alb_subnets = slice(sort(data.aws_subnets.default.ids), 0, 2)
}

# --- Security groups ---

resource "aws_security_group" "alb" {
  name        = "pl-alb"
  description = "project-logistic: load balancer"
  vpc_id      = data.aws_vpc.default.id
}

resource "aws_security_group" "app" {
  name        = "pl-app"
  description = "project-logistic: API tasks"
  vpc_id      = data.aws_vpc.default.id
}

resource "aws_vpc_security_group_ingress_rule" "alb_listener" {
  security_group_id = aws_security_group.alb.id
  ip_protocol       = "tcp"
  from_port         = var.listener_port
  to_port           = var.listener_port
  cidr_ipv4         = "0.0.0.0/0"
}

# Terraform removes the default allow-all egress rule of a group it creates, so
# it has to be declared to keep the load balancer's current behaviour.
resource "aws_vpc_security_group_egress_rule" "alb_all" {
  security_group_id = aws_security_group.alb.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_vpc_security_group_ingress_rule" "app_from_alb" {
  security_group_id            = aws_security_group.app.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
  referenced_security_group_id = aws_security_group.alb.id
}

# --- Load balancer ---

resource "aws_lb" "api" {
  name               = "pl-api"
  load_balancer_type = "application"
  internal           = false
  subnets            = local.alb_subnets
  security_groups    = [aws_security_group.alb.id]
}

resource "aws_lb_target_group" "api" {
  name        = "pl-api-tg"
  protocol    = "HTTP"
  port        = 8080
  target_type = "ip"
  vpc_id      = data.aws_vpc.default.id

  # Liveness, not readiness: a database outage must not remove every task.
  health_check {
    protocol            = "HTTP"
    path                = "/health/live"
    interval            = 5
    healthy_threshold   = 2
    unhealthy_threshold = 2
  }
}

resource "aws_lb_listener" "http" {
  load_balancer_arn = aws_lb.api.arn
  protocol          = "HTTP"
  port              = var.listener_port

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.api.arn
  }
}