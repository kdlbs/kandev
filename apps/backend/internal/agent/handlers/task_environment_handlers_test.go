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
	taskID, workspaceID, executorProfileID string
	draft                                  *agentruntime.RepositoryBindingDraft
	agentProfileID                         string
	conflicts                              []*runtimeenv.ConflictError
	err                                    error
	pendingSessionID                       string
	pending                                []runtimeenv.KeyChange
	recorded                               bool
}

func (f *fakeConflictChecker) TaskEnvironmentPending(_ context.Context, sessionID string, req agentruntime.TaskEnvironmentConflictRequest) ([]runtimeenv.KeyChange, bool, error) {
	f.pendingSessionID, f.taskID, f.executorProfileID, f.agentProfileID = sessionID, req.TaskID, req.ExecutorProfileID, req.AgentProfileID
	return f.pending, f.recorded, f.err
}

func (f *fakeConflictChecker) TaskEnvironmentConflicts(_ context.Context, req agentruntime.TaskEnvironmentConflictRequest) ([]*runtimeenv.ConflictError, error) {
	f.taskID, f.workspaceID, f.executorProfileID, f.draft = req.TaskID, req.WorkspaceID, req.ExecutorProfileID, req.Draft
	f.agentProfileID = req.AgentProfileID
	return f.conflicts, f.err
}

type fakeTaskEnvironmentReader struct {
	noEnvironment bool
	// inheritedEnvironmentID binds the session to an environment another task owns.
	inheritedEnvironmentID string
}

func (r fakeTaskEnvironmentReader) GetSessionTaskEnvironment(_ context.Context, session *models.TaskSession) (*models.TaskEnvironment, error) {
	if r.inheritedEnvironmentID != "" && session.TaskEnvironmentID == r.inheritedEnvironmentID {
		return &models.TaskEnvironment{ID: r.inheritedEnvironmentID, TaskID: "parent-task"}, nil
	}
	if r.noEnvironment {
		return nil, nil
	}
	return &models.TaskEnvironment{ID: "env-1", TaskID: session.TaskID}, nil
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
	checker := &fakeConflictChecker{conflicts: []*runtimeenv.ConflictError{{Key: "NPM_TOKEN", Origins: []string{"repository api", runtimeenv.OriginExecutorProfile, runtimeenv.OriginAgentProfile}}}}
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
	if len(body.Conflicts) != 1 || body.Conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("body = %+v", body)
	}
	wantOrigins := []taskEnvironmentConflictOrigin{{Kind: "repository", Name: "api"}, {Kind: "executor_profile"}, {Kind: "agent_profile"}}
	if !reflect.DeepEqual(body.Conflicts[0].Origins, wantOrigins) {
		t.Fatalf("origins = %+v, want %+v", body.Conflicts[0].Origins, wantOrigins)
	}
	if checker.taskID != "task-1" || checker.workspaceID != "ws-1" || checker.executorProfileID != "exec-1" || checker.agentProfileID != "agent-1" {
		t.Fatalf("checker inputs = %+v", checker)
	}
	if checker.draft == nil || checker.draft.RepositoryID != "repo-web" || checker.draft.Bindings[0].SecretID != "s9" {
		t.Fatalf("draft = %+v", checker.draft)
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
	if string(response.Payload) != `{"environment":true,"recorded":true,"keys":[{"key":"API_URL","change":"changed","cause":"secret_value"},{"key":"OLD_FLAG","change":"removed"}]}` {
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
	if string(response.Payload) != `{"environment":true,"recorded":true,"keys":[{"key":"API_URL","change":"changed"}]}` {
		t.Fatalf("payload = %s", response.Payload)
	}
}
