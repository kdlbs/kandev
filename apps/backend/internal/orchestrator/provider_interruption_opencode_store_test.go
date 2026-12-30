package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const (
	openCodeStoreFailureMessage = "Internal error: Failed to execute statement"
	agentStoreLivePolicy        = continuationPolicy("agent_store_live")
)

func openCodeStoreFailureData() watcher.AgentEventData {
	return watcher.AgentEventData{
		TaskID: "t1", SessionID: "s1", OwnerKind: queueStatusScopeTask,
		AgentID: "opencode-acp", AgentProfileID: "profile-1",
		AgentExecutionID: "execution-1", PromptGeneration: 7,
		ErrorMessage:             openCodeStoreFailureMessage,
		EvidenceKnown:            true,
		OutputObserved:           true,
		EffectObserved:           true,
		PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
		ProviderError: &streams.ProviderError{
			Source: streams.ProviderErrorSourceACPPrompt, ProviderID: "opencode-acp",
			ModelID: "model-x", RPCCode: -32603,
			ErrorKind: routingerr.OpenCodeSessionStoreFailureErrorKind,
			Message:   openCodeStoreFailureMessage, OccurredAt: time.Now().UTC(),
			DiagnosticIdentityComplete: true,
		},
		ContinuationSafety: &streams.ContinuationSafetySnapshot{
			Support:          streams.ContinuationOpenCodeLiveSessionSettledTools,
			PromptGeneration: 7, Known: true,
		},
	}
}

func openCodeStoreFailureFixture(t *testing.T) (*Service, *mockAgentManager, *mockMessageCreator, watcher.AgentEventData) {
	t.Helper()
	svc, _, _ := continuationFailureFixture(t)
	mgr := installContinuationRestoreFixture(t, svc)
	mgr.currentPromptExecutionID = "execution-1"
	mgr.currentPromptGeneration.Store(7)
	mgr.getACPSessionIDForSessionFunc = func(string) (string, bool) { return "provider-session", true }
	require.NoError(t, svc.repo.UpsertExecutorRunning(context.Background(), &models.ExecutorRunning{
		ID: "runtime-original", TaskID: "t1", SessionID: "s1", AgentExecutionID: "execution-1", Status: "ready",
	}))
	return svc, mgr, svc.messageCreator.(*mockMessageCreator), openCodeStoreFailureData()
}

