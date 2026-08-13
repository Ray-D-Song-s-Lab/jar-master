package chrootredis

import (
	"os/exec"
	"runtime"
	"strings"
)

// legacyServiceName is the unit the previous zip-based Linux installer wrote.
const legacyServiceName = "jarmaster-redis"

// StopLegacyService disables the unit left by the zip installer so it stops
// competing for the Redis port. Its data stays under run/components/redis and
// is not migrated. Anything it reports is informational: a machine that never
// ran the old installer has nothing to stop.
func StopLegacyService(emit func(string)) {
	if runtime.GOOS != "linux" {
		return
	}
	unit := legacyServiceName + ".service"
	if !unitKnown(unit) {
		return
	}
	if emit != nil {
		emit("检测到旧版 " + unit + "，停用后再安装 chroot-redis")
	}
	for _, action := range []string{"stop", "disable"} {
		output, err := exec.Command("systemctl", action, unit).CombinedOutput()
		if err != nil && emit != nil {
			if text := strings.TrimSpace(string(output)); text != "" {
				emit("systemctl " + action + " " + unit + ": " + text)
			}
		}
	}
}

func unitKnown(unit string) bool {
	output, _ := exec.Command("systemctl", "list-unit-files", unit).Output()
	return strings.Contains(string(output), unit)
}
