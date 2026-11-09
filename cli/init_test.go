package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/kardianos/service"
)

type fakeServiceController struct {
	status     service.Status
	statusErr  error
	installErr error
	startErr   error
	installs   int
	starts     int
}

func (f *fakeServiceController) Status() (service.Status, error) { return f.status, f.statusErr }
func (f *fakeServiceController) Install() error                  { f.installs++; return f.installErr }
func (f *fakeServiceController) Start() error                    { f.starts++; return f.startErr }

func TestRunInit(t *testing.T) {
	tests := []struct {
		name         string
		controller   fakeServiceController
		readyErr     error
		wantInstalls int
		wantStarts   int
		wantErr      bool
	}{
		{name: "not installed", controller: fakeServiceController{statusErr: service.ErrNotInstalled}, wantInstalls: 1, wantStarts: 1},
		{name: "stopped", controller: fakeServiceController{status: service.StatusStopped}, wantStarts: 1},
		{name: "running", controller: fakeServiceController{status: service.StatusRunning}},
		{name: "install failure", controller: fakeServiceController{statusErr: service.ErrNotInstalled, installErr: errors.New("install")}, wantInstalls: 1, wantErr: true},
		{name: "start failure", controller: fakeServiceController{status: service.StatusStopped, startErr: errors.New("start")}, wantStarts: 1, wantErr: true},
		{name: "readiness failure", controller: fakeServiceController{status: service.StatusRunning}, readyErr: errors.New("not ready"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller := tt.controller
			_, err := RunInit(&controller, func() error { return nil }, func() (string, error) { return "http://127.0.0.1:18555/", tt.readyErr })
			if (err != nil) != tt.wantErr {
				t.Fatalf("RunInit error = %v, wantErr %v", err, tt.wantErr)
			}
			if controller.installs != tt.wantInstalls || controller.starts != tt.wantStarts {
				t.Fatalf("install/start = %d/%d, want %d/%d", controller.installs, controller.starts, tt.wantInstalls, tt.wantStarts)
			}
		})
	}
}

func TestRunInitStopsWhenPreparationFails(t *testing.T) {
	controller := fakeServiceController{status: service.StatusStopped}
	_, err := RunInit(&controller, func() error { return errors.New("jre install failed") }, func() (string, error) {
		return "http://127.0.0.1:18555/", nil
	})
	if err == nil {
		t.Fatal("expected preparation failure")
	}
	if controller.starts != 0 {
		t.Fatalf("service started despite preparation failure: %d", controller.starts)
	}
}

func TestLocalAddress(t *testing.T) {
	if got := localAddress("", ""); got != "http://127.0.0.1:18555/" {
		t.Fatalf("default address = %q", got)
	}
	if got := localAddress("19000", "/jarmaster"); got != "http://127.0.0.1:19000/jarmaster/" {
		t.Fatalf("custom address = %q", got)
	}
}

func TestWaitForHTTPReadyDoesNotWriteConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	if err := os.MkdirAll("run/resources", 0755); err != nil {
		t.Fatal(err)
	}
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	if err := os.WriteFile("run/resources/application.yml", []byte("jarmaster:\n  port: "+port+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, err := WaitForHTTPReady(); err != nil || got != server.URL+"/" {
		t.Fatalf("WaitForHTTPReady() = %q, %v", got, err)
	}
	if _, err := os.Stat("run/resources/application-custom.yml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("readiness check wrote configuration: %v", err)
	}
}
