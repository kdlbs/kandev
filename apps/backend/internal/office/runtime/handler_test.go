package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/projects"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
)

type handlerHarness struct {
	router     *gin.Engine
	token      string
	comments   *handlerCommentWriter
	status     *recordingTaskStatusUpdater
	projects   *recordingProjectManager
	tasks      *handlerTaskCreator
	runs       *recordingRunSpawner
	runEvents  *recordingRunEvents
	decisions  *recordingDecisionRecorder
	agentSvc   *agents.AgentService
	repository *sqlite.Repository
	taskReads  *recordingTaskReads
}

type handlerCommentWriter struct {
	comments []*models.TaskComment
}

func (r *handlerCommentWriter) CreateComment(_ context.Context, comment *models.TaskComment) error {
	r.comments = append(r.comments, comment)
	return nil
}

type recordingTaskStatusUpdater struct {
	updates []TaskStatusUpdate
	err     error
}

func (r *recordingTaskStatusUpdater) UpdateTaskStatusAsAgent(_ context.Context, update TaskStatusUpdate) error {
	r.updates = append(r.updates, update)
	return r.err
}

type pendingApprovalsTestError struct {
	ids []string
}

func (e *pendingApprovalsTestError) Error() string {
	return "approvals pending"
}

func (e *pendingApprovalsTestError) PendingApproverIDs() []string {
	return e.ids
}

type statusValidationTestError struct {
	message string
}

func (e *statusValidationTestError) Error() string {
	return e.message
}

func (e *statusValidationTestError) IsTaskStatusValidationError() {}

type handlerTaskCreator struct {
	calls          int
	createErr      error
	rootWorkspaces []string
	rootProjects   []string
	assignees      []string
	taskScopes     map[string]taskScope
	workspaceReads []string
	projectReads   []string
	relations      []shared.AgentTaskRelations
}

func (r *handlerTaskCreator) GetTaskWorkspaceID(_ context.Context, taskID string) (string, error) {
	r.workspaceReads = append(r.workspaceReads, taskID)
	if scope, ok := r.taskScopes[taskID]; ok {
		return scope.WorkspaceID, nil
	}
	return "ws-1", nil
}

func (r *handlerTaskCreator) GetTaskProjectID(_ context.Context, taskID string) (string, error) {
	r.projectReads = append(r.projectReads, taskID)
	if scope, ok := r.taskScopes[taskID]; ok {
		return scope.ProjectID, nil
	}
	return "", nil
}

func (r *handlerTaskCreator) CreateOfficeTaskAsAgent(
	_ context.Context,
	_ string,
	workspaceID string,
	projectID string,
	assigneeAgentID string,
	_ string,
	_ string,
	_ string,
	relations shared.AgentTaskRelations,
) (string, error) {
	r.calls++
	if r.createErr != nil {
		return "", r.createErr
	}
	r.relations = append(r.relations, relations)
	r.rootWorkspaces = append(r.rootWorkspaces, workspaceID)
	r.rootProjects = append(r.rootProjects, projectID)
	r.assignees = append(r.assignees, assigneeAgentID)
	return "task-created", nil
}

func (r *handlerTaskCreator) CreateOfficeSubtaskAsAgent(
	_ context.Context,
	_ string,
	_ string,
	assigneeAgentID string,
	_ string,
	_ string,
	_ string,
	relations shared.AgentTaskRelations,
) (string, error) {
	r.calls++
	if r.createErr != nil {
		return "", r.createErr
	}
	r.relations = append(r.relations, relations)
	r.assignees = append(r.assignees, assigneeAgentID)
	return "task-created", nil
}

type recordingRunEvent struct {
	runID     string
	eventType string
	level     string
	payload   map[string]interface{}
}

type recordingRunEvents struct {
	events []recordingRunEvent
}

func (r *recordingRunEvents) AppendRunEvent(
	_ context.Context,
	runID string,
	eventType string,
	level string,
	payload map[string]interface{},
) {
	r.events = append(r.events, recordingRunEvent{
		runID:     runID,
		eventType: eventType,
		level:     level,
		payload:   payload,
	})
}

