package nativeservice

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	db "jarmaster-go/db/nativeservice"
)

type windowsController struct{ root string }

func syncDataFileOwner(dataDir, filePath string) error { return nil }

const administratorACL = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

func newController(root string) (controller, error) {
	root, err := rootPath(root)
	if err != nil {
		return nil, err
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, errors.New("服务部署需要以管理员身份运行 JarMaster")
	}
	if windowsExpansion.MatchString(root) {
		return nil, errors.New("安装路径不能包含 WinSW 的 %变量% 引用")
	}
	volume := filepath.VolumeName(root)
	volumeName, err := windows.UTF16PtrFromString(volume + "\\")
	if err != nil {
		return nil, err
	}
	var flags uint32
	if windows.GetDriveType(volumeName) != windows.DRIVE_FIXED ||
		windows.GetVolumeInformation(volumeName, nil, 0, nil, nil, &flags, nil, 0) != nil ||
		flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return nil, errors.New("服务部署需要支持访问控制列表的本地 Windows 分区")
	}
	for dir := filepath.Dir(base(root)); ; dir = filepath.Dir(dir) {
		if err := checkWindowsDir(dir); err != nil {
			return nil, err
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for _, path := range []string{base(root), filepath.Join(base(root), ".state")} {
		if err := ensurePlainDir(path, 0700); err != nil {
			return nil, err
		}
		if err := checkWindowsDir(path); err != nil {
			return nil, err
		}
		acl := administratorACL
		if path == base(root) {
			acl += "(A;;0x1200a0;;;AU)"
		}
		if err := setWindowsACL(path, acl); err != nil {
			return nil, err
		}
	}
	return &windowsController{root: root}, nil
}

func checkWindowsDir(path string) error {
	if err := checkPlainDir(path); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	flags, err := windows.GetFileAttributes(name)
	if err != nil {
		return err
	}
	if flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("服务目录不支持目录联接或重解析点: %s", path)
	}
	return nil
}

func setWindowsACL(path, rules string) error {
	sd, err := windows.SecurityDescriptorFromString(rules)
	if err != nil {
		return err
	}
	current, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	// Windows can set the auto-inheritance flags even when the ACEs match.
	control, _, err := current.Control()
	if err != nil {
		return err
	}
	_, actual, _ := strings.Cut(current.String(), "(")
	_, expected, _ := strings.Cut(sd.String(), "(")
	if control&windows.SE_DACL_PROTECTED != 0 && actual == expected {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("设置服务目录权限失败 (%s): %w", path, err)
	}
	return nil
}

func (c *windowsController) prepare(id string) error {
	dir := projectDir(c.root, id)
	for _, path := range []string{dir, DataDir(c.root, id), filepath.Join(dir, "versions"), filepath.Join(dir, "logs")} {
		if err := ensurePlainDir(path, 0700); err != nil {
			return err
		}
		if err := checkWindowsDir(path); err != nil {
			return err
		}
	}
	return nil
}

func replaceFile(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func (c *windowsController) wrapper(id string) string {
	return filepath.Join(projectDir(c.root, id), "wrapper.exe")
}

func virtualAccount(id string) string { return "NT SERVICE\\" + UnitName(id) }

func (c *windowsController) withService(id string, fn func(*mgr.Service, mgr.Config) error) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(UnitName(id))
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return fn(nil, mgr.Config{})
	}
	if err != nil {
		return err
	}
	defer service.Close()
	cfg, err := service.Config()
	if err != nil {
		return err
	}
	if !strings.EqualFold(cfg.BinaryPathName, windows.EscapeArg(c.wrapper(id))) ||
		!strings.EqualFold(cfg.ServiceStartName, virtualAccount(id)) || cfg.ServiceType != windows.SERVICE_WIN32_OWN_PROCESS {
		return fmt.Errorf("同名 Windows 服务已存在，无法确认归属: %s", UnitName(id))
	}
	return fn(service, cfg)
}

