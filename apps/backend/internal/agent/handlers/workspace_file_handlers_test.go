package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	commonlogger "github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryartifact"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type failingRecoveryArtifactProvider struct {
	session *models.TaskSession
}

func (p failingRecoveryArtifactProvider) GetTaskSession(
	context.Context,
	string,
) (*models.TaskSession, error) {
	return p.session, nil
}

func (p failingRecoveryArtifactProvider) ListTaskEnvironmentRecoveryArtifacts(
	context.Context,
	string,
) ([]recoveryartifact.Registered, error) {
	return nil, errors.New("recovery artifact registry unavailable")
}

type countingWorkspaceExecutionLookup struct {
	calls int
}

func (l *countingWorkspaceExecutionLookup) GetExecutionBySessionID(string) (*lifecycle.AgentExecution, bool) {
	return nil, false
}

func (l *countingWorkspaceExecutionLookup) GetOrEnsureExecution(context.Context, string) (*lifecycle.AgentExecution, error) {
	l.calls++
	return nil, context.Canceled
}

func TestWorkspaceFileHandlersValidateRequestsBeforeLookup(t *testing.T) {
	tests := []struct {
		name    string
		action  string
		payload any
		invoke  func(*WorkspaceFileHandlers, context.Context, *ws.Message) (*ws.Message, error)
	}{
		{name: "tree session", action: ws.ActionWorkspaceFileTreeGet, payload: map[string]any{}, invoke: (*WorkspaceFileHandlers).wsGetFileTree},
		{name: "content path", action: ws.ActionWorkspaceFileContentGet, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsGetFileContent},
		{name: "ref path", action: ws.ActionWorkspaceFileContentGetRef, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsGetFileContentAtRef},
		{name: "ref value", action: ws.ActionWorkspaceFileContentGetRef, payload: map[string]any{"session_id": "s", "path": "a"}, invoke: (*WorkspaceFileHandlers).wsGetFileContentAtRef},
		{name: "update diff", action: ws.ActionWorkspaceFileContentUpdate, payload: map[string]any{"session_id": "s", "path": "a"}, invoke: (*WorkspaceFileHandlers).wsUpdateFileContent},
		{name: "create path", action: ws.ActionWorkspaceFileCreate, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsCreateFile},
		{name: "delete session", action: ws.ActionWorkspaceFileDelete, payload: map[string]any{}, invoke: (*WorkspaceFileHandlers).wsDeleteFile},
		{name: "search session", action: ws.ActionWorkspaceFilesSearch, payload: map[string]any{}, invoke: (*WorkspaceFileHandlers).wsSearchFiles},
		{name: "rename old path", action: ws.ActionWorkspaceFileRename, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsRenameFile},
		{name: "rename new path", action: ws.ActionWorkspaceFileRename, payload: map[string]any{"session_id": "s", "old_path": "a"}, invoke: (*WorkspaceFileHandlers).wsRenameFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewWorkspaceFileHandlers(nil, newTestLogger())
			msg, _ := ws.NewRequest("id", tt.action, tt.payload)
			response, err := tt.invoke(h, context.Background(), msg)
			if err != nil || response == nil {
				t.Fatalf("response = (%#v, %v)", response, err)
			}
			assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
		})
	}
}

