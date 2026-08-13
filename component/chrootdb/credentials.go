package chrootdb

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Credentials mirrors the root-only KEY=VALUE file install.sh writes. The
// password is generated during the first install and is the only copy, so it
// has to be read back rather than guessed.
type Credentials struct {
	User     string
	Password string
	Port     string
}

const credentialsPortKeySuffix = "_PORT"

// ReadCredentials parses the credentials file of the component.
func (k Kind) ReadCredentials() (Credentials, error) {
	file, err := os.Open(k.CredentialsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return Credentials{}, fmt.Errorf("%s 凭据文件不存在: %s", k.Label, k.CredentialsPath)
		}
		return Credentials{}, fmt.Errorf("读取 %s 凭据文件失败: %w", k.Label, err)
	}
	defer file.Close()

	portKey := k.credentialsPortKey()
	var credentials Credentials
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, found := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if !found {
			continue
		}
		switch key {
		case k.CredUserKey:
			credentials.User = value
		case k.CredPasswordKey:
			credentials.Password = value
		case portKey:
			credentials.Port = value
		}
	}
	if err := scanner.Err(); err != nil {
		return Credentials{}, fmt.Errorf("读取 %s 凭据文件失败: %w", k.Label, err)
	}
	if credentials.User == "" || credentials.Password == "" {
		return Credentials{}, fmt.Errorf("%s 凭据文件缺少账号或密码: %s", k.Label, k.CredentialsPath)
	}
	return credentials, nil
}

// WriteCredentials rewrites the credentials file. It runs after a password
// change so that reinstalling on top of an existing data directory, which
// requires a matching credentials file, keeps working.
func (k Kind) WriteCredentials(credentials Credentials) error {
	if err := os.MkdirAll(filepath.Dir(k.CredentialsPath), 0750); err != nil {
		return fmt.Errorf("创建 %s 凭据目录失败: %w", k.Label, err)
	}
	content := fmt.Sprintf("%s=%s\n%s=%s\n%s=%s\n",
		k.CredUserKey, credentials.User,
		k.CredPasswordKey, credentials.Password,
		k.credentialsPortKey(), credentials.Port)
	if err := os.WriteFile(k.CredentialsPath, []byte(content), 0600); err != nil {
		return fmt.Errorf("写入 %s 凭据文件失败: %w", k.Label, err)
	}
	return nil
}

// credentialsPortKey derives the port entry name from the user key, which is
// how both upstream scripts name it (MYSQL_USER / MYSQL_PORT).
func (k Kind) credentialsPortKey() string {
	prefix, _, _ := strings.Cut(k.CredUserKey, "_")
	return prefix + credentialsPortKeySuffix
}