func (c *windowsController) status(id string) (Status, error) {
	out := Status{State: "uninstalled"}
	err := c.withService(id, func(s *mgr.Service, cfg mgr.Config) error {
		if s == nil {
			return nil
		}
		current, err := s.Query()
		if err != nil {
			return err
		}
		out.Installed, out.Enabled, out.PID = true, cfg.StartType == mgr.StartAutomatic, current.ProcessId
		switch current.State {
		case svc.Running:
			out.State = "running"
		case svc.StartPending, svc.ContinuePending:
			out.State = "starting"
		case svc.StopPending:
			out.State = "stopping"
		case svc.Stopped:
			out.State = "stopped"
			if current.Win32ExitCode != 0 {
				out.State = "failed"
			}
		default:
			out.State = "unknown"
		}
		return nil
	})
	return out, err
}

type winEnvironment struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type winLog struct {
	Mode  string `xml:"mode,attr"`
	Size  int    `xml:"sizeThreshold"`
	Files int    `xml:"keepFiles"`
}

type winDefinition struct {
	XMLName     xml.Name         `xml:"service"`
	ID          string           `xml:"id"`
	Name        string           `xml:"name"`
	Executable  string           `xml:"executable"`
	Arguments   string           `xml:"arguments"`
	Directory   string           `xml:"workingdirectory"`
	Environment []winEnvironment `xml:"env"`
	LogDir      string           `xml:"logpath"`
	Log         winLog           `xml:"log"`
	StopTimeout string           `xml:"stoptimeout"`
}

func (c *windowsController) definition(id string, launch db.Launch) ([]byte, error) {
	escaped := make([]string, 0, len(launch.Config.Args))
	for _, arg := range launch.Config.Args {
		escaped = append(escaped, windows.EscapeArg(arg))
	}
	args := winLiteral(strings.Join(escaped, " "))
	if len(args) > 30000 {
		return nil, errors.New("Windows 启动参数转义后超出大小限制")
	}
	def := winDefinition{
		ID: UnitName(id), Name: UnitName(id),
		Executable: versionPath(c.root, id, launch.Version),
		Arguments:  args, Directory: DataDir(c.root, id),
		LogDir: filepath.Join(projectDir(c.root, id), "logs"),
		Log:    winLog{Mode: "roll-by-size", Size: 10 * 1024, Files: 5}, StopTimeout: "15sec",
	}
	for key, value := range launch.Config.Env {
		def.Environment = append(def.Environment, winEnvironment{key, winLiteral(value)})
	}
	slices.SortFunc(def.Environment, func(a, b winEnvironment) int { return strings.Compare(a.Name, b.Name) })
	def.Environment = append([]winEnvironment{{"JARMASTER_NATIVE_PERCENT", "%"}}, def.Environment...)
	body, err := xml.MarshalIndent(def, "", "  ")
	return append([]byte(xml.Header), body...), err
}

// WinSW expands each XML value once and loads env entries in document order.
func winLiteral(value string) string {
	return strings.ReplaceAll(value, "%", "%JARMASTER_NATIVE_PERCENT%")
}

