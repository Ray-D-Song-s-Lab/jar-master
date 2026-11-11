package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

var apiBase = flag.String("api", "http://127.0.0.1:18555/api", "JarMaster API base")
var phase = flag.String("phase", "full", "full, seed, interrupt, recovered, finish, migrated, rebooted, or war")
var first = flag.String("first", "", "fixture v1 path")
var second = flag.String("second", "", "fixture v2 path")
var statePath = flag.String("state", "", "external fixture state path")
var install = flag.String("root", "", "expected JarMaster installation root")

var client *http.Client

var args = []string{`a "quoted" value\`, "", `$HOME ${PATH} %PATH% 中文 & |`}

const envValue = ` value with "quotes" and \$ & <xml> %PATH% `

type operation struct {
	ID, Phase, Message, Health string
	Busy                       bool
}

type service struct {
	ID, Name, DataDir string
	Status            struct {
		State              string
		Enabled, Installed bool
	}
	Active   *struct{ ID string }
	Last     *operation
	EnvNames []string
}

type version struct {
	ID string
}

type report struct {
	Version, Token, Cwd, Env            string
	Args                                []string
	OtherDataDenied, ProgramWriteDenied bool
}

type fixtureState struct {
	ID, OtherID, DataDir, Token, Version, Candidate string
	Port                                            int
}

func main() {
	flag.Parse()
	jar, err := cookiejar.New(nil)
	check(err)
	client = &http.Client{Jar: jar, Timeout: 30 * time.Second}
	password := os.Getenv("JARMASTER_HEADLESS_ADMIN_PASSWORD")
	if password == "" {
		password = "abcd@1234"
	}
	check(post("/auth/login", map[string]string{"username": "admin", "password": password}, nil))
	switch *phase {
	case "migrated", "rebooted":
		verifyMoved(readState())
	case "interrupt":
		interrupt(readState())
	case "recovered":
		verifyInterruptedRecovery(readState())
	case "finish":
		uninstall(readState())
	case "war":
		check(warSmoke())
	case "full", "seed":
		assert(*first != "" && *second != "" && *statePath != "", "fixtures and a state file are required")
		exercise()
	default:
		log.Fatalf("unknown phase: %s", *phase)
	}
}

func exercise() {
	state := fixtureState{Port: freePort()}
	state.ID = save("", "native fixture", state.Port, "", nil, true)
	writeState(state)
	current := detail(state.ID)
	state.DataDir = current.DataDir
	assert(filepath.Clean(current.DataDir) == filepath.Join(*install, "run", "native-services", state.ID, "data"), "wrong data path: %s", current.DataDir)

	f, err := os.ReadFile(*first)
	check(err)
	bad := append([]byte(nil), f...)
	if runtime.GOOS == "windows" {
		offset := binary.LittleEndian.Uint32(bad[60:])
		binary.LittleEndian.PutUint16(bad[offset+4:], 0xaa64)
	} else {
		binary.LittleEndian.PutUint16(bad[18:], 0)
	}
	_, err = upload(state.ID, *first, bad)
	assert(err != nil && strings.Contains(err.Error(), "目标平台"), "accepted wrong architecture: %v", err)

	v1, err := upload(state.ID, *first, f)
	check(err)
	current = detail(state.ID)
	assert(!current.Status.Installed && current.Active == nil, "upload installed a service")
	result := action(state.ID, "deploy", v1)
	assert(result.Health == "http", "first deployment did not check HTTP: %+v", result)
	current = detail(state.ID)
	assert(current.Status.Enabled, "first deployment did not enable autostart")
	initial := getReport(state.Port)
	assert(initial.Version == "fixture-v1" && initial.Cwd == state.DataDir && slices.Equal(initial.Args, args) &&
		initial.Env == envValue && initial.Token != "", "first fixture report: %+v", initial)
	state.Token = initial.Token
	assert(slices.Contains(current.EnvNames, "FIXTURE_ENV"), "environment variable name missing")
	var serviceLogs struct{ Log string }
	check(post("/native-services/logs", map[string]string{"id": state.ID}, &serviceLogs))
	assert(strings.Contains(serviceLogs.Log, "native service fixture fixture-v1"), "fixture log missing: %s", serviceLogs.Log)

	otherPort := freePort()
	state.OtherID = save("", "native fixture isolation", otherPort, "", map[string]string{
		"FIXTURE_OTHER_DATA": filepath.Join("..", "..", state.ID, "data", "native-token"),
	}, false)
	writeState(state)
	// A worker without an HTTP endpoint is still deployable.
	check(post("/native-services/save", map[string]any{
		"id": state.OtherID, "name": "native fixture isolation", "args": args,
	}, nil))
	otherVersion, err := upload(state.OtherID, *first, f)
	check(err)
	assert(action(state.OtherID, "deploy", otherVersion).Health == "process", "expected a process-only startup check")
	assert(getReport(otherPort).OtherDataDenied, "a service could read another service's data")
	action(state.OtherID, "uninstall", "")

	v2Body, err := os.ReadFile(*second)
	check(err)
	v2, err := upload(state.ID, *second, v2Body)
	check(err)
	assert(getReport(state.Port).Version == "fixture-v1", "upload stopped or replaced the active service")
	protected := filepath.Join("..", "versions", v1)
	if runtime.GOOS == "windows" {
		protected += ".exe"
	}
	save(state.ID, "native fixture", state.Port, "", map[string]string{"FIXTURE_PROTECTED_PROGRAM": protected}, true)
	action(state.ID, "deploy", v2)
	upgraded := getReport(state.Port)
	assert(upgraded.Version == "fixture-v2" && upgraded.Token == state.Token && upgraded.ProgramWriteDenied, "upgrade or program permissions: %+v", upgraded)

	blocker, err := net.Listen("tcp4", "127.0.0.1:0")
	check(err)
	save(state.ID, "native fixture", blocker.Addr().(*net.TCPAddr).Port, "", nil, false)
	failed := runAction(state.ID, "deploy", v1)
	_ = blocker.Close()
	assert(failed.Phase == "failed" && strings.Contains(failed.Message, "端口") && strings.Contains(failed.Message, "已恢复"), "occupied port: %+v", failed)

	save(state.ID, "native fixture", state.Port, "exit", nil, false)
	failed = runAction(state.ID, "deploy", v1)
	assert(failed.Phase == "failed" && strings.Contains(failed.Message, "已恢复"), "startup exit: %+v", failed)

	save(state.ID, "native fixture", state.Port, "unhealthy", nil, false)
	assert(getReport(state.Port).Version == "fixture-v2", "saving draft changed running service")
	failed = runAction(state.ID, "deploy", v1)
	assert(failed.Phase == "failed" && strings.Contains(failed.Message, "HTTP 503") && strings.Contains(failed.Message, "已恢复"), "failed health probe: %+v", failed)
	current = detail(state.ID)
	assert(current.Active.ID == v2 && current.Status.State == "running" && current.Status.Enabled &&
		getReport(state.Port).Token == state.Token, "auto rollback did not restore the version, data, or autostart")

	action(state.ID, "rollback", v1)
	assert(getReport(state.Port).Version == "fixture-v1", "manual rollback did not use the requested version")
	action(state.ID, "stop", "")
	assert(detail(state.ID).Status.State == "stopped", "stop did not stop process")
	action(state.ID, "start", "")
	action(state.ID, "restart", "")
	assert(getReport(state.Port).Token == state.Token, "start or restart changed the persistent data")

	state.Version, state.Candidate = v1, v2
	writeState(state)
	if *phase == "full" {
		uninstall(state)
	}
	log.Printf("native service %s passed (%s)", state.ID, *phase)
}

func verifyMoved(state fixtureState) {
	current := detail(state.ID)
	expected := filepath.Join(*install, "run", "native-services", state.ID, "data")
	assert(current.DataDir == expected && current.Status.State == "running" && current.Status.Enabled &&
		current.Active.ID == state.Version, "service was not retained at %s: %+v", expected, current)
	r := getReport(state.Port)
	assert(r.Cwd == expected && r.Token == state.Token && r.Version == "fixture-v1", "moved runtime: %+v", r)
	if *phase == "migrated" {
		action(state.ID, "restart", "")
		assert(getReport(state.Port).Token == state.Token, "restart after migration changed data")
	}
	log.Printf("native service %s passed (%s)", state.ID, *phase)
}

func interrupt(state fixtureState) {
	save(state.ID, "native fixture", state.Port, "unhealthy", nil, false)
	var result struct{ OperationID string }
	check(post("/native-services/action", map[string]string{"id": state.ID, "action": "deploy", "version": state.Candidate}, &result))
	probeURL := fmt.Sprintf("http://127.0.0.1:%d/report", state.Port)
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); {
		service := detail(state.ID)
		if service.Last != nil && service.Last.ID == result.OperationID && service.Last.Phase == "changing" && service.Last.Busy {
			if response, err := client.Get(probeURL); err == nil {
				var actual report
				err = json.NewDecoder(response.Body).Decode(&actual)
				_ = response.Body.Close()
				if err == nil && actual.Version == "fixture-v2" {
					log.Printf("candidate started, deployment is awaiting its health check")
					return
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Fatalf("no interrupted deployment to verify: %+v", detail(state.ID).Last)
}

func verifyInterruptedRecovery(state fixtureState) {
	service := detail(state.ID)
	assert(service.Active.ID == state.Version && service.Status.Enabled && service.Status.State == "running" &&
		service.Last.Phase == "failed" && strings.Contains(service.Last.Message, "版本切换中断") &&
		strings.Contains(service.Last.Message, "已恢复"), "interrupted deployment did not restore the previous service: %+v", service.Last)
	r := getReport(state.Port)
	assert(r.Version == "fixture-v1" && r.Token == state.Token, "wrong service after interruption: %+v", r)
	log.Printf("native service %s recovered after JarMaster process exit", state.ID)
}

func readState() fixtureState {
	data, err := os.ReadFile(*statePath)
	check(err)
	var state fixtureState
	check(json.Unmarshal(data, &state))
	return state
}

func uninstall(state fixtureState) {
	action(state.ID, "uninstall", "")
	current := detail(state.ID)
	assert(!current.Status.Installed && current.Active.ID == state.Version, "uninstall lost the version or kept the service")
	data, err := os.ReadFile(filepath.Join(current.DataDir, "native-token"))
	check(err)
	assert(string(data) == state.Token, "uninstall did not preserve data")
	action(state.ID, "rollback", state.Version)
	assert(getReport(state.Port).Token == state.Token, "reinstall did not preserve data")
	action(state.ID, "uninstall", "")
}

func freePort() int {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	check(err)
	port := l.Addr().(*net.TCPAddr).Port
	check(l.Close())
	return port
}

func save(id, name string, port int, mode string, extra map[string]string, auto bool) string {
	env := map[string]string{"FIXTURE_PORT": strconv.Itoa(port), "FIXTURE_MODE": mode, "FIXTURE_ENV": envValue}
	for key, value := range extra {
		env[key] = value
	}
	var result struct{ ID string }
	check(post("/native-services/save", map[string]any{
		"id": id, "name": name, "args": args, "env": env, "autostart": auto,
		"health": map[string]any{"port": port, "path": "/health"},
	}, &result))
	return result.ID
}

func detail(id string) service {
	var result struct{ Service service }
	check(post("/native-services/detail", map[string]string{"id": id}, &result))
	return result.Service
}

func upload(id, name string, data []byte) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filepath.Base(name))
	if err != nil {
		return "", err
	}
	_, err = part.Write(data)
	if err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	var result struct{ Version version }
	err = request("/native-services/upload/"+id, writer.FormDataContentType(), &body, &result)
	return result.Version.ID, err
}

func action(id, name, version string) operation {
	result := runAction(id, name, version)
	assert(result.Phase == "succeeded", "operation %s failed: %+v", name, result)
	return result
}

func runAction(id, name, version string) operation {
	var result struct{ OperationID string }
	check(post("/native-services/action", map[string]string{"id": id, "action": name, "version": version}, &result))
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		service := detail(id)
		if service.Last != nil && service.Last.ID == result.OperationID && !service.Last.Busy {
			return *service.Last
		}
		time.Sleep(300 * time.Millisecond)
	}
	log.Fatalf("operation %s timed out: %+v", name, detail(id).Last)
	return operation{}
}

func getReport(port int) report {
	r, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/report", port))
	check(err)
	defer r.Body.Close()
	assert(r.StatusCode == 200, "report HTTP %d", r.StatusCode)
	var result report
	check(json.NewDecoder(r.Body).Decode(&result))
	return result
}

func post(path string, data any, result any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return request(path, "application/json", bytes.NewReader(body), result)
}

func request(path, mime string, body io.Reader, result any) error {
	response, err := client.Post(*apiBase+path, mime, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var envelope struct {
		Code int
		Msg  string
		Data json.RawMessage
	}
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("%s: HTTP %d: %w", path, response.StatusCode, err)
	}
	if response.StatusCode != 200 || envelope.Code != 0 {
		return fmt.Errorf("%s: %s", path, envelope.Msg)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(envelope.Data, result)
}

func writeState(state fixtureState) {
	data, err := json.Marshal(state)
	check(err)
	check(os.WriteFile(*statePath, data, 0600))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func assert(ok bool, format string, args ...any) {
	if !ok {
		log.Fatalf(format, args...)
	}
}
