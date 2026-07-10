package fileutil

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/platformutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/djherbis/times"
	"github.com/saintfish/chardet"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// textDetector 复用的编码检测器，避免每次创建
var textDetector = chardet.NewTextDetector()

// ======================== 删除与目录操作 ========================

// Delete 删除文件或目录（递归删除目录）。
func Delete(fileName string) error {
	info, err := os.Stat(fileName)
	if err != nil {
		return fmt.Errorf("file not exists: %s", fileName)
	}
	if info.IsDir() {
		return os.RemoveAll(fileName)
	}
	return os.Remove(fileName)
}

// InitFolderPath 递归创建目录（类似 mkdir -p）。
func InitFolderPath(folderName string) error {
	if folderName == "" {
		return nil
	}
	return os.MkdirAll(folderName, os.ModePerm)
}

// ======================== 文件复制与合并 ========================

// UploadFile 将字节数组写入文件（用于上传二进制文件，不做编码转换）。
func UploadFile(data []byte, filePath string) error {
	return os.WriteFile(filePath, data, 0644)
}

// CopyFile 复制文件（目标文件已存在时直接覆盖，避免 TOCTOU 竞态）。
func CopyFile(sourceFilePath, targetFilePath string) error {
	srcFile, err := os.Open(sourceFilePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	// os.Create 会截断已存在的文件，避免 Stat+Remove 之间的竞态窗口
	dstFile, err := os.Create(targetFilePath)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

// CopyFolder 递归复制整个目录。
func CopyFolder(sourceFolderPath, targetFolderPath string) error {
	if err := os.MkdirAll(targetFolderPath, os.ModePerm); err != nil {
		return err
	}
	return filepath.Walk(sourceFolderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(sourceFolderPath, path)
		targetPath := filepath.Join(targetFolderPath, relPath)
		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}
		return CopyFile(path, targetPath)
	})
}

// MergeFiles 将多个文件按顺序合并为一个文件。仅当目标文件不存在时才执行合并。
func MergeFiles(fileList []string, mergeFilePath string) error {
	if _, err := os.Stat(mergeFilePath); err == nil {
		return nil // 目标文件已存在，跳过
	}

	dstFile, err := os.Create(mergeFilePath)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	buf := make([]byte, 5*1024*1024) // 5 MB 缓存
	for _, fp := range fileList {
		srcFile, err := os.Open(fp)
		if err != nil {
			return err
		}
		// 注意：defer 会累积，因此手动关闭
		for {
			n, readErr := srcFile.Read(buf)
			if n > 0 {
				if _, writeErr := dstFile.Write(buf[:n]); writeErr != nil {
					srcFile.Close()
					return writeErr
				}
			}
			if readErr != nil {
				if readErr != io.EOF {
					srcFile.Close()
					return readErr
				}
				break
			}
		}
		srcFile.Close()
	}
	return dstFile.Sync()
}

// ======================== 统一文件读取 API ========================

// ReadFileContentManage 自动检测编码并读取文件内容（保留系统换行符）。
// 这是推荐的通用文件读取方法。
func ReadFileContentManage(fileName string) (string, error) {
	encoding := DetectEncoding(fileName)

	if isGBKEncoding(encoding) {
		content, err := readGBKKeepLine(fileName)
		if err == nil {
			return content, nil
		}
		// GBK 读取失败，回退到 UTF-8
		logutil.Error("ReadFileContentManage GBK failed, falling back to UTF-8: %v", err)
	}
	return readUTF8KeepLine(fileName)
}

// ReadFileWithEncoding 用指定编码读取文件原始内容（不修改换行符）。
// encoding 参数如 "UTF-8"、"GBK"。不区分大小写，GB 前缀即可匹配 GBK/GB18030/GB2312。
func ReadFileWithEncoding(fileName, encoding string) (string, error) {
	data, err := os.ReadFile(fileName)
	if err != nil {
		logutil.Error("ReadFileWithEncoding error: %v", err)
		return "", err
	}
	if isGBKEncoding(encoding) {
		return decodeGBK(data)
	}
	return string(data), nil
}

// ReadFileWithEncodingKeepLine 用指定编码读取文件，每行保留系统换行符。
func ReadFileWithEncodingKeepLine(fileName, encoding string) (string, error) {
	if isGBKEncoding(encoding) {
		return readGBKKeepLine(fileName)
	}
	return readUTF8KeepLine(fileName)
}

