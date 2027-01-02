package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestRepositoryPreparationRecorderRemainsLiveAfterLifecycleHandoff(t *testing.T) {
	for _, priorClone := range []bool{false, true} {
		name := "without prior transfer"
		if priorClone {
			name = "after prior transfer"
		}
		t.Run(name, func(t *testing.T) {
			mgr, _ := newPrepareEventsTestManager(t, "profile-repository-handoff")
			ctx, finish := mgr.BeginRepositoryPreparation(
				context.Background(), "task-repository-handoff", "session-repository-handoff",
			)
			p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation)
			require.True(t, ok)
			if priorClone {
				p.report(repoclone.Progress{Kind: "repository_clone"})
			}

			recorder := mgr.launchPreparationRecorder(ctx, &LaunchRequest{
				TaskID: "task-repository-handoff", SessionID: "session-repository-handoff",
			})
			require.Same(t, p.recorder, recorder)
			p.report(repoclone.Progress{Kind: "repository_fetch"})

			steps := recorder.Steps()
			wantTotalSteps := 1
			if priorClone {
				wantTotalSteps++
				require.Equal(t, "repository_clone", steps[0].Kind)
			}
			require.Len(t, steps, wantTotalSteps)
			require.Equal(t, "repository_fetch", steps[len(steps)-1].Kind)

			finish(nil)
			p.report(repoclone.Progress{Kind: "repository_clone"})
			require.Len(t, recorder.Steps(), wantTotalSteps)
		})
	}
}

func TestReportRepositoryPreparationStepUpdatesNamedStep(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-first-start-refresh")
	ctx, finish := mgr.BeginRepositoryPreparation(context.Background(), "task-first-start", "session-first-start")
	startedAt := time.Now().UTC()
	mgr.ReportRepositoryPreparationStep(ctx, PrepareStep{
		Name: "Refresh worktree base (widget)", Kind: PrepareStepKindWorktreeBaseRefresh,
		Status: PrepareStepRunning, StartedAt: &startedAt,
	})
	endedAt := time.Now().UTC()
	mgr.ReportRepositoryPreparationStep(ctx, PrepareStep{
		Name: "Refresh worktree base (widget)", Kind: PrepareStepKindWorktreeBaseRefresh,
		Status: PrepareStepCompleted, Output: "Advanced the worktree by 2 commit(s).",
		Warning:   "The first fetch failed; the worktree uses its local base.",
		StartedAt: &startedAt, EndedAt: &endedAt,
	})

	finish(nil)
	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.Len(t, completed[0].Steps, 1)
	require.Equal(t, PrepareStepCompleted, completed[0].Steps[0].Status)
	require.Equal(t, "Advanced the worktree by 2 commit(s).", completed[0].Steps[0].Output)
	require.Equal(t, "The first fetch failed; the worktree uses its local base.", completed[0].Steps[0].Warning)
	progress := prepareProgressPayloads(eventBus)
	require.Len(t, progress, 2)
	require.Equal(t, "running", progress[0].Status)
	require.Equal(t, "completed", progress[1].Status)
}

func TestRepositoryPreparationPreservesUnsupportedFilterFailureCode(t *testing.T) {
	mgr, _ := newPrepareEventsTestManager(t, "profile-unsupported-filter")
	ctx, finish := mgr.BeginRepositoryPreparation(context.Background(), "task-filter", "session-filter")
	p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation)
	require.True(t, ok)
	p.report(repoclone.Progress{Kind: "repository_clone"})
	recorder := mgr.launchPreparationRecorder(ctx, &LaunchRequest{TaskID: "task-filter", SessionID: "session-filter"})
	p.report(repoclone.Progress{
		Kind: "repository_clone", Done: true, Failed: true,
		FailureCode: repoclone.FailureCodeUnsupportedFilter,
	})

	steps := recorder.Steps()
	require.Len(t, steps, 1)
	require.Equal(t, repoclone.FailureCodeUnsupportedFilter, steps[0].FailureCode)
	require.Equal(t, PrepareStepFailed, steps[0].Status)
	finish(nil)
}

