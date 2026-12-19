package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestSessionSettingsRestoreOriginalAndUserChoices(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-user-settings", Name: "Settings", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-user-settings", WorkspaceID: "ws-user-settings", Name: "Settings", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-user-settings", WorkspaceID: "ws-user-settings",
		WorkflowID: "wf-user-settings", WorkflowStepID: "step-source",
		Title: "Session settings", State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	profileSnapshot := map[string]interface{}{
		"agent_name":     "codex",
		"model":          "gpt-5.6-luna",
		"config_options": map[string]interface{}{"reasoning_effort": "high"},
	}
	session := &models.TaskSession{
		ID: "session-b", TaskID: "task-user-settings",
		State:     models.TaskSessionStateWaitingForInput,
		StartedAt: now, UpdatedAt: now, IsPrimary: true,
		AgentProfileSnapshot: profileSnapshot,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	agent := &mockAgentManager{
		isAgentRunning: true, setSessionModelSupported: true, setSessionConfigSupported: true,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.eventBus = &recordingEventBus{}

	setStep := configureSessionStep("step-set", "codex", "set", "gpt-5.6-sol", map[string]string{"reasoning_effort": "low"})
	svc.applyWorkflowSessionConfigBeforeLaunch(ctx, "task-user-settings", session, setStep)

	svc.handleSessionModelsEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-user-settings", SessionID: "session-b",
		Data: &lifecycle.AgentStreamEventData{
			CurrentModelID: "gpt-5.6-sol",
			OriginalConfigCandidate: []streams.ConfigOption{
				{Type: "select", ID: "model", Category: "model", CurrentValue: "gpt-5.6-luna"},
				{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
			},
			ConfigOptions: []streams.ConfigOption{{Type: "select", ID: "reasoning_effort", CurrentValue: "low"}},
			Data:          map[string]any{"original_config_settled": true},
		},
	})
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	snapshot, ok := models.LoadOriginalSessionEffectiveConfiguration(updated.Metadata)
	if !ok || snapshot.Model != "gpt-5.6-luna" || snapshot.ConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("starting snapshot = %+v, %v; want Luna High", snapshot, ok)
	}
	if models.SessionStartingConfigCapturePending(updated.Metadata) {
		t.Fatalf("capture marker remained: %#v", updated.Metadata)
	}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyUserSessionSettings, models.SessionRuntimeConfig{
		Model: "gpt-5.6-mini",
	}); err != nil {
		t.Fatalf("seed manual choice: %v", err)
	}

	restoreOriginal := configureSessionStep("step-restore", "codex", "restore_original", "", nil)
	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-user-settings", updated, restoreOriginal)
	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "gpt-5.6-luna" {
		t.Fatalf("restore original model calls = %#v", agent.setSessionModelCalls)
	}
	if len(agent.setSessionConfigCalls) != 1 || agent.setSessionConfigCalls[0].Value != "high" {
		t.Fatalf("restore original config calls = %#v", agent.setSessionConfigCalls)
	}
	updated, err = repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload after restore original: %v", err)
	}
	restoreUser := configureSessionStep("step-restore-user", "codex", "restore_user_settings", "", nil)
	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-user-settings", updated, restoreUser)
	if len(agent.setSessionModelCalls) != 2 || agent.setSessionModelCalls[1].ModelID != "gpt-5.6-mini" {
		t.Fatalf("restore user model calls = %#v", agent.setSessionModelCalls)
	}
	updated, err = repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload after restore user: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	if !ok || overrides.Model != "gpt-5.6-mini" || overrides.ConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("runtime overrides = %+v, %v", overrides, ok)
	}
	preferences, ok := models.LoadUserSessionSettings(updated.Metadata)
	if !ok || preferences.Model != "gpt-5.6-mini" || len(preferences.ConfigOptions) != 0 {
		t.Fatalf("user session settings = %+v, %v", preferences, ok)
	}

	// Restoring again to the same values is a silent no-op.
	modelCalls, configCalls := len(agent.setSessionModelCalls), len(agent.setSessionConfigCalls)
	svc.applyWorkflowSessionConfigOnEnter(ctx, "task-user-settings", updated, restoreUser)
	if len(agent.setSessionModelCalls) != modelCalls || len(agent.setSessionConfigCalls) != configCalls {
		t.Fatalf("equal restore performed calls: %#v %#v", agent.setSessionModelCalls, agent.setSessionConfigCalls)
	}
}

