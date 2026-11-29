#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

export FLOCI_VERSION="${FLOCI_VERSION:-2.5.0}"
DOCKER_GID="$(stat -c %g /var/run/docker.sock)"
export DOCKER_GID

exec docker compose up -d "$@"