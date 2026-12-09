#!/usr/bin/env bash
# Creates the network resources of the API in the emulator: security groups, an
# Application Load Balancer, a target group and a listener. Idempotent.
#
# Requires: eval "$(floci env --host localhost)"; tools: aws, jq, docker.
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

# rule_present DIRECTION SG PORT KIND VALUE: does the group already have a TCP rule
# on PORT for that CIDR (KIND=cidr) or source group (KIND=group)? The emulator
# does not reject a repeated rule, it stores it twice, so the check is ours.
rule_present() {
  local key=IpPermissions
  [[ "$1" == egress ]] && key=IpPermissionsEgress
  aws ec2 describe-security-groups --group-ids "$2" --output json |
    jq -e --arg sg "$2" --arg key "$key" --arg kind "$4" --argjson port "$3" --arg value "$5" '
      [.SecurityGroups[] | select(.GroupId == $sg)[$key][]
       | select(.IpProtocol == "tcp" and .FromPort == $port)
       | if $kind == "group" then .UserIdGroupPairs[]?.GroupId else .IpRanges[]?.CidrIp end]
      | index($value) != null' >/dev/null
}

# ensure_rule DIRECTION SG PORT KIND VALUE [DESCRIPTION]: adds the TCP rule unless
# it is already there.
ensure_rule() {
  local direction=$1 sg=$2 port=$3 kind=$4 value=$5 description=${6:-} perm
  if rule_present "$direction" "$sg" "$port" "$kind" "$value"; then
    return 0
  fi
  if [[ "$kind" == group ]]; then
    perm="IpProtocol=tcp,FromPort=$port,ToPort=$port,UserIdGroupPairs=[{GroupId=$value}]"
  elif [[ -n "$description" ]]; then
    perm="IpProtocol=tcp,FromPort=$port,ToPort=$port,IpRanges=[{CidrIp=$value,Description=$description}]"
  else
    perm="IpProtocol=tcp,FromPort=$port,ToPort=$port,IpRanges=[{CidrIp=$value}]"
  fi
  aws ec2 "authorize-security-group-${direction}" --group-id "$sg" \
    --ip-permissions "$perm" >/dev/null
}

# authorize_egress SG ARGS...: same, for egress rules.
authorize_egress() {
  local out
  if ! out=$(aws ec2 authorize-security-group-egress "$@" 2>&1); then
    grep -qi 'duplicate' <<<"$out" || { echo "$out" >&2; return 1; }
  fi
}

sg_alb=$(ensure_sg pl-alb 'project-logistic: load balancer')
sg_app=$(ensure_sg pl-app 'project-logistic: API tasks')

ensure_rule ingress "$sg_alb" "$listener_port" cidr 0.0.0.0/0
ensure_rule ingress "$sg_app" 8080 group "$sg_alb"

# Floci only: its ALB proxy reaches the tasks from Floci's own address, not from
# a member of pl-alb, so the rule above never matches. Remove for AWS.
floci_cidr=$(docker network inspect floci-net -f '{{(index .IPAM.Config 0).Subnet}}')
[[ -n "$floci_cidr" ]] || die "cannot read the floci-net subnet"
ensure_rule ingress "$sg_app" 8080 cidr "$floci_cidr" 'floci-only: emulated ALB proxy'

# Egress: the API only talks to Floci (S3 on 4566 and the database proxy on
# 7001; DNS is always allowed by the emulator). Verified in Floci to be filtered
# by IP and port for destinations that are not tasks.
# On AWS this becomes: 3306 to the database security group (by reference) and
# 443 to S3 through a gateway endpoint prefix list or the NAT (ADR-003).
floci_ip=$(docker network inspect floci-net \
  -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{"\n"}}{{end}}' |
  awk '$1=="floci"{sub("/.*","",$2); print $2}')
[[ "$floci_ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "cannot find the 'floci' container address on floci-net"

# Drop the allow-all egress rule only after the specific rules are in place, so
# a failure in between never leaves the group without egress.
ensure_rule egress "$sg_app" 4566 cidr "${floci_ip}/32" 'floci-only: S3 endpoint'
ensure_rule egress "$sg_app" 7001 cidr "${floci_ip}/32" 'floci-only: database proxy'
if ! out=$(aws ec2 revoke-security-group-egress --group-id "$sg_app" --ip-permissions \
  'IpProtocol=-1,IpRanges=[{CidrIp=0.0.0.0/0}]' 2>&1); then
  grep -qiE 'notfound|does not exist' <<<"$out" || die "cannot revoke the allow-all egress rule: $out"
fi

# Egress: the API only talks to Floci (S3 on 4566 and the database proxy on
# 7001; DNS is always allowed by the emulator). Verified in Floci to be filtered
# by IP and port for destinations that are not tasks.
# On AWS this becomes: 3306 to the database security group (by reference) and
# 443 to S3 through a gateway endpoint prefix list or the NAT (ADR-003).
floci_ip=$(docker network inspect floci-net \
  -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{"\n"}}{{end}}' |
  awk '$1=="floci"{sub("/.*","",$2); print $2}')
[[ "$floci_ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "cannot find the 'floci' container address on floci-net"

# Drop the allow-all egress rule only after the specific rules are in place, so
# a failure in between never leaves the group without egress.
authorize_egress --group-id "$sg_app" --ip-permissions \
  "IpProtocol=tcp,FromPort=4566,ToPort=4566,IpRanges=[{CidrIp=${floci_ip}/32,Description=floci-only: S3 endpoint}]" \
  "IpProtocol=tcp,FromPort=7001,ToPort=7001,IpRanges=[{CidrIp=${floci_ip}/32,Description=floci-only: database proxy}]"
if ! out=$(aws ec2 revoke-security-group-egress --group-id "$sg_app" --ip-permissions \
  'IpProtocol=-1,IpRanges=[{CidrIp=0.0.0.0/0}]' 2>&1); then
  grep -qiE 'notfound|does not exist' <<<"$out" || die "cannot revoke the allow-all egress rule: $out"
fi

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

cat <<OUT
security groups: pl-alb=$sg_alb pl-app=$sg_app
load balancer:   $lb_arn
target group:    $tg_arn
listener:        http://127.0.0.1:${listener_port}
OUT