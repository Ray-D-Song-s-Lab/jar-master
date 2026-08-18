package mysqlbackuputil

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

type Checkpoint struct {
	ToLSN string
}

type BinlogInfo struct {
	File     string
	Position string
}

func ParseCheckpoint(path string) (Checkpoint, error) {
	file, err := os.Open(path)
	if err != nil {
		return Checkpoint{}, err
	}
	defer file.Close()
	var toLSN string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "to_lsn") {
			if idx := strings.Index(line, "="); idx >= 0 {
				toLSN = strings.TrimSpace(line[idx+1:])
			} else {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					toLSN = parts[len(parts)-1]
				}
			}
		}
	}
	if toLSN == "" {
		return Checkpoint{}, os.ErrNotExist
	}
	return Checkpoint{ToLSN: toLSN}, nil
}

func ParseBinlogInfo(path string) (BinlogInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return BinlogInfo{}, err
	}
	parts := strings.Fields(string(data))
	if len(parts) < 2 {
		return BinlogInfo{}, os.ErrNotExist
	}
	return BinlogInfo{File: parts[0], Position: parts[1]}, nil
}

func DirSize(path string) (int64, error) {
	var total int64
	err := walkFiles(path, func(p string, size int64) error {
		total += size
		return nil
	})
	return total, err
}

func walkFiles(root string, fn func(path string, size int64) error) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		p := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			if err := walkFiles(p, fn); err != nil {
				return err
			}
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if err := fn(p, info.Size()); err != nil {
			return err
		}
	}
	return nil
}
