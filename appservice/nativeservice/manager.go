package nativeservice

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	db "jarmaster-go/db/nativeservice"
	"jarmaster-go/db/servicemetric"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/maintenance"
	"jarmaster-go/util/procutil"
)

type Status struct {
	State     string `json:"state"`
	Installed bool   `json:"installed"`
	Enabled   bool   `json:"enabled"`
	PID       uint32 `json:"-"`
}

type controller interface {
	prepare(id string) error
	status(id string) (Status, error)
	apply(id string, launch db.Launch) error
	start(id string) error
	stop(id string) error
	enable(id string, enabled bool) error
	remove(id string) error
	logs(id string) (string, error)
}

type Manager struct {
	root     string
	store    *db.Store
	platform controller
	locks    sync.Map
}

var defaultManager struct {
	sync.Mutex
	instance *Manager
}

func Default() (*Manager, error) {
	defaultManager.Lock()
	defer defaultManager.Unlock()
	if defaultManager.instance != nil {
		return defaultManager.instance, nil
	}
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	platform, err := newController(root)
	if err != nil {
		return nil, err
	}
	store, err := db.Open(root, false)
	if err != nil {
		return nil, err
	}
	defaultManager.instance = &Manager{root: root, store: store, platform: platform}
	return defaultManager.instance, nil
}

var idPattern = regexp.MustCompile(`^[a-f0-9]{20}$`)
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var windowsExpansion = regexp.MustCompile(`%[^%]+%`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func UnitName(id string) string { return "jarmaster-native-" + id }

func newID() string {
	var value [10]byte
	_, _ = rand.Read(value[:])
	return hex.EncodeToString(value[:])
}

func now() time.Time { return time.Now().UTC() }

func (m *Manager) lock(id string) (func(), error) {
	if !ValidID(id) {
		return nil, errors.New("服务 ID 无效")
	}
	mutex, _ := m.locks.LoadOrStore(id, &sync.Mutex{})
	if !mutex.(*sync.Mutex).TryLock() {
		return nil, errors.New("服务正在执行其他操作")
	}
	return mutex.(*sync.Mutex).Unlock, nil
}

func (m *Manager) get(id string) (db.Service, error) {
	if !ValidID(id) {
		return db.Service{}, errors.New("服务 ID 无效")
	}
	service, err := m.store.Get(id)
	if errors.Is(err, sql.ErrNoRows) {
		return service, errors.New("服务不存在")
	}
	return service, err
}

func (m *Manager) idle(id string) (db.Service, error) {
	service, err := m.get(id)
	if err == nil && service.Last.Pending() {
		err = errors.New("请等待服务操作完成，或先恢复中断的操作")
	}
	return service, err
}

type Edit struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Args      []string           `json:"args"`
	Env       map[string]*string `json:"env"`
	Autostart bool               `json:"autostart"`
	Health    *db.HealthCheck    `json:"health"`
}

func (m *Manager) Save(edit Edit) (string, error) {
	edit.Name = strings.TrimSpace(edit.Name)
	if len(edit.Name) == 0 || len(edit.Name) > 160 || !plainText(edit.Name) {
		return "", errors.New("请输入有效的服务名称（最多 160 字节）")
	}
	var service db.Service
	creating := edit.ID == ""
	if creating {
		edit.ID = newID()
	}
	unlock, err := m.lock(edit.ID)
	if err != nil {
		return "", err
	}
	defer unlock()
	if creating {
		service.ID = edit.ID
	} else {
		service, err = m.idle(edit.ID)
		if err != nil {
			return "", err
		}
	}
	service.Name = edit.Name
	if service.Draft.Env == nil {
		service.Draft.Env = make(map[string]string)
	}
	for key, value := range edit.Env {
		if value == nil {
			delete(service.Draft.Env, key)
		} else {
			service.Draft.Env[key] = *value
		}
	}
	service.Draft.Args = edit.Args
	service.Draft.Autostart = edit.Autostart
	service.Draft.Health = edit.Health
	if err := validateConfig(service.Draft); err != nil {
		return "", err
	}
	if err := m.platform.prepare(service.ID); err != nil {
		return "", err
	}
	return service.ID, m.store.Save(service)
}

func plainText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

func validateConfig(config db.Config) error {
	total := 0
	for i, arg := range config.Args {
		if !plainText(arg) {
			return fmt.Errorf("启动参数第 %d 项包含不可用字符", i+1)
		}
		total += len(arg) + 1
	}
	keys := map[string]bool{}
	for key, value := range config.Env {
		if !envName.MatchString(key) || !plainText(value) {
			return errors.New("环境变量名只能使用字母、数字和下划线，值不能包含控制字符")
		}
		if runtime.GOOS == "windows" {
			upper := strings.ToUpper(key)
			if keys[upper] || upper == "BASE" || upper == "SERVICE_ID" || upper == "JARMASTER_NATIVE_PERCENT" || strings.HasPrefix(upper, "WINSW") {
				return errors.New("Windows 环境变量不能重名或占用服务包装器保留名称")
			}
			keys[upper] = true
		}
		total += len(key) + len(value) + 2
	}
	if total > 24<<10 || len(config.Args) > 256 || len(config.Env) > 256 {
		return errors.New("启动参数和环境变量超出大小限制")
	}
	if health := config.Health; health != nil {
		parsed, err := url.ParseRequestURI(health.Path)
		if health.Port < 1 || health.Port > 65535 || len(health.Path) > 512 ||
			!strings.HasPrefix(health.Path, "/") || strings.HasPrefix(health.Path, "//") ||
			err != nil || parsed.Host != "" || parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(health.Path, "#") {
			return errors.New("健康检查需要有效端口和以 / 开头的 HTTP 路径")
		}
	}
	return nil
}

