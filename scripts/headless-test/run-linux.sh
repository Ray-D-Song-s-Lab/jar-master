#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=scripts/headless-test/lib/common.sh
source "$ROOT/scripts/headless-test/lib/common.sh"

PLATFORM=ubuntu
JARMaster_BIN="${JARMaster_BIN:-$ROOT/build/jarmaster-linux-amd64}"

usage() {
  echo "usage: $0 [--platform ubuntu|centos7] [--binary PATH]" >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) PLATFORM=$2; shift 2 ;;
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
require_command jq
require_command ss
require_command sqlite3
export LANG=C LC_ALL=C

TEST_ID="$(test_id)"
INSTALL_DIR="/opt/jarmaster-headless-$TEST_ID"
DB_PASSWORD='HeadlessPass1'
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
ADMIN_PASSWORD='abcd@1234'
API_BASE='http://127.0.0.1:18555/api'
AUTH_COOKIE="/tmp/jarmaster-headless-$TEST_ID.cookies"

cleanup() {
  local exit_code=${1:-0}
  set +e
  if (( exit_code != 0 )); then
    echo '==> headless failure diagnostics'
    for svc in chroot-mysql jarmaster; do
      echo "--- systemctl status $svc ---"
      systemctl status "$svc" --no-pager || true
      echo "--- journalctl -u $svc (last 300 lines) ---"
      journalctl -u "$svc" -n 300 --no-pager || true
    done
  fi
  if [[ -x "$INSTALL_DIR/jarmaster" ]]; then
    (cd "$INSTALL_DIR" && ./jarmaster stop 2>/dev/null || true)
    (cd "$INSTALL_DIR" && ./jarmaster uninstall 2>/dev/null || true)
  fi
  for svc in chroot-redis chroot-mysql chroot-pg chroot-rabbitmq chroot-nginx jarmaster-rabbitmq "$JAR_SERVICE"; do
    systemctl stop "$svc" 2>/dev/null || true
    systemctl disable "$svc" 2>/dev/null || true
  done
  for prefix in "$REDIS_PREFIX" "$MYSQL_PREFIX" "$PG_PREFIX" "$NGINX_PREFIX" "${RABBITMQ_PREFIX:-}"; do
    [[ -n "$prefix" ]] || continue
    unmount_chroot_prefix "$prefix"
  done
  rm -rf "$INSTALL_DIR" "$JAR_DIR" \
    "$REDIS_PREFIX" "/var/lib/chroot-redis-test-$TEST_ID" \
    "$MYSQL_PREFIX" "/var/lib/chroot-mysql-test-$TEST_ID" \
    "$PG_PREFIX" "/var/lib/chroot-pg-test-$TEST_ID" \
    "$NGINX_PREFIX" "$NGINX_CONF" "$NGINX_CERTS" "$NGINX_WWW" "$NGINX_LOG" \
    "$RABBITMQ_PREFIX" "/var/lib/chroot-rabbitmq-test-$TEST_ID" "/etc/chroot-rabbitmq-test-$TEST_ID" "/var/log/chroot-rabbitmq-test-$TEST_ID" \
    "$MYSQL_BACKUP_DIR"
  rm -f "$AUTH_COOKIE"
  return "$exit_code"
}
trap 'exit_code=$?; cleanup "$exit_code"; exit "$exit_code"' EXIT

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