func TestWorkspaceFileHandlersRejectAbsoluteTreePathBeforeLookup(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := commonlogger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	lookup := &countingWorkspaceExecutionLookup{}
	handler := NewWorkspaceFileHandlers(lookup, log)
	msg, err := ws.NewRequest("id", ws.ActionWorkspaceFileTreeGet, map[string]any{
		"session_id": "s",
		"path":       "/home/jcfs/project/public/assets",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := handler.wsGetFileTree(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsGetFileTree returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
	if lookup.calls != 0 {
		t.Fatalf("execution lookup calls = %d, want 0", lookup.calls)
	}
	if logs.FilterLevelExact(zap.ErrorLevel).Len() != 0 {
		t.Fatalf("error logs = %v, want none", logs.FilterLevelExact(zap.ErrorLevel).All())
	}
}

func TestWorkspaceFileHandlersSuccessContracts(t *testing.T) {
	tests := []struct {
		name      string
		action    string
		path      string
		method    string
		payload   any
		invoke    func(*WorkspaceFileHandlers, context.Context, *ws.Message) (*ws.Message, error)
		assertReq func(*testing.T, *http.Request)
	}{
		{name: "tree", action: ws.ActionWorkspaceFileTreeGet, path: "/api/v1/workspace/tree", method: http.MethodGet, payload: map[string]any{"session_id": "s", "path": "src", "depth": 2}, invoke: (*WorkspaceFileHandlers).wsGetFileTree, assertReq: expectWorkspaceQuery("path", "src")},
		{name: "content", action: ws.ActionWorkspaceFileContentGet, path: "/api/v1/workspace/file/content", method: http.MethodGet, payload: map[string]any{"session_id": "s", "path": "a.go", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsGetFileContent, assertReq: expectWorkspaceQuery("repo", "repo")},
		{name: "content at ref", action: ws.ActionWorkspaceFileContentGetRef, path: "/api/v1/workspace/file/content-at-ref", method: http.MethodGet, payload: map[string]any{"session_id": "s", "path": "a.go", "ref": "HEAD", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsGetFileContentAtRef, assertReq: expectWorkspaceQuery("ref", "HEAD")},
		{name: "update", action: ws.ActionWorkspaceFileContentUpdate, path: "/api/v1/workspace/file/content", method: http.MethodPost, payload: map[string]any{"session_id": "s", "path": "a.go", "diff": "patch", "original_hash": "old", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsUpdateFileContent, assertReq: expectWorkspaceJSON("diff", "patch")},
		{name: "create", action: ws.ActionWorkspaceFileCreate, path: "/api/v1/workspace/file/create", method: http.MethodPost, payload: map[string]any{"session_id": "s", "path": "new.go", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsCreateFile, assertReq: expectWorkspaceJSON("path", "new.go")},
		{name: "delete", action: ws.ActionWorkspaceFileDelete, path: "/api/v1/workspace/file", method: http.MethodDelete, payload: map[string]any{"session_id": "s", "path": "old.go", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsDeleteFile, assertReq: expectWorkspaceQuery("path", "old.go")},
		{name: "file search defaults limit", action: ws.ActionWorkspaceFilesSearch, path: "/api/v1/workspace/search", method: http.MethodGet, payload: map[string]any{"session_id": "s", "query": "go"}, invoke: (*WorkspaceFileHandlers).wsSearchFiles, assertReq: expectWorkspaceQuery("limit", "20")},
		{name: "content search", action: ws.ActionWorkspaceContentSearch, path: "/api/v1/workspace/content-search", method: http.MethodGet, payload: map[string]any{"session_id": "s", "query": "needle", "limit_per_repo": 7}, invoke: (*WorkspaceFileHandlers).wsSearchContent, assertReq: expectWorkspaceQuery("limit_per_repo", "7")},
		{name: "rename", action: ws.ActionWorkspaceFileRename, path: "/api/v1/workspace/file/rename", method: http.MethodPost, payload: map[string]any{"session_id": "s", "old_path": "a", "new_path": "b", "repo": "repo"}, invoke: (*WorkspaceFileHandlers).wsRenameFile, assertReq: expectWorkspaceJSON("new_path", "b")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := workspaceHandlerServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.path || r.Method != tt.method {
					t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.Path, tt.method, tt.path)
				}
				tt.assertReq(t, r)
				_, _ = w.Write([]byte(`{"success":true,"path":"a.go","content":"body","results":[],"matches":[]}`))
			})
			msg, _ := ws.NewRequest("id", tt.action, tt.payload)
			response, err := tt.invoke(h, context.Background(), msg)
			if err != nil || response == nil {
				t.Fatalf("response = (%s, %v)", response.Payload, err)
			}
		})
	}
}

func TestWorkspaceFileHandlersPreserveExclusionsWhenArtifactRegistryUnavailable(t *testing.T) {
	var exclusionsCalled atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/workspace/recovery-exclusions":
			exclusionsCalled.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case "/api/v1/workspace/root-files":
			_, _ = w.Write([]byte(`{"supported":true,"files":[],"truncated":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	client := agentctl.NewClient(u.Hostname(), port, newTestLogger())
	execution := &lifecycle.AgentExecution{SessionID: "s"}
	execution.SetAgentCtlClientForTesting(client)
	lookup := &mockExecutionLookup{
		executions: map[string]*lifecycle.AgentExecution{"s": execution},
	}
	handler := NewWorkspaceFileHandlers(
		lookup,
		newTestLogger(),
		failingRecoveryArtifactProvider{session: &models.TaskSession{
			ID: "s", TaskEnvironmentID: "env-1",
		}},
	)
	msg, _ := ws.NewRequest("id", ws.ActionWorkspaceRootFilesList, map[string]any{"session_id": "s"})
	response, err := handler.wsListWorkspaceRootFiles(context.Background(), msg)
	if err != nil || response == nil || response.Type == ws.MessageTypeError {
		t.Fatalf("root files response = (%#v, %v)", response, err)
	}
	if exclusionsCalled.Load() {
		t.Fatal("unknown artifact registry cleared live workspace exclusions")
	}
}

func TestWorkspaceFileHandlersMapDependencyFailures(t *testing.T) {
	tests := []struct {
		name    string
		action  string
		payload any
		invoke  func(*WorkspaceFileHandlers, context.Context, *ws.Message) (*ws.Message, error)
	}{
		{name: "tree", action: ws.ActionWorkspaceFileTreeGet, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsGetFileTree},
		{name: "content", action: ws.ActionWorkspaceFileContentGet, payload: map[string]any{"session_id": "s", "path": "a"}, invoke: (*WorkspaceFileHandlers).wsGetFileContent},
		{name: "content at ref", action: ws.ActionWorkspaceFileContentGetRef, payload: map[string]any{"session_id": "s", "path": "a", "ref": "HEAD"}, invoke: (*WorkspaceFileHandlers).wsGetFileContentAtRef},
		{name: "update", action: ws.ActionWorkspaceFileContentUpdate, payload: map[string]any{"session_id": "s", "path": "a", "diff": "patch"}, invoke: (*WorkspaceFileHandlers).wsUpdateFileContent},
		{name: "create", action: ws.ActionWorkspaceFileCreate, payload: map[string]any{"session_id": "s", "path": "a"}, invoke: (*WorkspaceFileHandlers).wsCreateFile},
		{name: "delete", action: ws.ActionWorkspaceFileDelete, payload: map[string]any{"session_id": "s", "path": "a"}, invoke: (*WorkspaceFileHandlers).wsDeleteFile},
		{name: "search", action: ws.ActionWorkspaceFilesSearch, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsSearchFiles},
		{name: "content search", action: ws.ActionWorkspaceContentSearch, payload: map[string]any{"session_id": "s"}, invoke: (*WorkspaceFileHandlers).wsSearchContent},
		{name: "rename", action: ws.ActionWorkspaceFileRename, payload: map[string]any{"session_id": "s", "old_path": "a", "new_path": "b"}, invoke: (*WorkspaceFileHandlers).wsRenameFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := workspaceHandlerServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":"dependency failed"}`))
			})
			msg, _ := ws.NewRequest("id", tt.action, tt.payload)
			response, err := tt.invoke(h, context.Background(), msg)
			if err != nil || response == nil {
				t.Fatalf("response = (%#v, %v)", response, err)
			}
			assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeInternalError)
		})
	}
}

