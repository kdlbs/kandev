package orchestrator

import (
	"context"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

func setAsOriginalStep() *wfmodels.WorkflowStep {
	return workflowmove.OverlayStep(
		&wfmodels.WorkflowStep{ID: "step-original", WorkflowID: "wf1", Name: "Original"},
		&workflowmove.EntryOptions{
			Model: "gpt-5.6-luna", ConfigOptions: map[string]string{"effort": "high"}, SetAsOriginal: true,
		},
	)
}

func requireOriginalConfig(t *testing.T, repo *sqliterepo.Repository, sessionID string, want models.SessionOriginalEffectiveConfiguration) {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	got, _ := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("original configuration = %+v, want %+v", got, want)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.2
func TestProcessOnEnter_SetAsOriginalMergesIntoLiveOriginal(t *testing.T) {
	ctx := context.Background()
	repo, svc, _, _, session := seedConfigureSessionTest(t, "task-orig-live", "session-orig-live", "codex")
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOriginalEffectiveConfig,
		models.SessionOriginalEffectiveConfiguration{
			Model: "gpt-5.6-sol", ConfigOptions: map[string]string{"effort": "medium", "speed": "normal"},
		}); err != nil {
		t.Fatalf("seed original: %v", err)
	}

	svc.processOnEnter(ctx, "task-orig-live", session, setAsOriginalStep(), "", 0, nil)

	requireOriginalConfig(t, repo, session.ID, models.SessionOriginalEffectiveConfiguration{
		Model: "gpt-5.6-luna", ConfigOptions: map[string]string{"effort": "high", "speed": "normal"},
	})
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1, 007.2
func TestProcessOnEnter_SetAsOriginalWaitsForStartupCapture(t *testing.T) {
	ctx := context.Background()
	repo, svc, agent, _, session := seedConfigureSessionTest(t, "task-orig-cold", "session-orig-cold", "codex")
	agent.isAgentRunning = false

	svc.processOnEnter(ctx, "task-orig-cold", session, setAsOriginalStep(), "", 0, nil)
	if _, err := svc.sessionOriginalEffectiveConfigurationForEvent(ctx, session.ID, &lifecycle.AgentStreamEventData{
		CurrentModelID: "gpt-5.6-sol",
		OriginalConfigCandidate: []streams.ConfigOption{
			{ID: "effort", Type: "select", CurrentValue: "medium"},
			{ID: "speed", Type: "select", CurrentValue: "normal"},
		},
		Data: map[string]any{"original_config_settled": true},
	}); err != nil {
		t.Fatalf("capture original: %v", err)
	}

	requireOriginalConfig(t, repo, session.ID, models.SessionOriginalEffectiveConfiguration{
		Model: "gpt-5.6-luna", ConfigOptions: map[string]string{"effort": "high", "speed": "normal"},
	})
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.3
func TestProcessOnEnter_SetAsOriginalIgnoresNonOriginalRecipient(t *testing.T) {
	ctx := context.Background()
	repo, svc, _, messages, session := seedConfigureSessionTest(t, "task-orig-other", "session-orig-other", "codex")
	original := models.SessionOriginalEffectiveConfiguration{Model: "gpt-5.6-sol"}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOriginalEffectiveConfig, original); err != nil {
		t.Fatalf("seed original: %v", err)
	}
	if err := repo.SetTaskMetadataKey(ctx, "task-orig-other", models.MetaKeyWorkflowInitialSession,
		models.WorkflowInitialSessionSnapshot{SessionID: "session-elsewhere"}); err != nil {
		t.Fatalf("point original elsewhere: %v", err)
	}

	svc.processOnEnter(ctx, "task-orig-other", session, setAsOriginalStep(), "", 0, nil)

	requireOriginalConfig(t, repo, session.ID, original)
	if len(messages.sessionMessages) == 0 {
		t.Fatal("expected a session-configuration warning for a non-original recipient")
	}
}