func TestRepositoryPreparationDoesNotRelabelSkippedWorktreeRefresh(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-skipped-worktree-refresh")
	ctx, finish := mgr.BeginRepositoryPreparation(context.Background(), "task-refresh", "session-refresh")
	mgr.ReportRepositoryPreparationStep(ctx, PrepareStep{
		Name: "Refresh worktree base (widget)", Kind: PrepareStepKindWorktreeBaseRefresh,
		Status: PrepareStepSkipped, Output: "The checkout is not eligible for refresh.",
	})

	finish(errors.New("agent launch failed before lifecycle handoff"))

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.Len(t, completed[0].Steps, 1)
	require.Equal(t, PrepareStepSkipped, completed[0].Steps[0].Status)
	require.Empty(t, completed[0].Steps[0].Error)
}

func TestRepositoryPreparationKeepsFetchAuthenticationFailureDuringFinalization(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-fetch-auth-failure")
	ctx, finish := mgr.BeginRepositoryPreparation(context.Background(), "task-fetch-auth", "session-fetch-auth")
	p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation)
	require.True(t, ok)
	p.report(repoclone.Progress{Kind: "repository_fetch"})
	p.report(repoclone.Progress{
		Kind: "repository_fetch", Done: true, Failed: true,
		AuthFailed: true, FailureCode: repoclone.FailureCodeAuthentication,
	})

	finish(errors.New("remote ref inspection failed"))

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.Len(t, completed[0].Steps, 1)
	require.Equal(t, PrepareStepFailed, completed[0].Steps[0].Status)
	require.Equal(t, repoclone.FailureCodeAuthentication, completed[0].Steps[0].FailureCode)
	require.NotEqual(t, "Repository transfer failed", completed[0].Steps[0].Error)
}

func TestPrepareProgressCarriesNativeMCPDiagnostic(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-mcp-diagnostic-progress")
	var step PrepareStep
	require.NoError(t, json.Unmarshal([]byte(`{"name":"Cursor MCP approval","kind":"agent_mcp_approval","mcp_provider":"cursor","mcp_server_id":"plugin-example","status":"failed","mcp_diagnostic":{"operation":"enable","stage":"wait","kind":"wait_failed","message":"native helper failed"}}`), &step))
	mgr.newProgressCallback("task-mcp", "session-mcp")(step, 0, 1)

	payloads := prepareProgressPayloads(eventBus)
	require.Len(t, payloads, 1)
	encoded, err := json.Marshal(payloads[0])
	require.NoError(t, err)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &payload))
	require.Contains(t, payload, "mcp_diagnostic")
}

func TestPreparationAttemptOptionalMCPFailureKeepsOverallSuccess(t *testing.T) {
	mgr, _ := newPrepareEventsTestManager(t, "profile-mcp-degraded")
	recorder := mgr.newPreparationAttemptRecorder("task-mcp", "session-mcp")
	recorder.AppendStep(PrepareStep{
		Name:   "MCP server",
		Kind:   PrepareStepKindAgentMCPVerification,
		Status: PrepareStepFailed,
	})

	result := mergePreparationAttemptResult(nil, recorder, "/workspace")

	require.True(t, result.Success)
	require.Equal(t, PrepareStepFailed, result.Steps[0].Status)
}

func TestPreparationAttemptKeepsEnvironmentOutcome(t *testing.T) {
	for _, success := range []bool{true, false} {
		t.Run(map[bool]string{true: "optional script failure", false: "fatal environment failure"}[success], func(t *testing.T) {
			recorder := newPrepareProgressRecorder(nil)
			recorder.AppendStep(PrepareStep{Name: "Run setup script", Status: PrepareStepFailed})
			result := mergePreparationAttemptResult(&EnvPrepareResult{Success: success}, recorder, "/workspace")
			require.Equal(t, success, result.Success)
			require.Equal(t, PrepareStepFailed, result.Steps[0].Status)
		})
	}
}