func TestWorkspaceFileHandlersMissingContentIsNotFoundAndDebug(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := commonlogger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("create observer logger: %v", err)
	}
	h := workspaceHandlerServerWithLogger(t, log, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"file not found: stat /workspace/gone.go: no such file or directory"}`))
	})
	msg, err := ws.NewRequest("id", ws.ActionWorkspaceFileContentGet, map[string]any{
		"session_id": "s",
		"path":       "gone.go",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := h.wsGetFileContent(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsGetFileContent returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeNotFound)

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("observed %d log entries, want 1: %v", len(entries), entries)
	}
	if entries[0].Level != zap.DebugLevel {
		t.Fatalf("log level = %s, want debug", entries[0].Level)
	}
	if entries[0].Message != "file not found (expected for deleted or stale files)" {
		t.Fatalf("log message = %q, want expected missing-file message", entries[0].Message)
	}
}

func TestWorkspaceFileHandlersNonMissingContentFailureRemainsError(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := commonlogger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("create observer logger: %v", err)
	}
	h := workspaceHandlerServerWithLogger(t, log, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"file not found: permission denied"}`))
	})
	msg, err := ws.NewRequest("id", ws.ActionWorkspaceFileContentGet, map[string]any{
		"session_id": "s",
		"path":       "private.go",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := h.wsGetFileContent(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsGetFileContent returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeInternalError)

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("observed %d log entries, want 1: %v", len(entries), entries)
	}
	if entries[0].Level != zap.ErrorLevel {
		t.Fatalf("log level = %s, want error", entries[0].Level)
	}
}

