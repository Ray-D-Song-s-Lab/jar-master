package resourceutil

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/logutil"
)

// InitResource 初始化运行时资源到 run/ 目录。
// - GoLand 开发环境：磁盘上存在 resources/ web/dist/，从磁盘拷贝（开发者可实时编辑）
// - 生产环境（打包后）：磁盘上无源目录，从二进制内嵌资源解压（每次全新覆盖）
func InitResource(resourcesFS embed.FS, embeddedResourcesRoot string, webappFS embed.FS) {
	// resources
	if dirExists("resources") {
		if err := fileutil.CopyFolder("resources", "run/resources"); err != nil {
			logutil.Error("CopyFolder resources → run/resources failed: %v", err)
		} else {
			logutil.Info("CopyFolder resources → run/resources success (dev mode)")
		}
	} else {
		extractEmbeddedDir(resourcesFS, embeddedResourcesRoot, "run/resources", true, true)
	}

	// React 前端（web/dist → run/webapp）
	const webDistSrc = "web/dist"
	const webappDst = "run/webapp"
	if dirExists(webDistSrc) {
		if err := fileutil.CopyFolder(webDistSrc, webappDst); err != nil {
			logutil.Error("CopyFolder %s → %s failed: %v", webDistSrc, webappDst, err)
		} else {
			logutil.Info("CopyFolder %s → %s success (dev mode)", webDistSrc, webappDst)
		}
	} else {
		extractEmbeddedDir(webappFS, webDistSrc, webappDst, false, true)
	}
	ensureStaticDeployDir(webappDst)
}

// RefreshRuntimeResources copies missing embedded resource files into
// run/resources without deleting files that are already in use.
func RefreshRuntimeResources(resourcesFS embed.FS, embeddedResourcesRoot string) {
	extractEmbeddedDir(resourcesFS, embeddedResourcesRoot, "run/resources", true, false)
}

// ensureStaticDeployDir 保证静态部署目录存在（用户上传的独立站点）。
func ensureStaticDeployDir(webappRoot string) {
	staticDir := filepath.Join(webappRoot, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		logutil.Error("Failed to create static deploy dir %s: %v", staticDir, err)
	}
}

// dirExists 判断目录是否存在。
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// extractEmbeddedDir unpacks embed.FS srcRoot into dstRoot.
// When clean is true it first RemoveAll's the destination. Individual write
// failures are logged and skipped so a locked Windows file cannot abort the
// rest of the extract.
func extractEmbeddedDir(efs fs.FS, srcRoot, dstRoot string, preserveCustomYml, clean bool) {
	// 保存用户修改的 application-custom.yml
	var customYmlData []byte
	if preserveCustomYml {
		customYmlPath := filepath.Join(dstRoot, "application-custom.yml")
		if data, err := os.ReadFile(customYmlPath); err == nil {
			customYmlData = data
			logutil.Info("Preserving user-modified application-custom.yml")
		}
	}

	if clean {
		if err := os.RemoveAll(dstRoot); err != nil {
			logutil.Error("Failed to clean %s: %v", dstRoot, err)
		}
	}

	var writeErr error
	err := fs.WalkDir(efs, srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// 去掉 srcRoot 前缀得到相对路径
		relPath := strings.TrimPrefix(path, srcRoot)
		relPath = strings.TrimPrefix(relPath, "/")

		// 根目录本身（即 srcRoot 目录，如 "resources"）
		if relPath == "" {
			return os.MkdirAll(dstRoot, 0755)
		}

		// 如果用户版本已被保留，跳过嵌入模板中的 application-custom.yml
		if len(customYmlData) > 0 && relPath == "application-custom.yml" {
			return nil
		}

		targetPath := filepath.Join(dstRoot, relPath)

		if d.IsDir() {
			return os.MkdirAll(targetPath, 0755)
		}

		if strings.HasSuffix(relPath, ".zip") || strings.HasSuffix(relPath, ".tar.gz") {
			logutil.Info("extract %s", relPath)
		}

		data, err := fs.ReadFile(efs, path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if (relPath == "application.yml" || relPath == "application-custom.yml") && installlayout.Root() != "" {
			mode = 0600
		}
		if err := os.WriteFile(targetPath, data, mode); err != nil {
			logutil.Error("Failed to extract %s: %v", targetPath, err)
			if writeErr == nil {
				writeErr = err
			}
			return nil
		}
		return nil
	})
	if err == nil {
		err = writeErr
	}

	// 还原用户修改的 application-custom.yml
	if len(customYmlData) > 0 {
		customYmlPath := filepath.Join(dstRoot, "application-custom.yml")
		mode := os.FileMode(0644)
		if installlayout.Root() != "" {
			mode = 0600
		}
		if err := os.WriteFile(customYmlPath, customYmlData, mode); err != nil {
			logutil.Error("Failed to restore application-custom.yml: %v", err)
		} else {
			logutil.Info("Restored user-modified application-custom.yml")
		}
	}

	if err != nil {
		logutil.Error("extractEmbeddedDir %s → %s failed: %v", srcRoot, dstRoot, err)
	} else {
		logutil.Info("extractEmbeddedDir %s → %s success", srcRoot, dstRoot)
	}
}

func GetStaticRootPath() string {
	absPath, err := filepath.Abs("run/webapp/static")
	if err != nil {
		return ""
	}
	return absPath
}
