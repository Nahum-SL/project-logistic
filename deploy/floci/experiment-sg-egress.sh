#!/usr/bin/env bash
# Does Floci filter EGRESS by CIDR and port towards destinations that are not
# ECS tasks (Floci's own endpoint, the RDS proxy)? Two one-off busybox tasks
# probe the same four targets:
#   baseline  group with the default allow-all egress rule
#   limited   group whose egress is only: Floci:4566 and the RDS endpoint
#
# Targets (in order):  1 floci:4566   2 RDS endpoint   3 floci:9   4 gateway:9
# Targets 1, 3 and 4 are fetched with wget and record one of: dropped (timeout),
# refused (the host answered, so the packet got out), connected, no-dns.
# The RDS endpoint is not HTTP, so wget would wait for a reply and time out even
# when the connection works. It is probed with nc and counted as connected only
# if the server's MySQL greeting arrives; no bytes means dropped or refused.
#
# Everything created here is removed on exit.
# Requires: eval "$(floci env --host localhost)"; Floci running; an RDS instance.
set -euo pipefail

cluster=project-logistic
client_family="${CLIENT_FAMILY:-pl-exp-client}"
probe_timeout="${PROBE_TIMEOUT:-120}"
vpc="" code=""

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
  if [[ -n "$vpc" ]]; then
    for name in pl-exp-egress-base pl-exp-egress-limited; do
      id=$(sg_id "$name" 2>/dev/null)
      [[ -n "$id" ]] || continue
      aws ec2 delete-security-group --group-id "$id" >/dev/null 2>&1 ||
        echo "could not delete $name ($id); delete it manually" >&2
    done
  fi
  exit "$rc"
}
trap cleanup EXIT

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
[[ -n "$vpc" && "$vpc" != None && -n "$subnets" ]] || die "cannot resolve the VPC and subnets"

container=$(aws ecs describe-task-definition --task-definition "$client_family" \
  --query 'taskDefinition.containerDefinitions[0].name' --output text)
[[ -n "$container" && "$container" != None ]] || die "task definition $client_family not found"

# Addresses on floci-net.
floci_ip=$(docker network inspect floci-net \
  -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{"\n"}}{{end}}' |
  awk '$1=="floci"{sub("/.*","",$2); print $2}')
[[ -n "$floci_ip" ]] || {
  docker network inspect floci-net -f '{{range .Containers}}{{.Name}}{{"\n"}}{{end}}' >&2
  die "no container named exactly 'floci' on floci-net (names above)"
}
gateway=$(docker network inspect floci-net -f '{{(index .IPAM.Config 0).Gateway}}')
read -r db_host db_port <<<"$(aws rds describe-db-instances \
  --query 'DBInstances[0].[Endpoint.Address,Endpoint.Port]' --output text)"
[[ "$db_host" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ && "$db_port" =~ ^[0-9]+$ ]] ||
  die "the RDS endpoint is not an IPv4 address and a port: ${db_host}:${db_port}"
[[ -n "$gateway" ]] || die "cannot read the floci-net gateway"

echo "floci=$floci_ip  rds=${db_host}:${db_port}  gateway=$gateway"

# Per target: no answer -> 0, refused -> 1, answered -> 2, no DNS -> 3.
# The exit code packs four of these, two bits each, first target in the top bits.
# The script runs inside the task, so the single quotes are intentional.
# shellcheck disable=SC2016
probe_script='rc=0
for u in "$@"; do
  case "$u" in
    tcp:*)
      hp=${u#tcp:}
      n=$(sleep 3 | timeout 6 nc -w 3 "${hp%:*}" "${hp##*:}" 2>/dev/null | head -c 1 | wc -c)
      if [ "$n" -gt 0 ]; then d=2; else d=0; fi
      ;;
    *)
      out=$(wget -T 3 -O /dev/null "$u" 2>&1)
      case "$out" in
        *"timed out"*) d=0 ;;
        *refused*) d=1 ;;
        *"bad address"*) d=3 ;;
        *) d=2 ;;
      esac
      ;;
  esac
  rc=$((rc * 4 + d))
done
exit "$rc"'

run_probe() { # SG -> sets $code
  local sg=$1 overrides task_arn status="" deadline
  overrides=$(jq -cn --arg c "$container" --arg s "$probe_script" \
    --arg u1 "http://floci:4566/" --arg u2 "tcp:${db_host}:${db_port}" \
    --arg u3 "http://floci:9/" --arg u4 "http://${gateway}:9/" \
    '{containerOverrides:[{name:$c,command:["sh","-c",$s,"sh",$u1,$u2,$u3,$u4]}]}')
  task_arn=$(aws ecs run-task --cluster "$cluster" --task-definition "$client_family" \
    --launch-type FARGATE --overrides "$overrides" \
    --network-configuration "awsvpcConfiguration={subnets=[$subnets],securityGroups=[$sg],assignPublicIp=ENABLED}" \
    --query 'tasks[0].taskArn' --output text)
  [[ -n "$task_arn" && "$task_arn" != None ]] || die "run-task failed"
  deadline=$((SECONDS + probe_timeout))
  while ((SECONDS < deadline)); do
    status=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$task_arn" \
      --query 'tasks[0].lastStatus' --output text)
    [[ "$status" == STOPPED ]] && break
    sleep 2
  done
  [[ "$status" == STOPPED ]] || die "probe task did not finish in ${probe_timeout}s"
  code=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$task_arn" \
    --query 'tasks[0].containers[0].exitCode' --output text)
  [[ "$code" =~ ^[0-9]+$ ]] || die "no exit code from the probe task ($code)"
}

report() { # LABEL
  local words=(dropped refused connected no-dns) i d names=(floci:4566 "rds:${db_port}" floci:9 gateway:9)
  printf '\n%s (exit %s)\n' "$1" "$code"
  if ((code >= 126 && code <= 127)); then
    echo "  the probe did not run (sh/wget missing?)"
    return 0
  fi
  for i in 0 1 2 3; do
    d=$(((code >> (2 * (3 - i))) & 3))
    if ((i == 1 && d == 0)); then
      printf '  %-14s %s\n' "${names[$i]}" "no greeting (dropped or refused)"
    else
      printf '  %-14s %s\n' "${names[$i]}" "${words[$d]}"
    fi
  done
}

sg_base=$(mk_sg pl-exp-egress-base)
sg_limited=$(mk_sg pl-exp-egress-limited)

aws ec2 revoke-security-group-egress --group-id "$sg_limited" --ip-permissions \
  'IpProtocol=-1,IpRanges=[{CidrIp=0.0.0.0/0}]' >/dev/null
aws ec2 authorize-security-group-egress --group-id "$sg_limited" --ip-permissions \
  "IpProtocol=tcp,FromPort=4566,ToPort=4566,IpRanges=[{CidrIp=${floci_ip}/32}]" \
  "IpProtocol=tcp,FromPort=${db_port},ToPort=${db_port},IpRanges=[{CidrIp=${db_host}/32}]" >/dev/null

run_probe "$sg_base"
report "baseline (default allow-all egress)"
run_probe "$sg_limited"
report "limited (egress only floci:4566 and the RDS endpoint)"