#!/usr/bin/env bash
set -euo pipefail
umask 022

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=scripts/headless-test/lib/common.sh
source "$ROOT/scripts/headless-test/lib/common.sh"

PLATFORM=ubuntu
LAYOUT=legacy
KEEP=false
JARMaster_BIN="${JARMaster_BIN:-$ROOT/build/jarmaster-linux-amd64}"

usage() {
  echo "usage: $0 [--platform ubuntu|centos7|alma9] [--binary PATH] [--layout legacy|home|data|migration] [--keep]" >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) PLATFORM=$2; shift 2 ;;
    --binary) JARMaster_BIN=$2; shift 2 ;;
    --layout) LAYOUT=$2; shift 2 ;;
    --keep) KEEP=true; shift ;;
    -h|--help) usage ;;
    *) echo "unknown argument: $1" >&2; usage ;;
  esac
done
[[ "$LAYOUT" == legacy || "$LAYOUT" == home || "$LAYOUT" == data || "$LAYOUT" == migration ]] || usage

if [[ ! "$JARMaster_BIN" = /* ]]; then
  JARMaster_BIN="$ROOT/$JARMaster_BIN"
fi
[[ -f "$JARMaster_BIN" ]] || { echo "missing binary: $JARMaster_BIN" >&2; exit 1; }
chmod +x "$JARMaster_BIN"

require_root
require_command curl
require_command jq
require_command ss
require_command sqlite3
export LANG=C LC_ALL=C

TEST_ID="$(test_id)"
[[ "$TEST_ID" =~ ^[a-zA-Z0-9_-]+$ ]] || { echo 'invalid headless test id' >&2; exit 2; }
INSTALL_DIR="/opt/jarmaster-headless-$TEST_ID"
DB_PASSWORD='HeadlessPass1'
: "${DEFAULT_PWD:?DEFAULT_PWD is required for the bundled RabbitMQ default password}"
JAR_SERVICE="headless-hello-$TEST_ID"
JAR_DIR="/var/lib/jarmaster-jar-$TEST_ID"
HELLO_JAR="$ROOT/scripts/headless-test/fixtures/hello.jar"
REDIS_PREFIX="/opt/chroot-redis-test-$TEST_ID"
MYSQL_PREFIX="/opt/chroot-mysql-test-$TEST_ID"
PG_PREFIX="/opt/chroot-pg-test-$TEST_ID"
NGINX_PREFIX="/opt/chroot-nginx-test-$TEST_ID"
NGINX_CONF="/etc/chroot-nginx-test-$TEST_ID/conf.d"
NGINX_CERTS="/etc/chroot-nginx-test-$TEST_ID/certs"
NGINX_WWW="/var/lib/chroot-nginx-test-$TEST_ID/www"
NGINX_LOG="/var/log/chroot-nginx-test-$TEST_ID"
MYSQL_BACKUP_DIR="/var/lib/jarmaster-mysql-backups-$TEST_ID"
PG_DATA_ROOT="/var/lib/chroot-pg-test-$TEST_ID"
PG_BACKUP_DIR="/var/lib/jarmaster-pg-backups-$TEST_ID"
PG_TABLESPACE_DIR="/var/lib/jarmaster-pg-tablespace-$TEST_ID"
REDIS_DATA="/var/lib/chroot-redis-test-$TEST_ID"
MYSQL_DATA="/var/lib/chroot-mysql-test-$TEST_ID"
RABBITMQ_PREFIX="/opt/chroot-rabbitmq-test-$TEST_ID"
RABBITMQ_DATA="/var/lib/chroot-rabbitmq-test-$TEST_ID/data"
RABBITMQ_CONF="/etc/chroot-rabbitmq-test-$TEST_ID/conf"
RABBITMQ_LOG="/var/log/chroot-rabbitmq-test-$TEST_ID"
REDIS_CREDENTIALS=/etc/chroot-redis/credentials
MYSQL_CREDENTIALS=/etc/chroot-mysql/credentials
PG_CREDENTIALS=/etc/chroot-pg/credentials
set_layout_paths() {
  INSTALL_DIR="$1"
  JAR_DIR="$INSTALL_DIR/run/projects/hello"
  REDIS_PREFIX="$INSTALL_DIR/run/components/redis"
  MYSQL_PREFIX="$INSTALL_DIR/run/components/mysql"
  PG_PREFIX="$INSTALL_DIR/run/components/postgres"
  RABBITMQ_PREFIX="$INSTALL_DIR/run/components/rabbitmq"
  NGINX_PREFIX="$INSTALL_DIR/run/components/nginx"
  REDIS_DATA="$INSTALL_DIR/run/data/redis"
  MYSQL_DATA="$INSTALL_DIR/run/data/mysql"
  PG_DATA_ROOT="$INSTALL_DIR/run/data/postgres"
  RABBITMQ_DATA="$INSTALL_DIR/run/data/rabbitmq"
  RABBITMQ_CONF="$INSTALL_DIR/run/conf/rabbitmq/conf"
  RABBITMQ_LOG="$INSTALL_DIR/run/logs/rabbitmq"
  NGINX_CONF="$INSTALL_DIR/run/conf/nginx/conf.d"
  NGINX_CERTS="$INSTALL_DIR/run/conf/nginx/certs"
  NGINX_WWW="$INSTALL_DIR/run/data/nginx/www"
  NGINX_LOG="$INSTALL_DIR/run/logs/nginx"
  MYSQL_BACKUP_DIR="$INSTALL_DIR/run/backups/mysql"
  PG_BACKUP_DIR="$INSTALL_DIR/run/backups/postgres"
  PG_TABLESPACE_DIR="$INSTALL_DIR/run/data/postgres-tablespace"
  REDIS_CREDENTIALS="$INSTALL_DIR/run/conf/redis/credentials"
  MYSQL_CREDENTIALS="$INSTALL_DIR/run/conf/mysql/credentials"
  PG_CREDENTIALS="$INSTALL_DIR/run/conf/postgres/credentials"
}
if [[ "$LAYOUT" == home ]]; then
  set_layout_paths "/home/jarmaster-headless-$TEST_ID"
elif [[ "$LAYOUT" == data ]]; then
  set_layout_paths "/data/jarmaster-headless-$TEST_ID"
  [[ ! -e "$INSTALL_DIR" && ! -L "$INSTALL_DIR" ]] || { echo "Refusing to replace $INSTALL_DIR" >&2; exit 1; }
elif [[ "$LAYOUT" == migration ]]; then
  require_command rsync
  [[ "$(findmnt -n -o TARGET -T /home)" == /home ]] || { echo 'Migration requires a dedicated /home filesystem' >&2; exit 1; }
  INSTALL_DIR=/opt/jarmaster
  MIGRATION_TARGET=/home/jarmaster
  JAR_DIR="$INSTALL_DIR/run/projects/hello"
  REDIS_PREFIX=/opt/chroot-redis
  MYSQL_PREFIX=/opt/chroot-mysql
  PG_PREFIX=/opt/chroot-pg
  RABBITMQ_PREFIX=/opt/chroot-rabbitmq
  NGINX_PREFIX=/opt/chroot-nginx
  REDIS_DATA=/var/lib/chroot-redis/data
  MYSQL_DATA=/var/lib/chroot-mysql/data
  PG_DATA_ROOT=/var/lib/chroot-pg/data
  RABBITMQ_DATA=/var/lib/chroot-rabbitmq/data
  RABBITMQ_CONF=/etc/chroot-rabbitmq/conf
  RABBITMQ_LOG=/var/log/chroot-rabbitmq
  NGINX_CONF=/etc/chroot-nginx/conf.d
  NGINX_CERTS=/etc/chroot-nginx/certs
  NGINX_WWW=/var/lib/chroot-nginx/www
  NGINX_LOG=/var/log/chroot-nginx
  MYSQL_BACKUP_DIR="$INSTALL_DIR/run/backups/mysql"
  PG_BACKUP_DIR="$INSTALL_DIR/run/backups/postgres"
  for path in "$INSTALL_DIR" "$MIGRATION_TARGET" /var/lib/jarmaster-migration \
    "$REDIS_PREFIX" "$MYSQL_PREFIX" "$PG_PREFIX" "$RABBITMQ_PREFIX" "$NGINX_PREFIX" \
    /etc/chroot-{mysql,pg,redis,rabbitmq,nginx} /var/lib/chroot-{mysql,pg,redis,rabbitmq,nginx} \
    "$RABBITMQ_LOG" "$NGINX_LOG"; do
    [[ ! -e "$path" && ! -L "$path" ]] || { echo "Refusing to replace existing path: $path" >&2; exit 1; }
  done
fi
# New installations exercise empty options so all defaults come from the layout.
request_path() { if [[ "$LAYOUT" == legacy ]]; then printf '%s' "$1"; fi; }
ADMIN_PASSWORD='abcd@1234'
API_BASE='http://127.0.0.1:18555/api'
AUTH_COOKIE="/tmp/jarmaster-headless-$TEST_ID.cookies"
NATIVE_TEST_DIR=""

cleanup() {
  local exit_code=${1:-0}
  set +e
  if [[ "$LAYOUT" == migration && "$exit_code" != 0 && -d /var/lib/jarmaster-migration ]]; then
    echo 'Preserving the disposable migration fixture and transaction for diagnosis.'
    "$JARMaster_BIN" migrate status || true
    return "$exit_code"
  fi
  if [[ "$exit_code" == 0 && "$KEEP" == true ]]; then
    echo "Kept test installation for reboot verification: $INSTALL_DIR"
    return 0
  fi
  if (( exit_code != 0 )); then
    echo '==> headless failure diagnostics'
    echo '--- PostgreSQL restore directory tree ---'
    find "$PG_BACKUP_DIR/sets" -path '*/.restore/*' -printf '%y %p\n' 2>/dev/null | sort | head -200 || true
    echo '--- PostgreSQL restored tablespace links ---'
    ls -la "$PG_DATA_ROOT/data/pg_tblspc" 2>/dev/null || true
    readlink -f "$PG_DATA_ROOT/data/pg_tblspc"/* 2>/dev/null || true
    echo '--- PostgreSQL external tablespace tree ---'
    find "$PG_TABLESPACE_DIR" -maxdepth 5 -printf '%y %p\n' 2>/dev/null | sort | head -200 || true
    for svc in chroot-mysql chroot-pg jarmaster jarmaster-backup-mysql jarmaster-backup-postgres "$JAR_SERVICE"; do
      echo "--- systemctl status $svc ---"
      systemctl status "$svc" --no-pager || true
      echo "--- journalctl -u $svc (last 300 lines) ---"
      journalctl -u "$svc" -n 300 --no-pager || true
    done
  fi
  if [[ -n "$NATIVE_TEST_DIR" && -s "$NATIVE_TEST_DIR/state.json" ]]; then
    local id
    while read -r id; do
      [[ "$id" =~ ^[a-f0-9]{20}$ ]] || continue
      local unit="jarmaster-native-$id.service"
      if (( exit_code != 0 )); then
        systemctl status "$unit" --no-pager || true
        journalctl -u "$unit" -n 80 --no-pager || true
      fi
      systemctl disable --now "$unit" 2>/dev/null || true
      unlink "/etc/systemd/system/$unit" 2>/dev/null || true
      userdel "jm-native-$id" 2>/dev/null || true
    done < <(jq -r '.ID,.OtherID' "$NATIVE_TEST_DIR/state.json")
  fi
  if [[ -x "$INSTALL_DIR/jarmaster" ]]; then
    (cd "$INSTALL_DIR" && ./jarmaster stop 2>/dev/null || true)
    (cd "$INSTALL_DIR" && ./jarmaster uninstall 2>/dev/null || true)
  fi
  for svc in jarmaster-backup-mysql jarmaster-backup-postgres chroot-redis chroot-mysql chroot-pg chroot-rabbitmq chroot-nginx jarmaster-rabbitmq "$JAR_SERVICE"; do
    systemctl stop "$svc" 2>/dev/null || true
    systemctl disable "$svc" 2>/dev/null || true
    rm -f "/etc/systemd/system/$svc.service"
  done
  rm -f "/etc/systemd/system/${JAR_SERVICE}start.sh" "/etc/systemd/system/${JAR_SERVICE}stop.sh"
  systemctl daemon-reload
  umount "$PG_PREFIX/rootfs/var/lib/jarmaster-pg-tablespace-$TEST_ID" 2>/dev/null || true
  for prefix in "$REDIS_PREFIX" "$MYSQL_PREFIX" "$PG_PREFIX" "$NGINX_PREFIX" "${RABBITMQ_PREFIX:-}"; do
    [[ -n "$prefix" ]] || continue
    unmount_chroot_prefix "$prefix"
  done
  rm -rf "$INSTALL_DIR" "$JAR_DIR" \
    "$REDIS_PREFIX" "$REDIS_DATA" \
    "$MYSQL_PREFIX" "$MYSQL_DATA" \
    "$PG_PREFIX" "$PG_DATA_ROOT" "$PG_BACKUP_DIR" \
    "$PG_TABLESPACE_DIR" \
    "$NGINX_PREFIX" "$NGINX_CONF" "$NGINX_CERTS" "$NGINX_WWW" "$NGINX_LOG" \
    "$RABBITMQ_PREFIX" "$RABBITMQ_DATA" "$RABBITMQ_CONF" "$RABBITMQ_LOG" \
    "$MYSQL_BACKUP_DIR"
  rm -f "$AUTH_COOKIE"
  if [[ -n "$NATIVE_TEST_DIR" ]]; then
    rm -rf -- "$NATIVE_TEST_DIR"
  fi
  if [[ "$LAYOUT" != legacy ]] && command -v semanage >/dev/null 2>&1; then
    local rules pattern remainder
    rules="$(semanage fcontext -l -C 2>/dev/null || true)"
    while read -r pattern remainder; do
      [[ "$pattern" != "$INSTALL_DIR"* ]] || semanage fcontext -d "$pattern" || true
    done <<< "$rules"
  fi
  return "$exit_code"
}
# Only run on an isolated test machine; never stop a pre-existing installation.
for service in jarmaster jarmaster-backup-mysql jarmaster-backup-postgres chroot-redis chroot-mysql chroot-pg chroot-rabbitmq chroot-nginx jarmaster-rabbitmq; do
  [[ "$(systemctl show "$service.service" --property=LoadState | sed -n 's/^LoadState=//p')" == not-found ]] || {
    echo "Refusing to replace existing service: $service" >&2
    exit 1
  }
done
trap 'exit_code=$?; cleanup "$exit_code"; exit "$exit_code"' EXIT

if [[ ! -f "$HELLO_JAR" ]]; then
  bash "$ROOT/scripts/headless-test/build-fixture.sh"
fi

echo "==> prepare jarmaster ($TEST_ID on $PLATFORM)"
mkdir -p "$INSTALL_DIR"
install -m 0755 "$JARMaster_BIN" "$INSTALL_DIR/jarmaster"
# Legacy and migration cases start with an unmarked pre-upgrade run tree.
if [[ "$LAYOUT" == legacy || "$LAYOUT" == migration ]]; then
  mkdir -p "$INSTALL_DIR/run/database"
fi
(cd "$INSTALL_DIR" && ./jarmaster init)
if [[ "$LAYOUT" == home || "$LAYOUT" == data ]]; then
  jq -e --arg dir "$INSTALL_DIR" '.version == 1 and .root == $dir' "$INSTALL_DIR/run/install-layout.json" >/dev/null
else
  [[ ! -e "$INSTALL_DIR/run/install-layout.json" ]]
fi
wait_http "http://127.0.0.1:18555/"

run_step() {
  local name=$1
  shift
  echo "==> $name"
  "$@"
}

api_post() {
  local endpoint=$1
  local payload=${2:-'{}'}
  curl --fail --silent --show-error --cookie "$AUTH_COOKIE" -X POST "$API_BASE/$endpoint" \
    -H 'content-type: application/json' --data "$payload"
}

api_login() {
  local response
  response="$(curl --fail --silent --show-error --cookie-jar "$AUTH_COOKIE" -X POST "$API_BASE/auth/login" \
    -H 'content-type: application/json' --data '{"username":"admin","password":"abcd@1234"}')"
  jq -e '.code == 0' <<<"$response" >/dev/null || { echo "login failed: $response" >&2; return 1; }
}

api_wait_task() {
  local endpoint=$1 response=$2 task_id engine task status
  task_id="$(jq -r '.data.taskID // empty' <<<"$response")"
  if [[ -z "$task_id" ]]; then printf '%s' "$response"; return 0; fi
  engine="${endpoint%%/*}"
  for _ in $(seq 1 900); do
    task="$(api_post "$engine/backup/task" "$(jq -nc --arg taskID "$task_id" '{taskID:$taskID}')")"
    status="$(jq -er '.data.task.status' <<<"$task")"
    case "$status" in
      succeeded) printf '%s' "$response"; return 0 ;;
      failed|interrupted|recovery_required) echo "Backup task failed: $task" >&2; return 1 ;;
    esac
    sleep 1
  done
  echo "Task did not complete: $task_id" >&2; return 1
}

api_expect_ok() {
  local response payload
  payload="${2:-'{}'}"
  response="$(api_post "$1" "$payload")"
  jq -e '.code == 0' <<<"$response" >/dev/null || {
    echo "API $1 failed: $response" >&2
    return 1
  }
  api_wait_task "$1" "$response"
}

api_expect_backup_run() {
  local endpoint=$1 payload=${2:-'{}'} response
  for _ in $(seq 1 120); do
    response="$(api_post "$endpoint" "$payload")"
    if jq -e '.code == 0' <<<"$response" >/dev/null; then
      if [[ "$endpoint" == mysql/backup/run && ! -e "$INSTALL_DIR/.backup-restart-checked" ]] && jq -e '.type == "full"' <<<"$payload" >/dev/null; then
        local worker_pid
        worker_pid="$(systemctl show jarmaster-backup-mysql --property=MainPID | sed 's/^MainPID=//')"
        systemctl restart jarmaster
        wait_http 'http://127.0.0.1:18555/'
        api_login
        [[ "$worker_pid" == "$(systemctl show jarmaster-backup-mysql --property=MainPID | sed 's/^MainPID=//')" ]]
        touch "$INSTALL_DIR/.backup-restart-checked"
      fi
      api_wait_task "$endpoint" "$response" || return 1
      return 0
    fi
    if jq -e '.msg | test("已有备份|服务不可用")' <<<"$response" >/dev/null; then
      sleep 1
      continue
    fi
    echo "API $endpoint failed: $response" >&2
    return 1
  done
  echo "API $endpoint remained busy for 120 seconds" >&2
  return 1
}

api_expect_error() {
  local response payload
  payload="${2:-'{}'}"
  response="$(api_post "$1" "$payload")"
  jq -e '.code != 0' <<<"$response" >/dev/null || {
    echo "API $1 unexpectedly succeeded: $response" >&2
    return 1
  }
  printf '%s' "$response"
}

api_login

echo '==> verify independent binary service deployment'
NATIVE_TEST_DIR="$(mktemp -d)"
CGO_ENABLED=0 go -C "$ROOT" build -o "$NATIVE_TEST_DIR/native-check" ./scripts/headless-test/native-service
CGO_ENABLED=0 go -C "$ROOT" build -o "$NATIVE_TEST_DIR/native-v1" ./scripts/headless-test/fixtures/native-service
CGO_ENABLED=0 go -C "$ROOT" build -ldflags='-X main.version=fixture-v2' -o "$NATIVE_TEST_DIR/native-v2" ./scripts/headless-test/fixtures/native-service
"$NATIVE_TEST_DIR/native-check" -phase seed -root "$INSTALL_DIR" -state "$NATIVE_TEST_DIR/state.json" \
  -first "$NATIVE_TEST_DIR/native-v1" -second "$NATIVE_TEST_DIR/native-v2"
"$NATIVE_TEST_DIR/native-check" -phase interrupt -state "$NATIVE_TEST_DIR/state.json"
systemctl kill --signal=SIGKILL --kill-who=main jarmaster.service
systemctl restart jarmaster.service
wait_http 'http://127.0.0.1:18555/'
"$NATIVE_TEST_DIR/native-check" -phase recovered -state "$NATIVE_TEST_DIR/state.json"
if [[ "$LAYOUT" != migration ]]; then
  "$NATIVE_TEST_DIR/native-check" -phase finish -state "$NATIVE_TEST_DIR/state.json"
fi
api_login
"$NATIVE_TEST_DIR/native-check" -phase war -root "$INSTALL_DIR"

echo '==> disable database backup schedulers for deterministic headless setup'
api_expect_ok 'mysql/backup/config/save' '{"enabled":false}' >/dev/null
api_expect_ok 'postgres/backup/config/save' '{"enabled":false}' >/dev/null

REDIS_PORT="$(random_port)"
run_step "install redis" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install redis \
    --install-path '$(request_path "$REDIS_PREFIX")' \
    --data-path '$(request_path "$REDIS_DATA")' \
    --port '$REDIS_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-redis
source "$REDIS_CREDENTIALS"
REDIS_CLI=(chroot "$REDIS_PREFIX/rootfs" /usr/bin/redis-cli -h 127.0.0.1 -p "$REDIS_PORT")
echo '==> verify redis rejects unauthenticated writes'
REDIS_UNAUTH="$("${REDIS_CLI[@]}" SET headless-redis unauthorized 2>&1 || true)"
grep -q 'NOAUTH' <<<"$REDIS_UNAUTH"
echo '==> verify redis authenticated read/write'
"${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning SET headless-redis persisted | grep -Fx OK
"${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning GET headless-redis | grep -Fx persisted
[[ -d "$REDIS_DATA/appendonlydir" ]] || { echo 'Redis AOF is not enabled' >&2; exit 1; }
echo '==> verify redis restart persistence'
systemctl restart chroot-redis
REDIS_RESTORED=false
for _ in $(seq 1 30); do
  if "${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning GET headless-redis 2>/dev/null | grep -Fx persisted >/dev/null; then
    REDIS_RESTORED=true
    break
  fi
  sleep 1
done
[[ "$REDIS_RESTORED" == true ]] || { dump_service chroot-redis; exit 1; }

RABBITMQ_PORT="$(random_port)"
RABBITMQ_MGMT_PORT="$(random_port)"
run_step "install rabbitmq" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install rabbitmq \
    --install-path '$(request_path "$RABBITMQ_PREFIX")' \
    --data-path '$(request_path "$RABBITMQ_DATA")' \
    --conf-path '$(request_path "$RABBITMQ_CONF")' \
    --log-path '$(request_path "$RABBITMQ_LOG")' \
    --port '$RABBITMQ_PORT' \
    --management-port '$RABBITMQ_MGMT_PORT' \
    --bind-address '127.0.0.1'"
echo '==> verify rabbitmq service is active'
systemctl is-active --quiet chroot-rabbitmq
echo '==> verify rabbitmq AMQP listener'
ss -ltn | grep ":$RABBITMQ_PORT" >/dev/null || { dump_service chroot-rabbitmq; exit 1; }
source "$(dirname "$RABBITMQ_CONF")/credentials"
[[ "$RABBITMQ_USER" == 'admin' ]] || { echo "unexpected RabbitMQ user: $RABBITMQ_USER" >&2; exit 1; }
[[ "$RABBITMQ_PASSWORD" == "$DEFAULT_PWD" ]] || { echo 'RabbitMQ password did not use DEFAULT_PWD' >&2; exit 1; }
echo '==> verify rabbitmq management API'
curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" "http://127.0.0.1:$RABBITMQ_MGMT_PORT/api/overview" >/dev/null
RABBIT_URL="http://127.0.0.1:$RABBITMQ_MGMT_PORT/api"
echo '==> declare delayed-message queue'
curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" -H 'content-type: application/json' -X PUT "$RABBIT_URL/queues/%2F/headless-delayed" --data '{"durable":true,"auto_delete":false,"arguments":{}}' >/dev/null
echo '==> declare delayed-message exchange'
curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" -H 'content-type: application/json' -X PUT "$RABBIT_URL/exchanges/%2F/headless-delayed" --data '{"type":"x-delayed-message","durable":true,"auto_delete":false,"internal":false,"arguments":{"x-delayed-type":"direct"}}' >/dev/null
echo '==> bind delayed-message queue'
curl --fail --silent -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" -H 'content-type: application/json' -X POST "$RABBIT_URL/bindings/%2F/e/headless-delayed/q/headless-delayed" --data '{"routing_key":"delay","arguments":{}}' >/dev/null
echo '==> publish delayed message'
# A delayed exchange accepts the message immediately but only routes it after the
# delay expires, so the management API's synchronous `routed` value is not a
# reliable delivery signal.  The consume loop below is the authoritative check.
curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" -H 'content-type: application/json' -X POST "$RABBIT_URL/exchanges/%2F/headless-delayed/publish" --data '{"properties":{"headers":{"x-delay":1000}},"routing_key":"delay","payload":"delayed-ok","payload_encoding":"string"}' >/dev/null
echo '==> consume delayed message'
DELAYED_DELIVERED=false
for _ in $(seq 1 8); do
  sleep 1
  DELAYED_RESULT="$(curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" -H 'content-type: application/json' -X POST "$RABBIT_URL/queues/%2F/headless-delayed/get" --data '{"count":1,"ackmode":"ack_requeue_false","encoding":"auto","truncate":50000}')"
  if grep -q 'delayed-ok' <<<"$DELAYED_RESULT"; then
    DELAYED_DELIVERED=true
    break
  fi
done
[[ "$DELAYED_DELIVERED" == true ]] || { echo 'delayed message was not delivered within 8 seconds' >&2; exit 1; }

MYSQL_PORT="$(random_port)"
run_step "install mysql" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install mysql \
    --install-path '$(request_path "$MYSQL_PREFIX")' \
    --data-path '$(request_path "$MYSQL_DATA")' \
    --port '$MYSQL_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-mysql
# shellcheck disable=SC1091
source "$MYSQL_CREDENTIALS"
MYSQL_PWD="$MYSQL_PASSWORD" chroot "$MYSQL_PREFIX/rootfs" /usr/bin/mysql \
  --protocol=TCP -h 127.0.0.1 -P "$MYSQL_PORT" -u "${MYSQL_USER:-root}" -e 'SELECT 1'

mysql_exec() {
  MYSQL_PWD="$MYSQL_PASSWORD" chroot "$MYSQL_PREFIX/rootfs" /usr/bin/mysql \
    --protocol=TCP -h 127.0.0.1 -P "$MYSQL_PORT" -u "${MYSQL_USER:-root}" -N -B -e "$1"
}

# xtrabackup reports `to_lsn`, which is InnoDB's last checkpoint LSN, not the
# current log LSN.  Writing rows only dirties buffer pool pages, so the
# checkpoint (and therefore the next backup's `to_lsn`) stays put until those
# pages are flushed.  Force a flush and wait for the checkpoint to pass the
# given LSN so the incremental backup is guaranteed a newer base.
wait_for_innodb_checkpoint_after() {
  local baseline="$1" checkpoint='' prev_pct prev_lwm status=1
  prev_pct="$(mysql_exec 'SELECT @@GLOBAL.innodb_max_dirty_pages_pct;')"
  prev_lwm="$(mysql_exec 'SELECT @@GLOBAL.innodb_max_dirty_pages_pct_lwm;')"
  mysql_exec 'SET GLOBAL innodb_max_dirty_pages_pct_lwm = 0; SET GLOBAL innodb_max_dirty_pages_pct = 0;'
  for _ in $(seq 1 60); do
    checkpoint="$(mysql_exec "SELECT STORAGE_ENGINES->>'\$.InnoDB.LSN_checkpoint' FROM performance_schema.log_status;")"
    if [[ "$checkpoint" =~ ^[0-9]+$ ]] && (( checkpoint > baseline )); then
      status=0
      break
    fi
    sleep 1
  done
  mysql_exec "SET GLOBAL innodb_max_dirty_pages_pct = $prev_pct; SET GLOBAL innodb_max_dirty_pages_pct_lwm = $prev_lwm;"
  (( status == 0 )) || echo "InnoDB checkpoint did not advance past $baseline (last=${checkpoint:-empty})" >&2
  return "$status"
}

echo '==> verify MySQL backup API rejects disabled and unbased incremental runs'
api_expect_error 'mysql/backup/run' '{"type":"full"}' >/dev/null
api_expect_ok 'mysql/connection/save' "$(jq -nc --arg port "$MYSQL_PORT" --arg password "$MYSQL_PASSWORD" --arg user "${MYSQL_USER:-root}" '{host:"127.0.0.1",port:$port,user:$user,password:$password}')" >/dev/null
api_expect_ok 'mysql/backup/config/save' "$(jq -nc --arg backupDir "$MYSQL_BACKUP_DIR" '{enabled:true,backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,compress:true,linuxThrottleMBps:0,stopServiceOnRestore:true}')" >/dev/null
api_expect_error 'mysql/backup/run' '{"type":"incremental"}' >/dev/null

echo '==> verify MySQL full, incremental, and restore through management API'
mysql_exec 'CREATE DATABASE ci_backup; CREATE TABLE ci_backup.records (id INT PRIMARY KEY, value_text VARCHAR(64)); INSERT INTO ci_backup.records VALUES (1, "baseline");'
api_expect_backup_run 'mysql/backup/run' '{"type":"full"}' >/dev/null
BACKUP_LIST="$(api_expect_ok 'mysql/backup/list')"
SET_ID="$(jq -er '.data.sets | map(select(.status == "active")) | .[0].setID' <<<"$BACKUP_LIST")"
SET_ROOT="$(jq -er --arg set_id "$SET_ID" '.data.sets | map(select(.setID == $set_id)) | .[0].backupDir' <<<"$BACKUP_LIST")"
FULL_LSN="$(jq -er --arg set_id "$SET_ID" '.data.runs[$set_id] | map(select(.type == "full" and .status == "success")) | .[0].toLSN' <<<"$BACKUP_LIST")"
[[ -n "$FULL_LSN" && -f "$SET_ROOT/full.metadata/xtrabackup_checkpoints" ]] || {
  echo "full backup metadata is missing (set root: $SET_ROOT, LSN: ${FULL_LSN:-empty})" >&2
  find "$SET_ROOT" -maxdepth 3 -type f -print >&2 || true
  exit 1
}

mysql_exec 'INSERT INTO ci_backup.records VALUES (2, "incremental"); FLUSH LOGS;'
wait_for_innodb_checkpoint_after "$FULL_LSN"
api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null
BACKUP_LIST="$(api_expect_ok 'mysql/backup/list')"
INC_LSN="$(jq -er --arg set_id "$SET_ID" '.data.runs[$set_id] | map(select(.type == "incremental" and .status == "success")) | .[-1].toLSN' <<<"$BACKUP_LIST")"
[[ -n "$INC_LSN" && "$INC_LSN" -gt "$FULL_LSN" ]] || { echo "incremental LSN did not advance (full=$FULL_LSN incremental=${INC_LSN:-empty})" >&2; exit 1; }
find "$SET_ROOT/incremental" -maxdepth 2 -path '*.metadata/xtrabackup_checkpoints' -type f -print -quit | grep -q . || { echo 'incremental backup metadata is missing' >&2; exit 1; }

mysql_exec 'INSERT INTO ci_backup.records VALUES (99, "not-backed-up");'
api_expect_error 'mysql/backup/restore' "$(jq -nc --arg set_id "$SET_ID" '{setId:$set_id,confirmPassword:"wrong-password",pointInTime:""}')" >/dev/null
api_expect_ok 'mysql/backup/restore' "$(jq -nc --arg set_id "$SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$set_id,confirmPassword:$password,pointInTime:""}')" >/dev/null
RESTORED_ROWS="$(mysql_exec 'SELECT GROUP_CONCAT(CONCAT(id, ":", value_text) ORDER BY id SEPARATOR ",") FROM ci_backup.records;')"
[[ "$RESTORED_ROWS" == '1:baseline,2:incremental' ]] || { echo "unexpected restored rows: $RESTORED_ROWS" >&2; exit 1; }
api_expect_ok 'mysql/backup/delete' "$(jq -nc --arg set_id "$SET_ID" '{setId:$set_id}')" >/dev/null
[[ ! -e "$SET_ROOT" ]] || { echo 'backup directory was not deleted' >&2; exit 1; }
api_expect_ok 'mysql/backup/list' | jq -e --arg set_id "$SET_ID" 'all(.data.sets[]; .setID != $set_id)' >/dev/null

echo '==> verify Linux logical MySQL backup, PITR, and target mismatch confirmation'
api_expect_ok 'mysql/connection/save' "$(jq -nc --arg port "$MYSQL_PORT" --arg password "$MYSQL_PASSWORD" --arg user "${MYSQL_USER:-root}" '{host:"127.0.0.1",port:$port,user:$user,password:$password,tlsMode:"disabled"}')" >/dev/null
api_expect_ok 'mysql/backup/config/save' "$(jq -nc --arg backupDir "$MYSQL_BACKUP_DIR" '{enabled:true,mode:"logical",backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,compress:true,linuxThrottleMBps:0,stopServiceOnRestore:true}')" >/dev/null
mysql_exec 'CREATE DATABASE ci_logical; CREATE TABLE ci_logical.records (id INT PRIMARY KEY, value_text VARCHAR(64)); INSERT INTO ci_logical.records VALUES (1, "baseline");'
api_expect_backup_run 'mysql/backup/run' '{"type":"full"}' >/dev/null
LOGICAL_LIST="$(api_expect_ok 'mysql/backup/list')"
LOGICAL_SET_ID="$(jq -er '.data.sets | map(select(.status == "active")) | .[0].setID' <<<"$LOGICAL_LIST")"
LOGICAL_SET_ROOT="$(jq -er --arg set_id "$LOGICAL_SET_ID" '.data.sets | map(select(.setID == $set_id)) | .[0].backupDir' <<<"$LOGICAL_LIST")"
jq -e '.version == 2 and .format == "logical" and .source.host == "127.0.0.1"' "$LOGICAL_SET_ROOT/manifest.json" >/dev/null
[[ -f "$LOGICAL_SET_ROOT/full/dump.sql.gz" ]] || { echo 'logical full dump is missing' >&2; exit 1; }

mysql_exec 'INSERT INTO ci_logical.records VALUES (2, "incremental"); FLUSH LOGS;'
api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null
jq -e '.archivedFiles | length >= 1' "$LOGICAL_SET_ROOT/manifest.json" >/dev/null || {
  echo "logical incremental did not archive any binlog files" >&2
  cat "$LOGICAL_SET_ROOT/manifest.json" >&2
  exit 1
}
sleep 1
PITR_TARGET="$(mysql_exec 'SELECT DATE_FORMAT(NOW(), "%Y-%m-%d %H:%i:%s")')"
sleep 2
mysql_exec 'INSERT INTO ci_logical.records VALUES (3, "pitr-after"); FLUSH LOGS;'
api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null

api_expect_ok 'mysql/connection/save' "$(jq -nc --arg port "$MYSQL_PORT" --arg password "$MYSQL_PASSWORD" --arg user "${MYSQL_USER:-root}" '{host:"localhost",port:$port,user:$user,password:$password,tlsMode:"disabled"}')" >/dev/null
MISMATCH_RESPONSE="$(api_expect_error 'mysql/backup/restore' "$(jq -nc --arg set_id "$LOGICAL_SET_ID" --arg password "$ADMIN_PASSWORD" --arg pointInTime "$PITR_TARGET" '{setId:$set_id,confirmPassword:$password,pointInTime:$pointInTime}')")"
jq -e '.data.code == "backup_target_mismatch" and .data.source.host == "127.0.0.1" and .data.current.host == "localhost"' <<<"$MISMATCH_RESPONSE" >/dev/null
api_expect_ok 'mysql/backup/restore' "$(jq -nc --arg set_id "$LOGICAL_SET_ID" --arg password "$ADMIN_PASSWORD" --arg pointInTime "$PITR_TARGET" '{setId:$set_id,confirmPassword:$password,pointInTime:$pointInTime,targetMismatchConfirmed:true}')" >/dev/null
LOGICAL_ROWS="$(mysql_exec 'SELECT GROUP_CONCAT(CONCAT(id, ":", value_text) ORDER BY id SEPARATOR ",") FROM ci_logical.records;')"
[[ "$LOGICAL_ROWS" == '1:baseline,2:incremental' ]] || { echo "unexpected logical PITR rows: $LOGICAL_ROWS" >&2; exit 1; }
api_expect_ok 'mysql/backup/delete' "$(jq -nc --arg set_id "$LOGICAL_SET_ID" '{setId:$set_id}')" >/dev/null
[[ ! -e "$LOGICAL_SET_ROOT" ]] || { echo 'logical backup directory was not deleted' >&2; exit 1; }

PG_PORT="$(random_port)"
run_step "install postgres" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install postgres \
    --install-path '$(request_path "$PG_PREFIX")' \
    --data-path '$(request_path "$PG_DATA_ROOT")' \
    --port '$PG_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-pg
# shellcheck disable=SC1091
source "$PG_CREDENTIALS"
PG_BIN='/usr/lib/postgresql/17/bin'
PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/pg_isready" -h 127.0.0.1 -p "$PG_PORT" -U postgres

pg_exec() {
  PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/psql" \
    -h 127.0.0.1 -p "$PG_PORT" -U postgres -d postgres -v ON_ERROR_STOP=1 "$@"
}

pg_query() {
  pg_exec -tAc "$1" | sed -e 's/^ *//' -e 's/ *$//' | tr -d '\r'
}

wait_for_pg_archive() {
  for _ in $(seq 1 60); do
    compgen -G "$PG_DATA_ROOT/wal-archive/[0-9A-Fa-f]*" >/dev/null && return 0
    sleep 1
  done
  echo 'PostgreSQL WAL archive was not updated in time' >&2
  return 1
}

switch_wal_and_wait_for_pg_archive() {
  local before current
  before="$(pg_query 'select archived_count from pg_stat_archiver')"
  pg_exec -tAc 'select pg_switch_wal()' >/dev/null
  for _ in $(seq 1 60); do
    current="$(pg_query 'select archived_count from pg_stat_archiver')"
    if [[ "$current" =~ ^[0-9]+$ && "$before" =~ ^[0-9]+$ ]] && (( current > before )); then
      return 0
    fi
    sleep 1
  done
  echo 'PostgreSQL WAL archiver did not complete after pg_switch_wal' >&2
  return 1
}

wait_for_pg_summary() {
  local count
  for _ in $(seq 1 60); do
    count="$(pg_query 'select count(*) from pg_available_wal_summaries()')"
    if [[ "$count" =~ ^[1-9][0-9]*$ ]]; then return 0; fi
    sleep 1
  done
  echo 'PostgreSQL WAL summary was not updated in time' >&2
  return 1
}

wait_for_pg_recovery_complete() {
  for _ in $(seq 1 60); do
    if [[ "$(pg_query 'select pg_is_in_recovery()')" == f ]]; then return 0; fi
    sleep 1
  done
  echo 'PostgreSQL did not leave recovery in time' >&2
  return 1
}

echo '==> verify postgres authenticated SQL read/write'
pg_exec -c "CREATE TABLE headless_smoke (value text NOT NULL); INSERT INTO headless_smoke VALUES ('persisted');"
PG_VALUE="$(pg_query 'SELECT value FROM headless_smoke')"
[[ "$PG_VALUE" == persisted ]] || { echo "unexpected PostgreSQL value: $PG_VALUE" >&2; exit 1; }
echo '==> verify postgres restart persistence'
systemctl restart chroot-pg
PG_RESTORED=false
for _ in $(seq 1 30); do
  PG_VALUE="$(pg_query 'SELECT value FROM headless_smoke' 2>/dev/null || true)"
  if [[ "$PG_VALUE" == persisted ]]; then
    PG_RESTORED=true
    break
  fi
  sleep 1
done
[[ "$PG_RESTORED" == true ]] || { dump_service chroot-pg; exit 1; }

echo '==> verify PostgreSQL backup API prerequisites and disabled incremental'
api_expect_error 'postgres/backup/run' '{"type":"incremental"}' >/dev/null
install -d -o chroot-pg -g chroot-pg -m 0700 "$PG_TABLESPACE_DIR" "$PG_PREFIX/rootfs$PG_TABLESPACE_DIR"
mount --bind "$PG_TABLESPACE_DIR" "$PG_PREFIX/rootfs$PG_TABLESPACE_DIR"
pg_exec -c "CREATE TABLESPACE ci_tablespace LOCATION '$PG_TABLESPACE_DIR'" \
  -c 'CREATE TABLE ci_backup_records (id integer primary key, note text not null) TABLESPACE ci_tablespace' \
  -c "INSERT INTO ci_backup_records VALUES (1, 'baseline')"
api_expect_ok 'postgres/backup/config/save' "$(jq -nc --arg backupDir "$PG_BACKUP_DIR" '{enabled:true,backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,stopServiceOnRestore:true}')" >/dev/null
PG_STATUS="$(api_expect_ok 'postgres/backup/status')"
jq -e '.data.walHealthy == true and .data.walSummaryAvailable == true' <<<"$PG_STATUS" >/dev/null || {
  echo "PostgreSQL backup prerequisites are unhealthy: $PG_STATUS" >&2
  exit 1
}

echo '==> verify PostgreSQL full backup through management API'
api_expect_backup_run 'postgres/backup/run' '{"type":"full"}' >/dev/null
PG_BACKUP_LIST="$(api_expect_ok 'postgres/backup/list')"
PG_SET_ID="$(jq -er '.data.sets | map(select(.status == "active")) | .[0].setID' <<<"$PG_BACKUP_LIST")"
PG_SET_ROOT="$(jq -er --arg set_id "$PG_SET_ID" '.data.sets | map(select(.setID == $set_id))[0].backupDir' <<<"$PG_BACKUP_LIST")"
PG_FULL_RUN_ID="$(jq -er --arg set_id "$PG_SET_ID" '.data.runs[$set_id] | map(select(.type == "full" and .status == "success"))[0].runID' <<<"$PG_BACKUP_LIST")"
PG_FULL_PATH="$(jq -er --arg set_id "$PG_SET_ID" '.data.runs[$set_id] | map(select(.type == "full" and .status == "success"))[0].path' <<<"$PG_BACKUP_LIST")"
[[ -f "$PG_SET_ROOT/full/backup_manifest" && "$PG_FULL_PATH" == "$PG_SET_ROOT/full" ]] || {
  echo "PostgreSQL full backup artifacts are incomplete: $PG_BACKUP_LIST" >&2
  exit 1
}

echo '==> verify PostgreSQL incremental backup chain'
pg_exec -c "INSERT INTO ci_backup_records VALUES (2, 'incremental')"
pg_exec -tAc 'select pg_switch_wal()' >/dev/null
wait_for_pg_archive
wait_for_pg_summary
api_expect_backup_run 'postgres/backup/run' '{"type":"incremental"}' >/dev/null
PG_BACKUP_LIST="$(api_expect_ok 'postgres/backup/list')"
PG_INC_RUN_ID="$(jq -er --arg set_id "$PG_SET_ID" '.data.runs[$set_id] | map(select(.type == "incremental" and .status == "success"))[-1].runID' <<<"$PG_BACKUP_LIST")"
PG_INC_BASE_RUN_ID="$(jq -er --arg set_id "$PG_SET_ID" --arg run_id "$PG_INC_RUN_ID" '.data.runs[$set_id] | map(select(.runID == $run_id))[0].baseRunID' <<<"$PG_BACKUP_LIST")"
PG_INC_PATH="$(jq -er --arg set_id "$PG_SET_ID" --arg run_id "$PG_INC_RUN_ID" '.data.runs[$set_id] | map(select(.runID == $run_id))[0].path' <<<"$PG_BACKUP_LIST")"
[[ "$PG_INC_BASE_RUN_ID" == "$PG_FULL_RUN_ID" && -f "$PG_INC_PATH/backup_manifest" ]] || {
  echo "PostgreSQL incremental chain is incomplete: $PG_BACKUP_LIST" >&2
  exit 1
}

echo '==> verify PostgreSQL ordinary restore and tablespace mapping'
pg_exec -c "INSERT INTO ci_backup_records VALUES (99, 'not-backed-up')"
api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" '{setId:$setId,confirmPassword:"wrong-password",pointInTime:""}')" >/dev/null
api_expect_ok 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:""}')" >/dev/null
wait_for_pg_recovery_complete
PG_ROWS="$(pg_query "select string_agg(note, ',' order by id) from ci_backup_records")"
[[ "$PG_ROWS" == 'baseline,incremental' ]] || { echo "unexpected PostgreSQL restored rows: $PG_ROWS" >&2; exit 1; }
[[ "$(pg_query "select spcname from pg_tablespace where oid = (select reltablespace from pg_class where relname = 'ci_backup_records')")" == ci_tablespace ]] || {
  echo 'PostgreSQL tablespace mapping was not restored' >&2
  exit 1
}
[[ ! -e "$PG_DATA_ROOT/data/recovery.signal" ]] || { echo 'recovery.signal remained after ordinary restore' >&2; exit 1; }

