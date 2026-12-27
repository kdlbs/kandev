package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type fakeConflictChecker struct {
	taskID, workspaceID, executorProfileID    string
	draft                                     *agentruntime.RepositoryBindingDraft
	agentProfileID                            string
	executorType                              string
	conflicts                                 []*runtimeenv.ConflictError
	sources                                   []runtimeenv.SourceDisposition
	err                                       error
	pendingSessionID                          string
	pendingEnvironmentID, pendingExecutorType string
	pending                                   []runtimeenv.KeyChange
	recorded                                  bool
	revision                                  string
	reload                                    agentruntime.EnvironmentReloadEligibility
}

func (f *fakeConflictChecker) EnvironmentReloadEligibility(context.Context, string) agentruntime.EnvironmentReloadEligibility {
	if f.reload == "" {
		return agentruntime.EnvironmentReloadAvailable
	}
	return f.reload
}

func (f *fakeConflictChecker) TaskEnvironmentPendingWithRevision(_ context.Context, sessionID string, req agentruntime.TaskEnvironmentConflictRequest) ([]runtimeenv.KeyChange, string, bool, error) {
	f.pendingSessionID, f.taskID, f.executorProfileID, f.agentProfileID = sessionID, req.TaskID, req.ExecutorProfileID, req.AgentProfileID
	f.pendingEnvironmentID, f.pendingExecutorType = req.TaskEnvironmentID, req.ExecutorType
	return f.pending, f.revision, f.recorded, f.err
}

func (f *fakeConflictChecker) TaskEnvironmentConflicts(_ context.Context, req agentruntime.TaskEnvironmentConflictRequest) (*agentruntime.TaskEnvironmentConflictResult, error) {
	f.taskID, f.workspaceID, f.executorProfileID, f.draft = req.TaskID, req.WorkspaceID, req.ExecutorProfileID, req.Draft
	f.agentProfileID = req.AgentProfileID
	f.executorType = req.ExecutorType
	return &agentruntime.TaskEnvironmentConflictResult{Conflicts: f.conflicts, Sources: f.sources}, f.err
}

type fakeTaskEnvironmentReader struct {
	noEnvironment bool
	// inheritedEnvironmentID binds the session to an environment another task owns.
	inheritedEnvironmentID string
	// environmentRemoved reports the session's bound environment as deleted.
	environmentRemoved bool
	removedErr         error
	// keptRevision is the stored Keep old values revision.
	keptRevision string
	keptErr      error
	// keeps records KeepSessionEnvironment revisions when set.
	keeps   *[]string
	keepErr error
}

func (r fakeTaskEnvironmentReader) SessionEnvironmentKeptRevision(context.Context, string) (string, error) {
	return r.keptRevision, r.keptErr
}

func (r fakeTaskEnvironmentReader) KeepSessionEnvironment(_ context.Context, _ string, revision string) (bool, error) {
	if r.keepErr != nil {
		return false, r.keepErr
	}
	if r.keeps != nil {
		*r.keeps = append(*r.keeps, revision)
	}
	return true, nil
}

func (r fakeTaskEnvironmentReader) SessionEnvironmentRemoved(context.Context, *models.TaskSession) (bool, error) {
	return r.environmentRemoved, r.removedErr
}

func (r fakeTaskEnvironmentReader) GetSessionTaskEnvironment(_ context.Context, session *models.TaskSession) (*models.TaskEnvironment, error) {
	if r.inheritedEnvironmentID != "" && session.TaskEnvironmentID == r.inheritedEnvironmentID {
		return &models.TaskEnvironment{ID: r.inheritedEnvironmentID, TaskID: "parent-task", ExecutorType: string(models.ExecutorTypeLocal)}, nil
	}
	if r.noEnvironment {
		return nil, nil
	}
	return &models.TaskEnvironment{ID: "env-1", TaskID: session.TaskID, ExecutorType: string(models.ExecutorTypeLocal)}, nil
}