func TestSessionSettingsCaptureIncludesNewTaskSeedAndExcludesStartStepSet(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-seed-settings", Name: "Seed", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-seed-settings", WorkspaceID: "ws-seed-settings", Name: "Seed", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	seed := models.SessionRuntimeConfig{
		Model:         "gpt-5.6-luna",
		ConfigOptions: map[string]string{"reasoning_effort": "high"},
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-seed-settings", WorkspaceID: "ws-seed-settings",
		WorkflowID: "wf-seed-settings", WorkflowStepID: "step-source",
		Title: "Seed settings", State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.MetaKeyInitialSessionRuntimeConfig:          seed,
			models.MetaKeyInitialSessionRuntimeConfigProfileID: "profile-seed",
		},
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	session := &models.TaskSession{
		ID: "session-seed-settings", TaskID: "task-seed-settings", AgentProfileID: "profile-seed",
		State: models.TaskSessionStateCreated, StartedAt: now, UpdatedAt: now,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
	}
	if err := repo.CreateTaskSessionWithInitialRuntimeSeed(ctx, session); err != nil {
		t.Fatalf("CreateTaskSessionWithInitialRuntimeSeed: %v", err)
	}
	agent := &mockAgentManager{isAgentRunning: false}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.eventBus = &recordingEventBus{}

	setStep := configureSessionStep("step-set", "codex", "set", "gpt-5.6-sol", map[string]string{"reasoning_effort": "low"})
	svc.applyWorkflowSessionConfigBeforeLaunch(ctx, "task-seed-settings", session, setStep)
	svc.handleSessionModelsEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-seed-settings", SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			CurrentModelID: "gpt-5.6-profile",
			OriginalConfigCandidate: []streams.ConfigOption{
				{Type: "select", ID: "model", Category: "model", CurrentValue: "gpt-5.6-profile"},
				{Type: "select", ID: "reasoning_effort", CurrentValue: "medium"},
			},
			Data: map[string]any{"original_config_settled": true},
		},
	})
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	snapshot, ok := models.LoadOriginalSessionEffectiveConfiguration(updated.Metadata)
	if !ok || snapshot.Model != "gpt-5.6-luna" || snapshot.ConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("starting snapshot = %+v, %v; want seed Luna High", snapshot, ok)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	if !ok || overrides.Model != "gpt-5.6-sol" || overrides.ConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("runtime overrides = %+v, %v; want start-step Set Sol Low", overrides, ok)
	}
	if _, ok := models.LoadUserSessionSettings(updated.Metadata); ok {
		t.Fatalf("workflow write created user session settings: %#v", updated.Metadata)
	}
}

func TestSessionSettingsExistingSessionWithoutSnapshotWarnsAndSkipsBothRestores(t *testing.T) {
	repo, svc, agent, messages, session := seedConfigureSessionTest(t, "task-legacy", "session-legacy", "codex")
	ctx := context.Background()
	if _, err := repo.RemoveSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyStartingConfigCapturePending); err != nil {
		t.Fatalf("remove pending capture marker: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyUserSessionSettings, models.SessionRuntimeConfig{
		Model: "gpt-5.6-mini",
	}); err != nil {
		t.Fatalf("seed manual choice: %v", err)
	}
	for _, operation := range []string{"restore_original", "restore_user_settings"} {
		before := len(messages.workflowSessionConfigWarnings())
		svc.applyWorkflowSessionConfigOnEnter(ctx, "task-legacy", session,
			configureSessionStep("step-"+operation, "codex", operation, "", nil))
		if len(agent.setSessionModelCalls) != 0 || len(agent.setSessionConfigCalls) != 0 {
			t.Fatalf("%s wrote provider settings: %#v %#v", operation, agent.setSessionModelCalls, agent.setSessionConfigCalls)
		}
		if got := len(messages.workflowSessionConfigWarnings()) - before; got != 1 {
			t.Fatalf("%s warnings = %d, want 1", operation, got)
		}
		updated, err := repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			t.Fatalf("reload session: %v", err)
		}
		if overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata); ok &&
			(overrides.Model != "" || len(overrides.ConfigOptions) > 0) {
			t.Fatalf("%s persisted overrides: %+v", operation, overrides)
		}
	}
}

type sessionModelStateAgent struct {
	*mockAgentManager
	state *lifecycle.CachedModelState
}

func (a *sessionModelStateAgent) GetModelStateForSession(string) *lifecycle.CachedModelState {
	return a.state
}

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
			"reasoning_effort": "low",
			"verbosity":        "low",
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
		overrides.ConfigOptions["verbosity"] != "low" {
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