echo '==> verify PostgreSQL PITR through management API'
pg_exec -c "INSERT INTO ci_backup_records VALUES (3, 'pitr-before')"
PITR_TARGET="$(pg_query "select to_char(clock_timestamp() at time zone 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.MS\"Z\"')")"
sleep 2
pg_exec -c "INSERT INTO ci_backup_records VALUES (4, 'pitr-after')"
switch_wal_and_wait_for_pg_archive
api_expect_ok 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" --arg password "$ADMIN_PASSWORD" --arg pointInTime "$PITR_TARGET" '{setId:$setId,confirmPassword:$password,pointInTime:$pointInTime}')" >/dev/null
wait_for_pg_recovery_complete
PG_ROWS="$(pg_query "select string_agg(note, ',' order by id) from ci_backup_records")"
[[ "$PG_ROWS" == 'baseline,incremental,pitr-before' ]] || { echo "unexpected PostgreSQL PITR rows: $PG_ROWS" >&2; exit 1; }
[[ ! -e "$PG_DATA_ROOT/data/recovery.signal" ]] || { echo 'recovery.signal remained after PITR' >&2; exit 1; }

echo '==> verify PostgreSQL restore rejects corrupted manifests and missing WAL'
PG_MANIFEST_BACKUP="$(mktemp)"
cp "$PG_SET_ROOT/full/backup_manifest" "$PG_MANIFEST_BACKUP"
printf '{}\n' >"$PG_SET_ROOT/full/backup_manifest"
api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:""}')" >/dev/null
install -o chroot-pg -g chroot-pg -m 0600 "$PG_MANIFEST_BACKUP" "$PG_SET_ROOT/full/backup_manifest"
rm -f "$PG_MANIFEST_BACKUP"

