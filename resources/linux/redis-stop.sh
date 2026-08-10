[redisBin] -c [redisConf] shutdown nosave 2>/dev/null || true
pkill -f "[redisConf]" 2>/dev/null || true