type OperationView struct {
	ID       string    `json:"id"`
	Action   string    `json:"action"`
	Phase    string    `json:"phase"`
	Message  string    `json:"message"`
	Health   string    `json:"health"`
	Busy     bool      `json:"busy"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`
}

type View struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	DataDir       string                  `json:"dataDir"`
	Status        Status                  `json:"status"`
	StatusError   string                  `json:"statusError,omitempty"`
	Args          []string                `json:"args"`
	EnvNames      []string                `json:"envNames"`
	Autostart     bool                    `json:"autostart"`
	Health        *db.HealthCheck         `json:"health"`
	Active        *db.Version             `json:"active"`
	Previous      string                  `json:"previous"`
	Last          *OperationView          `json:"last"`
	Deployment    *OperationView          `json:"deployment"`
	CPUPercent    float64                 `json:"cpuPercent"`
	MemoryBytes   uint64                  `json:"memoryBytes"`
	MetricPreview []servicemetric.Preview `json:"metricPreview,omitempty"`
}

type CollectedUsage struct {
	ID      string
	Running bool
	Usage   procutil.ProcUsage
}

func (m *Manager) CollectUsage(snap *procutil.Snapshot) []CollectedUsage {
	services, err := m.store.List()
	if err != nil {
		return nil
	}
	out := make([]CollectedUsage, 0, len(services))
	for _, service := range services {
		if !ValidID(service.ID) {
			continue
		}
		status, statusErr := m.platform.status(service.ID)
		running := statusErr == nil && status.State == "running" && status.PID != 0
		var usage procutil.ProcUsage
		if running {
			usage = snap.TreeUsage(int32(status.PID))
		}
		out = append(out, CollectedUsage{ID: service.ID, Running: running, Usage: usage})
	}
	return out
}

func (m *Manager) view(service db.Service) (View, error) {
	return m.viewWithMetrics(service, nil)
}

func (m *Manager) viewWithMetrics(service db.Service, getSnap func() *procutil.Snapshot) (View, error) {
	if !ValidID(service.ID) {
		return View{}, errors.New("服务记录中的 ID 无效")
	}
	idlePending := false
	if service.Last.Pending() {
		if unlock, err := m.lock(service.ID); err == nil {
			fresh, readErr := m.get(service.ID)
			unlock()
			if readErr != nil {
				return View{}, readErr
			}
			service = fresh
			idlePending = service.Last.Pending()
		}
	}
	status, err := m.platform.status(service.ID)
	view := View{
		ID: service.ID, Name: service.Name, DataDir: DataDir(m.root, service.ID), Status: status,
		Args: append([]string{}, service.Draft.Args...), EnvNames: []string{},
		Autostart: service.Draft.Autostart, Health: service.Draft.Health,
		Previous: service.PreviousVersion, Last: operationView(service.Last), Deployment: operationView(service.Deployment),
	}
	if idlePending {
		view.Last.Busy = false
	}
	if err != nil {
		view.Status.State = "unknown"
		view.StatusError = err.Error()
	}
	latest, previews, hasCached := servicemetric.DefaultCache().Get(servicemetric.ServiceNative, service.ID)
	view.MetricPreview = previews
	if view.Status.State == "running" {
		if hasCached {
			view.CPUPercent = latest.CPUPercent
			view.MemoryBytes = latest.MemBytes
		} else if view.Status.PID != 0 {
			var snap *procutil.Snapshot
			if getSnap != nil {
				snap = getSnap()
			}
			view.MemoryBytes = snap.TreeRSS(int32(view.Status.PID))
		}
	}
	for key := range service.Draft.Env {
		view.EnvNames = append(view.EnvNames, key)
	}
	slices.Sort(view.EnvNames)
	if service.Active != nil {
		active, err := m.store.Version(service.ID, service.Active.Version)
		if err != nil {
			return view, fmt.Errorf("读取服务 %s 的当前版本: %w", service.ID, err)
		}
		view.Active = &active
	}
	return view, nil
}

func operationView(op *db.Operation) *OperationView {
	if op == nil {
		return nil
	}
	return &OperationView{
		ID: op.ID, Action: op.Action, Phase: op.Phase, Message: op.Message,
		Health: op.Health, Busy: op.Pending() && !op.NeedsRecovery, Started: op.Started, Finished: op.Finished,
	}
}

