package metrics

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"jarmaster-go/db/servicemetric"

	"github.com/gin-gonic/gin"
)

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "jarmaster-metrics-api-test-")
	if err != nil {
		panic(err)
	}
	previous, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err := os.Chdir(root); err != nil {
		panic(err)
	}
	code := m.Run()
	if store, err := servicemetric.Default(); err == nil {
		_ = store.Close()
	}
	_ = os.Chdir(previous)
	_ = os.RemoveAll(root)
	os.Exit(code)
}

func TestHistoryHandlerCurrentMetrics(t *testing.T) {
	store, err := servicemetric.Default()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	const memory = 32 << 20
	if err := store.InsertBatch([]servicemetric.Sample{{ServiceType: servicemetric.ServiceNative, ServiceID: "n1", TS: now, CPUPercent: 12.5, MemBytes: memory}}); err != nil {
		t.Fatal(err)
	}
	cache := servicemetric.DefaultCache()
	cache.Update(map[string]servicemetric.Preview{
		servicemetric.Key(servicemetric.ServiceNative, "n1"): {TS: now, CPUPercent: 12.5, MemBytes: memory},
	})
	t.Cleanup(func() { cache.Update(nil) })
	r := gin.New()
	r.POST("/api/metrics/history", HistoryHandler)
	req := httptest.NewRequest(http.MethodPost, "/api/metrics/history", bytes.NewBufferString(`{"serviceType":"native","serviceId":"n1","range":"1h"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var payload struct {
		Code int `json:"code"`
		Data struct {
			Latest servicemetric.Preview `json:"latest"`
			Points []servicemetric.Point `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || payload.Code != 0 || payload.Data.Latest.MemBytes != memory || payload.Data.Latest.CPUPercent != 12.5 || len(payload.Data.Points) != 1 {
		t.Fatalf("unexpected metrics response: %s", w.Body.String())
	}
}

func TestHistoryHandlerValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/metrics/history", HistoryHandler)

	cases := []string{
		`{"serviceType":"unknown","serviceId":"p1","range":"1h"}`,
		`{"serviceType":"jar","serviceId":"","range":"1h"}`,
		`{"serviceType":"jar","serviceId":"p1","range":"7d"}`,
	}
	for _, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/metrics/history", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var payload struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal response failed: %v", err)
		}
		if payload.Code == 0 {
			t.Fatalf("expected non-zero error code for invalid body %s", body)
		}
	}
}
