package nativeservice

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	db "jarmaster-go/db/nativeservice"
)

type testController struct {
	root    string
	launch  db.Launch
	current Status
	server  *http.Server
	fail    string
}

func (c *testController) prepare(id string) error {
	return os.MkdirAll(filepath.Join(projectDir(c.root, id), "versions"), 0700)
}

func (c *testController) status(string) (Status, error) { return c.current, nil }

func (c *testController) apply(_ string, launch db.Launch) error {
	c.launch = launch
	c.current = Status{Installed: true, State: "stopped"}
	return nil
}

func (c *testController) start(string) error {
	if c.launch.Version == c.fail {
		return errors.New("start failed")
	}
	if check := c.launch.Config.Health; check != nil {
		listener, err := net.Listen("tcp4", healthAddress(check))
		if err != nil {
			return err
		}
		c.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })}
		go c.server.Serve(listener)
	}
	c.current.State, c.current.PID = "running", 12
	return nil
}

func (c *testController) stop(string) error {
	if c.server != nil {
		_ = c.server.Close()
		c.server = nil
	}
	c.current.State, c.current.PID = "stopped", 0
	return nil
}

func (c *testController) enable(_ string, enabled bool) error {
	c.current.Enabled = enabled
	return nil
}

func (c *testController) remove(id string) error {
	_ = c.stop(id)
	c.current = Status{State: "uninstalled"}
	return nil
}

func (c *testController) logs(string) (string, error) { return "", nil }

func testManager(t *testing.T) (*Manager, *testController) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, db.DatabaseFile)), 0700); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(root, false)
	if err != nil {
		t.Fatal(err)
	}
	c := &testController{root: root, current: Status{State: "uninstalled"}}
	t.Cleanup(func() { _ = c.stop(""); _ = store.Close() })
	return &Manager{root: root, store: store, platform: c}, c
}

