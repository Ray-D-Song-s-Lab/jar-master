package commands_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"
	"jarmaster-go/cli/agentcli"
	"jarmaster-go/util/routeutil"
)

// TestCLICoversAllRegisteredBackendRoutes audits 100% parity between every route
// registered in routeutil.InitRouter and the Agent CLI command registry.
func TestCLICoversAllRegisteredBackendRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	routeutil.InitRouter(engine)

	reg := agentcli.BuildRegistry()
	covered := make(map[string]bool)
	for _, cmd := range reg.AllCommands() {
		for _, ep := range cmd.Endpoints {
			covered[ep.Method+" "+ep.Path] = true
		}
	}

	var missing []string
	for _, rt := range engine.Routes() {
		key := fmt.Sprintf("%s %s", rt.Method, rt.Path)
		if !covered[key] {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("CLI 未覆盖以下 %d 个后端路由:\n  %v", len(missing), missing)
	}
}
