package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	host     = "192.168.113.128"
	user     = "root"
	pass     = "114514"
	binary   = "build/jarmanage-linux-amd64"
	remote   = "/opt/jarmanage/jarmanage"
	apiBase  = "http://192.168.113.128:8555"
	adminUser = "admin"
	adminPass = "abcd@1234"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "失败: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	client, err := dial()
	if err != nil {
		return err
	}
	defer client.Close()

	fmt.Println("==> 上传二进制...")
	if skip, err := shouldSkipUpload(client); err == nil && skip {
		fmt.Println("远程二进制已存在且大小一致，跳过上传")
	} else if err := uploadBinary(client); err != nil {
		return err
	}

	fmt.Println("==> 部署并重启 jarmanage...")
	if skipDeploy, _ := shouldSkipUpload(client); skipDeploy {
		fmt.Println("二进制未变化，跳过重新部署")
	} else {
		out, err := runRemote(client, `
set -e
mkdir -p /opt/jarmanage
mv /opt/jarmanage/jarmanage.new /opt/jarmanage/jarmanage
chmod +x /opt/jarmanage/jarmanage
cd /opt/jarmanage
./jarmanage stop 2>/dev/null || true
./jarmanage uninstall 2>/dev/null || true
./jarmanage install
./jarmanage start
sleep 5
curl -sf -o /dev/null -w "jarmanage HTTP %{http_code}\n" http://127.0.0.1:8555/ || true
systemctl is-active jarmanage || true
`)
		fmt.Print(out)
		if err != nil {
			return fmt.Errorf("部署失败: %w\n%s", err, out)
		}
	}

	fmt.Println("==> 确保 RabbitMQ 配置开启...")
	customYml := `/opt/jarmanage/run/resources/application-custom.yml`
	out, err := runRemote(client, fmt.Sprintf(`
set -e
mkdir -p /opt/jarmanage/run/resources
if [ ! -f %q ]; then
  cp /opt/jarmanage/run/resources/application.yml %q 2>/dev/null || true
fi
python3 <<'PY'
from pathlib import Path
import re
p = Path(%q)
text = p.read_text(encoding='utf-8') if p.exists() else ''
if 'rabbitmq:' not in text:
    text += '''
rabbitmq:
  open: true
  host: 127.0.0.1
  port: 5672
  username: guest
  password: guest
'''
if 'RabbitMQ' not in text:
    text = re.sub(r'(menuList:\s*\n(?:\s*-\s*.+\n)+)', r'\1  - RabbitMQ\n', text, count=1)
p.write_text(text, encoding='utf-8')
print('updated custom yml')
PY
systemctl restart jarmanage
sleep 3
`, customYml, customYml, customYml))
	fmt.Print(out)
	if err != nil {
		fmt.Println("警告: 配置修补可能失败，继续尝试安装")
	}

	fmt.Println("==> 调用安装 API（VM 本地）...")
	result, err := installRabbitmqRemote(client)
	if err != nil {
		return err
	}
	fmt.Println(result)

	fmt.Println("==> 远程验证...")
	verify, err := runRemote(client, `
systemctl is-active jarmanage-rabbitmq || true
systemctl status jarmanage-rabbitmq --no-pager -l | tail -20
ss -tlnp | grep 5672 || true
BASE=/opt/jarmanage/run/components/rabbitmq
if [ -d "$BASE/rabbitmq_server-4.2.0" ]; then
  export RABBITMQ_HOME="$BASE/rabbitmq_server-4.2.0"
  export ERLANG_HOME="$BASE/erlang"
  export RABBITMQ_MNESIA_BASE="$BASE/data"
  export RABBITMQ_CONFIG_FILE="$BASE/conf/rabbitmq"
  export PATH="$RABBITMQ_HOME/sbin:$ERLANG_HOME/bin:$PATH"
  "$RABBITMQ_HOME/sbin/rabbitmq-plugins" is_enabled rabbitmq_delayed_message_exchange || true
fi
grep -E 'data_dir|RABBITMQ_MNESIA' "$BASE/conf/rabbitmq.conf" "$BASE/scripts/start.sh" 2>/dev/null || true
`)
	fmt.Print(verify)
	return nil
}

