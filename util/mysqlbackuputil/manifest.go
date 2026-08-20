package mysqlbackuputil

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// BackupManifest is the durable description of a Windows logical backup set.
// It intentionally uses binlog file and position rather than GTIDs so it can
// archive existing non-GTID instances.
type BackupManifest struct {
	Version       int              `json:"version"`
	Platform      string           `json:"platform"`
	CreatedAt     string           `json:"createdAt"`
	Dump          ManifestDump     `json:"dump"`
	Baseline      BinlogCoordinate `json:"baseline"`
	ArchivedFiles []ArchivedBinlog `json:"archivedFiles"`
}

type ManifestDump struct {
	Path       string `json:"path"`
	Compressed bool   `json:"compressed"`
	SHA256     string `json:"sha256"`
}

type BinlogCoordinate struct {
	File     string `json:"file"`
	Position string `json:"position"`
}

type ArchivedBinlog struct {
	Name       string `json:"name"`
	SHA256     string `json:"sha256"`
	SizeBytes  int64  `json:"sizeBytes"`
	ArchivedAt string `json:"archivedAt"`
}

func NewBackupManifest(platform, dumpPath string, compressed bool, baseline BinlogCoordinate) BackupManifest {
	return BackupManifest{
		Version: 1, Platform: platform, CreatedAt: time.Now().Format(time.RFC3339),
		Dump: ManifestDump{Path: dumpPath, Compressed: compressed}, Baseline: baseline,
		ArchivedFiles: []ArchivedBinlog{},
	}
}

func ReadBackupManifest(setRoot string) (BackupManifest, error) {
	data, err := os.ReadFile(ManifestPath(setRoot))
	if err != nil {
		return BackupManifest{}, err
	}
	var manifest BackupManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return BackupManifest{}, fmt.Errorf("读取备份清单失败: %w", err)
	}
	if manifest.Version != 1 || manifest.Baseline.File == "" || manifest.Baseline.Position == "" {
		return BackupManifest{}, fmt.Errorf("备份清单无效")
	}
	sort.Slice(manifest.ArchivedFiles, func(i, j int) bool { return manifest.ArchivedFiles[i].Name < manifest.ArchivedFiles[j].Name })
	return manifest, nil
}

func WriteBackupManifest(setRoot string, manifest BackupManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	path := ManifestPath(setRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func SHA256File(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}
