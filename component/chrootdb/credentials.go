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
	file, err := os.Open(k.CredentialsFile())
	if err != nil {
		if os.IsNotExist(err) {
			return Credentials{}, fmt.Errorf("%s 凭据文件不存在: %s", k.Label, k.CredentialsFile())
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
		switch {
		case k.CredUserKey != "" && key == k.CredUserKey:
			credentials.User = value
		case key == k.CredPasswordKey:
			credentials.Password = value
		case key == portKey:
			credentials.Port = value
		}
	}
	if err := scanner.Err(); err != nil {
		return Credentials{}, fmt.Errorf("读取 %s 凭据文件失败: %w", k.Label, err)
	}
	// Bundles with a single built-in account do not write the account name.
	if credentials.User == "" && k.CredUserKey == "" {
		credentials.User = k.DefaultUser
	}
	if credentials.User == "" || credentials.Password == "" {
		return Credentials{}, fmt.Errorf("%s 凭据文件缺少账号或密码: %s", k.Label, k.CredentialsFile())
	}
	return credentials, nil
}

// WriteCredentials rewrites the credentials file. It runs after a password
// change so that reinstalling on top of an existing data directory, which
// requires a matching credentials file, keeps working.
func (k Kind) WriteCredentials(credentials Credentials) error {
	if err := os.MkdirAll(filepath.Dir(k.CredentialsFile()), 0750); err != nil {
		return fmt.Errorf("创建 %s 凭据目录失败: %w", k.Label, err)
	}
	var content string
	if k.CredUserKey != "" {
		content = fmt.Sprintf("%s=%s\n", k.CredUserKey, credentials.User)
	}
	content += fmt.Sprintf("%s=%s\n%s=%s\n",
		k.CredPasswordKey, credentials.Password,
		k.credentialsPortKey(), credentials.Port)
	if err := os.WriteFile(k.CredentialsFile(), []byte(content), 0600); err != nil {
		return fmt.Errorf("写入 %s 凭据文件失败: %w", k.Label, err)
	}
	return nil
}

// credentialsPortKey derives the port entry name from the password key, which
// is how every upstream script names it (MYSQL_PASSWORD / MYSQL_PORT). The
// password key is used rather than the user key because the Redis bundle only
// writes a password.
func (k Kind) credentialsPortKey() string {
	prefix, _, _ := strings.Cut(k.CredPasswordKey, "_")
	return prefix + credentialsPortKeySuffix
}