func TestRuntimeHandler_PostCommentUsesRuntimeToken(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanPostComments: true,
	}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/comments", map[string]string{
		"body": "runtime comment",
	})

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
	if len(h.comments.comments) != 1 {
		t.Fatalf("comments = %d, want 1", len(h.comments.comments))
	}
	comment := h.comments.comments[0]
	if comment.TaskID != "task-1" || comment.AuthorID != "agent-1" || comment.AuthorType != "agent" || comment.Source != "agent" {
		t.Fatalf("comment identity = %#v", comment)
	}
	assertActionRunEvent(t, h.runEvents, "post_comment", "task", "task-1")
}

func TestRuntimeHandler_WriteAndReadMemoryUsesRuntimeNamespace(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanReadMemory:  true,
		CanWriteMemory: true,
	}.WithTaskScope("task-1"))

	path := "/runtime/memory/workspaces/ws-1/memory/agents/agent-1/knowledge/runtime-note"
	put := h.request(t, http.MethodPut, path, map[string]string{"content": "remember this"})
	if put.Code != http.StatusOK {
		t.Fatalf("put status = %d, want %d; body=%s", put.Code, http.StatusOK, put.Body.String())
	}

	get := h.request(t, http.MethodGet, path, nil)
	if get.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d; body=%s", get.Code, http.StatusOK, get.Body.String())
	}
	var body struct {
		Memory models.AgentMemory `json:"memory"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode memory: %v", err)
	}
	if body.Memory.Content != "remember this" || body.Memory.Layer != "knowledge" {
		t.Fatalf("unexpected memory: %+v", body.Memory)
	}
	assertActionRunEvent(t, h.runEvents, "write_memory", "memory",
		"/workspaces/ws-1/memory/agents/agent-1/knowledge/runtime-note")
}

func TestRuntimeHandler_CreateAgentBindsSnakeCasePayload(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanCreateAgents:     true,
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/agents", map[string]interface{}{
		"name":                    "Runtime Worker",
		"role":                    "worker",
		"desired_skills":          `["runtime-skill"]`,
		"executor_preference":     `{"type":"local_pc"}`,
		"max_concurrent_sessions": 2,
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
	var body struct {
		Agent models.AgentInstance `json:"agent"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode agent: %v", err)
	}
	if body.Agent.DesiredSkills != `["runtime-skill"]` ||
		body.Agent.ExecutorPreference != `{"type":"local_pc"}` ||
		body.Agent.MaxConcurrentSessions != 2 {
		t.Fatalf("snake-case fields did not bind: %+v", body.Agent)
	}
	assertActionRunEvent(t, h.runEvents, "create_agent", "agent", body.Agent.ID)
}

// TestRuntimeHandler_SpawnAgentRunAcceptsRegistryReason exercises the
// AC-OFFICE-LAUNCH-SAFETY-004.3 registry check's positive path through the
// real HTTP route (POST /runtime/agents/:id/runs), not just the Actions
// layer: a registry-member reason reaches the run spawner and the caller
// gets 202 Accepted.
func TestRuntimeHandler_SpawnAgentRunAcceptsRegistryReason(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanSpawnAgentRun: true})

	resp := h.request(t, http.MethodPost, "/runtime/agents/agent-1/runs", map[string]interface{}{
		"reason": string(shared.RunReasonHeartbeat),
	})

	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusAccepted, resp.Body.String())
	}
	if len(h.runs.calls) != 1 || h.runs.calls[0].Reason != string(shared.RunReasonHeartbeat) {
		t.Fatalf("run spawner calls = %+v, want one call for reason %q", h.runs.calls, shared.RunReasonHeartbeat)
	}
}

