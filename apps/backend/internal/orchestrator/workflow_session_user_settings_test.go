package orchestrator

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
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

func TestSessionSettingsReusedSessionLiveStoppedRestartAndPreviewAgree(t *testing.T) {
	ctx := context.Background()
	repo, svc, agent, _, primary := seedConfigureSessionTest(t, "task-reuse-settings", "session-a-reuse", "codex")
	for key, value := range map[string]interface{}{
		models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
			Model: "A-original", ConfigOptions: map[string]string{"effort": "high"},
		},
		models.SessionMetaKeyUserSessionSettings: models.SessionRuntimeConfig{Model: "A-preference"},
		models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
			Model: "A-current", ConfigOptions: map[string]string{"effort": "low"},
		},
	} {
		if err := repo.SetSessionMetadataKey(ctx, primary.ID, key, value); err != nil {
			t.Fatalf("seed primary metadata %s: %v", key, err)
		}
	}
	primaryBefore, err := repo.GetTaskSession(ctx, primary.ID)
	if err != nil {
		t.Fatalf("reload primary baseline: %v", err)
	}

	secondary := &models.TaskSession{
		ID: "session-b-reuse", TaskID: primary.TaskID,
		AgentProfileID: "profile-b", ExecutionProfileID: "route-b", RouteGeneration: 1,
		State:                models.TaskSessionStateWaitingForInput,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
	}
	if err := repo.CreateTaskSession(ctx, secondary); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	for key, value := range map[string]interface{}{
		models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
			Model: "Luna", ConfigOptions: map[string]string{"effort": "high"},
		},
		models.SessionMetaKeyUserSessionSettings: models.SessionRuntimeConfig{Model: "Mini"},
		models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
			Model: "Sol", ConfigOptions: map[string]string{"effort": "low"},
		},
	} {
		if err := repo.SetSessionMetadataKey(ctx, secondary.ID, key, value); err != nil {
			t.Fatalf("seed secondary metadata %s: %v", key, err)
		}
	}
	reloadSecondary := func() *models.TaskSession {
		t.Helper()
		loaded, err := repo.GetTaskSession(ctx, secondary.ID)
		if err != nil {
			t.Fatalf("reload secondary: %v", err)
		}
		return loaded
	}
	preview := func(session *models.TaskSession, rule *wfmodels.WorkflowStep) *WorkflowMovePreview {
		t.Helper()
		return buildWorkflowMovePreview(workflowMovePreviewInput{
			TaskID: primary.TaskID, SourceSession: session, Sessions: []*models.TaskSession{session},
			Destination: rule, TargetProfileID: "profile-b",
			StartPolicy:     models.WorkflowProfileSessionStartPolicyReuse,
			SourceEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
		})
	}
	restoreOriginal := configureSessionStep("step-reuse-original", "codex", "restore_original", "", nil)
	restoreUser := configureSessionStep("step-reuse-user", "codex", "restore_user_settings", "", nil)
	setRule := configureSessionStep("step-reuse-set", "codex", "set", "model-sol", map[string]string{"effort": "low"})
	assertPreview := func(session *models.TaskSession, rule *wfmodels.WorkflowStep, wantModel, wantEffort string) {
		t.Helper()
		got := preview(session, rule)
		if got.Model.After.ID != wantModel || got.Model.After.ConfigOptions["effort"] != wantEffort {
			t.Fatalf("preview after = %+v, want %s/%s", got.Model.After, wantModel, wantEffort)
		}
	}

	initial := reloadSecondary()
	assertPreview(initial, restoreOriginal, "Luna", "high")
	assertPreview(initial, restoreUser, "Mini", "high")

	agent.isAgentRunning = false
	svc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, initial, restoreUser)
	if len(agent.setSessionModelCalls) != 0 || len(agent.setSessionConfigCalls) != 0 {
		t.Fatalf("stopped restore wrote provider settings: %+v %+v",
			agent.setSessionModelCalls, agent.setSessionConfigCalls)
	}
	stopped := reloadSecondary()
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stopped.Metadata)
	if !ok || overrides.Model != "Mini" || overrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("stopped overrides = %+v, %v; want Mini/high", overrides, ok)
	}
	preferences, ok := models.LoadUserSessionSettings(stopped.Metadata)
	if !ok || preferences.Model != "Mini" || len(preferences.ConfigOptions) != 0 {
		t.Fatalf("preferences after stopped restore = %+v, %v; want Mini only", preferences, ok)
	}
	assertPreview(stopped, restoreUser, "Mini", "high")
	assertPreview(stopped, restoreOriginal, "Luna", "high")

	restartedSvc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	agent.isAgentRunning = true
	restartedSvc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, stopped, restoreUser)
	if len(agent.setSessionModelCalls) != 0 || len(agent.setSessionConfigCalls) != 0 {
		t.Fatalf("post-restart equal restore wrote provider settings: %+v %+v",
			agent.setSessionModelCalls, agent.setSessionConfigCalls)
	}

	restartedSvc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, stopped, restoreOriginal)
	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "Luna" {
		t.Fatalf("original model calls = %+v, want Luna", agent.setSessionModelCalls)
	}
	if len(agent.setSessionConfigCalls) != 1 || agent.setSessionConfigCalls[0].ConfigID != "effort" ||
		agent.setSessionConfigCalls[0].Value != "high" {
		t.Fatalf("original option calls = %+v, want effort high", agent.setSessionConfigCalls)
	}
	restoredOriginal := reloadSecondary()
	originalOverrides, ok := models.LoadSessionRuntimeConfigOverrides(restoredOriginal.Metadata)
	if !ok || originalOverrides.Model != "Luna" || originalOverrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("original overrides = %+v, %v; want Luna/high", originalOverrides, ok)
	}
	assertPreview(restoredOriginal, restoreOriginal, "Luna", "high")
	assertPreview(restoredOriginal, restoreUser, "Mini", "high")

	chatSvc := taskservice.NewService(
		taskservice.Repos{Sessions: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	owner := sessionRuntimeConfigOwner(restoredOriginal)
	if err := chatSvc.PersistSessionRuntimeModel(ctx, secondary.ID, "model-latest", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeModel: %v", err)
	}
	if err := chatSvc.PersistSessionRuntimeConfigOption(ctx, secondary.ID, "effort", "medium", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
	}
	restartedSvc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, reloadSecondary(), setRule)
	setApplied := reloadSecondary()
	setOverrides, _ := models.LoadSessionRuntimeConfigOverrides(setApplied.Metadata)
	if setOverrides.Model != "model-sol" || setOverrides.ConfigOptions["effort"] != "low" {
		t.Fatalf("set overrides = %+v, want model-sol/low", setOverrides)
	}
	assertPreview(setApplied, restoreUser, "model-latest", "medium")
	restartedSvc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, setApplied, restoreUser)
	finalSecondary := reloadSecondary()
	finalOverrides, ok := models.LoadSessionRuntimeConfigOverrides(finalSecondary.Metadata)
	if !ok || finalOverrides.Model != "model-latest" || finalOverrides.ConfigOptions["effort"] != "medium" {
		t.Fatalf("final overrides = %+v, %v; want model-latest/medium", finalOverrides, ok)
	}
	finalPreferences, ok := models.LoadUserSessionSettings(finalSecondary.Metadata)
	if !ok || finalPreferences.Model != "model-latest" || finalPreferences.ConfigOptions["effort"] != "medium" {
		t.Fatalf("final preferences = %+v, %v; want model-latest/medium", finalPreferences, ok)
	}
	assertPreview(finalSecondary, restoreUser, "model-latest", "medium")
	if original, ok := models.LoadOriginalSessionEffectiveConfiguration(finalSecondary.Metadata); !ok ||
		original.Model != "Luna" || original.ConfigOptions["effort"] != "high" {
		t.Fatalf("starting snapshot = %+v, %v; want immutable Luna/high", original, ok)
	}
	primaryAfter, err := repo.GetTaskSession(ctx, primary.ID)
	if err != nil {
		t.Fatalf("reload primary after reuse: %v", err)
	}
	if !reflect.DeepEqual(primaryBefore.Metadata, primaryAfter.Metadata) {
		t.Fatalf("primary metadata changed: %#v -> %#v", primaryBefore.Metadata, primaryAfter.Metadata)
	}
}

