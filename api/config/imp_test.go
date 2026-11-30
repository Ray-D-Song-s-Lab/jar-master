package config

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"jarmaster-go/util/versionutil"
)

func TestSystemHandlerVersion(t *testing.T) {
	r := gin.New()
	r.POST("/api/config/system", SystemHandler)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/config/system", nil))
	var response struct {
		Code int `json:"code"`
		Data struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Code != 0 || response.Data.Version != versionutil.Current() {
		t.Fatalf("unexpected version response: %s", w.Body.String())
	}
}