func dial() (*ssh.Client, error) {
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         30 * time.Second,
	}
	conn, err := ssh.Dial("tcp", host+":22", cfg)
	if err != nil {
		return nil, err
	}
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			_, _, _ = conn.SendRequest("keepalive@openssh.com", true, nil)
		}
	}()
	return conn, nil
}

func runRemote(client *ssh.Client, script string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out, err := session.CombinedOutput(script)
	return string(out), err
}

func shouldSkipUpload(client *ssh.Client) (bool, error) {
	localPath, err := filepath.Abs(binary)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return false, err
	}
	out, err := runRemote(client, "stat -c %s /opt/jarmanage/jarmanage 2>/dev/null || echo 0")
	if err != nil {
		return false, err
	}
	remoteSize := strings.TrimSpace(out)
	return remoteSize == fmt.Sprintf("%d", info.Size()), nil
}

func uploadBinary(client *ssh.Client) error {
	if _, err := runRemote(client, "mkdir -p /opt/jarmanage"); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	localPath, err := filepath.Abs(binary)
	if err != nil {
		return err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	session.Stderr = &stderr
	if err := session.Start("sh -c 'cat > /opt/jarmanage/jarmanage.new'"); err != nil {
		return err
	}
	buf := make([]byte, 1024*1024)
	var written int64
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			if _, err := stdin.Write(buf[:n]); err != nil {
				return err
			}
			written += int64(n)
			if written%(20*1024*1024) == 0 {
				fmt.Printf("  已上传 %d MB...\n", written/1024/1024)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := stdin.Close(); err != nil {
		return err
	}
	if err := session.Wait(); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	fmt.Printf("已上传 %d bytes\n", info.Size())
	return nil
}

func installRabbitmqRemote(client *ssh.Client) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	// 安装可能持续数分钟，放宽 SSH 等待
	session.Setenv("LC_ALL", "C")
	script := `
BASE=http://127.0.0.1:8555
COOKIE=$(curl -sf --max-time 30 -c - -H 'Content-Type: application/json' -d '{"username":"admin","password":"abcd@1234"}' "$BASE/api/auth/login" | awk '/jarmanage-session/ {print $NF}')
if [ -z "$COOKIE" ]; then
  echo "login failed" >&2
  exit 1
fi
curl -sS --max-time 900 -H "Content-Type: application/json" -H "Cookie: jarmanage-session=$COOKIE" -d '{}' "$BASE/api/rabbitmq/install" | python3 -m json.tool 2>/dev/null || curl -sS --max-time 900 -H "Content-Type: application/json" -H "Cookie: jarmanage-session=$COOKIE" -d '{}' "$BASE/api/rabbitmq/install"
`
	out, err := session.CombinedOutput(script)
	return strings.TrimSpace(string(out)), err
}

func login() (string, error) {
	body := map[string]string{"username": adminUser, "password": adminPass}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/auth/login", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("登录失败 %s: %s", resp.Status, string(b))
	}
	for _, c := range resp.Cookies() {
		if c.Name == "jarmanage-session" {
			return c.Name + "=" + c.Value, nil
		}
	}
	// fallback Set-Cookie header
	sc := resp.Header.Get("Set-Cookie")
	if sc == "" {
		return "", fmt.Errorf("未获取 session cookie: %s", string(b))
	}
	return strings.Split(sc, ";")[0], nil
}

func installRabbitmq(cookie string) (string, error) {
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/rabbitmq/install", bytes.NewReader([]byte("{}")))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookie)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, b, "", "  "); err != nil {
		return string(b), nil
	}
	if resp.StatusCode != http.StatusOK {
		return pretty.String(), fmt.Errorf("安装 API 返回 %s", resp.Status)
	}
	var parsed map[string]any
	_ = json.Unmarshal(b, &parsed)
	if code, _ := parsed["code"].(float64); code != 0 && code != 200 {
		return pretty.String(), fmt.Errorf("安装失败: %v", parsed["msg"])
	}
	return pretty.String(), nil
}