func TestSessionSettingsRestoresReapplyOptionsAcrossModelSwitch(t *testing.T) {
	for _, operation := range []string{"restore_original", "restore_user_settings"} {
		for _, reset := range []bool{false, true} {
			name := operation + "/no reset"
			if reset {
				name = operation + "/provider resets option"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				repo, svc, agent, _, primary := seedConfigureSessionTest(t, "review-restore", "primary-restore", "codex")
				secondary := &models.TaskSession{
					ID: "secondary-restore", TaskID: primary.TaskID,
					AgentProfileID: "profile-review", State: models.TaskSessionStateWaitingForInput,
					IsPrimary: true, AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
					Metadata: map[string]interface{}{
						models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
							Model: "Luna", ConfigOptions: map[string]string{"effort": "high"},
						},
						models.SessionMetaKeyUserSessionSettings: models.SessionRuntimeConfig{Model: "Mini"},
						models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
							Model: "Sol", ConfigOptions: map[string]string{"effort": "high"},
						},
					},
				}
				if err := repo.CreateTaskSession(ctx, secondary); err != nil {
					t.Fatalf("CreateTaskSession: %v", err)
				}
				secondary, err := repo.GetTaskSession(ctx, secondary.ID)
				if err != nil {
					t.Fatalf("GetTaskSession: %v", err)
				}
				step := configureSessionStep("restore-step", "codex", operation, "", nil)
				wantModel := "Luna"
				if operation == "restore_user_settings" {
					wantModel = "Mini"
				}
				preview := buildWorkflowMovePreview(workflowMovePreviewInput{
					TaskID: primary.TaskID, SourceSession: secondary, Sessions: []*models.TaskSession{secondary},
					Destination: step, TargetProfileID: "profile-review",
					StartPolicy:     models.WorkflowProfileSessionStartPolicyReuse,
					SourceEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
				})
				if preview.Model.After.ID != wantModel || preview.Model.After.ConfigOptions["effort"] != "high" {
					t.Fatalf("preview after = %+v, want %s/high", preview.Model.After, wantModel)
				}

				model, effort := "Sol", "high"
				stateful := &resultAwareSessionAgent{mockAgentManager: agent}
				stateful.modelApplied = func(sessionID, modelID string) {
					if sessionID != secondary.ID {
						t.Fatalf("model switch targeted %q, want %q", sessionID, secondary.ID)
					}
					model = modelID
					if reset {
						effort = "low"
					}
				}
				stateful.optionApplied = func(sessionID, configID, value string) {
					if sessionID != secondary.ID {
						t.Fatalf("option switch targeted %q, want %q", sessionID, secondary.ID)
					}
					if configID == "effort" {
						effort = value
					}
				}
				svc.agentManager = stateful
				svc.applyWorkflowSessionConfigOnEnter(ctx, primary.TaskID, secondary, step)
				if model != wantModel || effort != "high" {
					t.Fatalf("active settings = %s/%s, want %s/high", model, effort, wantModel)
				}
				if len(agent.setSessionConfigCalls) != 1 || agent.setSessionConfigCalls[0].ConfigID != "effort" ||
					agent.setSessionConfigCalls[0].Value != "high" {
					t.Fatalf("option calls = %+v, want one effort=high reapplication", agent.setSessionConfigCalls)
				}
				stored, err := repo.GetTaskSession(ctx, secondary.ID)
				if err != nil {
					t.Fatalf("reload session: %v", err)
				}
				overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
				if !ok || overrides.Model != wantModel || overrides.ConfigOptions["effort"] != "high" {
					t.Fatalf("persisted overrides = %+v, %v; want %s/high", overrides, ok, wantModel)
				}
				prefs, ok := models.LoadUserSessionSettings(stored.Metadata)
				if !ok || prefs.Model != "Mini" || len(prefs.ConfigOptions) != 0 {
					t.Fatalf("manual preferences = %+v, %v; want Mini only", prefs, ok)
				}
			})
		}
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
			CurrentModelID: "gpt-5.6-luna",
			OriginalConfigCandidate: []streams.ConfigOption{
				{Type: "select", ID: "model", Category: "model", CurrentValue: "gpt-5.6-luna"},
				{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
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

type runtimeConfigWriteGate struct {
	first     string
	arrived   chan string
	start     chan struct{}
	firstDone chan struct{}
	once      sync.Once
	startOnce sync.Once
}

func (g *runtimeConfigWriteGate) releaseStart() {
	g.startOnce.Do(func() { close(g.start) })
}

func (g *runtimeConfigWriteGate) releaseAll() {
	g.releaseStart()
	g.once.Do(func() { close(g.firstDone) })
}

type orderedRuntimeConfigRepo struct {
	Repository *sqliterepo.Repository
	role       string
	gate       *runtimeConfigWriteGate
}

func (r *orderedRuntimeConfigRepo) UpdateTaskSessionRuntimeConfigIfCurrentRoute(
	ctx context.Context,
	sessionID string,
	owner models.SessionRuntimeConfigOwner,
	update func(map[string]interface{}),
) (bool, error) {
	r.gate.arrived <- r.role
	<-r.gate.start
	if r.role != r.gate.first {
		<-r.gate.firstDone
	}
	changed, err := r.Repository.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		ctx, sessionID, owner, update,
	)
	if r.role == r.gate.first {
		r.gate.once.Do(func() { close(r.gate.firstDone) })
	}
	return changed, err
}

func TestWorkflowAndChatRuntimeWritesOverlapInBothCommitOrders(t *testing.T) {
	for _, first := range []string{"workflow", "chat"} {
		t.Run("first="+first, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "task-overlap", "session-primary-overlap", "step-overlap")
			primary, err := repo.GetTaskSession(ctx, "session-primary-overlap")
			if err != nil {
				t.Fatalf("load primary: %v", err)
			}
			primary.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
			primary.ExecutionProfileID = "route-primary"
			primary.RouteGeneration = 1
			if err := repo.UpdateTaskSession(ctx, primary); err != nil {
				t.Fatalf("update primary: %v", err)
			}
			if err := repo.SetSessionMetadataKey(ctx, primary.ID, models.SessionMetaKeyRuntimeConfigOverrides, models.SessionRuntimeConfig{
				Model: "primary-model", ConfigOptions: map[string]string{"effort": "max"},
			}); err != nil {
				t.Fatalf("set primary overrides: %v", err)
			}
			if err := repo.SetSessionMetadataKey(ctx, primary.ID, models.SessionMetaKeyUserSessionSettings, models.SessionRuntimeConfig{
				Model: "primary-preference",
			}); err != nil {
				t.Fatalf("set primary preferences: %v", err)
			}
			primaryBefore, err := repo.GetTaskSession(ctx, primary.ID)
			if err != nil {
				t.Fatalf("reload primary before overlap: %v", err)
			}

			secondary := &models.TaskSession{
				ID: "session-secondary-overlap", TaskID: primary.TaskID,
				State:              models.TaskSessionStateWaitingForInput,
				ExecutionProfileID: "route-secondary", RouteGeneration: 1,
				AgentProfileSnapshot: map[string]interface{}{"agent_name": "codex"},
			}
			if err := repo.CreateTaskSession(ctx, secondary); err != nil {
				t.Fatalf("CreateTaskSession: %v", err)
			}
			secondary, err = repo.GetTaskSession(ctx, secondary.ID)
			if err != nil {
				t.Fatalf("load secondary: %v", err)
			}
			owner := sessionRuntimeConfigOwner(secondary)
			gate := &runtimeConfigWriteGate{
				first: first, arrived: make(chan string, 2),
				start: make(chan struct{}), firstDone: make(chan struct{}),
			}
			workflowSvc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			workflowSvc.repo = newRepoDouble(&orderedRuntimeConfigRepo{Repository: repo, role: "workflow", gate: gate})
			messages := &mockMessageCreator{}
			workflowSvc.messageCreator = messages
			chatSvc := taskservice.NewService(
				taskservice.Repos{Sessions: newRepoDouble(&orderedRuntimeConfigRepo{Repository: repo, role: "chat", gate: gate})},
				nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
			)
			var wg sync.WaitGroup
			wg.Add(2)
			workflowDone := make(chan struct{})
			chatDone := make(chan struct{})
			var chatErr error
			go func() {
				defer wg.Done()
				defer close(workflowDone)
				workflowSvc.applyWorkflowSessionConfigBeforeLaunch(ctx, primary.TaskID, secondary,
					configureSessionStep("step-overlap", "codex", "set", "", map[string]string{"effort": "low"}))
			}()
			go func() {
				defer wg.Done()
				defer close(chatDone)
				chatErr = chatSvc.PersistSessionRuntimeModel(ctx, secondary.ID, "model-mini", owner)
			}()
			arrived := map[string]bool{}
			timer := time.NewTimer(5 * time.Second)
			defer timer.Stop()
			earlyExit := ""
			for len(arrived) < 2 && earlyExit == "" {
				select {
				case role := <-gate.arrived:
					arrived[role] = true
				case <-workflowDone:
					earlyExit = "workflow writer exited before reaching the gate"
				case <-chatDone:
					earlyExit = "chat writer exited before reaching the gate"
				case <-timer.C:
					earlyExit = "timed out waiting for both writers to reach the gate"
				}
			}
			if earlyExit != "" || !arrived["workflow"] || !arrived["chat"] {
				gate.releaseAll()
				wg.Wait()
				t.Fatalf("overlap gate: %s (arrived=%#v)", earlyExit, arrived)
			}
			gate.releaseStart()
			wg.Wait()
			if chatErr != nil {
				t.Fatalf("PersistSessionRuntimeModel: %v", chatErr)
			}
			if warnings := messages.workflowSessionConfigWarnings(); len(warnings) != 0 {
				t.Fatalf("workflow persistence warnings = %#v", warnings)
			}
			stored, err := repo.GetTaskSession(ctx, secondary.ID)
			if err != nil {
				t.Fatalf("reload secondary: %v", err)
			}
			overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
			if !ok || overrides.Model != "model-mini" || overrides.ConfigOptions["effort"] != "low" {
				t.Fatalf("secondary overrides = %+v, %v; want model-mini and effort low", overrides, ok)
			}
			preferences, ok := models.LoadUserSessionSettings(stored.Metadata)
			if !ok || preferences.Model != "model-mini" || len(preferences.ConfigOptions) != 0 {
				t.Fatalf("secondary preferences = %+v, %v; want model-mini only", preferences, ok)
			}
			primaryAfter, err := repo.GetTaskSession(ctx, primary.ID)
			if err != nil {
				t.Fatalf("reload primary after overlap: %v", err)
			}
			if !reflect.DeepEqual(primaryBefore.Metadata, primaryAfter.Metadata) {
				t.Fatalf("primary metadata changed during secondary write: %#v -> %#v",
					primaryBefore.Metadata, primaryAfter.Metadata)
			}
		})
	}
}

