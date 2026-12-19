package orchestrator

import (
	"context"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestSessionSettingsLiveRestoreSkipsUnsupportedOptionWithOneWarning(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-partial", "session-partial", "step-source")
	session, err := repo.GetTaskSession(ctx, "session-partial")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}
	if _, err := repo.RemoveSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyStartingConfigCapturePending); err != nil {
		t.Fatalf("remove pending marker: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOriginalEffectiveConfig, models.SessionOriginalEffectiveConfiguration{
		Model: "gpt-5.6-luna",
		ConfigOptions: map[string]string{
			"reasoning_effort": "high",
			"verbosity":        "high",
		},
	}); err != nil {
		t.Fatalf("set starting snapshot: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyRuntimeConfigOverrides, models.SessionRuntimeConfig{
		Model: "gpt-5.6-sol",
		ConfigOptions: map[string]string{
			"reasoning_effort": "high",
			"verbosity":        "high",
		},
	}); err != nil {
		t.Fatalf("set current overrides: %v", err)
	}
	agent := &sessionModelStateAgent{
		mockAgentManager: &mockAgentManager{
			isAgentRunning: true, setSessionModelSupported: true, setSessionConfigSupported: true,
		},
		state: &lifecycle.CachedModelState{
			ConfigOptions: []streams.ConfigOption{
				{Type: "select", ID: "reasoning_effort"},
				{Type: "toggle", ID: "fast_mode"},
			},
			ConfigOptionsSettled: true,
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	session, err = repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}

	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-partial", session,
		configureSessionStep("step-restore", "codex", "restore_original", "", nil))

	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "gpt-5.6-luna" {
		t.Fatalf("model calls = %#v, want Luna", agent.setSessionModelCalls)
	}
	if len(agent.setSessionConfigCalls) != 1 || agent.setSessionConfigCalls[0].ConfigID != "reasoning_effort" ||
		agent.setSessionConfigCalls[0].Value != "high" {
		t.Fatalf("config calls = %#v, want only supported effort", agent.setSessionConfigCalls)
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload restored session: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	if !ok || overrides.Model != "gpt-5.6-luna" || overrides.ConfigOptions["reasoning_effort"] != "high" ||
		overrides.ConfigOptions["verbosity"] != "high" {
		t.Fatalf("restored overrides = %+v, %v; want model/effort restored and verbosity retained", overrides, ok)
	}
	warnings := messages.workflowSessionConfigWarnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "verbosity") ||
		!strings.Contains(warnings[0], "previous values") {
		t.Fatalf("warnings = %#v, want one partial-result warning naming verbosity", warnings)
	}
}

