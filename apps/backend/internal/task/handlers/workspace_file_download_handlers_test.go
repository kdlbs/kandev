package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/auth/authn"
)

const downloadServerTimeout = 80 * time.Millisecond

// startDownloadRoute serves the real route behind a server with short deadlines.
// The X-Test-User header selects the caller's identity.
func startDownloadRoute(t *testing.T, agentctl http.HandlerFunc) (string, *lifecycle.AgentExecution) {
	t.Helper()
	upstream := httptest.NewServer(agentctl)
	t.Cleanup(upstream.Close)
	mgr := managerWithSessionExecution(t, upstream.URL, "sess-b")
	execution, ok := mgr.GetExecutionBySessionID("sess-b")
	require.True(t, ok)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(authn.WithIdentity(c.Request.Context(),
			authn.Identity{UserID: c.GetHeader("X-Test-User"), Role: authn.RoleMember}))
	})
	RegisterWorkspaceFileRoutes(router, newForeignProcessHandlers(t, mgr))
	server := httptest.NewUnstartedServer(router)
	server.Config.ReadTimeout = downloadServerTimeout
	server.Config.WriteTimeout = downloadServerTimeout
	server.Start()
	t.Cleanup(server.Close)
	return server.URL + "/api/v1/task-sessions/sess-b/workspace/files/content", execution
}

func fetchDownload(t *testing.T, method, target, userID string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	require.NoError(t, err)
	for key, values := range header {
		req.Header[key] = values
	}
	req.Header.Set("X-Test-User", userID)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestWorkspaceFileDownloadOutlivesServerTimeouts(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "8")
		for range 4 {
			_, _ = io.WriteString(w, "ab")
			w.(http.Flusher).Flush()
			time.Sleep(downloadServerTimeout)
		}
	})
	resp := fetchDownload(t, http.MethodGet, target+"?path=a.dump", "user-b", nil)
	content, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "abababab", string(content))
}

func TestWorkspaceFileDownloadRelaysRangesAsAttachments(t *testing.T) {
	var seen http.Header
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Range", "bytes 2-3/4")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Set-Cookie", "leak=1")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusPartialContent)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "cd")
		}
	})
	target += "?repo=api&path=" + url.QueryEscape(`dir/résumé "final".html`)
	header := http.Header{"Range": {"bytes=2-"}, "If-Range": {`"v1"`}, "Cookie": {"session=secret"}}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		resp := fetchDownload(t, method, target, "user-b", header)
		require.Equal(t, http.StatusPartialContent, resp.StatusCode)
		require.Equal(t, "bytes 2-3/4", resp.Header.Get("Content-Range"))
		require.Equal(t, `"v1"`, resp.Header.Get("ETag"))
		require.Equal(t, "2", resp.Header.Get("Content-Length"))
		require.Equal(t, "application/octet-stream", resp.Header.Get("Content-Type"))
		require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
		require.Equal(t, "private, no-store", resp.Header.Get("Cache-Control"))
		require.Equal(t, "attachment; filename*=utf-8''r%C3%A9sum%C3%A9%20%22final%22.html", resp.Header.Get("Content-Disposition"))
		require.Empty(t, resp.Header.Get("Set-Cookie"))
		require.Equal(t, "bytes=2-", seen.Get("Range"))
		require.Equal(t, `"v1"`, seen.Get("If-Range"))
		require.Empty(t, seen.Get("Cookie"))
	}
}

func TestWorkspaceFileDownloadRefusals(t *testing.T) {
	var reached atomic.Int32
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		if r.URL.Query().Get("path") == "broken" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set(agentctltypes.WorkspaceDownloadReasonHeader, agentctltypes.WorkspaceDownloadReasonFileNotFound)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"file not found"}`)
	})
	require.Equal(t, http.StatusNotFound, fetchDownload(t, http.MethodGet, target+"?path=a", "user-a", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, fetchDownload(t, http.MethodGet, target, "user-b", nil).StatusCode)
	require.Zero(t, reached.Load(), "refusals must land before agentctl is contacted")

	missing := fetchDownload(t, http.MethodGet, target+"?path=a", "user-b", nil)
	body, err := io.ReadAll(missing.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, missing.StatusCode)
	require.Contains(t, string(body), "file not found")
	require.Empty(t, missing.Header.Get("Content-Disposition"), "an error must never be saved as the file")
	require.Equal(t, http.StatusBadGateway, fetchDownload(t, http.MethodGet, target+"?path=broken", "user-b", nil).StatusCode)
}

func TestWorkspaceFileDownloadNeverLooksCompleteWhenTruncated(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = io.WriteString(w, strings.Repeat("x", 500_000))
	})
	resp := fetchDownload(t, http.MethodGet, target+"?path=a", "user-b", nil)
	_, err := io.ReadAll(resp.Body)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestWorkspaceFileDownloadLeavesTheClientReplaceable(t *testing.T) {
	resume := make(chan struct{})
	finish := sync.OnceFunc(func() { close(resume) })
	target, execution := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		_, _ = io.WriteString(w, "ab")
		w.(http.Flusher).Flush()
		<-resume
		_, _ = io.WriteString(w, "cd")
	})
	t.Cleanup(finish)
	resp := fetchDownload(t, http.MethodGet, target+"?path=a", "user-b", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	field := reflect.ValueOf(execution).Elem().FieldByName("agentctlLifecycleMu")
	lifecycleMu := (*sync.RWMutex)(unsafe.Pointer(field.UnsafeAddr()))
	require.True(t, lifecycleMu.TryLock(), "a replacement must not wait for the download")
	lifecycleMu.Unlock()

	finish()
	content, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "abcd", string(content))
}
