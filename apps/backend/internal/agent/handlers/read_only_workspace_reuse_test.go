package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type workspaceReuseReader struct {
	sessions      map[string]*models.TaskSession
	envs          map[string]*models.TaskEnvironment
	paths         map[string]map[string]string
	activeCleanup bool
}

func (r *workspaceReuseReader) GetTask(context.Context, string) (*models.Task, error) {
	return nil, nil
}

func (r *workspaceReuseReader) GetTaskSession(_ context.Context, id string) (*models.TaskSession, error) {
	if session := r.sessions[id]; session != nil {
		return session, nil
	}
	return nil, models.ErrTaskSessionNotFound
}

func (r *workspaceReuseReader) HasActiveTaskResourceCleanupJob(context.Context, string) (bool, error) {
	return r.activeCleanup, nil
}

func (r *workspaceReuseReader) GetTaskEnvironment(_ context.Context, id string) (*models.TaskEnvironment, error) {
	if env := r.envs[id]; env != nil {
		return env, nil
	}
	return nil, fmt.Errorf("task environment %s not found", id)
}

func (r *workspaceReuseReader) GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error) {
	return nil, nil
}

func (r *workspaceReuseReader) ListTaskSessionsByTaskEnvironment(_ context.Context, envID string) ([]*models.TaskSession, error) {
	var sessions []*models.TaskSession
	for _, session := range r.sessions {
		if session.TaskEnvironmentID == envID {
			sessions = append(sessions, session)
		}
	}
	return sessions, nil
}

func (r *workspaceReuseReader) GetTaskSessionWorkspacePathsByTaskEnvironment(_ context.Context, envID string) (map[string]string, error) {
	return r.paths[envID], nil
}

type workspaceReuseFixture struct {
	reader      *workspaceReuseReader
	mgr         *lifecycle.Manager
	liveServer  *httptest.Server
	foreignHits *atomic.Int32
	liveHits    *atomic.Int32
	failedHits  *atomic.Int32
}

func newWorkspaceReuseServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/api/v1/git/cumulative-diff":
			_, _ = w.Write([]byte(`{"success":true,"diff":"live diff"}`))
		case "/api/v1/git/log":
			_, _ = w.Write([]byte(`{"commits":[{"sha":"abc"}]}`))
		case "/api/v1/workspace/tree":
			_, _ = w.Write([]byte(`{"success":true,"root":{"name":"","path":"","is_dir":true,"children":[{"name":"live.go","path":"live.go","is_dir":false}]}}`))
		case "/api/v1/workspace/file/content":
			_, _ = w.Write([]byte(`{"success":true,"path":"live.go","content":"live content"}`))
		case "/api/v1/workspace/root-files":
			_, _ = w.Write([]byte(`{"supported":true,"files":[{"path":"live.go","size":4}],"truncated":false}`))
		case "/api/v1/workspace/search":
			_, _ = w.Write([]byte(`{"success":true,"results":[]}`))
		case "/api/v1/workspace/content-search":
			_, _ = w.Write([]byte(`{"success":true,"matches":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, hits
}

func newWorkspaceReuseFixture(t *testing.T, withLiveSibling bool) *workspaceReuseFixture {
	t.Helper()
	log := newTestLogger()
	liveServer, liveHits := newWorkspaceReuseServer(t)
	failedServer, failedHits := newWorkspaceReuseServer(t)
	foreignHits := &atomic.Int32{}
	foreignServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		foreignHits.Add(1)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(foreignServer.Close)

	envA := &models.TaskEnvironment{
		ID: "env-a", TaskID: "task-a", WorkspacePath: "/workspace/task-a",
		Repos: []*models.TaskEnvironmentRepo{{RepositoryID: "repo", WorktreePath: "/workspace/task-a", Status: "active"}},
	}
	envB := &models.TaskEnvironment{
		ID: "env-b", TaskID: "task-b", WorkspacePath: "/workspace/task-a",
		Repos: []*models.TaskEnvironmentRepo{{RepositoryID: "repo", WorktreePath: "/workspace/task-a", Status: "active"}},
	}
	reader := &workspaceReuseReader{
		sessions: map[string]*models.TaskSession{
			"session-live":    {ID: "session-live", TaskID: "task-a", TaskEnvironmentID: "env-a", State: models.TaskSessionStateRunning},
			"session-failed":  {ID: "session-failed", TaskID: "task-a", TaskEnvironmentID: "env-a", State: models.TaskSessionStateFailed},
			"session-foreign": {ID: "session-foreign", TaskID: "task-b", TaskEnvironmentID: "env-b", State: models.TaskSessionStateRunning},
		},
		envs: map[string]*models.TaskEnvironment{"env-a": envA, "env-b": envB},
		paths: map[string]map[string]string{
			"env-a": {"session-live": "/workspace/task-a", "session-failed": "/workspace/task-a"},
			"env-b": {"session-foreign": "/workspace/task-a"},
		},
	}
	mgr := newTestManager()
	mgr.SetExecutorProfileReader(reader)
	liveURL, _ := url.Parse(liveServer.URL)
	port, _ := strconv.Atoi(liveURL.Port())
	if withLiveSibling {
		liveExecution := &lifecycle.AgentExecution{
			ID: "exec-live", TaskID: "task-a", SessionID: "session-live",
			TaskEnvironmentID: "env-a", WorkspacePath: "/workspace/task-a",
			Status: v1.AgentStatusRunning,
		}
		liveExecution.SetAgentCtlClientForTesting(agentctl.NewClient(liveURL.Hostname(), port, log))
		if err := mgr.ExecutionStoreForTesting().Add(liveExecution); err != nil {
			t.Fatal(err)
		}
	}
	foreignURL, _ := url.Parse(foreignServer.URL)
	foreignPort, _ := strconv.Atoi(foreignURL.Port())
	foreignExecution := &lifecycle.AgentExecution{
		ID: "exec-foreign", TaskID: "task-b", SessionID: "session-foreign",
		TaskEnvironmentID: "env-b", WorkspacePath: "/workspace/task-a",
		Status: v1.AgentStatusRunning,
	}
	foreignExecution.SetAgentCtlClientForTesting(agentctl.NewClient(foreignURL.Hostname(), foreignPort, log))
	if err := mgr.ExecutionStoreForTesting().Add(foreignExecution); err != nil {
		t.Fatal(err)
	}
	// A failed session may retain a stale in-memory execution row when the
	// durable state has already moved to FAILED. Read-only workspace operations
	// must not treat that terminal execution as reusable; a live restored
	// execution on the same session remains valid.
	failedURL, _ := url.Parse(failedServer.URL)
	failedPort, _ := strconv.Atoi(failedURL.Port())
	failedExecution := &lifecycle.AgentExecution{
		ID: "exec-failed", TaskID: "task-a", SessionID: "session-failed",
		TaskEnvironmentID: "env-a", WorkspacePath: "/workspace/task-a",
		Status: v1.AgentStatusFailed,
	}
	failedExecution.SetAgentCtlClientForTesting(agentctl.NewClient(failedURL.Hostname(), failedPort, log))
	if err := mgr.ExecutionStoreForTesting().Add(failedExecution); err != nil {
		t.Fatal(err)
	}
	return &workspaceReuseFixture{
		reader: reader, mgr: mgr, liveServer: liveServer,
		foreignHits: foreignHits, liveHits: liveHits, failedHits: failedHits,
	}
}

func TestReadOnlyGitHandlersUseLiveCanonicalSiblingForFailedSession(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, true)
	handlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
		baseCommits: map[string]string{"session-failed": "base-sha"},
	}, newTestLogger())

	for _, tc := range []struct {
		name   string
		action string
		body   any
		check  func(*testing.T, map[string]any)
	}{
		{
			name: "cumulative diff", action: ws.ActionSessionCumulativeDiff,
			body: CumulativeDiffRequest{SessionID: "session-failed"},
			check: func(t *testing.T, payload map[string]any) {
				if payload["ready"] == false || payload["cumulative_diff"] == nil {
					t.Fatalf("cumulative diff payload = %#v", payload)
				}
			},
		},
		{
			name: "git commits", action: ws.ActionSessionGitCommits,
			body: GitCommitsRequest{SessionID: "session-failed", Limit: 5},
			check: func(t *testing.T, payload map[string]any) {
				if payload["ready"] == false || payload["commits"] == nil {
					t.Fatalf("git commits payload = %#v", payload)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, _ := ws.NewRequest("id", tc.action, tc.body)
			var response *ws.Message
			var err error
			if tc.action == ws.ActionSessionCumulativeDiff {
				response, err = handlers.wsCumulativeDiff(context.Background(), msg)
			} else {
				response, err = handlers.wsGitCommits(context.Background(), msg)
			}
			if err != nil || response == nil {
				t.Fatalf("response = (%#v, %v)", response, err)
			}
			var payload map[string]any
			if err := json.Unmarshal(response.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			tc.check(t, payload)
		})
	}
	if fixture.liveHits.Load() == 0 {
		t.Fatal("live sibling execution was not used")
	}
	if fixture.failedHits.Load() != 0 {
		t.Fatal("stale failed execution was reused instead of the live sibling")
	}
	if fixture.foreignHits.Load() != 0 {
		t.Fatal("foreign environment execution was used")
	}
}

func TestSharedGitReadsDoNotRequireExecAdmission(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, true)
	execDenied := errors.New("session exec denied")
	fixture.mgr.SetSessionExecAccessChecker(func(context.Context, string) error { return execDenied })
	gitHandlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
		baseCommits: map[string]string{"session-failed": "base-sha"},
	}, newTestLogger())

	for _, tc := range []struct {
		name   string
		action string
		body   any
	}{
		{name: "commits", action: ws.ActionSessionGitCommits, body: GitCommitsRequest{SessionID: "session-failed", Limit: 5}},
		{name: "cumulative diff", action: ws.ActionSessionCumulativeDiff, body: CumulativeDiffRequest{SessionID: "session-failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, _ := ws.NewRequest("id", tc.action, tc.body)
			var response *ws.Message
			var err error
			if tc.action == ws.ActionSessionGitCommits {
				response, err = gitHandlers.wsGitCommits(context.Background(), msg)
			} else {
				response, err = gitHandlers.wsCumulativeDiff(context.Background(), msg)
			}
			if err != nil || response == nil || response.Type == ws.MessageTypeError {
				t.Fatalf("shared history response = (%#v, %v)", response, err)
			}
		})
	}
	if fixture.liveHits.Load() == 0 {
		t.Fatal("shared history reads did not use the running workspace")
	}

	fileHandlers := NewWorkspaceFileHandlers(fixture.mgr, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionWorkspaceFileTreeGet, map[string]any{"session_id": "session-failed"})
	beforeFileRead := fixture.liveHits.Load()
	response, err := fileHandlers.wsGetFileTree(context.Background(), msg)
	if err == nil && (response == nil || response.Type != ws.MessageTypeError) {
		t.Fatalf("file read response = (%#v, %v), want exec denial", response, err)
	}
	if fixture.liveHits.Load() != beforeFileRead {
		t.Fatal("workspace file read reached the live agentctl after exec denial")
	}

	stopped := newWorkspaceReuseFixture(t, false)
	stopped.mgr.SetSessionExecAccessChecker(func(context.Context, string) error { return execDenied })
	stoppedHandlers := NewGitHandlers(stopped.mgr, &mockSessionReader{
		baseCommits: map[string]string{"session-live": "base-sha"},
	}, newTestLogger())
	msg, _ = ws.NewRequest("id", ws.ActionSessionGitCommits, GitCommitsRequest{SessionID: "session-live", Limit: 5})
	response, err = stoppedHandlers.wsGitCommits(context.Background(), msg)
	if !errors.Is(err, execDenied) {
		t.Fatalf("stopped workspace recovery error = %v, want exec denial (response %#v)", err, response)
	}
	msg, _ = ws.NewRequest("id", ws.ActionSessionCumulativeDiff, CumulativeDiffRequest{SessionID: "session-live"})
	response, err = stoppedHandlers.wsCumulativeDiff(context.Background(), msg)
	if !errors.Is(err, execDenied) {
		t.Fatalf("stopped workspace diff recovery error = %v, want exec denial (response %#v)", err, response)
	}
	stoppedFileHandlers := NewWorkspaceFileHandlers(stopped.mgr, newTestLogger())
	msg, _ = ws.NewRequest("id", ws.ActionWorkspaceFileTreeGet, map[string]any{"session_id": "session-live"})
	response, err = stoppedFileHandlers.wsGetFileTree(context.Background(), msg)
	if err == nil && (response == nil || response.Type != ws.MessageTypeError) {
		t.Fatalf("stopped workspace file read response = (%#v, %v), want exec denial", response, err)
	}
	if stopped.liveHits.Load() != 0 {
		t.Fatal("exec-denied recovery started a workspace operation")
	}
}

func TestReadOnlyWorkspaceFileHandlersUseLiveCanonicalSiblingForFailedSession(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, true)
	handlers := NewWorkspaceFileHandlers(fixture.mgr, newTestLogger())
	for _, tc := range []struct {
		name    string
		action  string
		payload any
		invoke  func(*WorkspaceFileHandlers, context.Context, *ws.Message) (*ws.Message, error)
	}{
		{name: "tree", action: ws.ActionWorkspaceFileTreeGet, payload: map[string]any{"session_id": "session-failed", "path": ""}, invoke: (*WorkspaceFileHandlers).wsGetFileTree},
		{name: "file content", action: ws.ActionWorkspaceFileContentGet, payload: map[string]any{"session_id": "session-failed", "path": "live.go"}, invoke: (*WorkspaceFileHandlers).wsGetFileContent},
		{name: "root files", action: ws.ActionWorkspaceRootFilesList, payload: map[string]any{"session_id": "session-failed"}, invoke: (*WorkspaceFileHandlers).wsListWorkspaceRootFiles},
		{name: "file search", action: ws.ActionWorkspaceFilesSearch, payload: map[string]any{"session_id": "session-failed", "query": "live"}, invoke: (*WorkspaceFileHandlers).wsSearchFiles},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, _ := ws.NewRequest("id", tc.action, tc.payload)
			response, err := tc.invoke(handlers, context.Background(), msg)
			if err != nil || response == nil || response.Type == ws.MessageTypeError {
				t.Fatalf("response = (%#v, %v)", response, err)
			}
		})
	}
	if fixture.liveHits.Load() == 0 {
		t.Fatal("live sibling execution was not used")
	}
	if fixture.failedHits.Load() != 0 {
		t.Fatal("stale failed execution was reused instead of the live sibling")
	}
	if fixture.foreignHits.Load() != 0 {
		t.Fatal("foreign environment execution was used")
	}
}

func TestReadOnlyWorkspaceHandlersFailClosedWhenNoSiblingIsLive(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, false)
	gitHandlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
		baseCommits: map[string]string{"session-failed": "base-sha"},
	}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionSessionCumulativeDiff, CumulativeDiffRequest{SessionID: "session-failed"})
	response, err := gitHandlers.wsCumulativeDiff(context.Background(), msg)
	if err != nil || response == nil {
		t.Fatalf("response = (%#v, %v)", response, err)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["ready"] != false || payload["reason"] != nil {
		t.Fatalf("unavailable shared workspace payload = %#v", payload)
	}
	fileHandlers := NewWorkspaceFileHandlers(fixture.mgr, newTestLogger())
	msg, _ = ws.NewRequest("id", ws.ActionWorkspaceFileTreeGet, map[string]any{"session_id": "session-failed"})
	response, err = fileHandlers.wsGetFileTree(context.Background(), msg)
	if err != nil || response == nil || response.Type != ws.MessageTypeError {
		t.Fatalf("failed tree response = (%#v, %v)", response, err)
	}
	if fixture.liveHits.Load() != 0 || fixture.failedHits.Load() != 0 {
		t.Fatal("terminal failed session reused a dead execution")
	}
	if fixture.foreignHits.Load() != 0 {
		t.Fatal("foreign environment execution was used")
	}
	if strings.Contains(string(response.Payload), "owner reclaim") {
		t.Fatalf("terminal response attempted owner reclaim: %s", response.Payload)
	}
}

func TestReadOnlyWorkspaceHandlersRejectSiblingWhileTaskCleanupIsActive(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, true)
	fixture.reader.activeCleanup = true
	execution, handled, err := fixture.mgr.ResolveReadOnlyWorkspaceExecution(
		context.Background(), "session-failed",
	)
	if execution != nil || !handled || err == nil {
		t.Fatalf("active cleanup resolution = (%#v, %t, %v)", execution, handled, err)
	}
	if !errors.Is(err, lifecycle.ErrSessionWorkspaceNotReady) ||
		!errors.Is(err, lifecycle.ErrTaskCleanupActive) {
		t.Fatalf("active cleanup error = %v", err)
	}
	if fixture.liveHits.Load() != 0 || fixture.failedHits.Load() != 0 {
		t.Fatal("active cleanup returned a workspace execution")
	}
}

func TestReadOnlyWorkspaceHandlersReuseLiveRestoredExecutionForFailedSession(t *testing.T) {
	fixture := newWorkspaceReuseFixture(t, false)
	fixture.mgr.ExecutionStoreForTesting().UpdateStatus("exec-failed", v1.AgentStatusRunning)
	handlers := NewWorkspaceFileHandlers(fixture.mgr, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionWorkspaceFileTreeGet, map[string]any{"session_id": "session-failed"})
	response, err := handlers.wsGetFileTree(context.Background(), msg)
	if err != nil || response == nil || response.Type == ws.MessageTypeError {
		t.Fatalf("restored workspace tree response = (%#v, %v)", response, err)
	}
	gitHandlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
		baseCommits: map[string]string{"session-failed": "base-sha"},
	}, newTestLogger())
	msg, _ = ws.NewRequest("id", ws.ActionSessionCumulativeDiff, CumulativeDiffRequest{SessionID: "session-failed"})
	response, err = gitHandlers.wsCumulativeDiff(context.Background(), msg)
	if err != nil || response == nil {
		t.Fatalf("restored workspace diff response = (%#v, %v)", response, err)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["ready"] == false {
		t.Fatalf("restored workspace diff payload = %#v", payload)
	}
	if fixture.failedHits.Load() == 0 || fixture.liveHits.Load() != 0 || fixture.foreignHits.Load() != 0 {
		t.Fatalf("restored source hits = failed %d, live sibling %d, foreign %d",
			fixture.failedHits.Load(), fixture.liveHits.Load(), fixture.foreignHits.Load())
	}
}