func (r fakeTaskEnvironmentReader) GetTaskSession(_ context.Context, id string) (*models.TaskSession, error) {
	if id != "session-1" {
		return nil, errors.New("not found")
	}
	return &models.TaskSession{
		ID: id, TaskID: "task-1", ExecutorProfileID: "exec-1", AgentProfileID: "agent-1",
		TaskEnvironmentID: r.inheritedEnvironmentID,
	}, nil
}

func (fakeTaskEnvironmentReader) GetTask(_ context.Context, id string) (*models.Task, error) {
	return &models.Task{ID: id, WorkspaceID: "ws-1"}, nil
}

func TestTaskEnvironmentConflictsReturnsKeysAndOrigins(t *testing.T) {
	checker := &fakeConflictChecker{
		conflicts: []*runtimeenv.ConflictError{{Key: "NPM_TOKEN", Origins: []string{"repository api", runtimeenv.OriginExecutorProfile, runtimeenv.OriginAgentProfile}}},
		sources: []runtimeenv.SourceDisposition{
			{Key: "NPM_TOKEN", Origin: "repository api", Disposition: runtimeenv.DispositionConflicting},
			{Key: "NPM_TOKEN", Origin: runtimeenv.OriginExecutorProfile, Disposition: runtimeenv.DispositionConflicting},
			{Key: "NPM_TOKEN", Origin: runtimeenv.OriginAgentProfile, Disposition: runtimeenv.DispositionConflicting},
			{Key: "API_URL", Origin: runtimeenv.OriginManagedCredentials, Disposition: runtimeenv.DispositionSelected},
		},
	}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentConflicts, map[string]any{
		"session_id": "session-1",
		"draft":      map[string]any{"repository_id": "repo-web", "secret_bindings": []map[string]string{{"key": "NPM_TOKEN", "secret_id": "s9"}}},
	})
	response, err := h.wsTaskEnvironmentConflicts(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	var body taskEnvironmentConflictsResponse
	if err := json.Unmarshal(response.Payload, &body); err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["sources"]; !ok {
		t.Fatalf("response payload = %s, want source dispositions", response.Payload)
	}
	if len(body.Conflicts) != 1 || body.Conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("body = %+v", body)
	}
	wantOrigins := []taskEnvironmentConflictOrigin{{Kind: "repository", Name: "api"}, {Kind: "executor_profile"}, {Kind: "agent_profile"}}
	if !reflect.DeepEqual(body.Conflicts[0].Origins, wantOrigins) {
		t.Fatalf("origins = %+v, want %+v", body.Conflicts[0].Origins, wantOrigins)
	}
	wantSources := []taskEnvironmentSource{
		{Key: "NPM_TOKEN", Origin: taskEnvironmentConflictOrigin{Kind: "repository", Name: "api"}, Disposition: runtimeenv.DispositionConflicting},
		{Key: "NPM_TOKEN", Origin: taskEnvironmentConflictOrigin{Kind: "executor_profile"}, Disposition: runtimeenv.DispositionConflicting},
		{Key: "NPM_TOKEN", Origin: taskEnvironmentConflictOrigin{Kind: "agent_profile"}, Disposition: runtimeenv.DispositionConflicting},
		{Key: "API_URL", Origin: taskEnvironmentConflictOrigin{Kind: "other"}, Disposition: runtimeenv.DispositionSelected},
	}
	if !reflect.DeepEqual(body.Sources, wantSources) {
		t.Fatalf("sources = %+v, want %+v", body.Sources, wantSources)
	}
	if checker.taskID != "task-1" || checker.workspaceID != "ws-1" || checker.executorProfileID != "exec-1" || checker.agentProfileID != "agent-1" {
		t.Fatalf("checker inputs = %+v", checker)
	}
	if checker.draft == nil || checker.draft.RepositoryID != "repo-web" || checker.draft.Bindings[0].SecretID != "s9" {
		t.Fatalf("draft = %+v", checker.draft)
	}
	if checker.executorProfileID != "exec-1" || checker.executorType != string(models.ExecutorTypeLocal) {
		t.Fatalf("executor inputs = profile %q, type %q", checker.executorProfileID, checker.executorType)
	}
	for _, sensitive := range []string{"s9", "executor-value", "secret-value", "revision"} {
		if strings.Contains(string(response.Payload), sensitive) {
			t.Fatalf("conflict response exposed %q: %s", sensitive, response.Payload)
		}
	}
}

