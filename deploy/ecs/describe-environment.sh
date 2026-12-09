#!/usr/bin/env bash
# Prints a normalized description of the emulated environment: names, settings
# and rules, without IDs, ARNs or revision numbers, so two environments can be
# compared with diff. Read-only.
#
#   deploy/ecs/describe-environment.sh > /tmp/before.txt
#   ... rebuild the environment ...
#   deploy/ecs/describe-environment.sh > /tmp/after.txt
#   diff /tmp/before.txt /tmp/after.txt
#
# Requires: eval "$(floci env --host localhost)"; tools: aws, jq.
# A value that cannot be read is printed as n/a (the emulator may not implement
# the call), so a missing resource shows up as a difference, not as a failure.
set -uo pipefail

cluster=project-logistic
service=project-logistic-api
repo=project-logistic-api
bucket="${S3_BUCKET:-project-logistic-documents-local}"
log_group=/ecs/project-logistic-api
instance=project-logistic-db

for tool in aws jq; do
  command -v "$tool" >/dev/null || { echo "missing dependency: $tool" >&2; exit 1; }
done

# val CMD...: the command's output, or n/a if it fails or prints nothing.
val() {
  local out
  if out=$("$@" 2>/dev/null) && [[ -n "$out" && "$out" != None ]]; then
    printf '%s' "$out"
  else
    printf 'n/a'
  fi
}
# jval CMD...: like val, with JSON normalized (sorted keys, one line).
jval() {
  local x
  x=$(val "$@")
  jq -cS . <<<"$x" 2>/dev/null || printf '%s' "$x"
}
line() { printf '%-36s %s\n' "$1" "$2"; }

line cluster.status "$(val aws ecs describe-clusters --clusters "$cluster" --query 'clusters[0].status' --output text)"
line ecr.tag_mutability "$(val aws ecr describe-repositories --repository-names "$repo" --query 'repositories[0].imageTagMutability' --output text)"

line bucket.versioning "$(val aws s3api get-bucket-versioning --bucket "$bucket" --query Status --output text)"
line bucket.public_access_block "$(jval aws s3api get-public-access-block --bucket "$bucket" --query PublicAccessBlockConfiguration --output json)"
line bucket.ownership "$(jval aws s3api get-bucket-ownership-controls --bucket "$bucket" --query OwnershipControls.Rules --output json)"
line bucket.encryption "$(jval aws s3api get-bucket-encryption --bucket "$bucket" --query ServerSideEncryptionConfiguration.Rules --output json)"

line loggroup.retention_days "$(val aws logs describe-log-groups --log-group-name-prefix "$log_group" \
  --query "logGroups[?logGroupName=='$log_group']|[0].retentionInDays" --output text)"

line rds.instance "$(jval aws rds describe-db-instances --db-instance-identifier "$instance" \
  --query 'DBInstances[0].{engine:Engine,version:EngineVersion,class:DBInstanceClass,storage:AllocatedStorage,db:DBName,master:MasterUsername,port:Endpoint.Port,status:DBInstanceStatus}' --output json)"

secret=$(aws secretsmanager get-secret-value --secret-id project-logistic/db-app \
  --query SecretString --output text 2>/dev/null || true)
line secret.db_app.keys "$(jq -cS 'keys' <<<"$secret" 2>/dev/null || printf 'n/a')"

for role in project-logistic-ecs-execution project-logistic-api-task; do
  line "iam.$role.inline" "$(jval aws iam list-role-policies --role-name "$role" --query PolicyNames --output json)"
  line "iam.$role.attached" "$(jval aws iam list-attached-role-policies --role-name "$role" --query 'AttachedPolicies[].PolicyName' --output json)"
done

sgs=$(aws ec2 describe-security-groups --output json 2>/dev/null || true)
for name in pl-alb pl-app; do
  line "sg.$name" "$(jq -cS --arg n "$name" '
    (.SecurityGroups | map({(.GroupId): .GroupName}) | add) as $names
    | [.SecurityGroups[] | select(.GroupName == $n)][0]
    | def rules: [.[] | {proto: .IpProtocol, from: .FromPort, to: .ToPort,
        cidrs: ([.IpRanges[]? | (.CidrIp + (if .Description then " (" + .Description + ")" else "" end))] | sort),
        groups: ([.UserIdGroupPairs[]? | ($names[.GroupId] // .GroupId)] | sort)}]
        | sort_by(tostring);
      {ingress: (.IpPermissions | rules), egress: (.IpPermissionsEgress | rules)}' \
    <<<"$sgs" 2>/dev/null || printf 'n/a')"
done

line alb.pl-api "$(jval aws elbv2 describe-load-balancers --names pl-api \
  --query 'LoadBalancers[0].{scheme:Scheme,type:Type,state:State.Code}' --output json)"
lb_arn=$(val aws elbv2 describe-load-balancers --names pl-api --query 'LoadBalancers[0].LoadBalancerArn' --output text)
line alb.listeners "$(jval aws elbv2 describe-listeners --load-balancer-arn "$lb_arn" \
  --query 'Listeners[].{port:Port,protocol:Protocol}' --output json)"
line tg.pl-api-tg "$(jval aws elbv2 describe-target-groups --names pl-api-tg \
  --query 'TargetGroups[0].{protocol:Protocol,port:Port,type:TargetType,path:HealthCheckPath,interval:HealthCheckIntervalSeconds,healthy:HealthyThresholdCount,unhealthy:UnhealthyThresholdCount}' --output json)"
tg_arn=$(val aws elbv2 describe-target-groups --names pl-api-tg --query 'TargetGroups[0].TargetGroupArn' --output text)
line tg.healthy_targets "$(val aws elbv2 describe-target-health --target-group-arn "$tg_arn" \
  --query "length(TargetHealthDescriptions[?TargetHealth.State=='healthy'])" --output text)"

line service "$(jval aws ecs describe-services --cluster "$cluster" --services "$service" \
  --query 'services[0].{status:status,desired:desiredCount,launch:launchType,lb:loadBalancers[].{container:containerName,port:containerPort}}' --output json)"
td=$(val aws ecs describe-services --cluster "$cluster" --services "$service" --query 'services[0].taskDefinition' --output text)
td=${td##*/}
line service.task_family "${td%%:*}"