api_expect_ok() {
  local response payload
  payload="${2:-'{}'}"
  response="$(api_post "$1" "$payload")"
  jq -e '.code == 0' <<<"$response" >/dev/null || {
    echo "API $1 failed: $response" >&2
    return 1
  }
  printf '%s' "$response"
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

REDIS_PORT="$(random_port)"
run_step "install redis" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install redis \
    --install-path '$REDIS_PREFIX' \
    --data-path '/var/lib/chroot-redis-test-$TEST_ID' \
    --port '$REDIS_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-redis
source /etc/chroot-redis/credentials
REDIS_CLI=(chroot "$REDIS_PREFIX/rootfs" /usr/bin/redis-cli -h 127.0.0.1 -p "$REDIS_PORT")
echo '==> verify redis rejects unauthenticated writes'
REDIS_UNAUTH="$("${REDIS_CLI[@]}" SET headless-redis unauthorized 2>&1 || true)"
grep -q 'NOAUTH' <<<"$REDIS_UNAUTH"
echo '==> verify redis authenticated read/write'
"${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning SET headless-redis persisted | grep -Fx OK
"${REDIS_CLI[@]}" -a "$REDIS_PASSWORD" --no-auth-warning GET headless-redis | grep -Fx persisted
[[ -d "/var/lib/chroot-redis-test-$TEST_ID/appendonlydir" ]] || { echo 'Redis AOF is not enabled' >&2; exit 1; }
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
RABBITMQ_PREFIX="/opt/chroot-rabbitmq-test-$TEST_ID"
run_step "install rabbitmq" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install rabbitmq \
    --install-path '$RABBITMQ_PREFIX' \
    --data-path '/var/lib/chroot-rabbitmq-test-$TEST_ID/data' \
    --conf-path '/etc/chroot-rabbitmq-test-$TEST_ID/conf' \
    --log-path '/var/log/chroot-rabbitmq-test-$TEST_ID' \
    --port '$RABBITMQ_PORT' \
    --management-port '$RABBITMQ_MGMT_PORT' \
    --bind-address '127.0.0.1' \
    --password '$DB_PASSWORD'"
echo '==> verify rabbitmq service is active'
systemctl is-active --quiet chroot-rabbitmq
echo '==> verify rabbitmq AMQP listener'
ss -ltn | grep ":$RABBITMQ_PORT" >/dev/null || { dump_service chroot-rabbitmq; exit 1; }
source "/etc/chroot-rabbitmq-test-$TEST_ID/credentials"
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
    --install-path '$MYSQL_PREFIX' \
    --data-path '/var/lib/chroot-mysql-test-$TEST_ID' \
    --port '$MYSQL_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-mysql
# shellcheck disable=SC1091
source /etc/chroot-mysql/credentials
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
api_expect_ok 'mysql/backup/run' '{"type":"full"}' >/dev/null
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
api_expect_ok 'mysql/backup/run' '{"type":"incremental"}' >/dev/null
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

PG_PORT="$(random_port)"
run_step "install postgres" \
  bash -c "cd '$INSTALL_DIR' && ./jarmaster install postgres \
    --install-path '$PG_PREFIX' \
    --data-path '/var/lib/chroot-pg-test-$TEST_ID' \
    --port '$PG_PORT' \
    --listen '127.0.0.1' \
    --password '$DB_PASSWORD'"
systemctl is-active --quiet chroot-pg
# shellcheck disable=SC1091
source /etc/chroot-pg/credentials
PG_BIN='/usr/lib/postgresql/17/bin'
PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/pg_isready" -h 127.0.0.1 -p "$PG_PORT" -U postgres
echo '==> verify postgres authenticated SQL read/write'
PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/psql" -h 127.0.0.1 -p "$PG_PORT" -U postgres -d postgres -v ON_ERROR_STOP=1 -c "CREATE TABLE headless_smoke (value text NOT NULL); INSERT INTO headless_smoke VALUES ('persisted');"
PG_VALUE="$(PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/psql" -h 127.0.0.1 -p "$PG_PORT" -U postgres -d postgres -tAc 'SELECT value FROM headless_smoke')"
[[ "$PG_VALUE" == persisted ]] || { echo "unexpected PostgreSQL value: $PG_VALUE" >&2; exit 1; }
echo '==> verify postgres restart persistence'
systemctl restart chroot-pg
PG_RESTORED=false
for _ in $(seq 1 30); do
  PG_VALUE="$(PGPASSWORD="$POSTGRES_PASSWORD" chroot "$PG_PREFIX/rootfs" "$PG_BIN/psql" -h 127.0.0.1 -p "$PG_PORT" -U postgres -d postgres -tAc 'SELECT value FROM headless_smoke' 2>/dev/null || true)"
  if [[ "$PG_VALUE" == persisted ]]; then
    PG_RESTORED=true
    break
  fi
  sleep 1
done
[[ "$PG_RESTORED" == true ]] || { dump_service chroot-pg; exit 1; }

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
    --install-path '$NGINX_PREFIX' \
    --conf-dir '$NGINX_CONF' \
    --certs-dir '$NGINX_CERTS' \
    --www-dir '$NGINX_WWW' \
    --log-dir '$NGINX_LOG' \
    --port '$NGINX_PORT'"
echo '==> verify nginx service, configuration, static site, and reverse proxy'
systemctl is-active --quiet chroot-nginx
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

note_summary "headless-test passed on $PLATFORM ($TEST_ID)"
echo "headless-test passed on $PLATFORM"