func TestTaskEnvironmentConflictsReturnsEmptySources(t *testing.T) {
	h := NewTaskEnvironmentHandlers(nil, &fakeConflictChecker{}, fakeTaskEnvironmentReader{}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentConflicts, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentConflicts(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"conflicts":[],"sources":[]}` {
		t.Fatalf("payload = %s, want empty source list", response.Payload)
	}
}

func TestTaskEnvironmentConflictsValidatesAndHidesErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload map[string]any
		checker *fakeConflictChecker
		code    string
	}{
		{"missing session", map[string]any{}, &fakeConflictChecker{}, ws.ErrorCodeValidation},
		{"unknown session", map[string]any{"session_id": "nope"}, &fakeConflictChecker{}, ws.ErrorCodeNotFound},
		{"checker failure", map[string]any{"session_id": "session-1"}, &fakeConflictChecker{err: errors.New("secret s1 leaked")}, ws.ErrorCodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewTaskEnvironmentHandlers(nil, tc.checker, fakeTaskEnvironmentReader{}, newTestLogger())
			msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentConflicts, tc.payload)
			response, _ := h.wsTaskEnvironmentConflicts(context.Background(), msg)
			assertWorkspaceContentSearchErrorCode(t, response, tc.code)
			if strings.Contains(string(response.Payload), "s1 leaked") {
				t.Fatalf("internal error leaked: %s", response.Payload)
			}
		})
	}
}

func TestTaskEnvironmentConflictsFailsClosedWithoutExecutorType(t *testing.T) {
	checker := &fakeConflictChecker{}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{noEnvironment: true}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentConflicts, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentConflicts(context.Background(), msg)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeInternalError)
	if checker.taskID != "" {
		t.Fatalf("checker ran without a server-derived executor type: %+v", checker)
	}
}

func TestTaskEnvironmentPendingReturnsKeyNamesOnly(t *testing.T) {
	checker := &fakeConflictChecker{recorded: true, pending: []runtimeenv.KeyChange{
		{Key: "API_URL", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}, {Key: "OLD_FLAG", Change: runtimeenv.KeyRemoved},
	}}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"environment":true,"recorded":true,"keys":[{"key":"API_URL","change":"changed","cause":"secret_value"},{"key":"OLD_FLAG","change":"removed"}],"reload":{"available":true}}` {
		t.Fatalf("payload = %s", response.Payload)
	}
	if checker.pendingSessionID != "session-1" || checker.taskID != "task-1" || checker.executorProfileID != "exec-1" || checker.agentProfileID != "agent-1" {
		t.Fatalf("checker inputs = %+v", checker)
	}
}

func TestTaskEnvironmentPendingWithoutEnvironmentReportsNothing(t *testing.T) {
	checker := &fakeConflictChecker{recorded: true, pending: []runtimeenv.KeyChange{{Key: "API_URL", Change: runtimeenv.KeyChanged}}}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{noEnvironment: true}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"environment":false,"recorded":false,"keys":[]}` {
		t.Fatalf("payload = %s", response.Payload)
	}
}

func TestTaskEnvironmentPendingValidatesAndHidesErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload map[string]any
		checker *fakeConflictChecker
		code    string
	}{
		{"missing session", map[string]any{}, &fakeConflictChecker{}, ws.ErrorCodeValidation},
		{"unknown session", map[string]any{"session_id": "nope"}, &fakeConflictChecker{}, ws.ErrorCodeNotFound},
		{"checker failure", map[string]any{"session_id": "session-1"}, &fakeConflictChecker{err: errors.New("secret s1 leaked")}, ws.ErrorCodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewTaskEnvironmentHandlers(nil, tc.checker, fakeTaskEnvironmentReader{}, newTestLogger())
			msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, tc.payload)
			response, _ := h.wsTaskEnvironmentPending(context.Background(), msg)
			assertWorkspaceContentSearchErrorCode(t, response, tc.code)
			if strings.Contains(string(response.Payload), "s1 leaked") {
				t.Fatalf("internal error leaked: %s", response.Payload)
			}
		})
	}
}

// An office handoff child runs in its parent's environment, which the child
// task does not own; its pending check must still compare against the record.
func TestTaskEnvironmentPendingChecksAnInheritedEnvironment(t *testing.T) {
	checker := &fakeConflictChecker{recorded: true, pending: []runtimeenv.KeyChange{{Key: "API_URL", Change: runtimeenv.KeyChanged}}}
	reader := fakeTaskEnvironmentReader{noEnvironment: true, inheritedEnvironmentID: "env-parent"}
	h := NewTaskEnvironmentHandlers(nil, checker, reader, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"environment":true,"recorded":true,"keys":[{"key":"API_URL","change":"changed"}],"reload":{"available":true}}` {
		t.Fatalf("payload = %s", response.Payload)
	}
	if checker.pendingEnvironmentID != "env-parent" || checker.pendingExecutorType != string(models.ExecutorTypeLocal) {
		t.Fatalf("pending comparison identity = environment %q, executor %q", checker.pendingEnvironmentID, checker.pendingExecutorType)
	}
}