// TestRuntimeHandler_SpawnAgentRunRejectsReasonOutsideRegistryAndLogsRunEvent
// pins AC-OFFICE-LAUNCH-SAFETY-004.3 end to end through the HTTP route: a
// reason outside shared.WakeReasonRegistry (the empty string included)
// must be rejected with 400, must never reach the run spawner, and must be
// recorded as a denied run event — the same observable contract already
// proven for errTaskTitleRequired/ErrProjectRequired on other actions.
func TestRuntimeHandler_SpawnAgentRunRejectsReasonOutsideRegistryAndLogsRunEvent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason string
	}{
		{name: "unregistered reason", reason: "whatever-reason-the-agent-invents"},
		{name: "empty reason", reason: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRuntimeHandlerHarness(t, Capabilities{CanSpawnAgentRun: true})

			resp := h.request(t, http.MethodPost, "/runtime/agents/agent-1/runs", map[string]interface{}{
				"reason": tc.reason,
			})

			if resp.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
			}
			if len(h.runs.calls) != 0 {
				t.Fatalf("run spawner called for reason outside the registry: %+v", h.runs.calls)
			}
			assertDeniedRunEvent(t, h.runEvents, "spawn_agent_run", "agent", "agent-1")
		})
	}
}

func TestRuntimeHandler_SpawnAgentRunReturnsPolicyRefusal(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanSpawnAgentRun: true})
	h.runs.err = &runsservice.RefusalError{
		Gate:   runsservice.RefusalCausationDepth,
		Reason: "causation depth exceeds configured limit",
	}

	resp := h.request(t, http.MethodPost, "/runtime/agents/agent-1/runs", map[string]interface{}{
		"reason": string(shared.RunReasonHeartbeat),
	})

	if resp.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusConflict, resp.Body.String())
	}
	var body struct {
		Error string `json:"error"`
		Gate  string `json:"gate"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != "run enqueue refused" || body.Gate != string(runsservice.RefusalCausationDepth) {
		t.Fatalf("response = %#v, want a safe policy refusal", body)
	}
	assertDeniedRunEvent(t, h.runEvents, "spawn_agent_run", "agent", "agent-1")
	if got := h.runEvents.events[0].payload["error"]; got != "run enqueue refused" {
		t.Fatalf("denied event error = %#v, want sanitized refusal", got)
	}
}

func TestRuntimeHandler_ListProjectsUsesTokenWorkspace(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanListProjects: true})
	h.projects.projects = []*models.Project{
		{ID: "project-1", WorkspaceID: "ws-1", Name: "Alpha"},
	}

	resp := h.request(t, http.MethodGet, "/runtime/projects", nil)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusOK, resp.Body.String())
	}
	if len(h.projects.listWorkspaceIDs) != 1 || h.projects.listWorkspaceIDs[0] != "ws-1" {
		t.Fatalf("list workspaces = %+v, want [ws-1]", h.projects.listWorkspaceIDs)
	}
	var body struct {
		Projects []*models.Project `json:"projects"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode projects: %v", err)
	}
	if len(body.Projects) != 1 || body.Projects[0].ID != "project-1" {
		t.Fatalf("projects = %+v", body.Projects)
	}
}

func TestRuntimeHandler_CreateProjectLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateProjects: true})

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{
		"name":         "Alpha",
		"workspace_id": "ws-other",
		"repositories": []string{"github.com/acme/alpha"},
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
	if len(h.projects.created) != 1 || h.projects.created[0].WorkspaceID != "ws-1" {
		t.Fatalf("created projects = %+v", h.projects.created)
	}
	assertActionRunEvent(t, h.runEvents, "create_project", "project", "project-created")
}

func TestRuntimeHandler_CreateProjectDeniedLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanListProjects: true})

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{"name": "Alpha"})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.projects.created) != 0 {
		t.Fatalf("created projects = %d, want 0", len(h.projects.created))
	}
	assertDeniedRunEvent(t, h.runEvents, "create_project", "project", "")
}

