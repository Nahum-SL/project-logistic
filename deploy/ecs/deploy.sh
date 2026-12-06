#!/usr/bin/env bash
# Builds the API image, pushes it to ECR, registers a new task definition,
# rolls the ECS service onto it, waits for the new task and verifies it.
#
#   deploy/ecs/deploy.sh               # deploy HEAD
#   SKIP_SMOKE=1 deploy/ecs/deploy.sh  # skip the end-to-end smoke test
#
# Requires the AWS CLI to point at the emulator: eval "$(floci env --host localhost)"
set -euo pipefail

cd "$(dirname "$0")/../.."

cluster=project-logistic
service=project-logistic-api
repo=project-logistic-api
family=project-logistic-api
timeout="${DEPLOY_TIMEOUT:-180}"

log() { printf '\n==> %s\n' "$*"; }
die() { printf '\nERROR: %s\n' "$*" >&2; exit 1; }

for tool in docker aws jq git curl; do
  command -v "$tool" >/dev/null || die "missing dependency: $tool"
done

aws sts get-caller-identity >/dev/null 2>&1 ||
  die "AWS CLI cannot reach the emulator; run: eval \"\$(floci env --host localhost)\""
# ---------------------------------------------------------------------------
log "Checking the working tree"

# The tag is the commit hash, so the image must be exactly what that commit
# contains. Uncommitted or untracked changes in backend/ would make it lie.
if [[ -n "$(git status --porcelain -- backend)" ]]; then
  git status --short -- backend >&2
  die "backend/ has uncommitted changes; commit them first so the image tag matches the code"
fi

tag="$(git rev-parse --short HEAD)"
echo "image tag: $tag"

# ---------------------------------------------------------------------------
log "Building and pushing the image"

repository_uri="$(aws ecr describe-repositories --repository-names "$repo" \
  --query 'repositories[0].repositoryUri' --output text)"

# Tags are IMMUTABLE: an existing tag already holds this commit's image.
if aws ecr describe-images --repository-name "$repo" \
  --image-ids "imageTag=${tag}" >/dev/null 2>&1; then
  echo "tag $tag already exists in ECR; reusing it"
else
  docker build -t "${repository_uri}:${tag}" backend
  docker push "${repository_uri}:${tag}"
fi

# ---------------------------------------------------------------------------
log "Registering the task definition"

previous_def="$(aws ecs describe-services --cluster "$cluster" --services "$service" \
  --query 'services[0].taskDefinition' --output text)"
desired="$(aws ecs describe-services --cluster "$cluster" --services "$service" \
  --query 'services[0].desiredCount' --output text)"
((desired > 0)) || die "service $service has desiredCount $desired; nothing to roll out"

IMAGE_TAG="$tag" deploy/ecs/register-taskdef.sh >/dev/null
new_def="$(aws ecs describe-task-definition --task-definition "$family" \
  --query 'taskDefinition.taskDefinitionArn' --output text)"

echo "previous: $previous_def"
echo "new:      $new_def"

rollback_hint() {
  printf '\nTo roll back:\n  aws ecs update-service --cluster %s --service %s --task-definition %s\n' \
    "$cluster" "$service" "$previous_def" >&2
}

# ---------------------------------------------------------------------------
log "Rolling out"

aws ecs update-service --cluster "$cluster" --service "$service" \
  --task-definition "$new_def" >/dev/null

task_arn=""
deadline=$((SECONDS + timeout))
while ((SECONDS < deadline)); do
  mapfile -t arns < <(aws ecs list-tasks --cluster "$cluster" --service-name "$service" \
    --desired-status RUNNING --query 'taskArns[]' --output text | tr '\t' '\n' | sed '/^$/d')

  if ((${#arns[@]} > 0)); then
    tasks="$(aws ecs describe-tasks --cluster "$cluster" --tasks "${arns[@]}" \
      --query 'tasks' --output json)"

    # Done when every running task uses the new definition and the count matches.
    if jq -e --arg def "$new_def" --argjson want "$desired" \
      'length == $want and all(.[]; .taskDefinitionArn == $def and .lastStatus == "RUNNING")' \
      >/dev/null <<<"$tasks"; then
      task_arn="$(jq -r '.[0].taskArn' <<<"$tasks")"
      break
    fi
  fi

  sleep 3
done

if [[ -z "$task_arn" ]]; then
  rollback_hint
  die "no running task on the new definition after ${timeout}s"
fi
echo "task: $task_arn"

# ---------------------------------------------------------------------------
log "Verifying through the load balancer"

# Tasks are no longer reached by container address: the security group only
# admits the load balancer. Traffic goes through the listener, like a client's.
listener_port="${LISTENER_PORT:-8088}"
base_url="http://127.0.0.1:${listener_port}"

tg_arn="$(aws elbv2 describe-target-groups --names pl-api-tg \
  --query 'TargetGroups[0].TargetGroupArn' --output text)" ||
  die "target group pl-api-tg not found; run deploy/ecs/bootstrap-network.sh"

# The emulated ALB forwards to every target when none is healthy, so a 200
# through the listener proves nothing. Require explicit "healthy" targets first.
healthy=0
deadline=$((SECONDS + 90))
while ((SECONDS < deadline)); do
  healthy="$(aws elbv2 describe-target-health --target-group-arn "$tg_arn" \
    --query "length(TargetHealthDescriptions[?TargetHealth.State=='healthy'])" --output text)"
  ((healthy >= desired)) && break
  sleep 3
done

if ((healthy < desired)); then
  aws elbv2 describe-target-health --target-group-arn "$tg_arn" >&2 || true
  aws logs tail /ecs/project-logistic-api --since 5m >&2 || true
  rollback_hint
  die "fewer than $desired healthy targets after the rollout"
fi
echo "healthy targets: $healthy"

ready=0
deadline=$((SECONDS + 30))
while ((SECONDS < deadline)); do
  if [[ "$(curl -s -o /dev/null -w '%{http_code}' "$base_url/health/ready")" == "200" ]]; then
    ready=1
    break
  fi
  sleep 2
done

if ((ready == 0)); then
  aws logs tail /ecs/project-logistic-api --since 5m >&2 || true
  rollback_hint
  die "$base_url/health/ready did not return 200 through the load balancer"
fi
echo "ready: $base_url"

smoke_log="$(mktemp)"

if ! BASE_URL="$base_url" scripts/smoke-documents.sh >"$smoke_log" 2>&1; then
  tail -n 30 "$smoke_log" >&2; rollback_hint; die "smoke test failed"
fi
tail -n 3 "$smoke_log"

log "Deployed ${tag} (${new_def##*/})"