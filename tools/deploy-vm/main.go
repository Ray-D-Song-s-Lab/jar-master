package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	host   = "192.168.113.128"
	user   = "root"
	pass   = "114514"
	binary = "build/jarmaster-linux-amd64"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("部署完成。请在浏览器访问 http://192.168.113.128:8555 手动验证 RabbitMQ 安装。")
}

func run() error {
	client, err := dial()
	if err != nil {
		return err
	}
	defer client.Close()

	fmt.Println("==> 上传二进制...")
	if err := uploadBinary(client); err != nil {
		return err
	}

	fmt.Println("==> 安装并启动 jarmaster...")
	out, err := runRemote(client, `
set -e
mkdir -p /opt/jarmaster
mv /opt/jarmaster/jarmaster.new /opt/jarmaster/jarmaster
chmod +x /opt/jarmaster/jarmaster
cd /opt/jarmaster
./jarmaster stop 2>/dev/null || true
./jarmaster uninstall 2>/dev/null || true
./jarmaster install
./jarmaster start
sleep 5
curl -sf -o /dev/null -w "jarmaster HTTP %{http_code}\n" http://127.0.0.1:8555/ || true
systemctl is-active jarmaster || true
`)
	fmt.Print(out)
	if err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	fmt.Println("==> 检查服务状态...")
	check, err := runRemote(client, `
systemctl status jarmaster --no-pager -l | tail -10
ss -tlnp | grep 8555 || true
ls -lh /opt/jarmaster/jarmaster
test -f /opt/jarmaster/run/resources/rabbitmq/linux-amd64.zip && echo "rabbitmq zip: ok" || echo "rabbitmq zip: missing (首次启动后从 embed 解压)"
`)
	fmt.Print(check)
	return err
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

func uploadBinary(client *ssh.Client) error {
	if _, err := runRemote(client, "mkdir -p /opt/jarmaster"); err != nil {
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
	if err := session.Start("sh -c 'cat > /opt/jarmaster/jarmaster.new'"); err != nil {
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
