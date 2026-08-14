#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=scripts/headless-test/lib/common.sh
source "$ROOT/scripts/headless-test/lib/common.sh"

PLATFORM=ubuntu
ALLOW_RABBITMQ_FAIL=false
JARMaster_BIN="${JARMaster_BIN:-$ROOT/build/jarmaster-linux-amd64}"

usage() {
  echo "usage: $0 [--platform ubuntu|centos7] [--allow-rabbitmq-fail] [--binary PATH]" >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) PLATFORM=$2; shift 2 ;;
    --allow-rabbitmq-fail) ALLOW_RABBITMQ_FAIL=true; shift ;;
    --binary) JARMaster_BIN=$2; shift 2 ;;
    -h|--help) usage ;;
    *) echo "unknown argument: $1" >&2; usage ;;
  esac
done

if [[ ! "$JARMaster_BIN" = /* ]]; then
  JARMaster_BIN="$ROOT/$JARMaster_BIN"
fi
[[ -f "$JARMaster_BIN" ]] || { echo "missing binary: $JARMaster_BIN" >&2; exit 1; }
chmod +x "$JARMaster_BIN"

require_root
require_command curl
require_command ss
export LANG=C LC_ALL=C

TEST_ID="$(test_id)"
INSTALL_DIR="/opt/jarmaster-headless-$TEST_ID"
DB_PASSWORD='HeadlessPass1'
JAR_SERVICE="headless-hello-$TEST_ID"
JAR_DIR="/var/lib/jarmaster-jar-$TEST_ID"
HELLO_JAR="$ROOT/scripts/headless-test/fixtures/hello.jar"

cleanup() {
  if [[ -x "$INSTALL_DIR/jarmaster" ]]; then
    (cd "$INSTALL_DIR" && ./jarmaster stop 2>/dev/null || true)
    (cd "$INSTALL_DIR" && ./jarmaster uninstall 2>/dev/null || true)
  fi
  for svc in "chroot-redis-test-$TEST_ID" "chroot-mysql-test-$TEST_ID" "chroot-pg-test-$TEST_ID" "$JAR_SERVICE" jarmaster-rabbitmq; do
    systemctl stop "$svc" 2>/dev/null || true
    systemctl disable "$svc" 2>/dev/null || true
  done
  rm -rf "$INSTALL_DIR" "$JAR_DIR" \
    "/opt/chroot-redis-test-$TEST_ID" "/var/lib/chroot-redis-test-$TEST_ID" "/etc/chroot-redis-test-$TEST_ID" \
    "/opt/chroot-mysql-test-$TEST_ID" "/var/lib/chroot-mysql-test-$TEST_ID" "/etc/chroot-mysql-test-$TEST_ID" \
    "/opt/chroot-pg-test-$TEST_ID" "/var/lib/chroot-pg-test-$TEST_ID" "/etc/chroot-pg-test-$TEST_ID"
}
trap cleanup EXIT

if [[ ! -f "$HELLO_JAR" ]]; then
  bash "$ROOT/scripts/headless-test/build-fixture.sh"
fi

echo "==> prepare jarmaster ($TEST_ID on $PLATFORM)"
mkdir -p "$INSTALL_DIR"
install -m 0755 "$JARMaster_BIN" "$INSTALL_DIR/jarmaster"
(cd "$INSTALL_DIR" && ./jarmaster init)
wait_http "http://127.0.0.1:18555/"

run_step() {
  local name=$1
  shift
  echo "==> $name"
  "$@"
}

REDIS_PORT="$(random_port)"
run_step "install redis" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install redis \
    --install-path '/opt/chroot-redis-test-$TEST_ID' \
    --data-path '/var/lib/chroot-redis-test-$TEST_ID' \
    --port '$REDIS_PORT' \
    --listen '127.0.0.1'"
systemctl is-active --quiet "chroot-redis-test-$TEST_ID"

RABBITMQ_RC=0
set +e
run_step "install rabbitmq" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install rabbitmq \
    --user 'headless' \
    --password '$DB_PASSWORD'"
RABBITMQ_RC=$?
set -e
if [[ $RABBITMQ_RC -ne 0 ]]; then
  if [[ "$ALLOW_RABBITMQ_FAIL" == true ]]; then
    note_summary "**expected failure**: RabbitMQ on $PLATFORM (glibc/el9 Erlang); continuing remaining steps."
  else
    dump_service jarmaster-rabbitmq
    exit "$RABBITMQ_RC"
  fi
else
  ss -ltn | grep -q ':5672' || { dump_service jarmaster-rabbitmq; exit 1; }
fi

MYSQL_PORT="$(random_port)"
run_step "install mysql" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install mysql \
    --install-path '/opt/chroot-mysql-test-$TEST_ID' \
    --data-path '/var/lib/chroot-mysql-test-$TEST_ID' \
    --port '$MYSQL_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet "chroot-mysql-test-$TEST_ID"
MYSQL_CREDS="/etc/chroot-mysql-test-$TEST_ID/credentials"
# shellcheck disable=SC1090
source "$MYSQL_CREDS"
MYSQL_PWD="$MYSQL_PASSWORD" chroot "/opt/chroot-mysql-test-$TEST_ID/rootfs" /usr/bin/mysql \
  --protocol=TCP -h 127.0.0.1 -P "$MYSQL_PORT" -u "${MYSQL_USER:-root}" -e 'SELECT 1'

PG_PORT="$(random_port)"
run_step "install postgres" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install postgres \
    --install-path '/opt/chroot-pg-test-$TEST_ID' \
    --data-path '/var/lib/chroot-pg-test-$TEST_ID' \
    --port '$PG_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet "chroot-pg-test-$TEST_ID"
PG_CREDS="/etc/chroot-pg-test-$TEST_ID/credentials"
# shellcheck disable=SC1090
source "$PG_CREDS"
PG_BIN='/usr/lib/postgresql/17/bin'
PGPASSWORD="$POSTGRES_PASSWORD" chroot "/opt/chroot-pg-test-$TEST_ID/rootfs" "$PG_BIN/pg_isready" -h 127.0.0.1 -p "$PG_PORT" -U postgres

DEPLOY_PORT="$(random_port)"
mkdir -p "$JAR_DIR"
install -m 0644 "$HELLO_JAR" "$JAR_DIR/$JAR_SERVICE.jar"
PROJECT_ID="$(bash "$ROOT/scripts/headless-test/seed-project.sh" "$INSTALL_DIR" "$JAR_DIR" "$JAR_SERVICE" "$DEPLOY_PORT")"
run_step "start jar $PROJECT_ID" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster start jar '$PROJECT_ID'"
wait_http "http://127.0.0.1:$DEPLOY_PORT/"
curl -sf "http://127.0.0.1:$DEPLOY_PORT/" | grep -Fx ok

note_summary "headless-test passed on $PLATFORM ($TEST_ID)"
echo "headless-test passed on $PLATFORM"
