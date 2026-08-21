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
	"strings"
	"time"

	"jarmaster-go/util/dbutil"
)

// BackupManifest is the durable description of a logical backup set on either
// supported platform.
// It intentionally uses binlog file and position rather than GTIDs so it can
// archive existing non-GTID instances.
type BackupManifest struct {
	Version       int              `json:"version"`
	Format        string           `json:"format,omitempty"`
	Platform      string           `json:"platform"`
	CreatedAt     string           `json:"createdAt"`
	Source        BackupSource     `json:"source,omitempty"`
	Dump          ManifestDump     `json:"dump"`
	Baseline      BinlogCoordinate `json:"baseline"`
	ArchivedFiles []ArchivedBinlog `json:"archivedFiles"`
}

type BackupSource struct {
	Host          string `json:"host,omitempty"`
	Port          string `json:"port,omitempty"`
	User          string `json:"user,omitempty"`
	TLSMode       string `json:"tlsMode,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
}

type BackupTargetMismatch struct {
	Source  BackupSource
	Current BackupSource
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
		Version: 2, Format: "logical", Platform: platform, CreatedAt: time.Now().Format(time.RFC3339),
		Dump: ManifestDump{Path: dumpPath, Compressed: compressed}, Baseline: baseline,
		ArchivedFiles: []ArchivedBinlog{},
	}
}

func NewLogicalBackupManifest(platform string, target dbutil.Target, dumpPath string, compressed bool, baseline BinlogCoordinate) BackupManifest {
	manifest := NewBackupManifest(platform, dumpPath, compressed, baseline)
	manifest.Source = BackupSource{Host: target.Host, Port: target.Port, User: target.User, TLSMode: normalizedTLSMode(target.TLSMode)}
	return manifest
}

func PopulateBackupSourceVersion(manifest *BackupManifest, target dbutil.Target) {
	if version, err := dbutil.ServerVariable(target, "version"); err == nil {
		manifest.Source.ServerVersion = strings.TrimSpace(version)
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
	if manifest.Version == 1 {
		manifest.Format = "logical"
	}
	if (manifest.Version != 1 && manifest.Version != 2) || manifest.Format != "logical" || manifest.Baseline.File == "" || manifest.Baseline.Position == "" || !validManifestRelativePath(manifest.Dump.Path) {
		return BackupManifest{}, fmt.Errorf("备份清单无效")
	}
	for _, item := range manifest.ArchivedFiles {
		if item.Name == "" || filepath.Base(item.Name) != item.Name || item.Name == "." || item.Name == ".." {
			return BackupManifest{}, fmt.Errorf("备份清单无效")
		}
	}
	sort.Slice(manifest.ArchivedFiles, func(i, j int) bool { return manifest.ArchivedFiles[i].Name < manifest.ArchivedFiles[j].Name })
	return manifest, nil
}

func validManifestRelativePath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return false
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(os.PathSeparator))
}

func CheckBackupTarget(setRoot string, target dbutil.Target) *BackupTargetMismatch {
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil || manifest.Source.Host == "" {
		return nil
	}
	current := BackupSource{Host: target.Host, Port: target.Port, User: target.User, TLSMode: normalizedTLSMode(target.TLSMode)}
	if normalizeTargetPart(manifest.Source.Host) == normalizeTargetPart(current.Host) &&
		manifest.Source.Port == current.Port && manifest.Source.User == current.User &&
		normalizedTLSMode(manifest.Source.TLSMode) == current.TLSMode {
		return nil
	}
	return &BackupTargetMismatch{Source: manifest.Source, Current: current}
}

func normalizedTLSMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		return "disabled"
	}
	return mode
}

func normalizeTargetPart(value string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(value), "[]"))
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
