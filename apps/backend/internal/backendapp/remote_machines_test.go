package backendapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/remotemachines"
)

// @covers AC-EXECUTORS-MACHINE-ENROLL-007.4
func TestRemoteMachinesDisabledRoutes404(t *testing.T) {
	cfg := &config.Config{}
	repos := &Repositories{RemoteMachines: &remotemachines.Store{}}
	service := newRemoteMachines(cfg, repos, nil, logger.Default())
	if service != nil {
		t.Fatal("service must not be built while features.remoteMachines is off")
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerRemoteMachineRoutes(routeParams{router: router, services: &Services{RemoteMachines: service}, log: logger.Default()})
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/remote-machines"},
		{http.MethodPost, "/api/v1/remote-machines/links"},
		{http.MethodGet, "/api/v1/remote-machines/links/x/secret"},
		{http.MethodGet, "/m/k7dm2x"},
		{http.MethodGet, "/api/v1/remote-machines/helpers/linux-amd64"},
		{http.MethodPost, "/api/v1/remote-machines/claims"},
		{http.MethodGet, "/api/v1/remote-machines/connect"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(route.method, route.path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", route.method, route.path, rec.Code)
		}
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-007.4
func TestDevWebProxyNeverServesRemoteMachineLinks(t *testing.T) {
	for path, want := range map[string]bool{"/m/k7dm2x": true, "/api/v1/x": true, "/settings": false, "/t/1": false} {
		if got := serverOnlyPath(path); got != want {
			t.Errorf("serverOnlyPath(%q) = %v, want %v", path, got, want)
		}
	}
}
