package lifecycle

import (
	"bytes"
	"compress/gzip"
	"encoding/json"

	"context"
	"errors"
	"github.com/gin-gonic/gin"
	agentapi "github.com/kandev/kandev/internal/agentctl/server/api"
	agentconfig "github.com/kandev/kandev/internal/agentctl/server/config"
	agentprocess "github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/auth/authn"
	debughandlers "github.com/kandev/kandev/internal/debug"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

func TestAgentctlProfileReleasesLeaseAfterCapture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(gzipFixture(t, "profile")) }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	execution := &AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	file, err := manager.CaptureAgentctlProfile(t.Context(), "profile-session", "heap")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if !execution.agentctlLifecycleMu.TryLock() {
		t.Fatal("profile capture retained lifecycle lock after returning")
	}
	execution.agentctlLifecycleMu.Unlock()
	data, err := io.ReadAll(file)
	if err != nil || !bytes.Equal(data, gzipFixture(t, "profile")) {
		t.Fatalf("capture = %q, %v", data, err)
	}
}

func TestAgentctlProfileRejectsUnavailableAndBusy(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	execution := &AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	_, err = manager.CaptureAgentctlProfile(t.Context(), "profile-session", "heap")
	var profileErr *AgentctlProfileError
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("helper 404: %v", err)
	}
	execution.agentctlLifecycleMu.Lock()
	_, err = manager.CaptureAgentctlProfile(t.Context(), "profile-session", "heap")
	execution.agentctlLifecycleMu.Unlock()
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("busy: %v", err)
	}
}

func TestAgentctlProfileRemovesCaptureOnClose(t *testing.T) {
	setProfileTempDir(t, t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(gzipFixture(t, "profile")) }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}); err != nil {
		t.Fatal(err)
	}
	capture, err := manager.CaptureAgentctlProfile(t.Context(), "profile-session", "heap")
	if err != nil {
		t.Fatal(err)
	}
	path := capture.(*profileFile).dir
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if err := capture.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("capture directory remains: %v", err)
	}
}

func TestAgentctlProfileCancelReleasesLease(t *testing.T) {
	entered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		close(entered)
		<-r.Context().Done()
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	execution := &AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		body, err := manager.CaptureAgentctlProfile(ctx, "profile-session", "heap")
		if body != nil {
			_ = body.Close()
		}
		done <- err
	}()
	<-entered
	cancel()
	if err := <-done; err == nil {
		t.Fatal("canceled capture succeeded")
	}
	if !execution.agentctlLifecycleMu.TryLock() {
		t.Fatal("canceled capture retained lifecycle lock")
	}
	execution.agentctlLifecycleMu.Unlock()
}

func TestAgentctlProfileWithInstanceServer(t *testing.T) {
	t.Setenv("KANDEV_DEBUG_PPROF_ENABLED", "true")
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	cfg := &agentconfig.InstanceConfig{WorkDir: t.TempDir(), AuthToken: "test-token"}
	server := agentapi.NewServer(cfg, agentprocess.NewManager(cfg, log), nil, nil, log)
	helper := httptest.NewServer(server.Router())
	defer helper.Close()
	u, _ := url.Parse(helper.URL)
	port, _ := strconv.Atoi(u.Port())
	manager := newTestManager(t)
	if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log, agentctlclient.WithAuthToken("test-token"))}); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "test", Role: authn.RoleAdmin})
		c.Next()
	})
	debughandlers.RegisterAgentctlProfileRoutes(router.Group("/debug", authn.RequireAdmin()), manager, nil)
	for _, profile := range []string{"heap", "allocs", "memory"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/profile-session/"+profile, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status %d", profile, response.Code)
		}
		if profile == "memory" {
			var value map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || value["heap_alloc_mb"] == nil {
				t.Fatalf("memory: %v", err)
			}
			continue
		}
		compressed, err := gzip.NewReader(bytes.NewReader(response.Body.Bytes()))
		if err != nil {
			t.Fatalf("%s gzip: %v", profile, err)
		}
		data, err := io.ReadAll(compressed)
		_ = compressed.Close()
		if err != nil || len(data) == 0 {
			t.Fatalf("%s profile: %v", profile, err)
		}
	}
}

func TestAgentctlProfileRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa((1<<20)+1))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}); err != nil {
		t.Fatal(err)
	}
	body, err := manager.CaptureAgentctlProfile(t.Context(), "profile-session", "memory")
	if body != nil {
		_ = body.Close()
		t.Fatal("oversized profile succeeded")
	}
	var profileErr *AgentctlProfileError
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusBadGateway {
		t.Fatalf("got %v", err)
	}
}

