//go:build windows

package postgresbackuputil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
)

func automaticRestoreCapability(target dbutil.Target) RestoreCapability {
	cfg := configutil.GetPostgresConfig()
	capability := RestoreCapability{
		ServiceName: strings.TrimSpace(cfg.ServiceName),
		DataPath:    strings.TrimSpace(cfg.DataPath),
	}
	if !IsLocalTarget(target) {
		capability.Reason = "目标 PostgreSQL 不是本机回环地址"
		return capability
	}
	if capability.ServiceName == "" {
		capability.Reason = "未配置 PostgreSQL Windows 服务名"
		return capability
	}
	if strings.ContainsAny(capability.ServiceName, "/\\\r\n\x00") {
		capability.Reason = "PostgreSQL Windows 服务名包含非法字符"
		return capability
	}
	if !filepath.IsAbs(capability.DataPath) {
		capability.Reason = "未配置 PostgreSQL Windows 绝对数据目录"
		return capability
	}
	info, err := os.Stat(capability.DataPath)
	if err != nil || !info.IsDir() {
		capability.Reason = "PostgreSQL 数据目录不存在或不可访问"
		return capability
	}
	if _, err := os.Stat(filepath.Join(capability.DataPath, "PG_VERSION")); err != nil {
		capability.Reason = "PostgreSQL 数据目录缺少 PG_VERSION"
		return capability
	}
	if !configutil.GetPostgresBackupConfig().StopServiceOnRestore {
		capability.Reason = "Windows 自动恢复必须启用恢复前停止服务"
		return capability
	}
	if !chrootdb.Postgres.ServiceActive() {
		capability.Reason = "配置的 PostgreSQL Windows 服务不存在或未运行"
		return capability
	}
	instance, err := dbutil.PostgreSQLInstanceInfo(target)
	if err != nil {
		capability.Reason = "无法读取 PostgreSQL 实例身份: " + err.Error()
		return capability
	}
	if !sameWindowsPath(capability.DataPath, instance.DataDirectory) {
		capability.Reason = fmt.Sprintf("服务连接的数据目录不匹配：配置为 %s，实例报告为 %s", capability.DataPath, instance.DataDirectory)
		return capability
	}
	if strings.TrimSpace(instance.Port) != strings.TrimSpace(target.Port) {
		capability.Reason = fmt.Sprintf("服务端口不匹配：配置连接端口为 %s，实例报告为 %s", target.Port, instance.Port)
		return capability
	}
	capability.Available = true
	return capability
}

func validateAutomaticRestoreSource(setRoot string, target dbutil.Target) error {
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return fmt.Errorf("读取 PostgreSQL 备份清单失败: %w", err)
	}
	if manifest.Platform != "windows" {
		return errors.New("该备份不是 Windows 本机 PostgreSQL 备份")
	}
	if IsRemoteSource(manifest.Source) {
		return errors.New("远程来源备份只能手工恢复")
	}
	if manifest.Source.Host != "" && !sameLocalSource(manifest.Source, target) {
		return errors.New("备份来源不是当前受控的本机 PostgreSQL 实例")
	}
	identifier, err := dbutil.PostgreSQLSystemIdentifier(target)
	if err != nil {
		return fmt.Errorf("读取当前 PostgreSQL system identifier 失败: %w", err)
	}
	if manifest.SystemIdentifier != "" && manifest.SystemIdentifier != identifier {
		return errors.New("备份与当前 PostgreSQL cluster 的 system identifier 不一致")
	}
	return nil
}

func sameWindowsPath(left, right string) bool {
	left = filepath.Clean(strings.TrimSpace(left))
	right = filepath.Clean(strings.TrimSpace(right))
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	if leftErr == nil {
		left = leftAbs
	}
	if rightErr == nil {
		right = rightAbs
	}
	return strings.EqualFold(strings.TrimRight(left, `\\/`), strings.TrimRight(right, `\\/`))
}

func sameLocalSource(source BackupSource, target dbutil.Target) bool {
	if !IsLocalTarget(target) || !IsLocalTarget(dbutil.Target{Host: source.Host}) {
		return false
	}
	return strings.TrimSpace(source.Port) == strings.TrimSpace(target.Port) &&
		normalizedTLSMode(source.TLSMode) == normalizedTLSMode(target.TLSMode)
}