func TestRuntimeHandler_CreateProjectDeniesCrossWorkspaceLeadAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateProjects: true})
	if err := h.repository.CreateAgentInstance(context.Background(), &models.AgentInstance{
		ID: "lead-2", WorkspaceID: "ws-2", Name: "Other lead", Role: models.AgentRoleWorker,
	}); err != nil {
		t.Fatalf("create cross-workspace lead: %v", err)
	}

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{
		"name": "Alpha", "lead_agent_profile_id": "lead-2",
	})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.projects.created) != 0 {
		t.Fatalf("created projects = %d, want 0", len(h.projects.created))
	}
	assertDeniedRunEvent(t, h.runEvents, "create_project", "project", "lead-2")
}

func TestRuntimeHandler_CreateProjectDeniesMissingLeadAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateProjects: true})

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{
		"name": "Alpha", "lead_agent_profile_id": "missing-lead",
	})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.projects.created) != 0 {
		t.Fatalf("created projects = %d, want 0", len(h.projects.created))
	}
	assertDeniedRunEvent(t, h.runEvents, "create_project", "project", "missing-lead")
}

func TestRuntimeHandler_CreateProjectDeniesSameWorkspaceLeadAliasAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateProjects: true})
	if err := h.repository.CreateAgentInstance(context.Background(), &models.AgentInstance{
		ID: "lead-1", WorkspaceID: "ws-1", Name: "Platform lead", Role: models.AgentRoleWorker,
	}); err != nil {
		t.Fatalf("create same-workspace lead: %v", err)
	}

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{
		"name": "Alpha", "lead_agent_profile_id": "Platform lead",
	})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.projects.created) != 0 {
		t.Fatalf("created projects = %d, want 0", len(h.projects.created))
	}
	assertDeniedRunEvent(t, h.runEvents, "create_project", "project", "Platform lead")
}

func TestRuntimeHandler_CreateTaskUsesRuntimeToken(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true})

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "Runtime task",
	})

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
}

func TestRuntimeHandler_CreateTaskRequiresProjectWhenWorkspaceHasProjects(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true})
	h.projects.projects = []*models.Project{{ID: "project-1", WorkspaceID: "ws-1"}}

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "Runtime task",
	})

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called without a project selection: %d", h.tasks.calls)
	}
	assertDeniedRunEvent(t, h.runEvents, "create_task", "task", "")
}

func TestRuntimeHandler_CreateTaskWithParentRequiresSubtaskCapability(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "child", "parent_id": "task-1",
	})

	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called without subtask capability: %d", h.tasks.calls)
	}
	if len(h.tasks.workspaceReads) != 0 || len(h.tasks.projectReads) != 0 {
		t.Fatalf("parent relations read before capability denial: %#v/%#v", h.tasks.workspaceReads, h.tasks.projectReads)
	}
	assertDeniedRunEvent(t, h.runEvents, "create_task", "task", "task-1")
}

func TestRuntimeHandler_CreateTaskWithParentRequiresParentScope(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateSubtasks: true}.WithTaskScope("task-1"))
	h.tasks.taskScopes = map[string]taskScope{"parent-2": {WorkspaceID: "ws-1"}}

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "child", "parent_id": "parent-2",
	})

	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called for out-of-scope parent: %d", h.tasks.calls)
	}
	if len(h.tasks.workspaceReads) != 0 || len(h.tasks.projectReads) != 0 {
		t.Fatalf("parent relations read before scope denial: %#v/%#v", h.tasks.workspaceReads, h.tasks.projectReads)
	}
	assertDeniedRunEvent(t, h.runEvents, "create_task", "task", "parent-2")
}

func TestRuntimeHandler_CreateTaskWithParentUsesScopedSubtaskCapability(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateSubtasks: true}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "child", "parent_id": "task-1",
	})

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
	if h.tasks.calls != 1 {
		t.Fatalf("task creator calls = %d, want 1", h.tasks.calls)
	}
	assertActionRunEvent(t, h.runEvents, "create_task", "task", "task-created")
}

