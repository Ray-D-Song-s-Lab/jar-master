#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR=${1:?usage: seed-project.sh <install-dir> <jar-dir> <service-name> <deploy-port>}
JAR_DIR=${2:?}
SERVICE_NAME=${3:?}
DEPLOY_PORT=${4:?}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SEED="$ROOT/build/headless-seed-project"
if [[ ! -x "$SEED" ]]; then
  go build -o "$SEED" "$ROOT/scripts/headless-test/seed-project"
fi
exec "$SEED" -install-dir "$INSTALL_DIR" -jar-dir "$JAR_DIR" -service "$SERVICE_NAME" -port "$DEPLOY_PORT"