PG_INCREMENTAL_BACKUP="$PG_BACKUP_DIR/incremental.e2e-backup"
mv "$PG_INC_PATH" "$PG_INCREMENTAL_BACKUP"
api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:""}')" >/dev/null
mv "$PG_INCREMENTAL_BACKUP" "$PG_INC_PATH"

PG_WAL_BACKUP="$PG_BACKUP_DIR/wal.e2e-backup"
mv "$PG_BACKUP_DIR/wal" "$PG_WAL_BACKUP"
mkdir -p "$PG_BACKUP_DIR/wal"
api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:""}')" >/dev/null
rm -rf "$PG_BACKUP_DIR/wal"
mv "$PG_WAL_BACKUP" "$PG_BACKUP_DIR/wal"

api_expect_ok 'postgres/backup/delete' "$(jq -nc --arg setId "$PG_SET_ID" '{setId:$setId}')" >/dev/null
[[ ! -e "$PG_SET_ROOT" ]] || { echo 'PostgreSQL backup directory was not deleted' >&2; exit 1; }
api_expect_ok 'postgres/backup/list' | jq -e --arg set_id "$PG_SET_ID" 'all(.data.sets[]; .setID != $set_id)' >/dev/null

echo '==> verify PostgreSQL remote physical streaming through a TCP alias'
PG_REMOTE_HOST="pg-headless-$TEST_ID"
echo "127.0.0.1 $PG_REMOTE_HOST" >> /etc/hosts
api_expect_ok 'postgres/connection/save' "$(jq -nc --arg host "$PG_REMOTE_HOST" --arg port "$PG_PORT" --arg password "$POSTGRES_PASSWORD" '{host:$host,port:$port,user:"postgres",password:$password,tlsMode:"disabled"}')" >/dev/null
api_expect_ok 'postgres/backup/config/save' "$(jq -nc --arg backupDir "$PG_BACKUP_DIR" '{enabled:true,mode:"physical",backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,stopServiceOnRestore:true}')" >/dev/null
api_expect_backup_run 'postgres/backup/run' '{"type":"full"}' >/dev/null
PG_REMOTE_LIST="$(api_expect_ok 'postgres/backup/list')"
PG_REMOTE_SET_ID="$(jq -er '.data.sets | map(select(.status == "active")) | .[0].setID' <<<"$PG_REMOTE_LIST")"
PG_REMOTE_SET_ROOT="$(jq -er --arg set_id "$PG_REMOTE_SET_ID" '.data.sets | map(select(.setID == $set_id))[0].backupDir' <<<"$PG_REMOTE_LIST")"
jq -e --arg host "$PG_REMOTE_HOST" --arg set_id "$PG_REMOTE_SET_ID" '.data.sets | map(select(.setID == $set_id))[0] | .sourceHost == $host and .replicationSlot != "" and .manualRestore == true' <<<"$PG_REMOTE_LIST" >/dev/null
jq -e --arg host "$PG_REMOTE_HOST" '.source.host == $host and .format == "physical" and .replicationSlot != ""' "$PG_REMOTE_SET_ROOT/manifest.json" >/dev/null
[[ -f "$PG_REMOTE_SET_ROOT/full/backup_manifest" ]] || { echo 'remote PostgreSQL full manifest is missing' >&2; exit 1; }
pg_exec -c "INSERT INTO ci_backup_records VALUES (5, 'remote-incremental')"
api_expect_backup_run 'postgres/backup/run' '{"type":"incremental"}' >/dev/null
PG_REMOTE_LIST="$(api_expect_ok 'postgres/backup/list')"
PG_REMOTE_INC_PATH="$(jq -er --arg set_id "$PG_REMOTE_SET_ID" '.data.runs[$set_id] | map(select(.type == "incremental" and .status == "success"))[-1].path' <<<"$PG_REMOTE_LIST")"
[[ -f "$PG_REMOTE_INC_PATH/backup_manifest" && -n "$(find "$PG_REMOTE_SET_ROOT/wal" -type f -print -quit)" ]] || { echo 'remote PostgreSQL WAL/incremental artifacts are missing' >&2; exit 1; }
api_expect_ok 'postgres/connection/save' "$(jq -nc --arg port "$PG_PORT" --arg password "$POSTGRES_PASSWORD" '{host:"127.0.0.1",port:$port,user:"postgres",password:$password,tlsMode:"disabled"}')" >/dev/null
PG_REMOTE_MISMATCH="$(api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_REMOTE_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:""}')")"
jq -e '.data.code == "backup_target_mismatch"' <<<"$PG_REMOTE_MISMATCH" >/dev/null
PG_REMOTE_MANUAL="$(api_expect_error 'postgres/backup/restore' "$(jq -nc --arg setId "$PG_REMOTE_SET_ID" --arg password "$ADMIN_PASSWORD" '{setId:$setId,confirmPassword:$password,pointInTime:"",targetMismatchConfirmed:true}')")"
jq -e '.data.code == "postgres_manual_restore_required"' <<<"$PG_REMOTE_MANUAL" >/dev/null
curl --fail --silent --show-error --cookie "$AUTH_COOKIE" "http://127.0.0.1:18555/api/postgres/backup/bundle?setId=$PG_REMOTE_SET_ID" -o "/tmp/postgres-backup-$TEST_ID.tar.gz"
tar -tzf "/tmp/postgres-backup-$TEST_ID.tar.gz" | grep -Fx "$PG_REMOTE_SET_ID/restore-instructions.sh" >/dev/null
rm -f "/tmp/postgres-backup-$TEST_ID.tar.gz"
api_expect_ok 'postgres/backup/delete' "$(jq -nc --arg setId "$PG_REMOTE_SET_ID" '{setId:$setId}')" >/dev/null
[[ ! -e "$PG_REMOTE_SET_ROOT" ]] || { echo 'remote PostgreSQL backup directory was not deleted' >&2; exit 1; }

