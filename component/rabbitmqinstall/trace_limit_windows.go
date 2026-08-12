//go:build windows

package rabbitmqinstall

func readNoFileLimit() (soft, hard uint64) {
	return 0, 0
}