func TestAgentctlProfileDeadlineReturnsGatewayTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = manager.CaptureAgentctlProfile(ctx, "profile-session", "heap")
	var profileErr *AgentctlProfileError
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusGatewayTimeout {
		t.Fatalf("deadline: %v", err)
	}
}

type blockedProfileWriter struct {
	header  http.Header
	entered chan struct{}
	release chan struct{}
}

func (w *blockedProfileWriter) Header() http.Header { return w.header }
func (w *blockedProfileWriter) WriteHeader(int)     {}
func (w *blockedProfileWriter) Write(p []byte) (int, error) {
	close(w.entered)
	<-w.release
	return len(p), nil
}

func TestAgentctlProfileSlowReaderDoesNotBlockSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(gzipFixture(t, "profile")) }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	execution := &AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	debughandlers.RegisterAgentctlProfileRoutes(router.Group("/debug"), manager, nil)
	writer := &blockedProfileWriter{header: make(http.Header), entered: make(chan struct{}), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/profile-session/heap", nil))
		close(done)
	}()
	<-writer.entered
	if !execution.agentctlLifecycleMu.TryLock() {
		close(writer.release)
		<-done
		t.Fatal("slow download blocks lifecycle writer")
	}
	execution.agentctlLifecycleMu.Unlock()
	_, release := execution.AcquireAgentCtlClient()
	release()
	close(writer.release)
	<-done
}

func TestAgentctlProfileTempDirectoryFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(gzipFixture(t, "profile")) }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}); err != nil {
		t.Fatal(err)
	}
	setProfileTempDir(t, missing)
	body, err := manager.CaptureAgentctlProfile(t.Context(), "profile-session", "heap")
	if body != nil {
		_ = body.Close()
		t.Fatal("capture unexpectedly succeeded")
	}
	var profileErr *AgentctlProfileError
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("temporary directory failure: %v", err)
	}
}

type failedProfileWriter struct{}

func (failedProfileWriter) Write([]byte) (int, error) {
	return 0, &os.PathError{Op: "write", Path: "private", Err: syscall.ENOSPC}
}

func TestAgentctlProfileFileWriteFailure(t *testing.T) {
	err := copyAgentctlProfile(context.Background(), failedProfileWriter{}, strings.NewReader("profile"), 1024)
	var profileErr *AgentctlProfileError
	if !errors.As(err, &profileErr) || profileErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("file write failure: %v", err)
	}
}

func gzipFixture(t *testing.T, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, _ = writer.Write([]byte(content))
	if err := writer.Close(); err != nil {
		t.Error(err)
	}
	return buffer.Bytes()
}

func TestAgentctlProfileRejectsIncompatiblePayloads(t *testing.T) {
	compressed := gzipFixture(t, "profile")
	for _, tc := range []struct{ name, profile, body string }{
		{"empty heap", "heap", ""},
		{"html heap", "heap", "<!doctype html><title>app</title>"},
		{"truncated allocs", "allocs", string(compressed[:len(compressed)-4])},
		{"empty compressed heap", "heap", string(gzipFixture(t, ""))},
		{"empty memory", "memory", ""},
		{"html memory", "memory", "<!doctype html>"},
		{"malformed memory", "memory", `{"heap_alloc_mb":`},
		{"unrelated json", "memory", `{"status":"ok"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			setProfileTempDir(t, temp)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) }))
			defer server.Close()
			u, _ := url.Parse(server.URL)
			port, _ := strconv.Atoi(u.Port())
			log, err := logger.NewFromZap(zap.NewNop())
			if err != nil {
				t.Fatal(err)
			}
			manager := newTestManager(t)
			if err := manager.executionStore.Add(&AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient(u.Hostname(), port, log)}); err != nil {
				t.Fatal(err)
			}
			body, err := manager.CaptureAgentctlProfile(t.Context(), "profile-session", tc.profile)
			if body != nil {
				_ = body.Close()
			}
			var profileErr *AgentctlProfileError
			if !errors.As(err, &profileErr) || profileErr.Status != http.StatusBadGateway {
				t.Fatalf("got %v", err)
			}
			if left, _ := filepath.Glob(filepath.Join(temp, "kandev-agentctl-profile-*")); len(left) != 0 {
				t.Fatalf("capture left behind: %v", left)
			}
		})
	}
}

// setProfileTempDir points every platform's temporary-directory variable at dir.
func setProfileTempDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}