func TestSessionSettingsPreviewProjectsRestoresActiveSessionAndLegacyFallback(t *testing.T) {
	previewStep := func(operation string) *wfmodels.WorkflowStep {
		return configureSessionStep("step-target", "codex", operation, "", nil)
	}
	baseMetadata := func() map[string]interface{} {
		return map[string]interface{}{
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Model:         "gpt-5.6-sol",
				ConfigOptions: map[string]string{"reasoning_effort": "low"},
			},
			models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
				Model:         "gpt-5.6-luna",
				ConfigOptions: map[string]string{"reasoning_effort": "high"},
			},
			models.SessionMetaKeyUserSessionSettings: models.SessionRuntimeConfig{
				Model: "gpt-5.6-mini",
			},
		}
	}
	currentSession := func(metadata map[string]interface{}) *models.TaskSession {
		return &models.TaskSession{
			ID: "session-current", TaskID: "task-1", AgentProfileID: "profile-analysis",
			State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
			AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
			Metadata:             metadata,
		}
	}
	buildPreview := func(session *models.TaskSession, operation string) *WorkflowMovePreview {
		return buildWorkflowMovePreview(workflowMovePreviewInput{
			TaskID: "task-1", SourceSession: session, Sessions: []*models.TaskSession{session},
			Destination: previewStep(operation), TargetProfileID: "profile-analysis",
			StartPolicy:     models.WorkflowProfileSessionStartPolicyReuse,
			SourceEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
		})
	}

	restoreUser := buildPreview(currentSession(baseMetadata()), "restore_user_settings")
	if restoreUser.Model.After.ID != "gpt-5.6-mini" || restoreUser.Model.After.ConfigOptions["reasoning_effort"] != "high" ||
		restoreUser.Model.AfterSource != previewSourceStepRule || len(restoreUser.Notices) != 0 {
		t.Fatalf("restore user preview = %#v, want manual model with starting fallback and no notices", restoreUser)
	}
	restoreOriginal := buildPreview(currentSession(baseMetadata()), "restore_original")
	if restoreOriginal.Model.After.ID != "gpt-5.6-luna" ||
		restoreOriginal.Model.After.ConfigOptions["reasoning_effort"] != "high" ||
		restoreOriginal.Model.AfterSource != "original" || len(restoreOriginal.Notices) != 0 {
		t.Fatalf("restore original preview = %#v, want starting model and original source", restoreOriginal)
	}

	legacyMetadata := baseMetadata()
	delete(legacyMetadata, models.SessionMetaKeyOriginalEffectiveConfig)
	for _, operation := range []string{"restore_original", "restore_user_settings"} {
		legacy := buildPreview(currentSession(legacyMetadata), operation)
		foundMissing := false
		for _, notice := range legacy.Notices {
			if notice.Code == "missing_original_snapshot" {
				foundMissing = true
			}
		}
		if !foundMissing || legacy.Model.After.ID != "gpt-5.6-sol" ||
			legacy.Model.AfterSource != "override" {
			t.Fatalf("legacy %s preview = %#v, want missing snapshot notice and unchanged override", operation, legacy)
		}
	}

	for _, operation := range []string{"restore_original", "restore_user_settings"} {
		fresh := buildWorkflowMovePreview(workflowMovePreviewInput{
			TaskID: "task-1", Destination: previewStep(operation), TargetProfileID: "profile-new",
			ProfileInfo: &executor.AgentProfileInfo{ProfileID: "profile-new", ProfileName: "New", AgentName: "codex", Model: "gpt-5.6-luna"},
			StartPolicy: models.WorkflowProfileSessionStartPolicyReuse, SessionlessLaunchAllowed: true,
		})
		if fresh.Outcome != WorkflowMovePreviewOutcomeCreateNew || len(fresh.Notices) != 0 ||
			fresh.Model.After.ID != "gpt-5.6-luna" {
			t.Fatalf("fresh %s preview = %#v, want unchanged launch values without notice", operation, fresh)
		}
	}
}

func TestSessionSettingsRestoreUserSettingsUsesStartingValuesWithoutManualFields(t *testing.T) {
	session := &models.TaskSession{
		Metadata: map[string]interface{}{
			models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
				Model:         "gpt-5.6-luna",
				ConfigOptions: map[string]string{"reasoning_effort": "high"},
			},
		},
	}
	resolved, ok := resolveConfigureSessionTarget(session, wfmodels.ConfigureSessionRule{
		AgentName: "codex", Operation: wfmodels.ConfigureSessionRestoreUserSettings,
	})
	if !ok || resolved.appliedManual || resolved.target.model != "gpt-5.6-luna" ||
		resolved.target.configOptions["reasoning_effort"] != "high" {
		t.Fatalf("resolved fallback = %+v, %v", resolved, ok)
	}
	session.Metadata[models.SessionMetaKeyUserSessionSettings] = models.SessionRuntimeConfig{
		Model: "gpt-5.6-mini",
	}
	resolved, ok = resolveConfigureSessionTarget(session, wfmodels.ConfigureSessionRule{
		AgentName: "codex", Operation: wfmodels.ConfigureSessionRestoreUserSettings,
	})
	if !ok || !resolved.appliedManual || resolved.target.model != "gpt-5.6-mini" ||
		resolved.target.configOptions["reasoning_effort"] != "high" {
		t.Fatalf("resolved manual overlay = %+v, %v", resolved, ok)
	}
}
