//go:build !linux && !windows

package filelock

import (
	"errors"
	"os"
)

func Try(path string) (*os.File, error) {
	return nil, errors.New("backup services require Linux or Windows")
}