func (m *Manager) List() ([]View, error) {
	services, err := m.store.List()
	if err != nil {
		return nil, err
	}
	var snap *procutil.Snapshot
	var snapReady bool
	getSnap := func() *procutil.Snapshot {
		if !snapReady {
			snap, _ = procutil.NewSnapshot()
			snapReady = true
		}
		return snap
	}
	out := make([]View, 0, len(services))
	for _, service := range services {
		view, err := m.viewWithMetrics(service, getSnap)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (m *Manager) Detail(id string) (View, []db.Version, error) {
	service, err := m.get(id)
	if err != nil {
		return View{}, nil, err
	}
	view, err := m.viewWithMetrics(service, nil)
	if err != nil {
		return view, nil, err
	}
	versions, err := m.store.Versions(id)
	return view, versions, err
}

func (m *Manager) Logs(id string) (string, error) {
	if _, err := m.get(id); err != nil {
		return "", err
	}
	return m.platform.logs(id)
}

func (m *Manager) Queue(id, action, version string) (string, error) {
	release, err := maintenance.Job()
	if err != nil {
		return "", err
	}
	unlock, err := m.lock(id)
	if err != nil {
		release()
		return "", err
	}
	op, err := m.queue(id, action, version)
	if err != nil {
		unlock()
		release()
		return "", err
	}
	go func() {
		defer release()
		defer unlock()
		m.run(id, action == "recover")
	}()
	return op, nil
}

func (m *Manager) queue(id, action, version string) (string, error) {
	service, err := m.get(id)
	if err != nil {
		return "", err
	}
	if action == "recover" {
		if !service.Last.Pending() {
			return "", errors.New("没有需要恢复的操作")
		}
		service.Last.NeedsRecovery = false
		return service.Last.ID, m.store.Save(service)
	}
	if service.Last.Pending() {
		return "", errors.New("请等待服务操作完成，或先恢复中断的操作")
	}
	op := &db.Operation{ID: newID(), Action: action, Phase: "queued", Started: now(), Message: "等待执行"}
	switch action {
	case "deploy", "rollback":
		if !ValidID(version) {
			return "", errors.New("请选择要部署的版本")
		}
		if _, err := m.store.Version(id, version); err != nil {
			return "", err
		}
		config := service.Draft
		if action == "rollback" {
			if service.Active == nil {
				return "", errors.New("服务尚无成功部署的版本")
			}
			config = service.Active.Config
		}
		op.Target = &db.Launch{Version: version, Config: config}
	case "start", "stop", "restart", "uninstall":
	default:
		return "", errors.New("未知服务操作")
	}
	service.Last = op
	return op.ID, m.store.Save(service)
}

func healthAddress(check *db.HealthCheck) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(check.Port))
}

func checkFreePort(check *db.HealthCheck) error {
	if check == nil {
		return nil
	}
	listener, err := net.Listen("tcp4", healthAddress(check))
	if err != nil {
		return fmt.Errorf("健康检查端口 %d 不可用: %w", check.Port, err)
	}
	return listener.Close()
}

func (m *Manager) ready(id string, check *db.HealthCheck) (string, error) {
	deadline := time.Now().Add(30 * time.Second)
	var stable time.Time
	var pid uint32
	var lastProbe string
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport, Timeout: time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for time.Now().Before(deadline) {
		status, err := m.platform.status(id)
		if err != nil {
			return "", err
		}
		if status.State != "running" && status.State != "starting" {
			return "", errors.New("服务进程提前退出，请查看运行日志")
		}
		if status.State == "running" && status.PID != 0 {
			if pid != 0 && pid != status.PID {
				return "", errors.New("启动检查期间服务进程发生重启")
			}
			pid = status.PID
			if check == nil {
				if stable.IsZero() {
					stable = time.Now()
				} else if time.Since(stable) >= 5*time.Second {
					return "process", nil
				}
			} else {
				response, err := client.Get("http://" + healthAddress(check) + check.Path)
				if err != nil {
					lastProbe = "连接失败或请求超时"
				} else {
					_ = response.Body.Close()
					lastProbe = fmt.Sprintf("HTTP %d", response.StatusCode)
					if response.StatusCode >= 200 && response.StatusCode < 300 {
						current, err := m.platform.status(id)
						if err != nil {
							return "", err
						}
						if current.State == "running" && current.PID == pid {
							return "http", nil
						}
						return "", errors.New("健康检查期间服务进程已退出或重启")
					}
				}
			}
		} else {
			stable = time.Time{}
		}
		time.Sleep(250 * time.Millisecond)
	}
	if check != nil {
		return "", fmt.Errorf("HTTP 健康检查在 30 秒内未通过（%s）", lastProbe)
	}
	return "", errors.New("服务未能连续运行 5 秒")
}

func rootPath(root string) (string, error) {
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") ||
		(runtime.GOARCH != "amd64" && (runtime.GOOS != "linux" || runtime.GOARCH != "arm64")) {
		return "", errors.New("当前平台不支持独立二进制服务")
	}
	if !plainText(root) {
		return "", errors.New("安装路径包含不可用字符")
	}
	return filepath.Abs(root)
}

func logFailure(id string, err error) {
	logutil.Error("服务部署 %s: %v", id, err)
}
