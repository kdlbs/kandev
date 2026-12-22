package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
func TestMoveOverrideModelIsNotRestoredAsUserSetting(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-move-user", Name: "Move", CreatedAt: now, UpdatedAt: now}))
	must(repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-move-user", WorkspaceID: "ws-move-user", Name: "Move", CreatedAt: now, UpdatedAt: now}))
	must(repo.CreateTask(ctx, &models.Task{
		ID: "task-move-user", WorkspaceID: "ws-move-user", WorkflowID: "wf-move-user",
		WorkflowStepID: "step-source", Title: "Move settings", State: v1.TaskStateInProgress,
		CreatedAt: now, UpdatedAt: now,
	}))
	session := &models.TaskSession{
		ID: "session-move-user", TaskID: "task-move-user",
		State: models.TaskSessionStateWaitingForInput, StartedAt: now, UpdatedAt: now, IsPrimary: true,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex", "model": "gpt-5.6-luna"},
	}
	must(repo.CreateTaskSession(ctx, session))
	must(repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOriginalEffectiveConfig,
		models.SessionOriginalEffectiveConfiguration{Model: "gpt-5.6-luna"}))
	must(repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyUserSessionSettings,
		models.SessionRuntimeConfig{Model: "gpt-5.6-mini"}))
	agent := &mockAgentManager{isAgentRunning: true, setSessionModelSupported: true, setSessionConfigSupported: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.eventBus = &recordingEventBus{}

	moved := workflowmove.OverlayStep(&wfmodels.WorkflowStep{ID: "step-move", Name: "Review"},
		&workflowmove.EntryOptions{Model: "gpt-5.6-sol"})
	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-move-user", session, moved)
	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "gpt-5.6-sol" {
		t.Fatalf("move model calls = %#v, want one call for the move's model", agent.setSessionModelCalls)
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	must(err)
	if preferences, ok := models.LoadUserSessionSettings(updated.Metadata); !ok || preferences.Model != "gpt-5.6-mini" {
		t.Fatalf("user session settings = %+v, %v; the move's model must not replace the manual choice", preferences, ok)
	}

	restoreUser := configureSessionStep("step-restore-user", "codex", "restore_user_settings", "", nil)
	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-move-user", updated, restoreUser)
	if len(agent.setSessionModelCalls) != 2 || agent.setSessionModelCalls[1].ModelID != "gpt-5.6-mini" {
		t.Fatalf("restore user model calls = %#v, want the manual choice", agent.setSessionModelCalls)
	}
}
