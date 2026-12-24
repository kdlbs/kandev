package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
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

func TestSessionSettingsCaptureUsesSettledSeedInsteadOfRequestedSeed(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-seed-rejected", Name: "Seed", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-seed-rejected", WorkspaceID: "ws-seed-rejected", Name: "Seed", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	seed := models.SessionRuntimeConfig{
		Model:         "gpt-5.6-rejected",
		ConfigOptions: map[string]string{"reasoning_effort": "low"},
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-seed-rejected", WorkspaceID: "ws-seed-rejected",
		WorkflowID: "wf-seed-rejected", WorkflowStepID: "step-source",
		Title: "Seed rejected", State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.MetaKeyInitialSessionRuntimeConfig:          seed,
			models.MetaKeyInitialSessionRuntimeConfigProfileID: "profile-seed",
		},
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	session := &models.TaskSession{
		ID: "session-seed-rejected", TaskID: "task-seed-rejected", AgentProfileID: "profile-seed",
		State: models.TaskSessionStateCreated, StartedAt: now, UpdatedAt: now,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
	}
	if err := repo.CreateTaskSessionWithInitialRuntimeSeed(ctx, session); err != nil {
		t.Fatalf("CreateTaskSessionWithInitialRuntimeSeed: %v", err)
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.eventBus = &recordingEventBus{}
	svc.handleSessionModelsEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-seed-rejected", SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			CurrentModelID: "gpt-5.6-fallback",
			OriginalConfigCandidate: []streams.ConfigOption{
				{Type: "select", ID: "model", Category: "model", CurrentValue: "gpt-5.6-fallback"},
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
	if !ok || snapshot.Model != "gpt-5.6-fallback" || snapshot.ConfigOptions["reasoning_effort"] != "medium" {
		t.Fatalf("starting snapshot = %+v, %v; want settled gpt-5.6-fallback/medium", snapshot, ok)
	}
}

type resultAwareSessionAgent struct {
	*mockAgentManager
	modelResult   func(sessionID, modelID string) lifecycle.SessionConfigurationResult
	optionResult  func(sessionID, configID, value string) lifecycle.SessionConfigurationResult
	modelApplied  func(sessionID, modelID string)
	optionApplied func(sessionID, configID, value string)
}

func confirmedSessionConfigurationResult(configID, requested string) lifecycle.SessionConfigurationResult {
	return lifecycle.SessionConfigurationResult{
		ConfigID: configID, Requested: requested, Effective: requested, Confirmed: true,
	}
}

func (a *resultAwareSessionAgent) SetSessionModelBySessionIDWithResult(
	ctx context.Context,
	sessionID, modelID string,
) (lifecycle.SessionConfigurationResult, error) {
	if err := a.SetSessionModelBySessionID(ctx, sessionID, modelID); err != nil {
		return lifecycle.SessionConfigurationResult{ConfigID: "model", Requested: modelID}, err
	}
	if a.modelApplied != nil {
		a.modelApplied(sessionID, modelID)
	}
	if a.modelResult != nil {
		return a.modelResult(sessionID, modelID), nil
	}
	return confirmedSessionConfigurationResult("model", modelID), nil
}

func (a *resultAwareSessionAgent) SetSessionConfigOptionBySessionIDWithResult(
	ctx context.Context,
	sessionID, configID, value string,
) (lifecycle.SessionConfigurationResult, error) {
	if err := a.SetSessionConfigOptionBySessionID(ctx, sessionID, configID, value); err != nil {
		return lifecycle.SessionConfigurationResult{ConfigID: configID, Requested: value}, err
	}
	if a.optionApplied != nil {
		a.optionApplied(sessionID, configID, value)
	}
	if a.optionResult != nil {
		return a.optionResult(sessionID, configID, value), nil
	}
	return confirmedSessionConfigurationResult(configID, value), nil
}

func seedLiveRestoreSession(
	t *testing.T,
	agentMgr executor.AgentManagerClient,
	id string,
	original models.SessionOriginalEffectiveConfiguration,
	overrides models.SessionRuntimeConfig,
) (*Service, *mockMessageCreator, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-"+id, "session-"+id, "step-source")
	taskSession, err := repo.GetTaskSession(ctx, "session-"+id)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	taskSession.State = models.TaskSessionStateWaitingForInput
	taskSession.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
	if err := repo.UpdateTaskSession(ctx, taskSession); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}
	if _, err := repo.RemoveSessionMetadataKey(ctx, taskSession.ID, models.SessionMetaKeyStartingConfigCapturePending); err != nil {
		t.Fatalf("remove pending marker: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, taskSession.ID, models.SessionMetaKeyOriginalEffectiveConfig, original); err != nil {
		t.Fatalf("set original snapshot: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, taskSession.ID, models.SessionMetaKeyRuntimeConfigOverrides, overrides); err != nil {
		t.Fatalf("set runtime overrides: %v", err)
	}
	taskSession, err = repo.GetTaskSession(ctx, taskSession.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	return svc, messages, taskSession
}

func TestWorkflowLiveConfigPersistsOnlyConfirmedResults(t *testing.T) {
	ctx := context.Background()
	original := models.SessionOriginalEffectiveConfiguration{
		Model:         "gpt-5.6-luna",
		ConfigOptions: map[string]string{"reasoning_effort": "high"},
	}
	overrides := models.SessionRuntimeConfig{
		Model:         "gpt-5.6-sol",
		ConfigOptions: map[string]string{"reasoning_effort": "low"},
	}
	for _, tc := range []struct {
		name             string
		modelResult      func(string, string) lifecycle.SessionConfigurationResult
		optionResult     func(string, string, string) lifecycle.SessionConfigurationResult
		wantModel        string
		wantEffort       string
		wantWarningField string
	}{
		{
			name: "confirmed model unconfirmed option",
			optionResult: func(_ string, configID, value string) lifecycle.SessionConfigurationResult {
				return lifecycle.SessionConfigurationResult{
					ConfigID: configID, Requested: value, Effective: "medium", Confirmed: true,
				}
			},
			wantModel: "gpt-5.6-luna", wantEffort: "low", wantWarningField: "reasoning_effort",
		},
		{
			name: "unconfirmed model confirmed option",
			modelResult: func(_ string, modelID string) lifecycle.SessionConfigurationResult {
				return lifecycle.SessionConfigurationResult{
					ConfigID: "model", Requested: modelID, Effective: "gpt-5.6-sol", Confirmed: true,
				}
			},
			wantModel: "gpt-5.6-sol", wantEffort: "high", wantWarningField: "model",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := &resultAwareSessionAgent{
				mockAgentManager: &mockAgentManager{
					isAgentRunning: true, setSessionModelSupported: true, setSessionConfigSupported: true,
				},
				modelResult:  tc.modelResult,
				optionResult: tc.optionResult,
			}
			svc, messages, session := seedLiveRestoreSession(t, agent, "confirmed-"+strings.ReplaceAll(tc.name, " ", "-"), original, overrides)
			svc.applyWorkflowSessionConfigOnEnter(ctx, session.TaskID, session,
				configureSessionStep("step-restore", "codex", "restore_original", "", nil))

			if len(agent.setSessionModelCalls) != 1 || len(agent.setSessionConfigCalls) != 1 {
				t.Fatalf("setter calls = %#v %#v, want both fields attempted", agent.setSessionModelCalls, agent.setSessionConfigCalls)
			}
			stored, err := svc.repo.GetTaskSession(ctx, session.ID)
			if err != nil {
				t.Fatalf("reload session: %v", err)
			}
			storedOverrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
			if !ok || storedOverrides.Model != tc.wantModel || storedOverrides.ConfigOptions["reasoning_effort"] != tc.wantEffort {
				t.Fatalf("stored overrides = %+v, %v; want %s/%s", storedOverrides, ok, tc.wantModel, tc.wantEffort)
			}
			warnings := messages.workflowSessionConfigWarnings()
			if len(warnings) != 1 || !strings.Contains(warnings[0], tc.wantWarningField) {
				t.Fatalf("warnings = %#v, want one naming %s", warnings, tc.wantWarningField)
			}
		})
	}
}

func TestWorkflowLiveRestoreTreatsDisplayOnlyCatalogAsUnverified(t *testing.T) {
	ctx := context.Background()
	original := models.SessionOriginalEffectiveConfiguration{
		Model: "gpt-5.6-luna",
		ConfigOptions: map[string]string{
			"reasoning_effort": "high",
			"verbosity":        "high",
		},
	}
	overrides := models.SessionRuntimeConfig{
		Model:         "gpt-5.6-luna",
		ConfigOptions: map[string]string{"reasoning_effort": "high"},
	}
	agent := &sessionModelStateAgent{
		mockAgentManager: &mockAgentManager{
			isAgentRunning: true, setSessionModelSupported: true, setSessionConfigSupported: true,
		},
		state: &lifecycle.CachedModelState{
			CurrentModelID: "gpt-5.6-luna",
			ConfigOptions: []streams.ConfigOption{
				{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
			},
			ConfigOptionsDisplayOnly: true,
		},
	}
	svc, messages, session := seedLiveRestoreSession(t, agent, "display-only", original, overrides)
	svc.applyWorkflowSessionConfigOnEnter(ctx, session.TaskID, session,
		configureSessionStep("step-restore", "codex", "restore_original", "", nil))

	if len(agent.setSessionConfigCalls) != 1 || agent.setSessionConfigCalls[0].ConfigID != "verbosity" ||
		agent.setSessionConfigCalls[0].Value != "high" {
		t.Fatalf("option calls = %#v, want verbosity=high attempted despite display-only catalog", agent.setSessionConfigCalls)
	}
	stored, err := svc.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	storedOverrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if !ok || storedOverrides.ConfigOptions["verbosity"] != "high" {
		t.Fatalf("stored overrides = %+v, %v; want restored verbosity", storedOverrides, ok)
	}
	if warnings := messages.workflowSessionConfigWarnings(); len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
}

func TestWorkflowRestoreWarnsForStalePendingCaptureMarker(t *testing.T) {
	ctx := context.Background()
	repo, svc, agent, messages, session := seedConfigureSessionTest(
		t, "task-stale-pending", "session-stale-pending", "codex",
	)
	step := configureSessionStep("step-restore", "codex", "restore_original", "", nil)
	svc.applyWorkflowSessionConfigOnEnter(ctx, session.TaskID, session, step)
	if len(messages.workflowSessionConfigWarnings()) != 1 {
		t.Fatalf("warnings = %#v, want one missing-snapshot warning for stale pending marker", messages.workflowSessionConfigWarnings())
	}
	if len(agent.setSessionModelCalls) != 0 || len(agent.setSessionConfigCalls) != 0 {
		t.Fatalf("stale pending restore wrote provider settings: %#v %#v", agent.setSessionModelCalls, agent.setSessionConfigCalls)
	}

	session.State = models.TaskSessionStateCreated
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}
	reloaded, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	svc.applyWorkflowSessionConfigOnEnter(ctx, session.TaskID, reloaded, step)
	if len(messages.workflowSessionConfigWarnings()) != 1 {
		t.Fatalf("warnings = %#v, want first-launch capture in progress to stay silent", messages.workflowSessionConfigWarnings())
	}
}

type taskLookupErrorRepo struct {
	Repository *sqliterepo.Repository
	err        error
}

func (r taskLookupErrorRepo) GetTask(context.Context, string) (*models.Task, error) {
	return nil, r.err
}

func TestSessionSettingsCapturePropagatesTaskLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-capture-lookup", "session-capture-lookup", "step-capture")
	session, err := repo.GetTaskSession(ctx, "session-capture-lookup")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	session.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.repo = newRepoDouble(taskLookupErrorRepo{Repository: repo, err: errors.New("task lookup unavailable")})
	snapshot, err := svc.captureStartingSessionConfiguration(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-capture-lookup", SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			CurrentModelID: "gpt-5.6-luna",
			Data:           map[string]any{"original_config_settled": true},
		},
	})
	if err == nil || snapshot != nil {
		t.Fatalf("capture on task lookup failure = %+v, %v; want error and no snapshot", snapshot, err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if !models.SessionStartingConfigCapturePending(stored.Metadata) {
		t.Fatalf("task lookup failure consumed pending capture marker: %#v", stored.Metadata)
	}
	if _, ok := models.LoadOriginalSessionEffectiveConfiguration(stored.Metadata); ok {
		t.Fatalf("task lookup failure wrote starting snapshot: %#v", stored.Metadata)
	}
}

func TestResumeCandidateRejectionKeepsPendingStartCapture(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-resume-capture", "session-resume-capture", "step-start")
	session, err := repo.GetTaskSession(ctx, "session-resume-capture")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	if _, err := svc.loadResumeSessionCandidate(ctx, session.TaskID, session.ID, executor.ResumeOptions{}, nil); err == nil {
		t.Fatal("loadResumeSessionCandidate succeeded without an executor record")
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if !models.SessionStartingConfigCapturePending(stored.Metadata) {
		t.Fatalf("rejected resume candidate retired pending capture marker: %#v", stored.Metadata)
	}
}

func TestResumeAdmissionOwnerRetiresPendingStartCapture(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-resume-owner", "session-resume-owner", "step-start")
	session, err := repo.GetTaskSession(ctx, "session-resume-owner")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "execution-resume-owner")
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	admission, err := svc.prepareResumeSessionAdmission(ctx, session.TaskID, session.ID, executor.ResumeOptions{}, false, nil)
	if err != nil || admission == nil || admission.attempt == nil {
		t.Fatalf("prepareResumeSessionAdmission = %#v, %v; want owned attempt", admission, err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if models.SessionStartingConfigCapturePending(stored.Metadata) {
		t.Fatalf("resume admission owner kept pending capture marker: %#v", stored.Metadata)
	}
}
