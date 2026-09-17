package ziputil

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// ProgressBean 压缩/解压进度信息，对应Java的 ProgressBean
type ProgressBean struct {
	Finished    bool    `json:"finished"`
	CurrentNum  int     `json:"currentNum"`
	CurrentSize float64 `json:"currentSize"`
	TotalSize   float64 `json:"totalSize"`
}

// 进度文件目录，对应Java的 templatefiles/
const progressDir = "run/tempfiles/zip/"

// getProgressFilePath 获取进度文件路径
func getProgressFilePath(guid string) string {
	return filepath.Join(progressDir, guid)
}

// initProgressDir 确保进度文件目录存在（对应Java new File("templatefiles").mkdirs()）
func initProgressDir() {
	if err := os.MkdirAll(progressDir, os.ModePerm); err != nil {
		logutil.Error("initProgressDir error: %v", err)
	}
}

// GetProgress 根据guid获取ZIP任务进度（从文件读取，对应Java NginxGetProgressSerlvet）
// 文件格式（对应Java ZipUtil.compress中的 FileUtil.writeFile 格式）：
//
//	{bytesProcessed}|{percentage}|{totalSize}|{currentNum}
//
// 示例: 12345.00|85|15000.00|3
func GetProgress(guid string) int {
	filePath := getProgressFilePath(guid)
	data, err := os.ReadFile(filePath)
	if err != nil {
		return 0
	}
	content := strings.TrimSpace(string(data))
	parts := strings.Split(content, "|")
	if len(parts) < 2 {
		return 0
	}
	percentage, err2 := strconv.Atoi(parts[1])
	if err2 != nil {
		logutil.Error("GetProgress parse error")
		return 0
	}
	return percentage

}

// writeProgressFile 将进度写入文件（对应Java ZipUtil.compress 中的 FileUtil.writeFile）
// 格式：bytesProcessed|percentage|totalSize|currentNum
// 示例：12345.00|85|15000.00|3
func writeProgressFile(guid string, pb *ProgressBean) {
	initProgressDir()
	percentage := int64(0)
	if pb.Finished {
		percentage = 100
	} else if pb.TotalSize > 0 {
		percentage = int64(pb.CurrentSize * 100 / pb.TotalSize)
		if percentage >= 100 {
			percentage = 99
		}
	}
	content := fmt.Sprintf("%.0f|%d|%.0f|%d",
		pb.CurrentSize,
		percentage,
		pb.TotalSize,
		pb.CurrentNum,
	)
	filePath := getProgressFilePath(guid)
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		logutil.Error("writeProgressFile error: %v, guid: %s", err, guid)
	}
}

// CleanupProgress 删除进度文件（任务完成后可由调用方按需清理）
func CleanupProgress(guid string) {
	filePath := getProgressFilePath(guid)
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		logutil.Error("CleanupProgress error: %v, guid: %s", err, guid)
	}
}

// ========== 压缩 ==========

// AsyncZip 异步压缩文件/目录（对应Java ZipUtil.compress）
func AsyncZip(sourcePath, destZipPath, guid string) {
	AsyncZipWithFinalizer(sourcePath, destZipPath, guid, nil)
}

// AsyncZipWithFinalizer runs finalizer after the archive has been written and
// before progress reaches 100. It is used when a caller must finish an
// operation such as applying permissions before publishing completion.
func AsyncZipWithFinalizer(sourcePath, destZipPath, guid string, finalizer func() error) {
	go func() {
		pb := &ProgressBean{}

		totalSize, _ := fileutil.GetTotalSize(sourcePath)
		pb.TotalSize = float64(totalSize)
		writeProgressFile(guid, pb)

		err := doZip(sourcePath, destZipPath, guid, pb)
		if err == nil && finalizer != nil {
			err = finalizer()
		}
		if err != nil {
			logutil.Error("AsyncZip error: %v, sourcePath: %s", err, sourcePath)
		}

		pb.Finished = true
		writeProgressFile(guid, pb)
	}()
}

