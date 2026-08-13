package enviromentutil

import (
	"fmt"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/platformutil"
)

// 平台常量 —— 从 platformutil 重新导出，保持向后兼容
const (
	UnDefined      = platformutil.UnDefined
	Windows        = platformutil.Windows
	LinuxRedHat    = platformutil.LinuxRedHat
	LinuxCentOS    = platformutil.LinuxCentOS
	LinuxOpenEuler = platformutil.LinuxOpenEuler
	LinuxEuler     = platformutil.LinuxEuler
	LinuxFedora    = platformutil.LinuxFedora
	LinuxKylin     = platformutil.LinuxKylin
	LinuxUOS       = platformutil.LinuxUOS
	LinuxAnolis    = platformutil.LinuxAnolis
	LinuxUbuntu    = platformutil.LinuxUbuntu
	LinuxDebian    = platformutil.LinuxDebian
	LinuxArch      = platformutil.LinuxArch
)

var (
	// 替换 UnSupportSystemException
	ErrUnsupportedSystem = fmt.Errorf("unsupported operating system")
)

// CheckEnvInstall checks the host platform. Java is resolved per deployed
// project, normally from JarMaster's bundled JRE, so JAVA_HOME is optional.
func CheckEnvInstall() error {
	platform := GetDepolyPlatform()
	if platform == UnDefined {
		return ErrUnsupportedSystem
	}
	logutil.Info("【DepolyPlatform】：%s", platform)

	if javaHome := GetJavaHome(); javaHome != "" {
		logutil.Info("【JavaHome】：%s", javaHome)
	} else {
		logutil.Info("【JavaHome】：未设置（x64 平台将使用内置 JRE）")
	}
	return nil
}

// GetDepolyPlatform 委托给 platformutil（保持向后兼容）
func GetDepolyPlatform() string {
	return platformutil.GetDepolyPlatform()
}

// GetJavaHome 获取 JAVA_HOME 环境变量
func GetJavaHome() string {
	javaHomePath := ""
	if GetDepolyPlatform() == Windows {
		command := "echo %JAVA_HOME%"
		result := cmdutil.ExecuteWindowCommand(command)
		if result == "%JAVA_HOME%" {
			javaHomePath = ""
		} else {
			javaHomePath = result
		}
	} else {
		command := "source /etc/profile && echo $JAVA_HOME"
		javaHomePath = cmdutil.ExecuteLinuxCommand(command)
	}
	return javaHomePath
}

// GetFileRootHomePath 返回文件系统根路径（Windows 为空，其余为 "/"）
func GetFileRootHomePath() string {
	if GetDepolyPlatform() == Windows {
		return ""
	}
	return "/"
}
