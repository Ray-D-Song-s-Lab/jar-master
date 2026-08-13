package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

func main() {
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("114514")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         30 * time.Second,
	}
	client, err := ssh.Dial("tcp", "192.168.113.128:22", cfg)
	if err != nil {
		fmt.Println("ssh:", err)
		os.Exit(1)
	}
	defer client.Close()

	script := `
set +e
echo "========== 时间 =========="
date

echo
echo "========== jarmaster =========="
systemctl is-active jarmaster
ss -tlnp | grep 18555

echo
echo "========== jarmaster-rabbitmq systemd unit =========="
cat /etc/systemd/system/jarmaster-rabbitmq.service 2>/dev/null || echo "unit missing"

echo
echo "========== jarmaster-rabbitmq 状态 =========="
systemctl is-active jarmaster-rabbitmq
systemctl status jarmaster-rabbitmq --no-pager -l | tail -25

echo
echo "========== 端口 5672/15672 =========="
ss -tlnp | grep -E '5672|15672|25672|4369' || echo "无 RabbitMQ 端口"

echo
echo "========== 相关进程 =========="
ps aux | grep -E '[j]armanage|[r]abbitmq|[b]eam.smp|[e]pmd' | head -25

BASE=/opt/jarmaster/run/components/rabbitmq
echo
echo "========== 安装目录 =========="
ls -la "$BASE" 2>/dev/null || echo "BASE missing"
du -sh "$BASE" 2>/dev/null

echo
echo "========== start.sh / stop.sh =========="
cat "$BASE/scripts/start.sh" 2>/dev/null
echo "---"
cat "$BASE/scripts/stop.sh" 2>/dev/null

echo
echo "========== rabbitmq.conf =========="
cat "$BASE/conf/rabbitmq.conf" 2>/dev/null

echo
echo "========== enabled_plugins =========="
cat "$BASE/rabbitmq_server-"*/etc/rabbitmq/enabled_plugins 2>/dev/null

echo
echo "========== RabbitMQ 日志 =========="
find "$BASE" -path "*/var/log/rabbitmq/*.log" -o -path "$BASE/log/*.log" 2>/dev/null | while read f; do
  echo ">>> $f"
  tail -40 "$f"
done
if ! find "$BASE" -name "*.log" 2>/dev/null | head -1 | grep -q .; then
  echo "(无 log 文件)"
fi

echo
echo "========== journalctl jarmaster-rabbitmq =========="
journalctl -u jarmaster-rabbitmq --no-pager -n 30

echo
echo "========== journalctl jarmaster (安装相关) =========="
journalctl -u jarmaster --no-pager -n 40 | grep -E 'ERROR|rabbitmq|cmdutil|install|GIN.*rabbitmq' || journalctl -u jarmaster --no-pager -n 15

echo
echo "========== 手动执行 start.sh =========="
if [ -f "$BASE/scripts/start.sh" ]; then
  bash -x "$BASE/scripts/start.sh" 2>&1
  echo "start.sh exit=$?"
  sleep 5
fi

echo
echo "========== rabbitmqctl 检测 =========="
if [ -d "$BASE/rabbitmq_server-4.2.0" ]; then
  export RABBITMQ_HOME="$BASE/rabbitmq_server-4.2.0"
  export ERLANG_HOME="$BASE/erlang"
  export RABBITMQ_MNESIA_BASE="$BASE/data"
  export RABBITMQ_CONFIG_FILE="$BASE/conf/rabbitmq"
  export PATH="$RABBITMQ_HOME/sbin:$ERLANG_HOME/bin:$PATH"
  timeout 15 "$RABBITMQ_HOME/sbin/rabbitmqctl" status 2>&1 | head -25
  "$RABBITMQ_HOME/sbin/rabbitmq-plugins" is_enabled rabbitmq_delayed_message_exchange 2>&1
fi

echo
echo "========== 二进制执行权限抽样 =========="
ls -la "$BASE/erlang/bin/epmd" 2>/dev/null
ls -la "$BASE/rabbitmq_server-"*/sbin/rabbitmq-server 2>/dev/null | head -3

echo
echo "========== 最近 command 临时输出 =========="
ls -lt /opt/jarmaster/run/command 2>/dev/null | head -5
for f in $(ls -t /opt/jarmaster/run/command/*.cmd 2>/dev/null | head -3); do
  echo ">>> $f ($(wc -c < "$f") bytes)"
  head -c 2000 "$f" 2>/dev/null
  echo
done
`
	session, _ := client.NewSession()
	defer session.Close()
	out, err := session.CombinedOutput(script)
	fmt.Print(string(out))
	if err != nil {
		fmt.Println("ssh exit:", err)
	}
}