func workspaceHandlerServer(t *testing.T, handler http.HandlerFunc) *WorkspaceFileHandlers {
	return workspaceHandlerServerWithLogger(t, newTestLogger(), handler)
}

func workspaceHandlerServerWithLogger(t *testing.T, log *commonlogger.Logger, handler http.HandlerFunc) *WorkspaceFileHandlers {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	client := agentctl.NewClient(u.Hostname(), port, newTestLogger())
	execution := &lifecycle.AgentExecution{SessionID: "s"}
	execution.SetAgentCtlClientForTesting(client)
	lookup := &mockExecutionLookup{executions: map[string]*lifecycle.AgentExecution{"s": execution}}
	return NewWorkspaceFileHandlers(lookup, log)
}

func expectWorkspaceQuery(key, want string) func(*testing.T, *http.Request) {
	return func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get(key); got != want {
			t.Fatalf("query %s = %q, want %q", key, got, want)
		}
	}
}

func expectWorkspaceJSON(key string, want any) func(*testing.T, *http.Request) {
	return func(t *testing.T, r *http.Request) {
		t.Helper()
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body[key] != want {
			t.Fatalf("body[%s] = %#v, want %#v", key, body[key], want)
		}
	}
}

func TestWorkspaceFileHandlersRegisterContentSearch(t *testing.T) {
	handler := NewWorkspaceFileHandlers(nil, newTestLogger())
	dispatcher := ws.NewDispatcher()
	handler.RegisterHandlers(dispatcher)

	if !dispatcher.HasHandler(ws.ActionWorkspaceContentSearch) {
		t.Fatal("workspace.content.search handler was not registered")
	}
}