func startOpenCodeStoreEpisode(t *testing.T) (*Service, *mockAgentManager, *mockMessageCreator, watcher.AgentEventData, *transientRetryEntry) {
	t.Helper()
	svc, mgr, mc, data := openCodeStoreFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	require.True(t, svc.handleTransientFailure(context.Background(), data))
	value, ok := svc.transientRetries.Load("s1")
	require.True(t, ok)
	entry := value.(*transientRetryEntry)
	t.Cleanup(entry.cancel)
	return svc, mgr, mc, data, entry
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3
func TestOpenCodeStoreStorageFailureContinuesOnSameRuntime(t *testing.T) {
	svc, mgr, mc, _, entry := startOpenCodeStoreEpisode(t)
	require.Equal(t, recoveryModeContinue, entry.mode)
	require.Equal(t, agentStoreLivePolicy, entry.continuationPolicy)
	require.Equal(t, routingerr.CodeAgentStorageUnavailable, entry.failureCode)
	require.NotNil(t, entry.retainedRuntime)
	require.NotEmpty(t, mc.sessionMessages)
	notice := mc.sessionMessages[0]
	require.Equal(t, "agent_storage_unavailable", notice.metadata["failure_code"])
	require.Equal(t, true, notice.metadata["retrying"])
	actions, ok := notice.metadata["actions"].([]map[string]interface{})
	require.True(t, ok)
	require.NotNil(t, actionByTestID(actions, recoveryCancelRetryButtonTestID))

	require.True(t, entry.claim())
	svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
	mgr.mu.Lock()
	require.Empty(t, mgr.stopAgentWithReasonArgs, "storage continuation must not replace the retained runtime")
	require.Empty(t, mgr.stopAgentArgs)
	require.Len(t, mgr.capturedPromptCalls, 1)
	require.Equal(t, "execution-1", mgr.capturedPromptCalls[0].ExecutionID)
	require.True(t, mgr.capturedPromptCalls[0].DispatchOnly)
	require.Equal(t, continuationInstruction, mgr.capturedPrompts[0])
	mgr.mu.Unlock()
	require.Equal(t, 1, entry.started)
	require.Equal(t, "agent_storage_unavailable", mc.sessionMessages[len(mc.sessionMessages)-1].metadata["failure_code"])
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2
func TestOpenCodeStoreReplayUsesOriginalPromptWithoutEffects(t *testing.T) {
	svc, mgr, _, data := openCodeStoreFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	data.OutputObserved, data.EffectObserved = false, false
	data.ContinuationSafety = nil
	svc.rememberTurnPrompt("s1", "original request", "", false, nil)
	require.True(t, svc.handleTransientFailure(context.Background(), data))
	value, ok := svc.transientRetries.Load("s1")
	require.True(t, ok)
	entry := value.(*transientRetryEntry)
	t.Cleanup(entry.cancel)
	require.Equal(t, recoveryModeReplay, entry.mode)
	require.Nil(t, entry.continuation)
	require.True(t, entry.claim())
	svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	require.Len(t, mgr.capturedPrompts, 1)
	require.Equal(t, "original request", mgr.capturedPrompts[0])
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeStoreDefaultContinuationRejectsStorageSupport(t *testing.T) {
	svc, _, _, data := openCodeStoreFailureFixture(t)
	data.ErrorMessage = overloaded529
	data.ProviderError = nil
	data.PromptFailureDisposition = ""
	data.ContinuationSafety = &streams.ContinuationSafetySnapshot{
		Support:          streams.ContinuationOpenCodeLiveSessionSettledTools,
		PromptGeneration: 7, Known: true,
	}
	require.Nil(t, svc.continuationBindingForFailure(context.Background(), data))
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeStoreEvidenceRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, *Service, *watcher.AgentEventData)
	}{
		{"missing safety evidence", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.ContinuationSafety = nil }},
		{"unsafe work", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.ContinuationSafety.Unsafe = true }},
		{"pending tool", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.ContinuationSafety.Pending = true }},
		{"stale generation", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.ContinuationSafety.PromptGeneration-- }},
		{"missing retention", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.PromptFailureDisposition = "" }},
		{"unknown support", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) {
			d.ContinuationSafety.Support = streams.ContinuationNativeSavedHistoryV2
		}},
		{"dynamic route", func(_ *testing.T, _ *Service, d *watcher.AgentEventData) { d.DynamicRouteAttempt = true }},
		{"office task", func(t *testing.T, svc *Service, _ *watcher.AgentEventData) {
			task, err := svc.repo.GetTask(context.Background(), "t1")
			require.NoError(t, err)
			task.ProjectID = "office-project"
			require.NoError(t, svc.repo.UpdateTask(context.Background(), task))
			updated, err := svc.repo.GetTask(context.Background(), "t1")
			require.NoError(t, err)
			require.True(t, updated.IsFromOffice)
		}},
		{"automation owned", func(_ *testing.T, svc *Service, d *watcher.AgentEventData) {
			svc.automationService = &storeFailureAutomationService{
				run: &automation.AutomationRun{ID: "run-1", TaskID: "t1", SessionID: d.SessionID, RetryGroupID: "group-1"},
			}
		}},
		{"missing concrete profile", func(t *testing.T, svc *Service, _ *watcher.AgentEventData) {
			session, err := svc.repo.GetTaskSession(context.Background(), "s1")
			require.NoError(t, err)
			session.AgentProfileID = ""
			require.NoError(t, svc.repo.UpdateTaskSession(context.Background(), session))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _, data := openCodeStoreFailureFixture(t)
			tc.mutate(t, svc, &data)
			require.False(t, svc.handleTransientFailure(context.Background(), data))
			_, owned := svc.transientRetries.Load("s1")
			require.False(t, owned)
		})
	}
	t.Run("passthrough replay session", func(t *testing.T) {
		svc, _, _, data := openCodeStoreFailureFixture(t)
		data.OutputObserved, data.EffectObserved = false, false
		data.ContinuationSafety = nil
		session, err := svc.repo.GetTaskSession(context.Background(), "s1")
		require.NoError(t, err)
		session.IsPassthrough = true
		require.NoError(t, svc.repo.UpdateTaskSession(context.Background(), session))
		require.False(t, svc.handleTransientFailure(context.Background(), data))
		_, owned := svc.transientRetries.Load("s1")
		require.False(t, owned)
	})
}

