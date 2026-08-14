#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR=${1:?usage: seed-project.sh <install-dir> <jar-dir> <service-name> <deploy-port>}
JAR_DIR=${2:?}
SERVICE_NAME=${3:?}
DEPLOY_PORT=${4:?}

command -v sqlite3 >/dev/null || {
  echo "sqlite3 is required to seed headless project" >&2
  exit 1
}

sql_escape() {
  printf "%s" "$1" | sed "s/'/''/g"
}

DB_PATH="$INSTALL_DIR/run/database/manage.db"
if [[ ! -f "$DB_PATH" ]]; then
  echo "missing database: $DB_PATH (run jarmaster init first)" >&2
  exit 1
fi

PROJECT_ID="headless$(date +%s)$$"
CREATE_DATE="$(date '+%Y-%m-%d %H:%M:%S')"

ESC_PROJECT="$(sql_escape "$PROJECT_ID")"
ESC_JAR_DIR="$(sql_escape "$JAR_DIR")"
ESC_SERVICE="$(sql_escape "$SERVICE_NAME")"
ESC_PORT="$(sql_escape "$DEPLOY_PORT")"
ESC_DATE="$(sql_escape "$CREATE_DATE")"

sqlite3 "$DB_PATH" "INSERT INTO DepolyProject (
  ProjectID, ProjectName, ServiceName, JarPackagePath, DepolyPort,
  DepolyBeforeParam, DepolyAfterParam, CreateDate, LastDepolyDate,
  DependService, DepolyRemark, DepolyType, SortNum, GroupGuid,
  JavaHome, JavaRuntime, NeedWatch
) VALUES (
  '$ESC_PROJECT', 'Headless CI', '$ESC_SERVICE', '$ESC_JAR_DIR', '$ESC_PORT',
  '-Djava.awt.headless=true', '', '$ESC_DATE', '',
  '', 'headless-test', '', 0, '',
  '', 'embedded-8', 'false'
);"

echo "$PROJECT_ID"
