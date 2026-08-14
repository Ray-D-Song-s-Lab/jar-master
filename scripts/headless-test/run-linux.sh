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

cleanup() {
  set +e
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
    "$RABBITMQ_PREFIX" "/var/lib/chroot-rabbitmq-test-$TEST_ID" "/etc/chroot-rabbitmq-test-$TEST_ID" "/var/log/chroot-rabbitmq-test-$TEST_ID"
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