func seedVersion(t *testing.T, m *Manager, id string) string {
	t.Helper()
	v := db.Version{ID: newID(), Name: "fixture", Created: now()}
	data := []byte(v.ID)
	hash := sha256.Sum256(data)
	v.SHA256, v.Size = hex.EncodeToString(hash[:]), int64(len(data))
	if err := os.WriteFile(versionPath(m.root, id, v.ID), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.store.AddVersion(id, v); err != nil {
		t.Fatal(err)
	}
	return v.ID
}

func TestDeploymentRestoresPreviousConfigAndRecoversAfterInterruption(t *testing.T) {
	m, platform := testManager(t)
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	original := "only-in-environment"
	edit := Edit{Name: "fixture", Autostart: true, Env: map[string]*string{"SECRET": &original}, Health: &db.HealthCheck{Port: port, Path: "/ready"}}
	id, err := m.Save(edit)
	if err != nil {
		t.Fatal(err)
	}
	first, second := seedVersion(t, m, id), seedVersion(t, m, id)
	if _, err := m.queue(id, "deploy", first); err != nil {
		t.Fatal(err)
	}
	m.run(id, false)
	view, _, err := m.Detail(id)
	if err != nil || view.Active == nil || view.Active.ID != first || !view.Status.Enabled || view.Last.Health != "http" {
		t.Fatalf("initial deployment: %+v %v", view, err)
	}
	serialized, err := json.Marshal(view)
	if err != nil || bytes.Contains(serialized, []byte(original)) || !bytes.Contains(serialized, []byte("SECRET")) {
		t.Fatalf("view did not redact environment: %s, %v", serialized, err)
	}

	updated := "next-deployment-secret"
	edit.ID, edit.Autostart, edit.Env = id, false, map[string]*string{"SECRET": &updated}
	if _, err := m.Save(edit); err != nil {
		t.Fatal(err)
	}
	platform.fail = second
	if _, err := m.queue(id, "deploy", second); err != nil {
		t.Fatal(err)
	}
	m.run(id, false)
	view, _, err = m.Detail(id)
	if err != nil || view.Active.ID != first || view.Last.Phase != "failed" ||
		!strings.Contains(view.Last.Message, "已恢复") || view.Status.State != "running" ||
		!view.Status.Enabled || platform.launch.Config.Env["SECRET"] != original {
		t.Fatalf("failed update did not recover: %+v %v", view, err)
	}

	if _, err := m.queue(id, "deploy", second); err != nil {
		t.Fatal(err)
	}
	service, err := m.get(id)
	if err != nil {
		t.Fatal(err)
	}
	service.Last.WasInstalled, service.Last.WasRunning, service.Last.WasEnabled = true, true, true
	if err := m.progress(&service, "changing", ""); err != nil {
		t.Fatal(err)
	}
	_ = platform.stop(id)
	if err := platform.apply(id, *service.Last.Target); err != nil {
		t.Fatal(err)
	}
	reopened, err := db.Open(m.root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted := &Manager{root: m.root, store: reopened, platform: platform}
	restarted.run(id, true)
	view, _, err = restarted.Detail(id)
	if err != nil || view.Active.ID != first || !view.Status.Enabled || view.Status.State != "running" ||
		!strings.Contains(view.Last.Message, "版本切换中断") || platform.launch.Config.Env["SECRET"] != original {
		t.Fatalf("recovery after reopening state: %+v %v", view, err)
	}
}

func TestCommittedSwitchCompletesAutostartAfterReboot(t *testing.T) {
	m, platform := testManager(t)
	id, err := m.Save(Edit{Name: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	version := seedVersion(t, m, id)
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	launch := &db.Launch{Version: version, Config: db.Config{Autostart: true, Health: &db.HealthCheck{Port: port, Path: "/ready"}}}
	service, err := m.get(id)
	if err != nil {
		t.Fatal(err)
	}
	service.Active = launch
	service.Last = &db.Operation{Action: "deploy", Phase: "committed", Target: launch}
	if err := m.store.Save(service); err != nil {
		t.Fatal(err)
	}
	_ = platform.apply(id, *launch)
	m.run(id, true)
	view, _, err := m.Detail(id)
	if err != nil || view.Active.ID != version || view.Status.State != "running" ||
		!view.Status.Enabled || view.Last.Phase != "succeeded" {
		t.Fatalf("committed switch after reboot: %+v %v", view, err)
	}
}

func TestViewRefreshesOperationThatFinishedDuringPolling(t *testing.T) {
	m, _ := testManager(t)
	id, err := m.Save(Edit{Name: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.queue(id, "uninstall", ""); err != nil {
		t.Fatal(err)
	}
	old, err := m.get(id)
	if err != nil {
		t.Fatal(err)
	}
	m.run(id, false)
	view, err := m.view(old)
	if err != nil || view.Last.Phase != "succeeded" || view.Last.Busy {
		t.Fatalf("poll returned a stale operation: %+v %v", view.Last, err)
	}
}

func TestPruningKeepsActiveAndPreviousVersions(t *testing.T) {
	m, _ := testManager(t)
	id, err := m.Save(Edit{Name: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	active, previous := seedVersion(t, m, id), seedVersion(t, m, id)
	for range 6 {
		seedVersion(t, m, id)
	}
	service, err := m.get(id)
	if err != nil {
		t.Fatal(err)
	}
	service.Active, service.PreviousVersion = &db.Launch{Version: active}, previous
	m.prune(service)
	versions, err := m.store.Versions(id)
	if err != nil || len(versions) != 5 || versions[3].ID != previous || versions[4].ID != active {
		t.Fatalf("kept versions: %+v %v", versions, err)
	}
	entries, err := os.ReadDir(filepath.Join(projectDir(m.root, id), "versions"))
	if err != nil || len(entries) != len(versions) {
		t.Fatalf("version files: %v %v", entries, err)
	}
}

func TestBinaryFormatAndArchitecture(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("not a deployment target")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := validateBinary(file, runtime.GOOS, runtime.GOARCH); err != nil {
		t.Fatalf("test binary rejected: %v", err)
	}
	wrongArch := "arm64"
	if runtime.GOARCH == "arm64" {
		wrongArch = "amd64"
	}
	if validateBinary(file, runtime.GOOS, wrongArch) == nil || validateBinary(bytes.NewReader([]byte("not executable")), runtime.GOOS, runtime.GOARCH) == nil {
		t.Fatal("accepted a foreign architecture or invalid file")
	}
	header := make([]byte, 64)
	copy(header, elf.ELFMAG)
	header[4], header[5], header[6] = byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)
	binary.LittleEndian.PutUint16(header[16:], uint16(elf.ET_EXEC))
	binary.LittleEndian.PutUint16(header[18:], uint16(elf.EM_X86_64))
	if validateBinary(bytes.NewReader(header), "linux", "amd64") == nil {
		t.Fatal("accepted an ELF header without an executable segment")
	}
}

func TestHealthURLCannotChangeTarget(t *testing.T) {
	for _, path := range []string{"//example.org/ready", "https://example.org", "/ready?url=external", "/ready#foo"} {
		config := db.Config{Health: &db.HealthCheck{Port: 8080, Path: path}}
		if validateConfig(config) == nil {
			t.Fatalf("accepted path %s", strconv.Quote(path))
		}
	}
}
