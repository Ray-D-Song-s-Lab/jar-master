export RABBITMQ_HOME="[rabbitmqHome]"
export ERLANG_HOME="[erlangHome]"
export HOME="${HOME:-/root}"
export RABBITMQ_MNESIA_BASE="[dataDir]"
export RABBITMQ_NODENAME="rabbit@localhost"
export PATH="$RABBITMQ_HOME/sbin:$ERLANG_HOME/bin:$PATH"
export RABBITMQ_CONFIG_FILE="[confFileBase]"

# Erlang sizes its scheduler pool from /sys/devices/system/cpu/possible, which
# VMware and many container hosts report as 128 even when a single CPU is
# online. The surplus scheduler threads then fight over one core and stretch
# broker boot from ~15s to ~2min, so pin the pool to the online CPU count.
RABBITMQ_CPUS="$(nproc 2>/dev/null || echo 1)"
export RABBITMQ_SERVER_ADDITIONAL_ERL_ARGS="+S ${RABBITMQ_CPUS}:${RABBITMQ_CPUS} +SDcpu ${RABBITMQ_CPUS}:${RABBITMQ_CPUS} ${RABBITMQ_SERVER_ADDITIONAL_ERL_ARGS}"

exec "$RABBITMQ_HOME/sbin/rabbitmq-server"
