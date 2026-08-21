package postgresbackuputil

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jarmaster-go/util/dbutil"
)

const ManifestVersion = 2

type BackupManifest struct {
	Version            int                    `json:"version"`
	Format             string                 `json:"format"`
	Platform           string                 `json:"platform"`
	Mode               string                 `json:"mode"`
	CreatedAt          string                 `json:"createdAt"`
	Source             BackupSource           `json:"source,omitempty"`
	SystemIdentifier   string                 `json:"systemIdentifier"`
	ReplicationSlot    string                 `json:"replicationSlot,omitempty"`
	WALDir             string                 `json:"walDir"`
	Runs               []BackupManifestRun    `json:"runs"`
	TablespaceMappings []string               `json:"tablespaceMappings,omitempty"`
	Recovery           BackupRecoveryMetadata `json:"recovery"`
}

type BackupSource struct {
	Host          string `json:"host,omitempty"`
	Port          string `json:"port,omitempty"`
	User          string `json:"user,omitempty"`
	TLSMode       string `json:"tlsMode,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
}

type BackupManifestRun struct {
	RunID            string `json:"runId"`
	Type             string `json:"type"`
	Path             string `json:"path"`
	NativeManifest   string `json:"nativeManifest"`
	BackupStartLSN   string `json:"backupStartLSN,omitempty"`
	BackupEndLSN     string `json:"backupEndLSN,omitempty"`
	SystemIdentifier string `json:"systemIdentifier,omitempty"`
}

type BackupRecoveryMetadata struct {
	Manual          bool   `json:"manual"`
	InstructionsSh  string `json:"instructionsSh"`
	InstructionsPS1 string `json:"instructionsPs1"`
}

type BackupTargetMismatch struct {
	Source  BackupSource `json:"source"`
	Current BackupSource `json:"current"`
}

func TargetTLSMode(mode string) string { return normalizedTLSMode(mode) }

func ManifestRunFromResult(runID, runType, setRoot string, result BackupResult) BackupManifestRun {
	path := result.Path
	if relative, err := filepath.Rel(setRoot, result.Path); err == nil && relative != "" && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && relative != ".." {
		path = filepath.ToSlash(relative)
	}
	native := result.ManifestPath
	if relative, err := filepath.Rel(setRoot, result.ManifestPath); err == nil && relative != "" && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && relative != ".." {
		native = filepath.ToSlash(relative)
	}
	return BackupManifestRun{RunID: runID, Type: runType, Path: path, NativeManifest: native, BackupStartLSN: result.BackupStartLSN, BackupEndLSN: result.BackupEndLSN, SystemIdentifier: result.SystemIdentifier}
}

func ManifestPath(setRoot string) string { return filepath.Join(setRoot, "manifest.json") }

func IsRemoteSource(source BackupSource) bool {
	return IsRemoteTarget(dbutil.Target{
		Engine:  dbutil.EnginePostgres,
		Host:    source.Host,
		Port:    source.Port,
		User:    source.User,
		TLSMode: source.TLSMode,
	})
}

func NewBackupManifest(platform, mode string, target dbutil.Target, systemIdentifier, slot, serverVersion string) BackupManifest {
	return BackupManifest{
		Version: ManifestVersion, Format: "physical", Platform: platform, Mode: mode,
		CreatedAt:        time.Now().Format(time.RFC3339),
		Source:           BackupSource{Host: target.Host, Port: target.Port, User: target.User, TLSMode: normalizedTLSMode(target.TLSMode), ServerVersion: serverVersion},
		SystemIdentifier: systemIdentifier, ReplicationSlot: slot, WALDir: "wal",
		Runs: []BackupManifestRun{}, Recovery: BackupRecoveryMetadata{Manual: IsRemoteTarget(target) || platform == "windows", InstructionsSh: "restore-instructions.sh", InstructionsPS1: "restore-instructions.ps1"},
	}
}

func ReadBackupManifest(setRoot string) (BackupManifest, error) {
	data, err := os.ReadFile(ManifestPath(setRoot))
	if err != nil {
		return BackupManifest{}, err
	}
	var manifest BackupManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return BackupManifest{}, fmt.Errorf("读取 PostgreSQL JarMaster manifest 失败: %w", err)
	}
	if (manifest.Version != 1 && manifest.Version != ManifestVersion) || manifest.Format != "physical" || strings.TrimSpace(manifest.WALDir) == "" || strings.TrimSpace(manifest.SystemIdentifier) == "" {
		return BackupManifest{}, errors.New("PostgreSQL JarMaster manifest 无效")
	}
	return manifest, nil
}

func WriteBackupManifest(setRoot string, manifest BackupManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(setRoot, 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(setRoot, ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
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
	return os.Rename(tmpName, ManifestPath(setRoot))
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
