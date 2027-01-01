package debug

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
)

type fakeProfileSource struct {
	calls   int
	capture io.ReadCloser
}

func (f *fakeProfileSource) CheckSessionAccess(context.Context, string) error { return nil }
func (f *fakeProfileSource) CaptureAgentctlProfile(context.Context, string, string) (io.ReadCloser, error) {
	f.calls++
	if f.capture != nil {
		return f.capture, nil
	}
	return io.NopCloser(strings.NewReader("profile")), nil
}

func TestAgentctlProfileRejectsInvalidRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &fakeProfileSource{}
	router := gin.New()
	RegisterAgentctlProfileRoutes(router.Group("/debug"), source, nil)
	for _, path := range []string{"/debug/agentctl/sessions/s/heap?gc=1", "/debug/agentctl/sessions/s/heap?%zz=1", "/debug/agentctl/sessions/s/cmdline"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", path, response.Code)
		}
	}
	if source.calls != 0 {
		t.Fatal("invalid request reached agentctl")
	}
}

func TestAgentctlProfileRequiresAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &fakeProfileSource{}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		role := authn.RoleMember
		if c.Request.Header.Get("X-Test-Admin") == "yes" {
			role = authn.RoleAdmin
		}
		authn.SetOnGin(c, authn.Identity{UserID: "test", Role: role})
		c.Next()
	})
	RegisterAgentctlProfileRoutes(router.Group("/debug", authn.RequireAdmin()), source, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/s/heap", nil))
	if response.Code != http.StatusForbidden || source.calls != 0 {
		t.Fatalf("member: %d calls %d", response.Code, source.calls)
	}
}

type blockingProfileSource struct{ entered, release chan struct{} }

func (f *blockingProfileSource) CheckSessionAccess(context.Context, string) error { return nil }
func (f *blockingProfileSource) CaptureAgentctlProfile(context.Context, string, string) (io.ReadCloser, error) {
	close(f.entered)
	<-f.release
	return nil, errors.New("unavailable")
}

func TestAgentctlProfileLimitsConcurrentCaptures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &blockingProfileSource{entered: make(chan struct{}), release: make(chan struct{})}
	router := gin.New()
	RegisterAgentctlProfileRoutes(router.Group("/debug"), source, nil)
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/s/heap", nil))
		close(done)
	}()
	<-source.entered
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/s/heap", nil))
	close(source.release)
	<-done
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d", response.Code)
	}
}

func TestAgentctlProfileServesAdminCapture(t *testing.T) {
	gin.SetMode(gin.TestMode)
	file, err := os.CreateTemp(t.TempDir(), "capture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("profile"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	source := &fakeProfileSource{capture: file}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "test", Role: authn.RoleAdmin})
		c.Next()
	})
	RegisterAgentctlProfileRoutes(router.Group("/debug", authn.RequireAdmin()), source, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/s/heap", nil))
	if response.Code != http.StatusOK || response.Body.String() != "profile" || response.Header().Get("X-Kandev-Profile-Scope") != "process" || response.Header().Get("Content-Length") != "7" {
		t.Fatalf("capture: status=%d headers=%v body=%q", response.Code, response.Header(), response.Body.String())
	}
}