// ReadLastLines 读取文件最后 n 行，返回字符串每行以 "</br>" 结尾。
// 注意：此函数按原始字节匹配换行符，不做编码转换，文件应确保是 UTF-8 编码。
func ReadLastLines(path string, numLastLineToRead int) (string, error) {
	lines, err := readLastLinesReverse(path, numLastLineToRead)
	if err != nil {
		logutil.Error("ReadLastLines error: %v", err)
		return "", err
	}
	// 逆序结果转正序
	reversed := make([]string, len(lines))
	for i, j := 0, len(lines)-1; i < len(lines); i, j = i+1, j-1 {
		reversed[i] = lines[j]
	}
	var builder strings.Builder
	for _, line := range reversed {
		builder.WriteString(line + "</br>")
	}
	return builder.String(), nil
}

// ======================== 统一文件写入 API ========================

// WriteFileManage 智能编码写入文件（覆盖模式）。
// 若文件已存在，检测其编码并保持一致；若为新文件，使用平台默认编码（Windows→GBK, 其他→UTF-8）。
func WriteFileManage(fileName, content string) error {
	encoding := "UTF-8"
	if _, err := os.Stat(fileName); err == nil {
		// 文件已存在，检测并保持原编码
		encoding = DetectEncoding(fileName)
	} else if platformutil.GetDepolyPlatform() == platformutil.Windows {
		// 新文件使用平台默认编码
		encoding = "GBK"
	}

	if isGBKEncoding(encoding) {
		encoded, err := encodeToGBK(content)
		if err != nil {
			logutil.Error("WriteFileManage encode error: %v", err)
			return err
		}
		return os.WriteFile(fileName, encoded, 0644)
	}
	return os.WriteFile(fileName, []byte(content), 0644)
}

// WriteFileManageWithEncoding 指定编码写入文件（覆盖模式）。
// encoding 参数直接决定文件编码，不检测已有文件编码也不依赖平台默认值。
func WriteFileManageWithEncoding(fileName, content, encoding string) error {
	if isGBKEncoding(encoding) {
		encoded, err := encodeToGBK(content)
		if err != nil {
			logutil.Error("WriteFileManageWithEncoding encode error: %v", err)
			return err
		}
		return os.WriteFile(fileName, encoded, 0644)
	}
	return os.WriteFile(fileName, []byte(content), 0644)
}

// ======================== 编码检测 ========================

// DetectEncoding 检测文件编码（仅读取前 4096 字节），返回编码名称，如 "UTF-8"、"GBK" 等。
// 若检测失败或无法判断，根据平台回退（Windows→GBK, 其他→UTF-8）。
func DetectEncoding(filePath string) string {
	f, err := os.Open(filePath)
	if err != nil {
		logutil.Error("DetectEncoding open error: %v", err)
		return fallbackEncoding()
	}
	defer f.Close()

	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	if n == 0 {
		return fallbackEncoding()
	}
	data := buf[:n]

	result, err := textDetector.DetectBest(data)
	if err != nil {
		logutil.Error("DetectEncoding detect error: %v", err)
		return fallbackEncoding()
	}
	return result.Charset
}

// ======================== 文件元数据 ========================

// GetCreationTime 获取文件创建时间，格式 yyyy-MM-dd HH:mm:ss。
func GetCreationTime(filePath string) (string, error) {
	t, err := times.Stat(filePath)
	if err != nil {
		return "", err
	}
	if t.HasBirthTime() {
		return t.BirthTime().Format("2006-01-02 15:04:05"), nil
	}
	// 系统不支持创建时间时回退到修改时间
	return t.ModTime().Format("2006-01-02 15:04:05"), nil
}

// GetLastModifyTime 获取文件最后修改时间，格式 yyyy-MM-dd HH:mm:ss。
func GetLastModifyTime(filePath string) (string, error) {
	t, err := times.Stat(filePath)
	if err != nil {
		return "", err
	}
	return t.ModTime().Format("2006-01-02 15:04:05"), nil
}

// GetTotalSize 递归计算文件或目录的总大小（字节）。
func GetTotalSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return getTotalSizeRecursive(path, info)
}

// ======================== 文件锁检测 ========================

// CheckFileInUse 检测文件是否被其他进程占用（平台相关实现见 fileutil_windows.go / fileutil_unix.go）。
func CheckFileInUse(filePath string) bool {
	return checkFileInUsePlatform(filePath)
}

// ======================== 文件属性 ========================

// IsHidden 判断文件是否为隐藏文件。
// 跨平台实现：. 开头的文件视为隐藏（Unix/Linux/Mac），同时排除 . 和 ..。
func IsHidden(info os.FileInfo) bool {
	name := info.Name()
	if name == "." || name == ".." {
		return true
	}
	return strings.HasPrefix(name, ".")
}

// IsDirFile 判断 os.FileInfo 是否为目录。
func IsDirFile(info os.FileInfo) bool {
	return info.IsDir()
}

// ======================== 内部辅助函数 ========================

