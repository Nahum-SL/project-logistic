#!/usr/bin/env bash
# Recreates the API service behind the load balancer, using the pl-app security
# group. Run deploy/ecs/bootstrap-network.sh first.
#
# Requires: eval "$(floci env --host localhost)"
#           CLUSTER, SERVICE, TASK_FAMILY exported (no defaults on purpose).
set -euo pipefail

: "${CLUSTER:?set CLUSTER}" "${SERVICE:?set SERVICE}" "${TASK_FAMILY:?set TASK_FAMILY}"
timeout_s="${HEALTH_TIMEOUT:-120}"

die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

vpc=$(aws ec2 describe-vpcs --query 'Vpcs[?IsDefault]|[0].VpcId' --output text)
sg_app=$(aws ec2 describe-security-groups \
  --query "SecurityGroups[?GroupName=='pl-app' && VpcId=='$vpc'].GroupId|[0]" --output text)
tg_arn=$(aws elbv2 describe-target-groups \
  --query "TargetGroups[?TargetGroupName=='pl-api-tg'].TargetGroupArn|[0]" --output text)
subnets=$(aws ec2 describe-subnets \
  --query "Subnets[?VpcId=='$vpc']|[0:2].SubnetId" --output text | tr '\t' ',')
for v in "$sg_app" "$tg_arn" "$subnets"; do
  [[ -n "$v" && "$v" != None ]] || die "run bootstrap-network.sh first (missing network resources)"
done

status=$(aws ecs describe-services --cluster "$CLUSTER" --services "$SERVICE" \
  --query 'services[0].status' --output text 2>/dev/null || true)
if [[ "$status" == ACTIVE ]]; then
  echo "deleting existing service $SERVICE"
  aws ecs delete-service --cluster "$CLUSTER" --service "$SERVICE" --force >/dev/null
  for _ in $(seq 1 30); do
    s=$(aws ecs describe-services --cluster "$CLUSTER" --services "$SERVICE" \
      --query 'services[0].status' --output text)
    [[ "$s" == INACTIVE ]] && break
    sleep 2
  done
fi

aws ecs create-service --cluster "$CLUSTER" --service-name "$SERVICE" \
  --task-definition "$TASK_FAMILY" --desired-count 1 --launch-type FARGATE \
  --network-configuration "awsvpcConfiguration={subnets=[$subnets],securityGroups=[$sg_app],assignPublicIp=ENABLED}" \
  --load-balancers "targetGroupArn=$tg_arn,containerName=api,containerPort=8080" \
  --health-check-grace-period-seconds 30 >/dev/null

# The emulated ALB sends traffic to every target when none is healthy, so a
# response through the listener proves nothing: wait for an explicit "healthy".
echo "waiting for a healthy target (up to ${timeout_s}s)"
deadline=$((SECONDS + timeout_s))
while ((SECONDS < deadline)); do
  states=$(aws elbv2 describe-target-health --target-group-arn "$tg_arn" \
    --query 'TargetHealthDescriptions[].TargetHealth.State' --output text)
  echo "  targets: ${states:-none}"
  [[ " $states " == *" healthy "* ]] && { echo "service is healthy"; exit 0; }
  sleep 5
done
die "no healthy target after ${timeout_s}s"