func TestRuntimeHandler_CreateTaskRejectsBlankTitleAndLogsRunEvent(t *testing.T) {
	for _, parentID := range []string{"", "parent-1"} {
		name := "root"
		if parentID != "" {
			name = "child"
		}
		t.Run(name, func(t *testing.T) {
			h := newRuntimeHandlerHarness(t, Capabilities{
				CanCreateTasks:    true,
				CanCreateSubtasks: true,
			}.WithTaskScope("parent-1"))

			resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
				"title": " \t ", "parent_id": parentID,
			})

			if resp.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
			}
			if h.tasks.calls != 0 {
				t.Fatalf("task creator called for blank title: %d", h.tasks.calls)
			}
			assertDeniedRunEvent(t, h.runEvents, "create_task", "task", parentID)
		})
	}
}

func TestRuntimeHandler_CreateTaskRejectsUnsupportedFields(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true})

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "Runtime task", "priority": "high",
	})

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called for unsupported input: %d", h.tasks.calls)
	}
}

func TestRuntimeHandler_CreateTaskForcesSignedWorkspaceAndAssignment(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true})
	h.projects.projects = []*models.Project{{ID: "project-1", WorkspaceID: "ws-1"}}

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "Runtime task", "workspace_id": "ws-2", "project_id": "project-1", "assignee": "agent-1",
	})

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}
	if len(h.tasks.rootWorkspaces) != 1 || h.tasks.rootWorkspaces[0] != "ws-1" {
		t.Fatalf("root workspaces = %#v, want signed ws-1", h.tasks.rootWorkspaces)
	}
	if h.tasks.rootProjects[0] != "project-1" || h.tasks.assignees[0] != "agent-1" {
		t.Fatalf("project/assignee = %#v/%#v", h.tasks.rootProjects, h.tasks.assignees)
	}
	assertActionRunEvent(t, h.runEvents, "create_task", "task", "task-created")
}

func TestRuntimeHandler_CreateTaskDeniesCrossWorkspaceRelations(t *testing.T) {
	tests := []struct {
		name          string
		prepare       func(*handlerHarness)
		payload       map[string]interface{}
		auditTargetID string
	}{
		{
			name: "project",
			prepare: func(h *handlerHarness) {
				h.projects.projects = []*models.Project{{ID: "project-2", WorkspaceID: "ws-2"}}
			},
			payload: map[string]interface{}{"title": "task", "project_id": "project-2"},
		},
		{
			name: "parent",
			prepare: func(h *handlerHarness) {
				h.tasks.taskScopes = map[string]taskScope{"parent-2": {WorkspaceID: "ws-2"}}
			},
			payload:       map[string]interface{}{"title": "task", "parent_id": "parent-2"},
			auditTargetID: "parent-2",
		},
		{
			name: "assignee",
			prepare: func(h *handlerHarness) {
				if err := h.repository.CreateAgentInstance(context.Background(), &models.AgentInstance{
					ID: "agent-2", WorkspaceID: "ws-2", Name: "Other worker", Role: models.AgentRoleWorker,
				}); err != nil {
					t.Fatalf("create cross-workspace agent: %v", err)
				}
			},
			payload: map[string]interface{}{"title": "task", "assignee": "agent-2"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newRuntimeHandlerHarness(t, Capabilities{
				CanCreateTasks:    true,
				CanCreateSubtasks: true,
			}.WithTaskScope("parent-2"))
			tc.prepare(h)

			resp := h.request(t, http.MethodPost, "/runtime/tasks", tc.payload)
			if resp.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
			}
			if h.tasks.calls != 0 {
				t.Fatalf("task creator called on denied relation: %d", h.tasks.calls)
			}
			assertDeniedRunEvent(t, h.runEvents, "create_task", "task", tc.auditTargetID)
		})
	}
}