DEPLOY_PORT="$(random_port)"
mkdir -p "$JAR_DIR"
install -m 0644 "$HELLO_JAR" "$JAR_DIR/$JAR_SERVICE.jar"
PROJECT_ID="$(bash "$ROOT/scripts/headless-test/seed-project.sh" "$INSTALL_DIR" "$JAR_DIR" "$JAR_SERVICE" "$DEPLOY_PORT")"
run_step "start jar $PROJECT_ID" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster start jar '$PROJECT_ID'"
wait_http "http://127.0.0.1:$DEPLOY_PORT/"
curl -sf "http://127.0.0.1:$DEPLOY_PORT/" | grep -Fx ok

NGINX_PORT="$(random_port)"
run_step "install nginx" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install nginx \
    --install-path '$(request_path "$NGINX_PREFIX")' \
    --conf-dir '$(request_path "$NGINX_CONF")' \
    --certs-dir '$(request_path "$NGINX_CERTS")' \
    --www-dir '$(request_path "$NGINX_WWW")' \
    --log-dir '$(request_path "$NGINX_LOG")' \
    --port '$NGINX_PORT'"
echo '==> verify nginx service, configuration, static site, and reverse proxy'
systemctl is-active --quiet chroot-nginx
grep -Fxq 'worker_shutdown_timeout 3s;' "$NGINX_PREFIX/rootfs/etc/nginx/nginx.conf" || {
  echo 'embedded Nginx bundle does not limit graceful shutdown to 3 seconds' >&2
  exit 1
}
printf 'nginx-static-ok\n' > "$NGINX_WWW/index.html"
cat > "$NGINX_CONF/default.conf" <<EOF
server {
    listen $NGINX_PORT;
    server_name _;
    root /var/www/html;
    index index.html;

    location = /jarmaster-health {
        proxy_pass http://127.0.0.1:$DEPLOY_PORT/;
    }
}
EOF
"$NGINX_PREFIX/bin/chroot-nginx-run" --test --rootfs "$NGINX_PREFIX/rootfs" --conf-dir "$NGINX_CONF" --certs-dir "$NGINX_CERTS" --www-dir "$NGINX_WWW" --log-dir "$NGINX_LOG"
systemctl reload chroot-nginx || { dump_service chroot-nginx; exit 1; }
wait_http "http://127.0.0.1:$NGINX_PORT/"
if ! NGINX_STATIC="$(curl -sf "http://127.0.0.1:$NGINX_PORT/")"; then
  echo 'Nginx static request failed' >&2
  dump_service chroot-nginx
  exit 1
