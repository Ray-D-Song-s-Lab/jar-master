package common

import (
	"crypto/md5"
	"encoding/hex"
	"jarmanage-go/db/command"
	dbgroup "jarmanage-go/db/group"
	"jarmanage-go/util/configutil"
	convertutil "jarmanage-go/util/converutil"
	"jarmanage-go/util/enviromentutil"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/stringutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileInfo 文件信息，对应Java的 FileInfo model
type FileInfo struct {
	FileName       string `json:"fileName"`
	FileID         string `json:"fileID"`
	CreateDate     string `json:"createDate"`
	LastModifyDate string `json:"lastModifyDate"`
}

// GetString 从参数map中安全获取字符串值
func GetString(paramMap map[string]any, key string) string {
	return convertutil.Convert2String(paramMap[key])
}

// IsFile 判断路径是否是文件（不是目录）
func IsFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// GetFileInfo 从 os.FileInfo + 路径获取文件信息 map
func GetFileInfo(info os.FileInfo, dirPath string) map[string]any {
	fullPath := filepath.Join(dirPath, info.Name())
	fileID := ""
	hash := md5.Sum([]byte(info.Name()))
	fileID = hex.EncodeToString(hash[:])
	createTime, _ := fileutil.GetCreationTime(fullPath)
	modTime, _ := fileutil.GetLastModifyTime(fullPath)
	return map[string]any{
		"fileName":       info.Name(),
		"fileID":         fileID,
		"checkDir":       info.IsDir(),
		"isHidden":       IsHidden(info),
		"createDate":     createTime,
		"lastModifyDate": modTime,
		"fileSize":       info.Size(),
	}
}

// BuildFileInfoList 遍历目录返回文件信息列表
func BuildFileInfoList(dirPath string) []map[string]any {
	fileList := make([]map[string]any, 0)
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return fileList
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		// 过滤隐藏文件/文件夹，对应Java中 !f.isHidden() 的逻辑
		if IsHidden(info) {
			continue
		}
		fileList = append(fileList, GetFileInfo(info, dirPath))
	}
	// 按目录优先、名称排序
	sort.Slice(fileList, func(i, j int) bool {
		iDir := fileList[i]["checkDir"].(bool)
		jDir := fileList[j]["checkDir"].(bool)
		if iDir != jDir {
			return iDir // 目录在前
		}
		return fileList[i]["fileName"].(string) < fileList[j]["fileName"].(string)
	})
	return fileList
}

// ResolveGroupNames 根据 groupGuid（以|分隔）解析出 groupName，对应Java的 GroupDB.selectOne + 拼接逻辑
func ResolveGroupNames(groupGuid string) string {
	if stringutil.IsEmpty(groupGuid) {
		return ""
	}
	groupGuidList := strings.Split(groupGuid, "|")
	var groupNames []string
	for _, gid := range groupGuidList {
		if gid == "" {
			continue
		}
		g, err := dbgroup.SelectOne(gid)
		if err == nil && g != nil {
			groupNames = append(groupNames, g.GroupName)
		}
	}
	return strings.Join(groupNames, "|")
}

// GetConfigFileList 获取项目配置文件列表，对应Java的 ProjectBizloigc.getConfigFileList
func GetConfigFileList(jarPackagePath, depolyType, serviceName string) []FileInfo {
	var configFileInfoList []FileInfo = []FileInfo{}
	fileExtStr := configutil.GetConfigValue("configFileExt")
	fileExtList := strings.Split(fileExtStr, ",")

	var filePath string
	if stringutil.IsEmpty(depolyType) {
		filePath = jarPackagePath
	} else {
		filePath = filepath.Join(jarPackagePath, "webapps")
	}

	entries, err := os.ReadDir(filePath)
	if err != nil {
		return configFileInfoList
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		// 检查文件扩展名是否匹配
		matched := false
		for _, ext := range fileExtList {
			if strings.HasSuffix(entry.Name(), ext) {
				matched = true
				break
			}
		}
		// 跳过以 serviceName 开头的文件
		if matched && !strings.HasPrefix(entry.Name(), serviceName) {
			fileID := ""
			hash := md5.Sum([]byte(entry.Name()))
			fileID = hex.EncodeToString(hash[:])
			createTime, _ := fileutil.GetCreationTime(filepath.Join(filePath, entry.Name()))
			modTime, _ := fileutil.GetLastModifyTime(filepath.Join(filePath, entry.Name()))
			configFileInfoList = append(configFileInfoList, FileInfo{
				FileName:       entry.Name(),
				FileID:         fileID,
				CreateDate:     createTime,
				LastModifyDate: modTime,
			})
		}
	}
	return configFileInfoList
}

// GetCommandList 获取项目的命令列表，对应Java的 ProjectBizloigc.getCommondList
func GetCommandList(projectID string) []command.Command {
	list, err := command.SelectList("projectID = '" + projectID + "'")
	if err != nil {
		return nil
	}
	return list
}

// IsHidden 判断文件是否为隐藏文件
// 跨平台实现：. 开头的文件视为隐藏（Unix/Linux/Mac），同时排除 . 和 ..
func IsHidden(info os.FileInfo) bool {
	name := info.Name()
	// 排除 . 和 ..
	if name == "." || name == ".." {
		return true
	}
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows {
		// Windows: 使用 . 前缀检查（大多数隐藏配置文件）
		return strings.HasPrefix(name, ".")
	}
	// Unix/Linux/Mac: 以 . 开头的文件/目录
	return strings.HasPrefix(name, ".")
}

// IsDirFile 判断 os.FileInfo 是否为目录
func IsDirFile(info os.FileInfo) bool {
	return info.IsDir()
}
