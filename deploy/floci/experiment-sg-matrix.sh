#!/usr/bin/env bash
# Security-group behaviour in Floci that is not verified yet. All clients are
# one-off ECS tasks (busybox) that fetch the API's liveness endpoint.
#   N  non-task container in floci-net: admitted by the floci-only CIDR rule
#   A  group reference when the client task starts AFTER the app task
#   B  egress filtering (group whose allow-all egress rule was revoked)
#   C  control: task client in a group with no ingress rule on the app
#   D  task client when pl-app allows 0.0.0.0/0 (is a broad CIDR honoured
#      for task peers? the /16 floci-only rule is not)
#
# Everything created here is removed on exit. The API stays reachable through
# the load balancer during the run.
#
# Requires: eval "$(floci env --host localhost)", and the Terraform stack (infra/floci) applied, and
# bootstrap-service.sh already run. The client task definition must use an
# image with sh and wget (busybox).
set -euo pipefail

cluster=project-logistic
client_family="${CLIENT_FAMILY:-pl-exp-client}"
probe_timeout="${PROBE_TIMEOUT:-120}"

vpc="" sg_app="" open_cidr_added=0 last=""

die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

sg_id() { # NAME -> id or empty
  local id
  id=$(aws ec2 describe-security-groups \
    --query "SecurityGroups[?GroupName=='$1' && VpcId=='$vpc'].GroupId|[0]" --output text)
  [[ "$id" == None ]] && id=""
  echo "$id"
}

cleanup() {
  local rc=$? name id
  set +e
  if [[ -n "$vpc" && -n "$sg_app" ]]; then
    if ((open_cidr_added)); then
      aws ec2 revoke-security-group-ingress --group-id "$sg_app" --protocol tcp \
        --port 8080 --cidr 0.0.0.0/0 >/dev/null 2>&1
    fi
    for name in pl-exp-open pl-exp-noegress pl-exp-none; do
      id=$(sg_id "$name" 2>/dev/null)
      [[ -n "$id" ]] || continue
      aws ec2 revoke-security-group-ingress --group-id "$sg_app" --protocol tcp \
        --port 8080 --source-group "$id" >/dev/null 2>&1
      aws ec2 delete-security-group --group-id "$id" >/dev/null 2>&1 ||
        echo "could not delete $name ($id); delete it manually" >&2
    done
  fi
  exit "$rc"
}
trap cleanup EXIT

authorize_from() { # TARGET_SG SOURCE_SG PORT
  local out
  if ! out=$(aws ec2 authorize-security-group-ingress --group-id "$1" --protocol tcp \
    --port "$3" --source-group "$2" 2>&1); then
    grep -qi 'duplicate' <<<"$out" || die "authorize failed: $out"
  fi
}

mk_sg() { # NAME -> id
  local id
  id=$(sg_id "$1")
  if [[ -z "$id" ]]; then
    id=$(aws ec2 create-security-group --group-name "$1" --description "experiment: $1" \
      --vpc-id "$vpc" --query GroupId --output text)
  fi
  [[ -n "$id" && "$id" != None ]] || die "no id for security group $1"
  echo "$id"
}

vpc=$(aws ec2 describe-vpcs --query 'Vpcs[?IsDefault]|[0].VpcId' --output text)
subnets=$(aws ec2 describe-subnets --query "Subnets[?VpcId=='$vpc']|[0:2].SubnetId" \
  --output text | tr '\t' ',')
sg_app=$(sg_id pl-app)
tg_arn=$(aws elbv2 describe-target-groups --names pl-api-tg \
  --query 'TargetGroups[0].TargetGroupArn' --output text)
app_ip=$(aws elbv2 describe-target-health --target-group-arn "$tg_arn" \
  --query "TargetHealthDescriptions[?TargetHealth.State=='healthy']|[0].Target.Id" --output text)
for v in "$vpc" "$subnets" "$sg_app" "$app_ip"; do
  [[ -n "$v" && "$v" != None ]] || die "need the network and a healthy API task (run bootstrap-*.sh)"
done

container=$(aws ecs describe-task-definition --task-definition "$client_family" \
  --query 'taskDefinition.containerDefinitions[0].name' --output text)
[[ -n "$container" && "$container" != None ]] || die "task definition $client_family not found"

# probe LABEL SG: runs a one-off client task in SG that fetches the API's
# liveness endpoint. Sets $last to reachable | blocked | broken | timeout | unknown.
probe() {
  local label=$1 sg=$2 overrides task_arn status="" code deadline
  overrides=$(jq -cn --arg c "$container" --arg url "http://${app_ip}:8080/health/live" \
    '{containerOverrides:[{name:$c,command:["sh","-c",("wget -q -T 4 -O /dev/null " + $url)]}]}')
  task_arn=$(aws ecs run-task --cluster "$cluster" --task-definition "$client_family" \
    --launch-type FARGATE --overrides "$overrides" \
    --network-configuration "awsvpcConfiguration={subnets=[$subnets],securityGroups=[$sg],assignPublicIp=ENABLED}" \
    --query 'tasks[0].taskArn' --output text)
  if [[ -z "$task_arn" || "$task_arn" == None ]]; then
    last=unknown
    printf '%-44s run-task failed\n' "$label"
    return 0
  fi
  deadline=$((SECONDS + probe_timeout))
  while ((SECONDS < deadline)); do
    status=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$task_arn" \
      --query 'tasks[0].lastStatus' --output text)
    [[ "$status" == STOPPED ]] && break
    sleep 2
  done
  if [[ "$status" != STOPPED ]]; then
    last=timeout
    printf '%-44s task did not finish in %ss\n' "$label" "$probe_timeout"
    return 0
  fi
  code=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$task_arn" \
    --query 'tasks[0].containers[0].exitCode' --output text)
  case "$code" in
    0) last=reachable ;;
    126 | 127) last=broken ;;
    None | "") last=unknown ;;
    *) last=blocked ;;
  esac
  printf '%-44s exit %-4s -> %s\n' "$label" "$code" "$last"
}

sg_open=$(mk_sg pl-exp-open)
sg_noeg=$(mk_sg pl-exp-noegress)
sg_none=$(mk_sg pl-exp-none)
aws ec2 revoke-security-group-egress --group-id "$sg_noeg" --ip-permissions \
  'IpProtocol=-1,IpRanges=[{CidrIp=0.0.0.0/0}]' >/dev/null
authorize_from "$sg_app" "$sg_open" 8080
authorize_from "$sg_app" "$sg_noeg" 8080

echo "API task: ${app_ip}:8080   pl-app: $sg_app"
echo
echo "== N: client that is not an ECS task =="
if docker run --rm --network floci-net busybox:1.37 \
  wget -q -T 4 -O /dev/null "http://${app_ip}:8080/health/live"; then
  printf '%-44s -> reachable\n' "N non-task container, CIDR rule"
else
  printf '%-44s -> blocked\n' "N non-task container, CIDR rule"
  die "the API does not answer a plain container: stop here and check the service"
fi

echo
echo "== A/B/C: task clients start after the API task =="
probe "A open egress, allowed by group" "$sg_open"
probe "B no egress,   allowed by group" "$sg_noeg"
probe "C open egress, NOT allowed (control)" "$sg_none"

echo
echo "== D: pl-app also allows 0.0.0.0/0 =="
aws ec2 authorize-security-group-ingress --group-id "$sg_app" --protocol tcp \
  --port 8080 --cidr 0.0.0.0/0 >/dev/null
open_cidr_added=1
probe "D task NOT allowed by group, 0.0.0.0/0 open" "$sg_none"