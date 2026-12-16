package nativeservice

import (
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	db "jarmaster-go/db/nativeservice"
	"jarmaster-go/util/logutil"
)

const MaxUpload = 256 << 20
const versionsToKeep = 5

func base(root string) string { return filepath.Join(root, db.Directory) }

func projectDir(root, id string) string { return filepath.Join(base(root), id) }

func DataDir(root, id string) string { return filepath.Join(projectDir(root, id), "data") }

// ResolveDataDir validates the native service ID, verifies the service exists,
// ensures its DataDir is prepared, and returns the absolute path to DataDir.
func (m *Manager) ResolveDataDir(id string) (string, error) {
	if _, err := m.get(id); err != nil {
		return "", err
	}
	if err := m.platform.prepare(id); err != nil {
		return "", err
	}
	return DataDir(m.root, id), nil
}

// SyncDataFileOwner aligns the ownership of a newly uploaded file inside DataDir
// with DataDir's owner on Linux so the unprivileged service user can read/write it.
func (m *Manager) SyncDataFileOwner(id, filePath string) error {
	return syncDataFileOwner(DataDir(m.root, id), filePath)
}

func versionPath(root, service, version string) string {
	if runtime.GOOS == "windows" {
		version += ".exe"
	}
	return filepath.Join(projectDir(root, service), "versions", version)
}

func (m *Manager) Upload(id, name string, source io.Reader) (db.Version, error) {
	var version db.Version
	unlock, err := m.lock(id)
	if err != nil {
		return version, err
	}
	defer unlock()
	service, err := m.idle(id)
	if err != nil {
		return version, err
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return version, errors.New("二进制文件名无效")
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(name), ".exe") {
		return version, errors.New("Windows 请上传 .exe 文件")
	}
	if err := m.platform.prepare(id); err != nil {
		return version, err
	}
	version = db.Version{ID: newID(), Name: name, Created: now()}
	path := versionPath(m.root, id, version.ID)
	file, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return db.Version{}, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(source, MaxUpload+1))
	if err != nil {
		return db.Version{}, err
	}
	if size == 0 || size > MaxUpload {
		return db.Version{}, errors.New("文件为空或超过 256 MiB")
	}
	if err := validateBinary(file, runtime.GOOS, runtime.GOARCH); err != nil {
		return db.Version{}, err
	}
	if err := file.Sync(); err != nil {
		return db.Version{}, err
	}
	if err := file.Close(); err != nil {
		return db.Version{}, err
	}
	if err := replaceFile(file.Name(), path); err != nil {
		return db.Version{}, err
	}
	version.Size, version.SHA256 = size, hex.EncodeToString(hash.Sum(nil))
	if err := m.store.AddVersion(id, version); err != nil {
		return db.Version{}, err
	}
	m.prune(service)
	return version, nil
}

func validateBinary(r io.ReaderAt, platform, arch string) error {
	formatError := fmt.Errorf("需要目标平台的可执行文件 (%s/%s)", platform, arch)
	switch platform {
	case "linux":
		// Check the header before parsing tables from untrusted input. The
		// standard ELF parser is intended for trusted binaries.
		var header [64]byte
		if _, err := r.ReadAt(header[:], 0); err != nil ||
			string(header[:4]) != elf.ELFMAG || header[4] != byte(elf.ELFCLASS64) ||
			header[5] != byte(elf.ELFDATA2LSB) || header[6] != byte(elf.EV_CURRENT) {
			return formatError
		}
		return validateELF(r, header, arch, formatError)
	case "windows":
		return validatePE(r, arch, formatError)
	default:
		return formatError
	}
}

func (m *Manager) verifyVersion(id, versionID string) error {
	if !ValidID(versionID) {
		return errors.New("版本 ID 无效")
	}
	version, err := m.store.Version(id, versionID)
	if err != nil {
		return err
	}
	path := versionPath(m.root, id, version.ID)
	file, err := openRegular(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(file, MaxUpload+1))
	if err != nil {
		return err
	}
	if size != version.Size || hex.EncodeToString(hash.Sum(nil)) != version.SHA256 {
		return errors.New("版本文件校验失败，请重新上传")
	}
	return nil
}

func openRegular(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("需要普通文件: %s", path)
	}
	return os.Open(path)
}

func (m *Manager) prune(service db.Service) {
	versions, err := m.store.Versions(service.ID)
	if err != nil {
		logutil.Error("读取服务 %s 的版本失败: %v", service.ID, err)
		return
	}
	keep := map[string]bool{}
	if service.Active != nil {
		keep[service.Active.Version] = true
	}
	if service.PreviousVersion != "" {
		keep[service.PreviousVersion] = true
	}
	if service.Last.Pending() && service.Last.Target != nil {
		keep[service.Last.Target.Version] = true
	}
	recorded := map[string]bool{}
	for _, version := range versions {
		if !ValidID(version.ID) {
			logutil.Error("服务 %s 的版本 ID 无效", service.ID)
			return
		}
		if keep[version.ID] || len(keep) < versionsToKeep {
			keep[version.ID] = true
		} else if err := m.store.DeleteVersion(service.ID, version.ID); err != nil {
			logutil.Error("清理服务 %s 的版本记录失败: %v", service.ID, err)
			keep[version.ID] = true
		}
		if keep[version.ID] {
			recorded[filepath.Base(versionPath(m.root, service.ID, version.ID))] = true
		}
	}
	dir := filepath.Join(projectDir(m.root, service.ID), "versions")
	if err := checkPlainDir(dir); err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if recorded[name] || (!ValidID(strings.TrimSuffix(name, ".exe")) && !strings.HasPrefix(name, ".upload-")) {
			continue
		}
		if entry.Type().IsRegular() {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				logutil.Error("清理服务 %s 的版本文件失败: %v", service.ID, err)
			}
		}
	}
}

func atomicFile(path string, body []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if _, err := f.Write(body); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return replaceFile(f.Name(), path)
}

func ensurePlainDir(path string, mode os.FileMode) error {
	if err := os.Mkdir(path, mode); err != nil && !os.IsExist(err) {
		return err
	}
	return checkPlainDir(path)
}

func checkPlainDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("服务目录必须是普通目录: %s", path)
	}
	return nil
}