func TestRuntimeHandler_CreateTaskDeniesSameWorkspaceAssigneeAliasAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanCreateTasks: true})
	if err := h.repository.CreateAgentInstance(context.Background(), &models.AgentInstance{
		ID: "agent-2", WorkspaceID: "ws-1", Name: "Platform worker", Role: models.AgentRoleWorker,
	}); err != nil {
		t.Fatalf("create same-workspace assignee: %v", err)
	}

	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
		"title": "task", "assignee": "Platform worker",
	})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called for non-canonical assignee: %d", h.tasks.calls)
	}
	assertDeniedRunEvent(t, h.runEvents, "create_task", "task", "")
}

func TestRuntimeHandler_CreateTaskDeniedWithoutCapability(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{})
	resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{"title": "task"})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if h.tasks.calls != 0 {
		t.Fatalf("task creator called without capability: %d", h.tasks.calls)
	}
	assertDeniedRunEvent(t, h.runEvents, "create_task", "task", "")
}

func TestRuntimeHandler_CreateProjectPersistsOnlyInSignedTokenWorkspace(t *testing.T) {
	h := newRuntimeHandlerHarnessWithProjectManager(t, Capabilities{CanCreateProjects: true},
		func(repo *sqlite.Repository) ProjectManager {
			return projects.NewProjectService(repo, logger.Default(), nil)
		})

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{
		"name":         "Alpha",
		"workspace_id": "ws-other",
		"repositories": []string{"https://github.com/acme/alpha"},
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
	}

	var body struct {
		Project models.Project `json:"project"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	persisted, err := h.repository.GetProject(context.Background(), body.Project.ID)
	if err != nil {
		t.Fatalf("get persisted project: %v", err)
	}
	if persisted.WorkspaceID != "ws-1" {
		t.Fatalf("persisted workspace = %q, want token workspace ws-1", persisted.WorkspaceID)
	}
	otherWorkspaceProjects, err := h.repository.ListProjects(context.Background(), "ws-other")
	if err != nil {
		t.Fatalf("list other workspace projects: %v", err)
	}
	if len(otherWorkspaceProjects) != 0 {
		t.Fatalf("cross-workspace projects = %+v, want none", otherWorkspaceProjects)
	}
}

func TestRuntimeHandler_DeniedProjectCreationDoesNotPersist(t *testing.T) {
	h := newRuntimeHandlerHarnessWithProjectManager(t, Capabilities{CanListProjects: true},
		func(repo *sqlite.Repository) ProjectManager {
			return projects.NewProjectService(repo, logger.Default(), nil)
		})

	resp := h.request(t, http.MethodPost, "/runtime/projects", map[string]interface{}{"name": "Alpha"})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	persisted, err := h.repository.ListProjects(context.Background(), "ws-1")
	if err != nil {
		t.Fatalf("list persisted projects: %v", err)
	}
	if len(persisted) != 0 {
		t.Fatalf("persisted projects = %+v, want none", persisted)
	}
}

func TestRuntimeHandler_DeniesOutOfScopeStatusUpdateAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-2/status", map[string]string{
		"status": "in_review",
	})

	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.status.updates) != 0 {
		t.Fatalf("status updates = %d, want 0", len(h.status.updates))
	}
	assertDeniedRunEvent(t, h.runEvents, "update_task_status", "task", "task-2")
}

func TestRuntimeHandler_DeniesMissingCapabilityAndLogsRunEvent(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{}.WithTaskScope("task-1"))

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "in_review",
	})

	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	if len(h.status.updates) != 0 {
		t.Fatalf("status updates = %d, want 0", len(h.status.updates))
	}
	assertDeniedRunEvent(t, h.runEvents, "update_task_status", "task", "task-1")
}

func TestRuntimeHandler_UpdateTaskStatusReturnsApprovalConflict(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))
	approver := &models.AgentInstance{
		ID:          "approver-1",
		WorkspaceID: "ws-1",
		Name:        "Reviewer",
		Role:        models.AgentRoleWorker,
	}
	if err := h.repository.CreateAgentInstance(context.Background(), approver); err != nil {
		t.Fatalf("create approver: %v", err)
	}
	h.status.err = &pendingApprovalsTestError{ids: []string{"approver-1"}}

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "done",
	})

	if resp.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusConflict, resp.Body.String())
	}
	var body struct {
		Error            string `json:"error"`
		Status           string `json:"status"`
		PendingApprovers []struct {
			AgentProfileID string `json:"agent_profile_id"`
			Name           string `json:"name"`
		} `json:"pending_approvers"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != "approvals pending" || body.Status != "in_review" {
		t.Fatalf("response = %#v", body)
	}
	if len(body.PendingApprovers) != 1 ||
		body.PendingApprovers[0].AgentProfileID != "approver-1" ||
		body.PendingApprovers[0].Name != "Reviewer" {
		t.Fatalf("pending approvers = %#v", body.PendingApprovers)
	}
	assertActionRunEvent(t, h.runEvents, "update_task_status", "task", "task-1")
}

func TestRuntimeHandler_UpdateTaskStatusReturnsValidationError(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))
	h.status.err = &statusValidationTestError{message: "unknown status: invalid"}

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "invalid",
	})

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
	}
}

