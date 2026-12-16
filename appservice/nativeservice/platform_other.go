//go:build !linux && !windows

package nativeservice

import "errors"

func newController(root string) (controller, error) {
	return nil, errors.New("当前平台不支持独立二进制服务")
}

func replaceFile(from, to string) error {
	return errors.New("当前平台不支持独立二进制服务")
}

func syncDataFileOwner(dataDir, filePath string) error { return nil }
