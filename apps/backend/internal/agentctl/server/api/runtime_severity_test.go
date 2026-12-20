package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

func TestRuntimeSeverityGitStatusCancellationTimeoutAndBrokenRepository(t *testing.T) {
	repo := t.TempDir()
	runGitAPI(t, repo, "init", "--initial-branch=main")
	runGitAPI(t, repo, "config", "user.email", "test@example.com")
	runGitAPI(t, repo, "config", "user.name", "Runtime Severity")
	writeFileAPI(t, repo, "README.md", "tracked\n")
	runGitAPI(t, repo, "add", ".")
	runGitAPI(t, repo, "commit", "-m", "initial")

	cfg := &config.InstanceConfig{WorkDir: repo}
	server, observed := newDiagnosticTestServerAt(t, cfg, zapcore.DebugLevel)

	cancelRequest := func(requestContext context.Context) GitStatusResult {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/git/status?fresh=true", nil).WithContext(requestContext)
		rec := httptest.NewRecorder()
		server.Router().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var result GitStatusResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	canceledResult := cancelRequest(cancelled)
	require.Equal(t, "status_canceled", canceledResult.ErrorCode)
	cancelEntries := observed.FilterMessage("git status request canceled").All()
	require.Len(t, cancelEntries, 1)
	require.Equal(t, zapcore.DebugLevel, cancelEntries[0].Level)
	server.logGitStatusFailure(errors.Join(context.Canceled, errors.New("token=canary-secret")))
	cancelEntries = observed.FilterMessage("git status request canceled").All()
	require.Len(t, cancelEntries, 2)
	cancelFields := cancelEntries[1].ContextMap()
	require.NotContains(t, cancelFields, "error")
	require.NotContains(t, cancelFields, "token=canary-secret")

	fakeGitDir := t.TempDir()
	fakeGit := filepath.Join(fakeGitDir, "git")
	require.NoError(t, os.WriteFile(fakeGit, []byte("#!/bin/sh\nexec /bin/sleep 5\n"), 0o700))
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", fakeGitDir+string(os.PathListSeparator)+originalPath)
	tracker := server.procMgr.GetWorkspaceTracker()
	require.NotNil(t, tracker)
	tracker.SetGitEnvironment(os.Environ())
	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), 100*time.Millisecond)
	timeoutResult := cancelRequest(timeoutCtx)
	cancelTimeout()
	require.Equal(t, "status_timeout", timeoutResult.ErrorCode)
	timeoutEntries := observed.FilterMessage("git status failed").All()
	require.Len(t, timeoutEntries, 1)
	require.GreaterOrEqual(t, int(timeoutEntries[0].Level), int(zapcore.WarnLevel))

	t.Setenv("PATH", originalPath)
	tracker.SetGitEnvironment(os.Environ())
	require.NoError(t, os.Rename(filepath.Join(repo, ".git"), filepath.Join(repo, ".git-unavailable")))
	brokenResult := cancelRequest(context.Background())
	require.False(t, brokenResult.Success)
	require.Equal(t, "unavailable", brokenResult.StatusState)
	brokenEntries := observed.FilterMessage("git status failed").All()
	require.Len(t, brokenEntries, 2)
	require.GreaterOrEqual(t, int(brokenEntries[1].Level), int(zapcore.WarnLevel))
}