func (c *windowsController) apply(id string, launch db.Launch) error {
	if !ValidID(launch.Version) {
		return errors.New("版本 ID 无效")
	}
	if err := c.prepare(id); err != nil {
		return err
	}
	status, err := c.status(id)
	if err != nil {
		return err
	}
	data, err := c.definition(id, launch)
	if err != nil {
		return err
	}
	wrapper, err := os.ReadFile(filepath.Join(c.root, "run", "resources", "windows", "deploy.exe"))
	if err != nil {
		return fmt.Errorf("读取内置 Windows 服务包装器失败: %w", err)
	}
	if _, err := os.Stat(c.wrapper(id)); os.IsNotExist(err) {
		if err := atomicFile(c.wrapper(id), wrapper, 0700); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	definition := filepath.Join(projectDir(c.root, id), "wrapper.xml")
	if err := atomicFile(definition, data, 0600); err != nil {
		return err
	}
	if !status.Installed {
		manager, err := mgr.Connect()
		if err != nil {
			return err
		}
		defer manager.Disconnect()
		s, err := manager.CreateService(UnitName(id), c.wrapper(id), mgr.Config{
			DisplayName: UnitName(id), StartType: mgr.StartManual, ServiceStartName: virtualAccount(id),
		})
		if err != nil {
			return err
		}
		defer s.Close()
	}
	sid, _, _, err := windows.LookupSID("", virtualAccount(id))
	if err != nil {
		return fmt.Errorf("无法解析 Windows 服务账户: %w", err)
	}
	account := sid.String()
	for _, path := range []string{projectDir(c.root, id), filepath.Join(projectDir(c.root, id), "versions")} {
		if err := setWindowsACL(path, administratorACL+"(A;;0x1200a0;;;"+account+")"); err != nil {
			return err
		}
	}
	for _, path := range []string{c.wrapper(id), definition, versionPath(c.root, id, launch.Version)} {
		if err := setWindowsACL(path, administratorACL+"(A;;FRFX;;;"+account+")"); err != nil {
			return err
		}
	}
	// Grant create and traverse on the directory, and Modify on its contents.
	// The service does not own the directory and cannot replace it.
	modify := administratorACL + "(A;;0x1201bf;;;" + account + ")(A;OICIIO;0x1301bf;;;" + account + ")"
	for _, path := range []string{DataDir(c.root, id), filepath.Join(projectDir(c.root, id), "logs")} {
		if err := setWindowsACL(path, modify); err != nil {
			return err
		}
	}
	return nil
}

func (c *windowsController) start(id string) error {
	return c.withService(id, func(s *mgr.Service, _ mgr.Config) error {
		if s == nil {
			return errors.New("系统服务未安装")
		}
		return s.Start()
	})
}

func (c *windowsController) stop(id string) error {
	return c.withService(id, func(s *mgr.Service, _ mgr.Config) error {
		if s == nil {
			return nil
		}
		deadline := time.Now().Add(35 * time.Second)
		for time.Now().Before(deadline) {
			state, err := s.Query()
			if err != nil {
				return err
			}
			switch state.State {
			case svc.Stopped:
				return nil
			case svc.StopPending, svc.StartPending:
			default:
				if _, err := s.Control(svc.Stop); err != nil &&
					!errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) && !errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
					return err
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		return errors.New("等待 Windows 服务停止超时")
	})
}

func (c *windowsController) enable(id string, enabled bool) error {
	return c.withService(id, func(s *mgr.Service, cfg mgr.Config) error {
		if s == nil {
			return errors.New("系统服务未安装")
		}
		wanted := uint32(mgr.StartManual)
		if enabled {
			wanted = mgr.StartAutomatic
		}
		if cfg.StartType == wanted {
			return nil
		}
		return windows.ChangeServiceConfig(s.Handle, windows.SERVICE_NO_CHANGE, wanted, windows.SERVICE_NO_CHANGE,
			nil, nil, nil, nil, nil, nil, nil)
	})
}

func (c *windowsController) remove(id string) error {
	err := c.withService(id, func(s *mgr.Service, _ mgr.Config) error {
		if s == nil {
			return nil
		}
		if err := c.enable(id, false); err != nil {
			return err
		}
		if err := c.stop(id); err != nil {
			return err
		}
		return s.Delete()
	})
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return err
	}
	path := filepath.Join(projectDir(c.root, id), "wrapper.xml")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *windowsController) logs(id string) (string, error) {
	dir := filepath.Join(projectDir(c.root, id), "logs")
	if err := checkWindowsDir(dir); err != nil {
		return "", err
	}
	var out logTail
	for _, name := range []string{"wrapper.out.log", "wrapper.err.log", "wrapper.wrapper.log"} {
		file, err := openLog(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(&out, "\n--- %s ---\n", name)
		info, err := file.Stat()
		if err == nil {
			_, err = file.Seek(max(0, info.Size()-maxLogBytes/3), io.SeekStart)
		}
		if err == nil {
			_, err = io.Copy(&out, io.LimitReader(file, maxLogBytes/3))
		}
		_ = file.Close()
		if err != nil {
			return "", err
		}
	}
	return string(out), nil
}

func openLog(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.NumberOfLinks != 1 {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("日志不是受管普通文件: %s", path)
	}
	return os.NewFile(uintptr(handle), path), nil
}