func TestRuntimeHandler_UpdateTaskStatusReturnsInternalErrorForOperationalFailure(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))
	h.status.err = errors.New("update task state: database unavailable")

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "done",
	})

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusInternalServerError, resp.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != runtimeInternalErrorMessage {
		t.Fatalf("error = %q, want stable internal error", body.Error)
	}
}

func TestRuntimeHandler_LogsInternalErrorWithoutExposingCause(t *testing.T) {
	core, observed := observer.New(zap.ErrorLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("create test logger: %v", err)
	}
	h := newRuntimeHandlerHarnessWithLogger(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"), log)
	underlyingErr := errors.New("update task state: database unavailable")
	h.status.err = underlyingErr

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "done",
	})

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusInternalServerError, resp.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != runtimeInternalErrorMessage {
		t.Fatalf("error = %q, want stable internal error", body.Error)
	}
	entries := observed.All()
	if len(entries) != 1 {
		t.Fatalf("error log entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Message != "office runtime action failed" {
		t.Fatalf("log message = %q, want runtime action failure", entry.Message)
	}
	if got := fmt.Sprint(entry.ContextMap()["error"]); got != underlyingErr.Error() {
		t.Fatalf("logged error = %q, want %q", got, underlyingErr.Error())
	}
}

func TestRuntimeHandler_UpdateTaskStatusAuditsWrappedAuthorizationFailure(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{
		CanUpdateTaskStatus: true,
	}.WithTaskScope("task-1"))
	h.status.err = fmt.Errorf("status update denied: %w", ErrTaskOutOfScope)

	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{
		"status": "done",
	})

	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusForbidden, resp.Body.String())
	}
	assertDeniedRunEvent(t, h.runEvents, "update_task_status", "task", "task-1")
}

func newRuntimeHandlerHarness(t *testing.T, caps Capabilities) *handlerHarness {
	return newRuntimeHandlerHarnessWithProjectManager(t, caps, nil)
}

func newRuntimeHandlerHarnessWithLogger(t *testing.T, caps Capabilities, log *logger.Logger) *handlerHarness {
	return newRuntimeHandlerHarnessWithProjectManagerAndLogger(t, caps, nil, log)
}

func newRuntimeHandlerHarnessWithProjectManager(
	t *testing.T,
	caps Capabilities,
	projectManagerFactory func(*sqlite.Repository) ProjectManager,
) *handlerHarness {
	return newRuntimeHandlerHarnessWithProjectManagerAndLogger(t, caps, projectManagerFactory, logger.Default())
}

