package jreinstall

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const installRoot = "run/components/jre"

const (
	RuntimeEmbedded17 = "embedded-17"
	RuntimeEmbedded8  = "embedded-8"
	RuntimeCustom     = "custom"
)

// Install extracts the two bundled JREs for supported x64 release builds.
// Linux arm64 deliberately has no bundled runtime and remains usable with an
// external Java installation.
func Install() (string, error) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		return "当前平台不包含内置 JRE；部署 Java 应用时请填写自定义 Java 路径或配置 JAVA_HOME。", nil
	}
	var messages []string
	for _, version := range []string{"8", "17"} {
		if err := installVersion(version); err != nil {
			return strings.Join(messages, "\n"), err
		}
		messages = append(messages, "内置 JRE "+version+" 已就绪: "+Home(version))
	}
	return strings.Join(messages, "\n"), nil
}

// Home returns the absolute install home for an embedded JRE version.
func Home(version string) string {
	path := filepath.Join(installRoot, version)
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

func javaName() string {
	if runtime.GOOS == "windows" {
		return "java.exe"
	}
	return "java"
}

func javaAt(home string) string { return filepath.Join(home, "bin", javaName()) }

func installVersion(version string) error {
	destination := Home(version)
	marker := filepath.Join(destination, ".jarmaster-version")
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) == version && validJava(destination) == nil {
		return nil
	}

	extension := ".tar.gz"
	if runtime.GOOS == "windows" {
		extension = ".zip"
	}
	archive := filepath.Join("run", "resources", "jre", "jre-"+version+extension)
	if _, err := os.Stat(archive); err != nil {
		return fmt.Errorf("内置 JRE %s 安装包不存在: %s", version, archive)
	}
	temporary := destination + ".extracting"
	if err := os.RemoveAll(temporary); err != nil {
		return err
	}
	if err := os.MkdirAll(temporary, 0755); err != nil {
		return err
	}
	var err error
	if extension == ".zip" {
		err = extractZIP(archive, temporary)
	} else {
		err = extractTarGZ(archive, temporary)
	}
	if err != nil {
		_ = os.RemoveAll(temporary)
		return fmt.Errorf("解压内置 JRE %s 失败: %w", version, err)
	}
	root, err := archiveRoot(temporary)
	if err == nil {
		err = validJava(root)
	}
	if err != nil {
		_ = os.RemoveAll(temporary)
		return fmt.Errorf("内置 JRE %s 校验失败: %w", version, err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(javaAt(root), 0755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".jarmaster-version"), []byte(version+"\n"), 0644); err != nil {
		return err
	}
	if err := os.RemoveAll(destination); err != nil {
		return err
	}
	if err := os.Rename(root, destination); err != nil {
		return err
	}
	return nil
}

func archiveRoot(temporary string) (string, error) {
	entries, err := os.ReadDir(temporary)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return "", errors.New("安装包必须包含唯一的 JRE 根目录")
	}
	return filepath.Join(temporary, entries[0].Name()), nil
}

func validJava(home string) error {
	info, err := os.Stat(javaAt(home))
	if err != nil || info.IsDir() {
		return fmt.Errorf("未找到 Java 可执行文件 %s", javaAt(home))
	}
	return nil
}

// ResolveJava returns the absolute Java executable used by a project.
// A populated custom home always overrides the selected embedded runtime for
// backward compatibility with existing projects.
func ResolveJava(javaRuntime, javaHome string) (string, error) {
	javaHome = strings.TrimSpace(javaHome)
	if javaHome != "" {
		return resolveCustom(javaHome)
	}
	if javaRuntime == "" {
		javaRuntime = RuntimeEmbedded17
	}
	if javaRuntime == RuntimeCustom {
		return "", errors.New("已选择自定义 Java 路径，请填写 Java 运行时目录")
	}
	version := ""
	switch javaRuntime {
	case RuntimeEmbedded17:
		version = "17"
	case RuntimeEmbedded8:
		version = "8"
	default:
		return "", fmt.Errorf("未知 Java 运行时: %s", javaRuntime)
	}
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		if systemHome := strings.TrimSpace(os.Getenv("JAVA_HOME")); systemHome != "" {
			return resolveCustom(systemHome)
		}
		return "", errors.New("当前平台未内置 JRE；请填写自定义 Java 路径或配置 JAVA_HOME")
	}
	path := javaAt(Home(version))
	if err := validJava(Home(version)); err != nil {
		return "", fmt.Errorf("内置 JRE %s 尚未安装，请先执行 jarmaster init: %w", version, err)
	}
	return path, nil
}

func resolveCustom(home string) (string, error) {
	if filepath.Base(home) == javaName() {
		if info, err := os.Stat(home); err == nil && !info.IsDir() {
			return filepath.Abs(home)
		}
	}
	path := javaAt(home)
	if err := validJava(home); err != nil {
		return "", fmt.Errorf("自定义 Java 路径无效: %w", err)
	}
	return filepath.Abs(path)
}

func extractZIP(archive, destination string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		path, err := safeArchivePath(destination, file.Name)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, file.Mode())
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr := dst.Close()
		src.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func extractTarGZ(archive, destination string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		path, err := safeArchivePath(destination, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, os.FileMode(header.Mode)); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			dst, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(header.Mode))
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(dst, reader)
			closeErr := dst.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			linkTarget, err := safeSymlinkTarget(destination, path, header.Linkname)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			if err := os.Symlink(linkTarget, path); err != nil {
				return err
			}
		}
	}
}

func safeSymlinkTarget(destination, path, target string) (string, error) {
	if filepath.IsAbs(target) {
		return "", fmt.Errorf("非法绝对符号链接: %s", target)
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(path), target))
	if rel, err := filepath.Rel(destination, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法符号链接: %s", target)
	}
	return target, nil
}

func safeArchivePath(destination, name string) (string, error) {
	path := filepath.Join(destination, filepath.FromSlash(name))
	rel, err := filepath.Rel(destination, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法压缩包路径: %s", name)
	}
	return path, nil
}