func TestLaunchPrepareCompletionProjectsSpriteControllerFailure(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-sprite-failure")
	startedAt := time.Now().UTC().Add(-8 * time.Second)
	req := &LaunchRequest{TaskID: "task-sprite", SessionID: "session-sprite", ExecutorType: "sprites"}
	failure := spriteControllerBootstrapFailure(&ExecutorCreateRequest{}, errors.Join(
		&spriteCommandExitError{status: 36}, errors.New("provider diagnostic sentinel"),
	))
	recorder := newPrepareProgressRecorder(nil)
	recorder.preparationID = "preparation-sprite"
	recorder.preparationStartedAt = startedAt
	recorder.AppendStep(PrepareStep{
		Name: "Uploading agent controller", Status: PrepareStepFailed,
		Error: "provider diagnostic sentinel", Output: "provider diagnostic sentinel",
	})
	result := &EnvPrepareResult{Success: true, Duration: 2 * time.Millisecond}
	mgr.publishLaunchPrepareCompleted(req, result, recorder, "/workspace", false, failure)

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.Equal(t, "preparation-sprite", completed[0].PreparationID)
	require.Equal(t, startedAt.Format(time.RFC3339Nano), completed[0].PreparationStartedAt)
	require.Equal(t, failure.SafeDetail(), completed[0].ErrorMessage)
	require.NotContains(t, completed[0].ErrorMessage, "provider diagnostic sentinel")
	require.Equal(t, failure.SafeDetail(), completed[0].Steps[0].Error)
	require.Empty(t, completed[0].Steps[0].Output)
	require.Equal(t, failure.SafeDetail(), result.ErrorMessage)
	require.Equal(t, failure.SafeDetail(), result.Steps[0].Error)
	require.GreaterOrEqual(t, result.Duration, 8*time.Second)
	require.GreaterOrEqual(t, completed[0].DurationMs, int64(8_000))
	encoded, marshalErr := json.Marshal(completed[0])
	require.NoError(t, marshalErr)
	require.NotContains(t, string(encoded), "provider diagnostic sentinel")
}

func TestExecutionPrepareCompletionFatalErrorUpdatesResultAndEvent(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-mcp-materialization-error")
	recorder := mgr.newPreparationAttemptRecorder("task-mcp", "session-mcp")
	recorder.AppendStep(PrepareStep{
		Name:   "MCP discovery",
		Kind:   PrepareStepKindAgentMCPDiscovery,
		Status: PrepareStepFailed,
	})
	execution := &AgentExecution{
		TaskID:        "task-mcp",
		SessionID:     "session-mcp",
		WorkspacePath: "/workspace",
		PrepareResult: &EnvPrepareResult{Success: true},
	}

	mgr.publishExecutionPrepareCompleted(execution, recorder, errors.New("materialization failed"))

	require.False(t, execution.PrepareResult.Success)
	require.Equal(t, "materialization failed", execution.PrepareResult.ErrorMessage)
	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.False(t, completed[0].Success)
	require.Equal(t, "materialization failed", completed[0].ErrorMessage)
}

func TestLaunch_WorktreeResumePublishesPrepareCompleted(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-worktree-resume")
	mgr.preparerRegistry = NewPreparerRegistry(mgr.logger)
	mgr.preparerRegistry.Register(models.ExecutorTypeWorktree, &progressPreparer{})

	_, err := mgr.Launch(context.Background(), &LaunchRequest{
		TaskID:         "task-worktree-resume",
		SessionID:      "session-worktree-resume",
		ACPSessionID:   "acp-session-worktree-resume",
		AgentProfileID: "profile-worktree-resume",
		ExecutorType:   string(models.ExecutorTypeWorktree),
		RepositoryPath: "/tmp/repo",
		UseWorktree:    true,
		BaseBranch:     "main",
	})
	require.NoError(t, err)
	require.NotEmpty(t, prepareProgressPayloads(eventBus))

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.True(t, completed[0].Success)
	requirePrepareStep(t, completed[0].Steps, "Validate Docker")
}

func TestLaunchManagedWorkspaceSourceFailureSettlesHandedOffPreparation(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-managed-source-failure")
	workspacePath := t.TempDir()
	existingFolder := t.TempDir()
	missingFolder := filepath.Join(t.TempDir(), "missing")
	ctx, finish := mgr.BeginRepositoryPreparation(
		context.Background(), "task-managed-source-failure", "session-managed-source-failure",
	)
	p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation)
	require.True(t, ok)
	p.report(repoclone.Progress{Kind: "repository_fetch"})

	_, err := mgr.Launch(ctx, &LaunchRequest{
		TaskID:          "task-managed-source-failure",
		SessionID:       "session-managed-source-failure",
		WorkspaceID:     "workspace-managed-source-failure",
		ACPSessionID:    "resume-managed-source-failure",
		AgentProfileID:  "profile-managed-source-failure",
		ExecutorType:    string(models.ExecutorTypeLocal),
		WorkspacePath:   workspacePath,
		WorkspaceLayout: workspaceLayoutTaskRoot,
		WorkspaceFolders: []WorkspaceFolderSpec{
			{Name: "assets", LocalPath: existingFolder},
			{Name: "missing", LocalPath: missingFolder},
		},
	})
	require.ErrorContains(t, err, "workspace folder")
	require.True(t, p.handedOff, "lifecycle launch must own the preparation recorder")
	finish(err)

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.False(t, completed[0].Success)
	require.Contains(t, completed[0].ErrorMessage, "workspace folder")
}

