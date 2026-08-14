// Package nginxsvc resolves which Nginx the management UI is talking to and
// where that instance keeps its files. Three cases exist: the Linux chroot
// bundle, the Windows package and an externally installed Nginx the operator
// pointed JarMaster at. The API and the site file browser both go through here
// so the directory layout is decided in one place.
package nginxsvc

import (
	"fmt"
	"jarmaster-go/component/chrootbundle"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/nginxinstall"
	"jarmaster-go/util/cmdutil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Installers name the automatic installer available on this platform.
const (
	InstallerChroot = "chroot"
	InstallerWinSW  = "winsw"
	InstallerNone   = "none"
)

// Modes name what the configuration and file editors currently act on.
const (
	ModeChroot   = "chroot"
	ModeWinSW    = "winsw"
	ModeExternal = "external"
	ModeNone     = "none"
)

// Conf modes tell the UI whether the instance has a conf.d directory or only
// the single main file of a hand-made install.
const (
	ConfModeDir    = "dir"
	ConfModeSingle = "single"
)

// Layout describes the active instance.
type Layout struct {
	// Installer is the automatic installer this platform supports, regardless
	// of whether it has run; Mode is what is actually being managed.
	Installer     string
	Mode          string
	CanInstall    bool
	Installed     bool
	ServiceActive bool
	ServiceName   string
	InstallPath   string
	ConfDir       string
	CertsDir      string
	WwwDir        string
	LogDir        string
	Port          string
	ConfMode      string
	Target        string
	Platform      string
	BundleVersion string
	EngineVersion string
}

// TargetName returns "{os}-{arch}" of the running JarMaster.
func TargetName() string {
	return chrootbundle.TargetName()
}

// PlatformName returns the deploy platform identifier for the status API.
func PlatformName() string {
	return chrootbundle.PlatformName()
}

// Installer returns the automatic installer of this platform.
func Installer() string {
	switch {
	case runtime.GOOS == "linux" && chrootbundle.CanInstall():
		return InstallerChroot
	case nginxinstall.CanInstall():
		return InstallerWinSW
	}
	return InstallerNone
}

// Resolve reports the active layout. externalHome is the directory the operator
// configured for an Nginx that JarMaster did not install; it only takes over
// when no managed install is present.
func Resolve(externalHome string) Layout {
	layout := Layout{
		Installer: Installer(),
		Mode:      ModeNone,
		Target:    TargetName(),
		Platform:  PlatformName(),
		ConfMode:  ConfModeDir,
	}
	switch layout.Installer {
	case InstallerChroot:
		layout.CanInstall = true
		applyChroot(&layout)
	case InstallerWinSW:
		layout.CanInstall = true
		applyWinSW(&layout)
	}
	if !layout.Installed {
		applyExternal(&layout, externalHome)
	}
	return layout
}

func applyChroot(layout *Layout) {
	kind := chrootnginx.Kind
	options := kind.Current()
	layout.ServiceName = kind.ServiceName
	layout.InstallPath = options.InstallPath
	layout.ConfDir = options.ConfDir
	layout.CertsDir = options.CertsDir
	layout.WwwDir = options.WwwDir
	layout.LogDir = options.LogDir
	layout.Port = options.Port
	if !kind.IsInstalled() {
		return
	}
	layout.Mode = ModeChroot
	layout.Installed = true
	layout.ServiceActive = kind.ServiceActive()
	manifest := kind.ReadManifest()
	layout.BundleVersion = manifest.BundleVersion
	layout.EngineVersion = manifest.EngineVersion
}

func applyWinSW(layout *Layout) {
	prefix := nginxinstall.InstallPath()
	layout.ServiceName = nginxinstall.ServiceName
	layout.InstallPath = prefix
	layout.ConfDir = nginxinstall.ConfDirOf(prefix)
	layout.CertsDir = nginxinstall.CertsDirOf(prefix)
	layout.WwwDir = nginxinstall.WwwDirOf(prefix)
	layout.LogDir = nginxinstall.LogDirOf(prefix)
	layout.Port = nginxinstall.Port()
	if !nginxinstall.IsInstalled() {
		return
	}
	layout.Mode = ModeWinSW
	layout.Installed = true
	layout.ServiceActive = nginxinstall.ServiceActive()
	layout.EngineVersion = nginxinstall.Version()
}

// applyExternal points the editors at an Nginx installed outside JarMaster.
// Such a tree has no conf.d guarantee, so only its main nginx.conf is exposed.
func applyExternal(layout *Layout, home string) {
	home = strings.TrimSpace(home)
	if home == "" {
		return
	}
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return
	}
	layout.Mode = ModeExternal
	layout.ConfMode = ConfModeSingle
	layout.ServiceName = ""
	layout.ServiceActive = false
	layout.InstallPath = home
	layout.ConfDir = filepath.Join(home, "conf")
	layout.CertsDir = filepath.Join(home, "conf")
	layout.WwwDir = filepath.Join(home, "html")
	layout.LogDir = filepath.Join(home, "logs")
	layout.Port = ""
}

// Reload asks the running instance to pick up the configuration. The chroot
// unit and nginx itself both verify the configuration first, so a broken file
// fails the reload instead of taking the server down.
func Reload(layout Layout) (string, error) {
	switch layout.Mode {
	case ModeChroot:
		return chrootnginx.Kind.ControlService("reload")
	case ModeWinSW:
		return nginxinstall.ControlService("reload")
	case ModeExternal:
		return reloadExternal(layout.InstallPath), nil
	}
	return "", fmt.Errorf("未检测到可管理的 Nginx 实例")
}

// TestConfig runs the configuration check and returns nginx's own output, which
// is what names the offending file and line.
func TestConfig(layout Layout) (string, error) {
	switch layout.Mode {
	case ModeChroot:
		return chrootnginx.Kind.TestConfig()
	case ModeWinSW:
		return nginxinstall.TestConfig()
	case ModeExternal:
		return testExternal(layout.InstallPath)
	}
	return "", fmt.Errorf("未检测到可管理的 Nginx 实例")
}

// ControlService runs a systemd or WinSW verb against the managed instance.
func ControlService(layout Layout, action string) (string, error) {
	switch layout.Mode {
	case ModeChroot:
		return chrootnginx.Kind.ControlService(action)
	case ModeWinSW:
		return nginxinstall.ControlService(action)
	}
	return "", fmt.Errorf("外部 Nginx 由操作系统管理，JarMaster 只能重载配置")
}

// reloadExternal keeps the behaviour the manual mode always had: Windows has no
// service to signal, so nginx is restarted in place.
func reloadExternal(home string) string {
	if runtime.GOOS == "windows" {
		return cmdutil.ExecuteCommandKeepLine("taskkill /f /t /im nginx.exe & start nginx")
	}
	return cmdutil.ExecuteCommandKeepLine("cd " + home + "/sbin/;./nginx -s reload")
}

func testExternal(home string) (string, error) {
	binary := filepath.Join(home, "sbin", "nginx")
	args := []string{"-t"}
	if runtime.GOOS == "windows" {
		binary = filepath.Join(home, "nginx.exe")
		args = []string{"-p", home, "-t"}
	}
	output, err := exec.Command(binary, args...).CombinedOutput()
	return strings.TrimSpace(string(output)), err
}
