# Everything in this file exists only because of the emulator. Delete it when
# moving to AWS and replace it with the real rules:
#   - egress from the tasks to the database group on 3306, by group reference;
#   - egress to S3 on 443 through a gateway endpoint prefix list or the NAT.
# Verified in Floci: egress is filtered by IP and port for destinations that are
# not tasks; DNS is always allowed by the emulator.

# Floci's ALB proxy reaches the tasks from Floci's own address, not from a member
# of pl-alb, so the group reference in network.tf never matches there.
resource "aws_vpc_security_group_ingress_rule" "app_from_floci_proxy" {
  security_group_id = aws_security_group.app.id
  description       = "floci-only: emulated ALB proxy"
  ip_protocol       = "tcp"
  from_port         = 8080
  to_port           = 8080
  cidr_ipv4         = var.floci_network_cidr
}

resource "aws_vpc_security_group_egress_rule" "app_to_floci_s3" {
  security_group_id = aws_security_group.app.id
  description       = "floci-only: S3 endpoint"
  ip_protocol       = "tcp"
  from_port         = 4566
  to_port           = 4566
  cidr_ipv4         = "${var.floci_address}/32"
}

resource "aws_vpc_security_group_egress_rule" "app_to_floci_database" {
  security_group_id = aws_security_group.app.id
  description       = "floci-only: database proxy"
  ip_protocol       = "tcp"
  from_port         = var.database_port
  to_port           = var.database_port
  cidr_ipv4         = "${var.floci_address}/32"
}