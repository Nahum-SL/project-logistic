#!/usr/bin/env bash
# Deletes everything Floci holds (containers it created, its data volumes) and
# the Terraform state that belongs to that emulator instance, leaving it ready
# for `up.sh` on an empty environment. Destructive: it asks first.
#
#   deploy/floci/reset.sh          # asks for confirmation
#   deploy/floci/reset.sh --yes    # no prompt
#
# Floci keeps its state in Docker volumes and recreates the containers it manages
# while it runs, so it has to be stopped before its containers are removed.
# The local MariaDB stack (port 3307) is a different project and is not touched.
set -euo pipefail

cd "$(dirname "$0")"

if [[ "${1:-}" != "--yes" ]]; then
  echo "This deletes the Floci database, buckets, images and every other resource it holds."
  read -r -p "Type 'yes' to continue: " answer
  [[ "$answer" == yes ]] || { echo "aborted"; exit 1; }
fi

# The compose file requires these; up.sh exports the same values.
export FLOCI_VERSION="${FLOCI_VERSION:-2.5.0}"
DOCKER_GID="$(stat -c %g /var/run/docker.sock)"
export DOCKER_GID

# The local API container sits on floci-net and uses Floci's S3.
docker stop project-logistic-api >/dev/null 2>&1 || true

docker compose down -v
docker ps -a --filter name=floci-aws -q | xargs -r docker rm -f >/dev/null
docker volume ls -q | grep -E '^floci-aws-' | xargs -r docker volume rm >/dev/null || true

# Terraform state describes resources that no longer exist.
rm -f ../../infra/floci/terraform.tfstate ../../infra/floci/terraform.tfstate.backup \
  ../../infra/floci/tfplan

leftover=$(docker volume ls -q | grep -i floci || true)
if [[ -n "$leftover" ]]; then
  printf 'ERROR: these Floci volumes are still there:\n%s\n' "$leftover" >&2
  exit 1
fi
echo "Floci is empty. Next: deploy/floci/up.sh (it must print 'Container floci Started')."