func newRuntimeHandlerHarnessWithProjectManagerAndLogger(
	t *testing.T,
	caps Capabilities,
	projectManagerFactory func(*sqlite.Repository) ProjectManager,
	log *logger.Logger,
) *handlerHarness {
	t.Helper()
	if log == nil {
		log = logger.Default()
	}
	gin.SetMode(gin.TestMode)
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store init: %v", err)
	}
	repo, err := sqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	agentSvc := agents.NewAgentService(repo, log, nil)
	agentSvc.SetAuth(agents.NewAgentAuth("runtime-handler-test-key"))
	agent := &models.AgentInstance{
		ID:          "agent-1",
		WorkspaceID: "ws-1",
		Name:        "CEO",
		Role:        models.AgentRoleCEO,
	}
	if err := repo.CreateAgentInstance(context.Background(), agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	capabilityJSON, err := MarshalCapabilities(caps)
	if err != nil {
		t.Fatalf("marshal capabilities: %v", err)
	}
	token, err := agentSvc.MintRuntimeJWT("agent-1", "task-1", "ws-1", "run-1", "sess-1", capabilityJSON)
	if err != nil {
		t.Fatalf("mint runtime token: %v", err)
	}
	comments := &handlerCommentWriter{}
	status := &recordingTaskStatusUpdater{}
	tasks := &handlerTaskCreator{}
	runs := &recordingRunSpawner{}
	projects := &recordingProjectManager{}
	var projectManager ProjectManager = projects
	if projectManagerFactory != nil {
		projectManager = projectManagerFactory(repo)
	}
	runEvents := &recordingRunEvents{}
	decisions := &recordingDecisionRecorder{}
	taskReads := &recordingTaskReads{allowed: map[[2]string]bool{}}
	router := gin.New()
	RegisterRoutes(router.Group(""), NewHandler(
		agentSvc,
		NewActions(ActionDependencies{
			Comments:      comments,
			Tasks:         tasks,
			TaskStatus:    status,
			Agents:        agentSvc,
			Projects:      projectManager,
			Runs:          runs,
			AgentModifier: agentSvc,
			TaskReads:     taskReads,
		}),
		nil,
		runEvents,
		decisions,
		log,
		nil,
	))
	return &handlerHarness{
		router:     router,
		token:      token,
		comments:   comments,
		status:     status,
		projects:   projects,
		tasks:      tasks,
		runs:       runs,
		runEvents:  runEvents,
		decisions:  decisions,
		agentSvc:   agentSvc,
		repository: repo,
		taskReads:  taskReads,
	}
}

func (h *handlerHarness) request(
	t *testing.T,
	method string,
	path string,
	payload interface{},
) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	h.router.ServeHTTP(resp, req)
	return resp
}

func assertActionRunEvent(
	t *testing.T,
	runEvents *recordingRunEvents,
	action string,
	targetType string,
	targetID string,
) {
	t.Helper()
	if len(runEvents.events) != 1 {
		t.Fatalf("run events = %d, want 1", len(runEvents.events))
	}
	event := runEvents.events[0]
	if event.runID != "run-1" || event.eventType != "runtime.action" || event.level != "info" {
		t.Fatalf("event identity = %#v", event)
	}
	if event.payload["action"] != action ||
		event.payload["target_type"] != targetType ||
		event.payload["target_id"] != targetID ||
		event.payload["agent_id"] != "agent-1" ||
		event.payload["session_id"] != "sess-1" {
		t.Fatalf("event payload = %#v", event.payload)
	}
}

func assertDeniedRunEvent(
	t *testing.T,
	runEvents *recordingRunEvents,
	action string,
	targetType string,
	targetID string,
) {
	t.Helper()
	if len(runEvents.events) != 1 {
		t.Fatalf("run events = %d, want 1", len(runEvents.events))
	}
	event := runEvents.events[0]
	if event.runID != "run-1" || event.eventType != "runtime.denied" || event.level != "warn" {
		t.Fatalf("event identity = %#v", event)
	}
	if event.payload["action"] != action ||
		event.payload["target_type"] != targetType ||
		event.payload["target_id"] != targetID ||
		event.payload["agent_id"] != "agent-1" ||
		event.payload["session_id"] != "sess-1" {
		t.Fatalf("event payload = %#v", event.payload)
	}
}