type storeFailureAutomationService struct {
	mockAutomationRunService
	run *automation.AutomationRun
}

func (s *storeFailureAutomationService) ListOpenRunsByTaskID(context.Context, string) ([]*automation.AutomationRun, error) {
	return []*automation.AutomationRun{s.run}, nil
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
func TestOpenCodeStoreRetryLadderEndsAtFiveAttempts(t *testing.T) {
	svc, _, mc, data := openCodeStoreFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	svc.config.RetryClock = fixedCodexRetryClock{now: now}
	wantDelays := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second}
	for index, wantDelay := range wantDelays {
		generation := uint64(index + 7)
		data.PromptGeneration = generation
		data.ContinuationSafety.PromptGeneration = generation
		svc.beginPromptAttempt("s1", "execution-1", generation, false)
		require.True(t, svc.handleTransientFailure(context.Background(), data), "attempt %d", index+1)
		value, ok := svc.transientRetries.Load("s1")
		require.True(t, ok)
		entry := value.(*transientRetryEntry)
		t.Cleanup(entry.cancel)
		require.Equal(t, index+1, entry.attempt)
		require.Equal(t, now.Add(wantDelay), entry.retryAt)
		last := mc.sessionMessages[len(mc.sessionMessages)-1]
		require.Equal(t, "agent_storage_unavailable", last.metadata["failure_code"])
		require.Equal(t, index+1, last.metadata["attempt"])
	}
	generation := uint64(12)
	data.PromptGeneration = generation
	data.ContinuationSafety.PromptGeneration = generation
	svc.beginPromptAttempt("s1", "execution-1", generation, false)
	require.False(t, svc.handleTransientFailure(context.Background(), data), "the sixth failure must stop")
	_, owned := svc.transientRetries.Load("s1")
	require.False(t, owned)
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7
func TestOpenCodeStoreExhaustionPersistsStoppedFailureCode(t *testing.T) {
	svc, _, _, data := openCodeStoreFailureFixture(t)
	svc.beginPromptAttempt("s1", "execution-1", 7, false)
	binding := svc.continuationBindingForFailure(context.Background(), data)
	require.NotNil(t, binding)
	require.Equal(t, agentStoreLivePolicy, binding.policy)
	svc.transientRetries.Store("s1", &transientRetryEntry{
		attempt: 5, started: 5, mode: recoveryModeContinue,
		continuationPolicy: binding.policy, continuation: binding,
		retainedRuntime: &retainedRuntimeRetry{executionID: "execution-1", nativeID: "provider-session"},
		cancel:          func() {},
	})
	session, err := svc.repo.GetTaskSession(context.Background(), "s1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, svc.repo.UpdateTaskSession(context.Background(), session))
	recorder := &testTurnErrorRecorder{}
	svc.SetTaskTurnErrorRecorder(recorder)
	svc.handleAgentTurnFailed(context.Background(), data)

	mc := svc.messageCreator.(*mockMessageCreator)
	require.NotEmpty(t, mc.sessionMessages)
	last := mc.sessionMessages[len(mc.sessionMessages)-1]
	require.Equal(t, "agent_storage_unavailable", last.metadata["failure_code"])
	require.Equal(t, "exhausted", last.metadata["recovery_disposition"])
	require.Equal(t, 5, last.metadata["attempts_started"])
	require.Equal(t, true, last.metadata["runtime_retained"])
	require.Equal(t, openCodeStoreFailureMessage, last.content)
	require.Equal(t, openCodeStoreFailureMessage, recorder.current(t).Message)
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
func TestOpenCodeStoreReplayLostRuntimeRefusesWithoutRestore(t *testing.T) {
	svc, mgr, mc, data := openCodeStoreFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	data.OutputObserved, data.EffectObserved = false, false
	data.ContinuationSafety = nil
	svc.rememberTurnPrompt("s1", "original request", "", false, nil)
	launches := 0
	mgr.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launches++
		return &executor.LaunchAgentResponse{AgentExecutionID: "replacement"}, nil
	}
	require.True(t, svc.handleTransientFailure(context.Background(), data))
	value, ok := svc.transientRetries.Load("s1")
	require.True(t, ok)
	entry := value.(*transientRetryEntry)
	t.Cleanup(entry.cancel)
	require.Equal(t, recoveryModeReplay, entry.mode)
	require.NotNil(t, entry.retainedRuntime)
	mgr.isAgentRunning = false
	require.True(t, entry.claim())
	svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
	_, owned := svc.transientRetries.Load("s1")
	require.False(t, owned)
	require.Zero(t, launches)
	mgr.mu.Lock()
	require.Empty(t, mgr.capturedPromptCalls)
	require.Empty(t, mgr.capturedPrompts)
	mgr.mu.Unlock()
	last := mc.sessionMessages[len(mc.sessionMessages)-1]
	require.Equal(t, "agent_storage_unavailable", last.metadata["failure_code"])
	require.Equal(t, "refused", last.metadata["recovery_disposition"])
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5
func TestOpenCodeStoreHumanPromptDuringReplayPreservesSuccessorReplay(t *testing.T) {
	svc, mgr, _, data := openCodeStoreFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	data.OutputObserved, data.EffectObserved = false, false
	data.ContinuationSafety = nil
	svc.rememberTurnPrompt("s1", "original request", "", false, nil)
	require.True(t, svc.handleTransientFailure(context.Background(), data))
	value, ok := svc.transientRetries.Load("s1")
	require.True(t, ok)
	entry := value.(*transientRetryEntry)
	t.Cleanup(entry.cancel)
	require.Equal(t, recoveryModeReplay, entry.mode)

	_, err := svc.PromptTask(context.Background(), "t1", "s1", "new human request", "", false, nil, false)
	require.NoError(t, err)
	_, owned := svc.transientRetries.Load("s1")
	require.False(t, owned)
	value, ok = svc.lastTurnPrompt.Load("s1")
	require.True(t, ok, "human dispatch must keep its newly cached prompt")
	require.Equal(t, "new human request", value.(capturedPrompt).text)

	failedB := openCodeStoreFailureData()
	failedB.OutputObserved, failedB.EffectObserved = false, false
	failedB.ContinuationSafety = nil
	attempt, ok := svc.promptAttemptForSession("s1")
	require.True(t, ok)
	attempt.mu.Lock()
	failedB.AgentExecutionID = attempt.executionID
	failedB.PromptGeneration = attempt.promptGeneration
	attempt.mu.Unlock()
	svc.beginPromptAttempt("s1", failedB.AgentExecutionID, failedB.PromptGeneration, false)
	require.True(t, svc.handleTransientFailure(context.Background(), failedB))
	value, ok = svc.transientRetries.Load("s1")
	require.True(t, ok)
	replay := value.(*transientRetryEntry)
	t.Cleanup(replay.cancel)
	require.Equal(t, recoveryModeReplay, replay.mode)
	require.True(t, replay.claim())
	svc.retryTransientPrompt(replay.retryCtx, "t1", "s1", "execution-1")
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	require.NotEmpty(t, mgr.capturedPrompts)
	require.Equal(t, "new human request", mgr.capturedPrompts[len(mgr.capturedPrompts)-1])
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
func TestOpenCodeStoreRuntimeUnavailableRefusesWithoutRestore(t *testing.T) {
	svc, mgr, mc, _, entry := startOpenCodeStoreEpisode(t)
	launches := 0
	mgr.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launches++
		return &executor.LaunchAgentResponse{AgentExecutionID: "replacement"}, nil
	}
	mgr.isAgentRunning = false
	require.True(t, entry.claim())
	svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
	_, owned := svc.transientRetries.Load("s1")
	require.False(t, owned)
	require.Zero(t, launches)
	mgr.mu.Lock()
	require.Empty(t, mgr.capturedPromptCalls)
	mgr.mu.Unlock()
	last := mc.sessionMessages[len(mc.sessionMessages)-1]
	require.Equal(t, "agent_storage_unavailable", last.metadata["failure_code"])
	require.Equal(t, "refused", last.metadata["recovery_disposition"])
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5
func TestOpenCodeStoreContinuationSupersession(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		svc, mgr, mc, _, _ := startOpenCodeStoreEpisode(t)
		require.True(t, svc.CancelTransientRetry(context.Background(), "t1", "s1"))
		_, owned := svc.transientRetries.Load("s1")
		require.False(t, owned)
		mgr.mu.Lock()
		require.Empty(t, mgr.capturedPromptCalls)
		mgr.mu.Unlock()
		last := mc.sessionMessages[len(mc.sessionMessages)-1]
		require.Equal(t, "agent_storage_unavailable", last.metadata["failure_code"])
		require.Equal(t, "cancelled", last.metadata["recovery_disposition"])
	})
	t.Run("new human prompt", func(t *testing.T) {
		svc, mgr, _, _, entry := startOpenCodeStoreEpisode(t)
		_, err := svc.PromptTask(context.Background(), "t1", "s1", "new human request", "", false, nil, false)
		require.NoError(t, err)
		_, owned := svc.transientRetries.Load("s1")
		require.False(t, owned)
		entry.cancel()
		mgr.mu.Lock()
		defer mgr.mu.Unlock()
		require.Len(t, mgr.capturedPrompts, 1)
		require.Equal(t, "new human request", mgr.capturedPrompts[0])
	})
	t.Run("queued prompt", func(t *testing.T) {
		svc, mgr, _, _, entry := startOpenCodeStoreEpisode(t)
		_, err := svc.messageQueue.QueueMessage(context.Background(), "s1", "t1", "human queued prompt", "", "user", false, nil)
		require.NoError(t, err)
		require.True(t, entry.claim())
		svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
		_, owned := svc.transientRetries.Load("s1")
		require.False(t, owned)
		mgr.mu.Lock()
		defer mgr.mu.Unlock()
		require.Empty(t, mgr.capturedPromptCalls)
	})
	t.Run("new human prompt during replay", func(t *testing.T) {
		svc, mgr, _, data := openCodeStoreFailureFixture(t)
		t.Cleanup(svc.cancelAllTransientRetries)
		data.OutputObserved, data.EffectObserved = false, false
		data.ContinuationSafety = nil
		svc.rememberTurnPrompt("s1", "original request", "", false, nil)
		require.True(t, svc.handleTransientFailure(context.Background(), data))
		_, err := svc.PromptTask(context.Background(), "t1", "s1", "new human request", "", false, nil, false)
		require.NoError(t, err)
		_, owned := svc.transientRetries.Load("s1")
		require.False(t, owned)
		mgr.mu.Lock()
		defer mgr.mu.Unlock()
		require.Len(t, mgr.capturedPrompts, 1)
		require.Equal(t, "new human request", mgr.capturedPrompts[0])
	})
	t.Run("stop", func(t *testing.T) {
		svc, mgr, _, _, entry := startOpenCodeStoreEpisode(t)
		require.NoError(t, svc.StopSession(context.Background(), "s1", "operator stopped", false))
		require.ErrorIs(t, entry.retryCtx.Err(), context.Canceled)
		require.True(t, entry.claim())
		svc.retryTransientPrompt(entry.retryCtx, "t1", "s1", "execution-1")
		mgr.mu.Lock()
		defer mgr.mu.Unlock()
		require.Empty(t, mgr.capturedPromptCalls)
	})
}