func TestWorkflowSessionConfigPersistenceRejectsStaleRouteOwner(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-stale-owner", "session-stale-owner", "step-stale-owner")
	session, err := repo.GetTaskSession(ctx, "session-stale-owner")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.ExecutionProfileID = "route-a"
	session.RouteGeneration = 1
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update route: %v", err)
	}
	session, err = repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload route: %v", err)
	}
	owner := sessionRuntimeConfigOwner(session)
	session.ExecutionProfileID = "route-b"
	session.RouteGeneration = 2
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("switch route: %v", err)
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	err = svc.persistWorkflowSessionConfigOverride(ctx, session.ID, owner,
		sessionConfigurationTarget{model: "model-stale"})
	if err == nil || !strings.Contains(err.Error(), "route changed") {
		t.Fatalf("stale workflow write error = %v, want route changed", err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if _, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata); ok {
		t.Fatalf("stale workflow write stored overrides: %#v", stored.Metadata)
	}
}

func TestSessionSettingsCaptureLeavesMarkerForStaleEventsAndSupersededSteps(t *testing.T) {
	t.Run("stale and duplicate events", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task-stale-capture", "session-stale-capture", "step-start")
		session, err := repo.GetTaskSession(ctx, "session-stale-capture")
		if err != nil {
			t.Fatalf("GetTaskSession: %v", err)
		}
		session.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
		session.ExecutionProfileID = "profile-stale"
		if err := repo.UpdateTaskSession(ctx, session); err != nil {
			t.Fatalf("UpdateTaskSession: %v", err)
		}
		seedExecutorRunning(t, repo, session.ID, session.TaskID, "execution-current")
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
		stale := &lifecycle.AgentStreamEventPayload{
			TaskID: "task-stale-capture", SessionID: session.ID,
			ExecutionID: "execution-stale", ExecutionProfileID: "profile-stale",
			Data: &lifecycle.AgentStreamEventData{
				CurrentModelID: "gpt-5.6-luna",
				Data:           map[string]any{"original_config_settled": true},
			},
		}
		snapshot, err := svc.captureStartingSessionConfiguration(ctx, stale)
		if err != nil || snapshot != nil {
			t.Fatalf("stale capture = %+v, %v; want no snapshot", snapshot, err)
		}
		current, err := repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			t.Fatalf("reload after stale event: %v", err)
		}
		if !models.SessionStartingConfigCapturePending(current.Metadata) {
			t.Fatalf("stale event consumed pending capture marker: %#v", current.Metadata)
		}
		if _, ok := models.LoadOriginalSessionEffectiveConfiguration(current.Metadata); ok {
			t.Fatalf("stale event wrote starting snapshot: %#v", current.Metadata)
		}

		valid := &lifecycle.AgentStreamEventPayload{
			TaskID: "task-stale-capture", SessionID: session.ID,
			ExecutionID: "execution-current", ExecutionProfileID: "profile-stale",
			Data: &lifecycle.AgentStreamEventData{
				CurrentModelID: "gpt-5.6-luna",
				OriginalConfigCandidate: []streams.ConfigOption{
					{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
				},
				Data: map[string]any{"original_config_settled": true},
			},
		}
		snapshot, err = svc.captureStartingSessionConfiguration(ctx, valid)
		if err != nil || snapshot == nil || snapshot.Model != "gpt-5.6-luna" ||
			snapshot.ConfigOptions["reasoning_effort"] != "high" {
			t.Fatalf("valid capture = %+v, %v; want Luna/high", snapshot, err)
		}
		duplicate, err := svc.captureStartingSessionConfiguration(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task-stale-capture", SessionID: session.ID,
			ExecutionID: "execution-current", ExecutionProfileID: "profile-stale",
			Data: &lifecycle.AgentStreamEventData{
				CurrentModelID: "gpt-5.6-sol",
				OriginalConfigCandidate: []streams.ConfigOption{
					{Type: "select", ID: "reasoning_effort", CurrentValue: "low"},
				},
				Data: map[string]any{"original_config_settled": true},
			},
		})
		if err != nil || duplicate == nil || duplicate.Model != "gpt-5.6-luna" ||
			duplicate.ConfigOptions["reasoning_effort"] != "high" {
			t.Fatalf("duplicate capture = %+v, %v; want immutable Luna/high", duplicate, err)
		}
	})

	t.Run("superseded step", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task-step-capture", "session-step-capture", "step-before")
		stepSession, err := repo.GetTaskSession(ctx, "session-step-capture")
		if err != nil {
			t.Fatalf("load step session: %v", err)
		}
		stepSession.AgentProfileSnapshot = map[string]interface{}{"agent_name": "codex"}
		if err := repo.UpdateTaskSession(ctx, stepSession); err != nil {
			t.Fatalf("update step session: %v", err)
		}
		task, err := repo.GetTask(ctx, "task-step-capture")
		if err != nil {
			t.Fatalf("GetTask: %v", err)
		}
		task.WorkflowStepID = "step-after"
		if err := repo.UpdateTask(ctx, task); err != nil {
			t.Fatalf("move task step: %v", err)
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
		moved, err := svc.captureStartingSessionConfiguration(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task-step-capture", SessionID: stepSession.ID,
			Data: &lifecycle.AgentStreamEventData{
				CurrentModelID: "gpt-5.6-luna",
				Data:           map[string]any{"original_config_settled": true},
			},
		})
		if err != nil || moved != nil {
			t.Fatalf("step-changed capture = %+v, %v; want no snapshot", moved, err)
		}
		retired, err := repo.GetTaskSession(ctx, stepSession.ID)
		if err != nil {
			t.Fatalf("reload step session: %v", err)
		}
		if models.SessionStartingConfigCapturePending(retired.Metadata) {
			t.Fatalf("step change kept pending capture marker: %#v", retired.Metadata)
		}
		if _, ok := models.LoadOriginalSessionEffectiveConfiguration(retired.Metadata); ok {
			t.Fatalf("step change wrote starting snapshot: %#v", retired.Metadata)
		}
	})
}