// doZip 执行压缩
func doZip(sourcePath, destZipPath, guid string, pb *ProgressBean) error {
	destDir := filepath.Dir(destZipPath)
	if err := os.MkdirAll(destDir, os.ModePerm); err != nil {
		return err
	}

	zipFile, err := os.Create(destZipPath)
	if err != nil {
		return err
	}
	defer zipFile.Close()

	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	baseDir := filepath.Dir(sourcePath)

	return filepath.Walk(sourcePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if fileutil.IsHidden(info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, _ := filepath.Rel(baseDir, path)
		relPath = filepath.ToSlash(relPath)

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relPath
		header.Method = zip.Deflate

		if info.IsDir() {
			header.Name += "/"
			_, err := zipWriter.CreateHeader(header)
			return err
		}

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		written, err := io.Copy(writer, file)
		if err != nil {
			return err
		}

		pb.CurrentNum++
		pb.CurrentSize += float64(written)
		writeProgressFile(guid, pb)

		return nil
	})
}

// ========== 解压 ==========

// AsyncUnzip 异步解压ZIP文件（对应Java ZipUtil.decompress）
func AsyncUnzip(zipPath, destPath, guid string) {
	AsyncUnzipWithFinalizer(zipPath, destPath, guid, nil)
}

// AsyncUnzipWithFinalizer runs finalizer after extraction and before progress
// reaches 100.
func AsyncUnzipWithFinalizer(zipPath, destPath, guid string, finalizer func() error) {
	go func() {
		pb := &ProgressBean{}
		writeProgressFile(guid, pb)

		err := doUnzip(zipPath, destPath, guid, pb)
		if err == nil && finalizer != nil {
			err = finalizer()
		}
		if err != nil {
			logutil.Error("AsyncUnzip error: %v, zipPath: %s", err, zipPath)
		}

		pb.Finished = true
		writeProgressFile(guid, pb)
	}()
}

// Unzip 同步解压ZIP文件（用于上传后自动解压场景）
func Unzip(zipPath, destPath string) error {
	return doUnzip(zipPath, destPath, "", nil)
}

// fixZipFileName 修复ZIP文件中的中文乱码文件名
// ZIP规范中非UTF-8标志位未设置时，文件名可能是GBK编码（常见于中文Windows环境），
// 需要手动检测并转换为UTF-8。对应Java中 FileEncodeUtil.getEncode + ZipFile(charset) 的逻辑。
func fixZipFileName(name string) string {
	if utf8.ValidString(name) {
		return name
	}
	b := []byte(name)
	reader := transform.NewReader(bytes.NewReader(b), simplifiedchinese.GBK.NewDecoder())
	decoded, err := io.ReadAll(reader)
	if err == nil && utf8.Valid(decoded) {
		return string(decoded)
	}
	return name
}

// doUnzip 执行解压
func doUnzip(zipPath, destPath, guid string, pb *ProgressBean) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if err := os.MkdirAll(destPath, os.ModePerm); err != nil {
		return err
	}

	// 预计算解压任务的总大小（用于进度百分比）
	if pb != nil {
		var totalSize uint64
		for _, f := range reader.File {
			if !f.FileInfo().IsDir() {
				totalSize += f.UncompressedSize64
			}
		}
		pb.TotalSize = float64(totalSize)
		writeProgressFile(guid, pb)
	}

	for _, file := range reader.File {
		correctedName := fixZipFileName(file.Name)

		if strings.HasPrefix(filepath.Base(correctedName), ".") {
			continue
		}

		targetPath := filepath.Join(destPath, filepath.FromSlash(correctedName))

		if !strings.HasPrefix(filepath.Clean(targetPath), filepath.Clean(destPath)+string(os.PathSeparator)) {
			continue
		}

		if file.FileInfo().IsDir() {
			os.MkdirAll(targetPath, os.ModePerm)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), os.ModePerm); err != nil {
			return err
		}

		outFile, err := os.Create(targetPath)
		if err != nil {
			return err
		}

		rc, err := file.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		written, err := io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return err
		}

		if pb != nil {
			pb.CurrentNum++
			pb.CurrentSize += float64(written)
			writeProgressFile(guid, pb)
		}
	}

	return nil
}
