export RABBITMQ_HOME="[rabbitmqHome]"
export ERLANG_HOME="[erlangHome]"
export HOME="${HOME:-/root}"
export RABBITMQ_MNESIA_BASE="[dataDir]"
export RABBITMQ_NODENAME="rabbit@$(hostname -s)"
export RABBITMQ_CONFIG_FILE="[confFileBase]"
export PATH="$RABBITMQ_HOME/sbin:$ERLANG_HOME/bin:$PATH"
"$RABBITMQ_HOME/sbin/rabbitmqctl" stop 2>/dev/null || true
