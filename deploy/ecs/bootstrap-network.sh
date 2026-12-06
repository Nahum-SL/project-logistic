#!/usr/bin/env bash
# Creates the network resources of the API in the emulator: security groups, an
# Application Load Balancer, a target group and a listener. Idempotent.
#
# Requires: eval "$(floci env --host localhost)"
set -euo pipefail

listener_port="${LISTENER_PORT:-8088}"

die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

vpc=$(aws ec2 describe-vpcs --query 'Vpcs[?IsDefault]|[0].VpcId' --output text)
read -r -a subnets <<<"$(aws ec2 describe-subnets \
  --query "Subnets[?VpcId=='$vpc']|[0:2].SubnetId" --output text)"
[[ -n "$vpc" && "$vpc" != None && ${#subnets[@]} -eq 2 ]] || die "cannot resolve the VPC and two subnets"

ensure_sg() { # NAME DESCRIPTION
  local id
  id=$(aws ec2 describe-security-groups \
    --query "SecurityGroups[?GroupName=='$1' && VpcId=='$vpc'].GroupId|[0]" --output text)
  if [[ -z "$id" || "$id" == None ]]; then
    id=$(aws ec2 create-security-group --group-name "$1" --description "$2" \
      --vpc-id "$vpc" --query GroupId --output text)
  fi
  [[ -n "$id" && "$id" != None ]] || die "no id for security group $1"
  echo "$id"
}

# authorize SG ARGS...: ignores only "rule already exists".
authorize() {
  local out
  if ! out=$(aws ec2 authorize-security-group-ingress "$@" 2>&1); then
    grep -qi 'duplicate' <<<"$out" || { echo "$out" >&2; return 1; }
  fi
}

sg_alb=$(ensure_sg pl-alb 'project-logistic: load balancer')
sg_app=$(ensure_sg pl-app 'project-logistic: API tasks')

authorize --group-id "$sg_alb" --protocol tcp --port "$listener_port" --cidr 0.0.0.0/0
authorize --group-id "$sg_app" --protocol tcp --port 8080 --source-group "$sg_alb"

# Floci only: its ALB proxy reaches the tasks from Floci's own address, not from
# a member of pl-alb, so the rule above never matches. Remove for AWS.
floci_cidr=$(docker network inspect floci-net -f '{{(index .IPAM.Config 0).Subnet}}')
[[ -n "$floci_cidr" ]] || die "cannot read the floci-net subnet"
authorize --group-id "$sg_app" --ip-permissions \
  "IpProtocol=tcp,FromPort=8080,ToPort=8080,IpRanges=[{CidrIp=${floci_cidr},Description=floci-only: emulated ALB proxy}]"

lb_arn=$(aws elbv2 describe-load-balancers \
  --query "LoadBalancers[?LoadBalancerName=='pl-api'].LoadBalancerArn|[0]" --output text)
if [[ -z "$lb_arn" || "$lb_arn" == None ]]; then
  lb_arn=$(aws elbv2 create-load-balancer --name pl-api --type application \
    --scheme internet-facing --subnets "${subnets[@]}" --security-groups "$sg_alb" \
    --query 'LoadBalancers[0].LoadBalancerArn' --output text)
fi

tg_arn=$(aws elbv2 describe-target-groups \
  --query "TargetGroups[?TargetGroupName=='pl-api-tg'].TargetGroupArn|[0]" --output text)
if [[ -z "$tg_arn" || "$tg_arn" == None ]]; then
  # Liveness, not readiness: a database outage must not remove every task.
  tg_arn=$(aws elbv2 create-target-group --name pl-api-tg --protocol HTTP --port 8080 \
    --vpc-id "$vpc" --target-type ip --health-check-protocol HTTP \
    --health-check-path /health/live --health-check-interval-seconds 5 \
    --healthy-threshold-count 2 --unhealthy-threshold-count 2 \
    --query 'TargetGroups[0].TargetGroupArn' --output text)
fi

listener=$(aws elbv2 describe-listeners --load-balancer-arn "$lb_arn" \
  --query "Listeners[?Port==\`$listener_port\`].ListenerArn|[0]" --output text)
if [[ -z "$listener" || "$listener" == None ]]; then
  aws elbv2 create-listener --load-balancer-arn "$lb_arn" --protocol HTTP \
    --port "$listener_port" \
    --default-actions "Type=forward,TargetGroupArn=$tg_arn" >/dev/null
fi

cat <<EOF
security groups: pl-alb=$sg_alb pl-app=$sg_app
load balancer:   $lb_arn
target group:    $tg_arn
listener:        http://127.0.0.1:${listener_port}
EOF