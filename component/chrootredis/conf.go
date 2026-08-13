package chrootredis

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// RewriteRequirePass persists a new password into redis.conf so it survives a
// service restart. Every requirepass line is replaced, not just the one inside
// the managed block: Redis applies the last occurrence, so an operator
// directive below the block would otherwise win.
//
// The file is rewritten in place rather than replaced, because it is owned by
// the chroot-redis service account and a new file created by JarMaster would be
// owned by root and unreadable to the daemon.
func RewriteRequirePass(password string) error {
	path := ConfPath()
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("读取 Redis 配置失败: %w", err)
	}
	defer file.Close()

	var builder strings.Builder
	replaced := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if isRequirePass(line) {
			builder.WriteString("requirepass " + password)
			replaced = true
		} else {
			builder.WriteString(line)
		}
		builder.WriteString("\n")
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取 Redis 配置失败: %w", err)
	}
	if !replaced {
		builder.WriteString("requirepass " + password + "\n")
	}
	if err := os.WriteFile(path, []byte(builder.String()), 0600); err != nil {
		return fmt.Errorf("写入 Redis 配置失败: %w", err)
	}
	return nil
}

func isRequirePass(line string) bool {
	fields := strings.Fields(line)
	return len(fields) > 0 && strings.EqualFold(fields[0], "requirepass")
}