func TestLaunch_PromotionPublishesPrepareCompletedAfterCursorMCPPreparation(t *testing.T) {
	installStubCursorCLI(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	cursorHome := filepath.Join(home, ".cursor")
	writeCursorMCPRecoveryPlugin(t, cursorHome)
	workspace := t.TempDir()
	profile := &AgentProfileInfo{
		ProfileID: "profile-promotion-mcp", AgentName: "cursor-acp",
		CursorPluginsMCPEnabled: true, MCPSelectionMode: "selected",
		MCPSelectedServers: []string{"plugin-harness-figma"},
	}
	manager, eventBus := newPrepareEventsTestManager(t, profile.ProfileID)
	manager.profileResolver = &mockPassthroughProfileResolver{profile: profile}
	manager.eventPublisher = NewEventPublisher(eventBus, manager.logger)
	inventoryStarted := make(chan struct{})
	releaseInventory := make(chan struct{})
	manager.cursorInventoryLoader = func(context.Context) (mcpconfig.CursorNativeInventory, error) {
		close(inventoryStarted)
		<-releaseInventory
		return mcpconfig.CursorNativeInventory{}, nil
	}
	execution := &AgentExecution{
		ID: "workspace-only-mcp", TaskID: "task-promotion-mcp", SessionID: "session-promotion-mcp",
		AgentProfileID: profile.ProfileID, WorkspacePath: workspace, ExecutorType: "local",
		RuntimeName: agentruntime.RuntimeStandalone,
		metadata:    map[string]interface{}{MetadataKeyRepositoryConfigured: false},
	}
	attachLegacyMCPRouteClient(execution)
	execution.setRuntimeEnvironment(map[string]string{"HOME": home})
	execution.setMetadataValue("executor_mcp_policy", mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, manager.executionStore.Add(execution))
	type launchOutcome struct {
		execution *AgentExecution
		err       error
	}
	done := make(chan launchOutcome, 1)
	go func() {
		got, err := manager.Launch(context.Background(), &LaunchRequest{
			TaskID: execution.TaskID, SessionID: execution.SessionID,
			AgentProfileID: profile.ProfileID, ExecutorType: "local",
			LocalRuntimeSelection: verifiedCursorRuntime(),
		})
		done <- launchOutcome{execution: got, err: err}
	}()
	select {
	case <-inventoryStarted:
	case <-time.After(5 * time.Second):
		close(releaseInventory)
		t.Fatal("promotion did not reach Cursor MCP discovery")
	}
	require.Empty(t, prepareCompletedPayloads(eventBus), "promotion must not complete while MCP discovery is blocked")
	close(releaseInventory)
	outcome := <-done
	require.NoError(t, outcome.err)
	require.Same(t, execution, outcome.execution)
	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.True(t, completed[0].Success)
	requirePrepareStep(t, completed[0].Steps, "Cursor MCP verification")
}

func TestLaunch_ResumeWithoutPreparationPublishesNoPrepareEvents(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-resume-without-preparation")

	_, err := mgr.Launch(context.Background(), &LaunchRequest{
		TaskID:         "task-resume-without-preparation",
		SessionID:      "session-resume-without-preparation",
		ACPSessionID:   "acp-session-resume-without-preparation",
		AgentProfileID: "profile-resume-without-preparation",
		ExecutorType:   string(models.ExecutorTypeLocal),
		IsEphemeral:    true,
	})
	require.NoError(t, err)
	require.Empty(t, prepareProgressPayloads(eventBus))
	require.Empty(t, prepareCompletedPayloads(eventBus))
}

func TestPrepareProgressPublishesTypedRemoteHelperFields(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-remote-helper-progress")
	mgr.newProgressCallback("task-1", "session-1")(
		PrepareStep{
			Kind:           PrepareStepKindRemoteHelperDownload,
			RemotePlatform: "linux/amd64",
			FailureCode:    "timeout",
			Status:         PrepareStepFailed,
			Error:          "context deadline exceeded",
		},
		0,
		1,
	)

	payloads := prepareProgressPayloads(eventBus)
	require.Len(t, payloads, 1)
	require.Equal(t, PrepareStepKindRemoteHelperDownload, payloads[0].StepKind)
	require.Equal(t, "linux/amd64", payloads[0].RemotePlatform)
	require.Equal(t, "timeout", payloads[0].FailureCode)
}

func TestPrepareAttemptEventsCarryDurableOrderedIdentityAndMCPFields(t *testing.T) {
	mgr, eventBus := newPrepareEventsTestManager(t, "profile-mcp-events")
	recorder := mgr.newPreparationAttemptRecorder("task-mcp", "session-mcp")
	startedAt := recorder.preparationStartedAt
	index := recorder.AppendStep(PrepareStep{
		Name:        "MCP server",
		Kind:        PrepareStepKindAgentMCPVerification,
		MCPProvider: "cursor",
		MCPServerID: "plugin-fixture-server",
		Status:      PrepareStepRunning,
	})
	recorder.UpdateStep(index, PrepareStep{
		Name:        "MCP server",
		Kind:        PrepareStepKindAgentMCPVerification,
		MCPProvider: "cursor",
		MCPServerID: "plugin-fixture-server",
		Status:      PrepareStepCompleted,
	})
	mgr.publishLaunchPrepareCompleted(&LaunchRequest{TaskID: "task-mcp", SessionID: "session-mcp"}, nil, recorder, "/workspace", true, nil)

	progress := prepareProgressPayloads(eventBus)
	require.Len(t, progress, 2)
	require.NotEmpty(t, recorder.preparationID)
	for _, payload := range progress {
		require.Equal(t, recorder.preparationID, payload.PreparationID)
		require.Equal(t, startedAt.Format(time.RFC3339Nano), payload.PreparationStartedAt)
		require.Equal(t, "cursor", payload.MCPProvider)
		require.Equal(t, "plugin-fixture-server", payload.MCPServerID)
	}
	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.Equal(t, recorder.preparationID, completed[0].PreparationID)
	require.Equal(t, startedAt.Format(time.RFC3339Nano), completed[0].PreparationStartedAt)
	require.Equal(t, PrepareStepKindAgentMCPVerification, completed[0].Steps[0].Kind)
	require.Equal(t, "plugin-fixture-server", completed[0].Steps[0].MCPServerID)

	serialized := SerializePrepareResult(&EnvPrepareResult{
		Success:              true,
		Steps:                recorder.Steps(),
		PreparationID:        recorder.preparationID,
		PreparationStartedAt: startedAt,
	})
	require.Equal(t, recorder.preparationID, serialized["preparation_id"])
	require.Equal(t, startedAt.Format(time.RFC3339Nano), serialized["preparation_started_at"])
}

func newPrepareEventsTestManager(t *testing.T, profileID string) (*Manager, *MockEventBusWithTracking) {
	t.Helper()
	log := newTestLogger()
	execRegistry := NewExecutorRegistry(log)
	execRegistry.Register(&createInstanceExecutor{
		MockExecutor: MockExecutor{name: executor.NameStandalone},
		client:       newReadyAgentctlClient(t, log),
	})
	eventBus := &MockEventBusWithTracking{}
	mgr := NewManager(
		newTestRegistry(), eventBus, execRegistry,
		&MockCredentialsManager{}, &countingProfileResolver{info: &AgentProfileInfo{
			ProfileID: profileID,
			AgentName: "auggie",
		}}, nil,
		ExecutorFallbackWarn, "", log,
	)
	cleanupManagerStopCh(t, mgr)
	return mgr, eventBus
}

func prepareProgressPayloads(eventBus *MockEventBusWithTracking) []*PrepareProgressEventPayload {
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	var out []*PrepareProgressEventPayload
	for _, tracked := range eventBus.PublishedEvents {
		payload, ok := tracked.Event.Data.(*PrepareProgressEventPayload)
		if ok {
			out = append(out, payload)
		}
	}
	return out
}

func TestLaunch_WorkspaceOnlyPrepareWithoutAgentProfileDoesNotRequireProfile(t *testing.T) {
	mgr, _ := newPrepareEventsTestManager(t, "profile-unused")
	mgr.profileResolver = &countingProfileResolver{err: errors.New("profile not found")}
	workspace := t.TempDir()
	execution, err := mgr.Launch(context.Background(), &LaunchRequest{
		TaskID:        "task-workspace-only",
		SessionID:     "session-workspace-only",
		ExecutorType:  string(models.ExecutorTypeMockRemote),
		WorkspacePath: workspace,
		IsEphemeral:   true,
	})
	require.NoError(t, err)
	require.NotNil(t, execution)
	require.Empty(t, execution.AgentProfileID)
	require.Empty(t, execution.AgentCommand, "workspace-only launch must not configure an agent command")
}