fi
[[ "$NGINX_STATIC" == nginx-static-ok ]] || { echo "unexpected Nginx static response: $NGINX_STATIC" >&2; dump_service chroot-nginx; exit 1; }
if ! wait_http "http://127.0.0.1:$NGINX_PORT/jarmaster-health"; then
  echo 'Nginx reverse proxy did not become ready' >&2
  curl -sS -i "http://127.0.0.1:$NGINX_PORT/jarmaster-health" || true
  tail -n 100 "$NGINX_LOG/error.log" 2>/dev/null || true
  dump_service chroot-nginx
  exit 1
fi
if ! NGINX_PROXY="$(curl -sf "http://127.0.0.1:$NGINX_PORT/jarmaster-health")"; then
  echo 'Nginx reverse-proxy request failed' >&2
  curl -sS -i "http://127.0.0.1:$NGINX_PORT/jarmaster-health" || true
  tail -n 100 "$NGINX_LOG/error.log" 2>/dev/null || true
  dump_service chroot-nginx
  exit 1
fi
[[ "$NGINX_PROXY" == ok ]] || { echo "unexpected Nginx reverse-proxy response: $NGINX_PROXY" >&2; dump_service chroot-nginx; exit 1; }

if [[ "$LAYOUT" == migration ]]; then
  # The separate tablespace test above uses a manual host mount. The
  # migration fixture leaves only standard, movable storage.
  pg_exec -c 'DROP TABLE ci_backup_records' -c 'DROP TABLESPACE ci_tablespace'
  umount "$PG_PREFIX/rootfs$PG_TABLESPACE_DIR"
  rmdir "$PG_TABLESPACE_DIR"
  pg_exec -c "CREATE TABLE migration_records(id integer primary key); INSERT INTO migration_records VALUES (1)"
  api_expect_backup_run 'postgres/backup/run' '{"type":"full"}' >/dev/null
  migration_pg="$(api_expect_ok 'postgres/backup/list' | jq -er '.data.sets[] | select(.status == "active") | .setID')"
  pg_exec -c 'INSERT INTO migration_records VALUES (2)'
  switch_wal_and_wait_for_pg_archive
  wait_for_pg_summary
  api_expect_backup_run 'postgres/backup/run' '{"type":"incremental"}' >/dev/null
  migration_pg_time="$(pg_query "select to_char(clock_timestamp() at time zone 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.MS\"Z\"')")"
  sleep 2
  pg_exec -c 'INSERT INTO migration_records VALUES (3)'
  switch_wal_and_wait_for_pg_archive

  api_expect_ok 'mysql/connection/save' "$(jq -nc --arg port "$MYSQL_PORT" --arg password "$MYSQL_PASSWORD" --arg user "$MYSQL_USER" '{host:"127.0.0.1",port:$port,user:$user,password:$password,tlsMode:"disabled"}')" >/dev/null
  mysql_exec 'CREATE TABLE ci_logical.migration_records(id INT PRIMARY KEY); INSERT INTO ci_logical.migration_records VALUES (1);'
  api_expect_backup_run 'mysql/backup/run' '{"type":"full"}' >/dev/null
  migration_mysql="$(api_expect_ok 'mysql/backup/list' | jq -er '.data.sets[] | select(.status == "active") | .setID')"
  mysql_exec 'INSERT INTO ci_logical.migration_records VALUES (2); FLUSH LOGS;'
  api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null
  sleep 1
  migration_mysql_time="$(mysql_exec 'SELECT DATE_FORMAT(NOW(), "%Y-%m-%d %H:%i:%s")')"
  sleep 2
  mysql_exec 'INSERT INTO ci_logical.migration_records VALUES (3); FLUSH LOGS;'
  api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null

  # Stop scheduled WAL syncs before migration tries to take its exclusive job lock.
  api_expect_ok 'mysql/backup/config/save' '{"enabled":false}' >/dev/null
  api_expect_ok 'postgres/backup/config/save' '{"enabled":false}' >/dev/null
  (cd "$INSTALL_DIR" && ./jarmaster backup-service stop all)
  "$JARMaster_BIN" migrate plan --target "$MIGRATION_TARGET"
  fault_tools="$(mktemp -d)"
  printf '#!/bin/sh\nexit 42\n' > "$fault_tools/rsync"
  chmod 0755 "$fault_tools/rsync"
  for _ in $(seq 1 120); do
    if printf 'y\n' | (cd "$INSTALL_DIR" && PATH="$fault_tools:$PATH" ./jarmaster migrate) >"$fault_tools/apply.log" 2>&1; then
      cat "$fault_tools/apply.log"
      echo 'Migration unexpectedly succeeded with a failing copy' >&2
      exit 1
    fi
    if grep -Fq '迁移失败，已自动回滚并恢复旧安装' "$fault_tools/apply.log"; then
      grep -Fq 'rsync: exit status 42' "$fault_tools/apply.log"
      break
    fi
    if ! grep -Fq '迁移或管理任务正在运行' "$fault_tools/apply.log"; then
      cat "$fault_tools/apply.log"
      echo 'Migration failed before exercising the failing copy' >&2
      exit 1
    fi
    sleep 1
  done
  rm -rf "$fault_tools"
  "$JARMaster_BIN" migrate status | grep -F rolled-back
  [[ ! -e "$MIGRATION_TARGET" ]]
  [[ "$(pg_query 'select count(*) from migration_records')" == 3 ]]

  fault_tools="$(mktemp -d)"
  printf '#!/bin/sh\nkill -KILL "$PPID"\nexit 42\n' > "$fault_tools/systemd-analyze"
  chmod 0755 "$fault_tools/systemd-analyze"
  if PATH="$fault_tools:$PATH" "$JARMaster_BIN" migrate apply --target "$MIGRATION_TARGET" --confirm-downtime; then
    echo 'Interrupted migration unexpectedly succeeded' >&2
    exit 1
  fi
  rm -rf "$fault_tools"
  grep -Fq "$MIGRATION_TARGET/jarmaster" /etc/systemd/system/jarmaster.service
  "$JARMaster_BIN" migrate rollback
  grep -Fq '/opt/jarmaster/jarmaster' /etc/systemd/system/jarmaster.service

  if [[ "$PLATFORM" == alma9 ]]; then
    semanage fcontext -a -t var_t "$MIGRATION_TARGET(/.*)?"
    if "$JARMaster_BIN" migrate apply --target "$MIGRATION_TARGET" --confirm-downtime; then
      echo 'Migration unexpectedly accepted a conflicting SELinux label' >&2
      exit 1
    fi
    "$JARMaster_BIN" migrate rollback
    semanage fcontext -d "$MIGRATION_TARGET(/.*)?"
  fi

  printf 'y\n' | (
    cd "$INSTALL_DIR"
    ./jarmaster migrate
    [[ "$PWD" == "$INSTALL_DIR" ]]
  )
  "$JARMaster_BIN" migrate status | grep -F committed
  [[ ! -e /opt/jarmaster ]]
  systemctl is-active --quiet jarmaster
  set_layout_paths "$MIGRATION_TARGET"
  (cd "$INSTALL_DIR" && ./jarmaster backup-service upgrade all)
  REDIS_CLI=(chroot "$REDIS_PREFIX/rootfs" /usr/bin/redis-cli -h 127.0.0.1 -p "$REDIS_PORT")
  wait_http "http://127.0.0.1:$NGINX_PORT/jarmaster-health"
  [[ "$(curl -sf "http://127.0.0.1:$NGINX_PORT/jarmaster-health")" == ok ]]
  "${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning GET headless-redis | grep -Fx persisted
  for _ in $(seq 1 60); do
    if curl --fail --silent -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" "$RABBIT_URL/queues/%2F/headless-delayed" >/dev/null; then
      break
    fi
    sleep 1
  done
  curl --fail --silent --show-error -u "$RABBITMQ_USER:$RABBITMQ_PASSWORD" "$RABBIT_URL/queues/%2F/headless-delayed" >/dev/null
  api_login
  "$NATIVE_TEST_DIR/native-check" -phase migrated -root "$INSTALL_DIR" -state "$NATIVE_TEST_DIR/state.json"
  api_expect_ok 'postgres/backup/config/save' "$(jq -nc --arg backupDir "$PG_BACKUP_DIR" '{enabled:true,mode:"physical",backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,stopServiceOnRestore:true}')" >/dev/null
  api_expect_ok 'mysql/backup/config/save' "$(jq -nc --arg backupDir "$MYSQL_BACKUP_DIR" '{enabled:true,mode:"logical",backupDir:$backupDir,fullIntervalDays:7,fullAtHour:1,incrementalIntervalMinutes:5,retainFullSets:2,compress:true,stopServiceOnRestore:true}')" >/dev/null
  [[ "$(pg_query 'select count(*) from migration_records')" == 3 ]]
  [[ "$(mysql_exec 'SELECT COUNT(*) FROM ci_logical.migration_records')" == 3 ]]
  api_expect_ok 'postgres/backup/list' | jq -e --arg set "$migration_pg" --arg root "$PG_BACKUP_DIR/" '.data.sets[] | select(.setID == $set) | .backupDir | startswith($root)' >/dev/null
  api_expect_ok 'mysql/backup/list' | jq -e --arg set "$migration_mysql" --arg root "$MYSQL_BACKUP_DIR/" '.data.sets[] | select(.setID == $set) | .backupDir | startswith($root)' >/dev/null
  pg_exec -c 'INSERT INTO migration_records VALUES (4)'
  switch_wal_and_wait_for_pg_archive
  wait_for_pg_summary
  api_expect_backup_run 'postgres/backup/run' '{"type":"incremental"}' >/dev/null
  mysql_exec 'INSERT INTO ci_logical.migration_records VALUES (4); FLUSH LOGS;'
  api_expect_backup_run 'mysql/backup/run' '{"type":"incremental"}' >/dev/null
  api_expect_ok 'postgres/backup/restore' "$(jq -nc --arg setId "$migration_pg" --arg password "$ADMIN_PASSWORD" --arg pointInTime "$migration_pg_time" '{setId:$setId,confirmPassword:$password,pointInTime:$pointInTime}')" >/dev/null
  wait_for_pg_recovery_complete
  [[ "$(pg_query 'select string_agg(id::text, chr(44) order by id) from migration_records')" == '1,2' ]]
  api_expect_ok 'mysql/backup/restore' "$(jq -nc --arg setId "$migration_mysql" --arg password "$ADMIN_PASSWORD" --arg pointInTime "$migration_mysql_time" '{setId:$setId,confirmPassword:$password,pointInTime:$pointInTime}')" >/dev/null
  [[ "$(mysql_exec 'SELECT GROUP_CONCAT(id ORDER BY id) FROM ci_logical.migration_records')" == '1,2' ]]
  "$JARMaster_BIN" migrate cleanup --confirm-delete
  [[ "$(stat -c %d "$INSTALL_DIR/run/data")" == "$(stat -c %d /home)" ]]
  ! compgen -G '/opt/jarmaster.jarmaster-retired-*' >/dev/null
fi

note_summary "headless-test passed on $PLATFORM ($TEST_ID)"
echo "headless-test passed on $PLATFORM"
