package backendapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
)

func TestAgentctlProfileRouteRequiresExplicitProfiling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		enabled, dev bool
		want         int
	}{{false, true, http.StatusNotFound}, {true, false, http.StatusUnauthorized}} {
		router := gin.New()
		registerAgentctlProfileRoute(routeParams{router: router, lifecycleMgr: &lifecycle.Manager{}, devMode: tc.dev, pprofEnabled: tc.enabled})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/debug/agentctl/sessions/s/heap", nil))
		if response.Code != tc.want {
			t.Fatalf("enabled=%v dev=%v: got %d want %d", tc.enabled, tc.dev, response.Code, tc.want)
		}
	}
}