func TestWorkspaceRootFilesRequiresSessionID(t *testing.T) {
	handler := NewWorkspaceFileHandlers(nil, newTestLogger())
	dispatcher := ws.NewDispatcher()
	handler.RegisterHandlers(dispatcher)
	if !dispatcher.HasHandler(ws.ActionWorkspaceRootFilesList) {
		t.Fatal("workspace root files handler was not registered")
	}
	msg, err := ws.NewRequest("request-1", ws.ActionWorkspaceRootFilesList, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	response, err := dispatcher.Dispatch(context.Background(), msg)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
}

func TestWorkspaceRootFilesReturnsAgentctlListing(t *testing.T) {
	handler := workspaceHandlerServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/workspace/root-files" {
			t.Errorf("request = %s %s, want GET /api/v1/workspace/root-files", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"supported":true,"files":[{"path":"dashboard.json","size":2}],"truncated":false,"destinations":[{"repository_name":"frontend","path":"frontend"}]}`))
	})
	dispatcher := ws.NewDispatcher()
	handler.RegisterHandlers(dispatcher)
	msg, err := ws.NewRequest("request-1", ws.ActionWorkspaceRootFilesList, map[string]any{"session_id": "s"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := dispatcher.Dispatch(context.Background(), msg)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	var listing struct {
		Supported bool `json:"supported"`
		Files     []struct {
			Path string `json:"path"`
		} `json:"files"`
		Destinations []struct {
			Path string `json:"path"`
		} `json:"destinations"`
	}
	if err := response.ParsePayload(&listing); err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if !listing.Supported || len(listing.Files) != 1 || listing.Files[0].Path != "dashboard.json" || len(listing.Destinations) != 1 || listing.Destinations[0].Path != "frontend" {
		t.Fatalf("listing = %+v, want dashboard.json and frontend destination", listing)
	}
}

func TestWorkspaceContentSearchRequiresSessionID(t *testing.T) {
	handler := NewWorkspaceFileHandlers(nil, newTestLogger())
	msg, err := ws.NewRequest("request-1", ws.ActionWorkspaceContentSearch, map[string]any{
		"query": "needle",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := handler.wsSearchContent(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsSearchContent returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
}

func TestWorkspaceContentSearchRejectsLongQueryBeforeLifecycleLookup(t *testing.T) {
	handler := NewWorkspaceFileHandlers(nil, newTestLogger())
	msg, err := ws.NewRequest("request-1", ws.ActionWorkspaceContentSearch, map[string]any{
		"session_id": "session-1",
		"query":      strings.Repeat("界", 201),
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := handler.wsSearchContent(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsSearchContent returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
}

func TestDecodeWorkspaceContentSearchRequestUsesPerRepositoryLimit(t *testing.T) {
	msg, err := ws.NewRequest("request-1", ws.ActionWorkspaceContentSearch, map[string]any{
		"session_id":     "session-1",
		"query":          "needle",
		"limit_per_repo": 37,
		"limit":          9,
	})
	if err != nil {
		t.Fatal(err)
	}

	request, err := decodeWorkspaceContentSearchRequest(msg)
	if err != nil {
		t.Fatalf("decodeWorkspaceContentSearchRequest returned error: %v", err)
	}
	if request.LimitPerRepo != 37 {
		t.Fatalf("limit_per_repo = %d, want 37", request.LimitPerRepo)
	}
}

func assertWorkspaceContentSearchErrorCode(t *testing.T, response *ws.Message, want string) {
	t.Helper()
	if response == nil || response.Type != ws.MessageTypeError {
		t.Fatalf("response = %#v, want error message", response)
	}
	var payload ws.ErrorPayload
	if err := response.ParsePayload(&payload); err != nil {
		t.Fatalf("parse error payload: %v", err)
	}
	if payload.Code != want {
		t.Fatalf("error code = %q, want %q", payload.Code, want)
	}
}

func TestWorkspaceFileHandlersReportTooLargeContentWithItsSize(t *testing.T) {
	h := workspaceHandlerServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = w.Write([]byte(`{"error":"any wording","size":32212254720}`))
	})
	msg, err := ws.NewRequest("id", ws.ActionWorkspaceFileContentGet, map[string]any{"session_id": "s", "path": "prod.dump"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := h.wsGetFileContent(context.Background(), msg)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
	var payload struct {
		Details struct {
			Reason string `json:"reason"`
			Size   int64  `json:"size"`
		} `json:"details"`
	}
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Details.Reason != "file_too_large" || payload.Details.Size != 32212254720 {
		t.Fatalf("details = %+v", payload.Details)
	}
}