// readUTF8KeepLine 以 UTF-8 读取文件，每行末尾保留系统换行符。
func readUTF8KeepLine(fileName string) (string, error) {
	f, err := os.Open(fileName)
	if err != nil {
		logutil.Error("readUTF8KeepLine error: %v", err)
		return "", err
	}
	defer f.Close()

	var builder strings.Builder
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		builder.WriteString(scanner.Text() + lineSeparator())
	}
	if err := scanner.Err(); err != nil {
		logutil.Error("readUTF8KeepLine scan error: %v", err)
		return "", err
	}
	return builder.String(), nil
}

// readGBKKeepLine 以 GBK 读取文件，每行末尾保留系统换行符。
func readGBKKeepLine(fileName string) (string, error) {
	data, err := os.ReadFile(fileName)
	if err != nil {
		logutil.Error("readGBKKeepLine error: %v", err)
		return "", err
	}
	decoded, err := decodeGBK(data)
	if err != nil {
		return "", err
	}
	lines := strings.Split(decoded, "\n")
	sep := lineSeparator()
	for i, line := range lines {
		lines[i] = line + sep
	}
	return strings.Join(lines, ""), nil
}

// decodeGBK 将 GBK 编码的字节切片解码为 UTF-8 字符串。
func decodeGBK(data []byte) (string, error) {
	reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
	decoded, err := io.ReadAll(reader)
	if err != nil {
		logutil.Error("decodeGBK error: %v", err)
		return "", err
	}
	return string(decoded), nil
}

// encodeToGBK 将 UTF‑8 字符串转换为 GBK 编码的字节切片。
// 注意：GBK 无法表示的字符会被替换为 '?'，建议调用方确认内容不含 GBK 字符集以外的符号。
func encodeToGBK(s string) ([]byte, error) {
	var buf bytes.Buffer
	writer := transform.NewWriter(&buf, simplifiedchinese.GBK.NewEncoder())
	_, err := writer.Write([]byte(s))
	if err != nil {
		return nil, err
	}
	err = writer.Close()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// isGBKEncoding 判断编码名称是否属于 GBK 系列。
func isGBKEncoding(encoding string) bool {
	upper := strings.ToUpper(encoding)
	return strings.Contains(upper, "GB") || strings.Contains(upper, "GBK") ||
		strings.Contains(upper, "GB18030") || strings.Contains(upper, "GB2312")
}

// fallbackEncoding 返回平台默认编码。
func fallbackEncoding() string {
	if platformutil.GetDepolyPlatform() == platformutil.Windows {
		return "GBK"
	}
	return "UTF-8"
}

// lineSeparator 返回当前操作系统的默认行分隔符。
func lineSeparator() string {
	if platformutil.GetDepolyPlatform() == platformutil.Windows {
		return "\r\n"
	}
	return "\n"
}

func getTotalSizeRecursive(path string, info os.FileInfo) (int64, error) {
	if !info.IsDir() {
		return info.Size(), nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, entry := range entries {
		entryInfo, err := entry.Info()
		if err != nil {
			continue
		}
		subPath := filepath.Join(path, entry.Name())
		size, err := getTotalSizeRecursive(subPath, entryInfo)
		if err != nil {
			continue
		}
		total += size
	}
	return total, nil
}

// readLastLinesReverse 从文件末尾逆序读取最多 n 行，返回的 slice 按从末尾开始的顺序排列。
func readLastLinesReverse(filePath string, n int) ([]string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}
	fileSize := stat.Size()
	if fileSize == 0 {
		return []string{}, nil
	}

	buf := make([]byte, 4096)
	var lines []string
	pos := fileSize
	leftover := []byte{}
	for pos > 0 && len(lines) < n {
		readSize := int64(len(buf))
		if pos < readSize {
			readSize = pos
		}
		pos -= readSize
		_, err := f.ReadAt(buf[:readSize], pos)
		if err != nil {
			return nil, err
		}
		chunk := append(buf[:readSize], leftover...)
		parts := splitLines(chunk)
		// 最后一部分是不完整的行，留到下一次循环
		if len(parts) > 1 {
			for i := len(parts) - 2; i >= 0 && len(lines) < n; i-- {
				lines = append(lines, string(parts[i]))
			}
		}
		leftover = parts[len(parts)-1]
	}
	if len(leftover) > 0 && len(lines) < n {
		lines = append(lines, string(leftover))
	}
	if len(lines) > n {
		lines = lines[:n]
	}
	return lines, nil
}

// splitLines 将字节切片按行拆分（支持 \n 和 \r\n），保留所有行（最后一行可能不完整）。
func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			end := i
			if end > start && data[end-1] == '\r' {
				end--
			}
			lines = append(lines, data[start:end])
			start = i + 1
		}
	}
	lines = append(lines, data[start:]) // 剩余部分（可能为空或最后不完整行）
	return lines
}