func TestTaskEnvironmentPendingReportsReloadEligibility(t *testing.T) {
	checker := &fakeConflictChecker{recorded: true, reload: "cannot_restore"}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"environment":true,"recorded":true,"keys":[],"reload":{"available":false,"reason":"cannot_restore"}}` {
		t.Fatalf("payload = %s", response.Payload)
	}
}

// Reset acts on the task's own environment, so a session that runs in another
// one must not be sent to it.
func TestTaskEnvironmentPendingReportsASharedEnvironmentInsteadOfAReset(t *testing.T) {
	cases := []struct{ eligibility, want string }{
		{"cannot_restore", "shared_environment"},
		{"passthrough", "shared_environment"},
		{"unsupported_executor", "shared_environment"},
		{"mcp_applied", "mcp_applied"},
		{"not_running", "not_running"},
	}
	for _, tc := range cases {
		t.Run(tc.eligibility, func(t *testing.T) {
			checker := &fakeConflictChecker{recorded: true, reload: agentruntime.EnvironmentReloadEligibility(tc.eligibility)}
			h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{inheritedEnvironmentID: "env-parent"}, newTestLogger())
			msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
			response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
			if err != nil || response.Type != ws.MessageTypeResponse {
				t.Fatalf("response = %+v, %v", response, err)
			}
			if !strings.Contains(string(response.Payload), `"reload":{"available":false,"reason":"`+tc.want+`"}`) {
				t.Fatalf("payload = %s, want reason %s", response.Payload, tc.want)
			}
		})
	}
}

// After a reset, a later session may create a new task environment; the old
// session still reports that its own environment is gone.
func TestTaskEnvironmentPendingReportsARemovedSessionEnvironment(t *testing.T) {
	checker := &fakeConflictChecker{recorded: true, pending: []runtimeenv.KeyChange{{Key: "API_URL", Change: runtimeenv.KeyChanged}}}
	h := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{environmentRemoved: true}, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]any{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if string(response.Payload) != `{"environment":false,"recorded":false,"keys":[],"environment_removed":true}` {
		t.Fatalf("payload = %s", response.Payload)
	}
	if checker.pendingSessionID != "" {
		t.Fatalf("pending check ran for a removed environment")
	}

	failing := NewTaskEnvironmentHandlers(nil, checker, fakeTaskEnvironmentReader{removedErr: errors.New("db s1 locked")}, newTestLogger())
	response, _ = failing.wsTaskEnvironmentPending(context.Background(), msg)
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeInternalError)
	if strings.Contains(string(response.Payload), "s1 locked") {
		t.Fatalf("internal error leaked: %s", response.Payload)
	}
}
