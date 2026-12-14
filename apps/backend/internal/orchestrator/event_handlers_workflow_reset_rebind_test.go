package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

const (
	rebindExecutionID   = "exec-rebind"
	rebindOldNative     = "native-before-reset"
	rebindResumedNative = "native-after-resume"
	rebindFreshNative   = "native-after-reset"
)

type nativeSwitchingResetManager struct {
	*mockAgentManager
	reset               atomic.Bool
	resetCount          atomic.Int32
	resumed             atomic.Bool
	resetNative         string
	previousUnavailable bool
	resetErr            error
	onReset             func()
}

func (m *nativeSwitchingResetManager) ResetAgentContext(context.Context, string) error {
	m.resetCount.Add(1)
	m.reset.Store(true)
	if m.onReset != nil {
		m.onReset()
	}
	return m.resetErr
}

func newNativeRebindResetService(t *testing.T) (*Service, *sqliterepo.Repository, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1", "inc-rebind")
	seedExecutorRunning(t, repo, "s1", "t1", rebindExecutionID)
	require.NoError(t, repo.UpdateResumeToken(ctx, "s1", rebindExecutionID, rebindOldNative, ""))
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: "s1", IncarnationID: rebindIncarnationID(session), Generation: 1,
		NativeSessionID: rebindOldNative, CreationReason: "native_started",
	}))
	manager := &nativeSwitchingResetManager{mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo}}
	manager.getACPSessionIDForSessionFunc = func(string) (string, bool) {
		if manager.reset.Load() {
			if manager.resetNative != "" {
				return manager.resetNative, true
			}
			return rebindFreshNative, true
		}
		if manager.resumed.Load() {
			return rebindResumedNative, true
		}
		if manager.previousUnavailable {
			return "", false
		}
		return rebindOldNative, true
	}
	steps := newMockStepGetter()
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Name: "Step 1"}
	session.AgentExecutionID = rebindExecutionID
	return createTestServiceWithAgent(repo, steps, newMockTaskRepo(), manager), repo, session
}

func rebindIncarnationID(session *models.TaskSession) string {
	if session.QueueIncarnationID != "" {
		return session.QueueIncarnationID
	}
	return session.ID
}

func newResumedNativeRebindResetService(
	t *testing.T,
) (*Service, *sqliterepo.Repository, *models.TaskSession, *nativeSwitchingResetManager) {
	t.Helper()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.resumed.Store(true)
	svc.handleSessionStatusEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: "t1", SessionID: session.ID, ExecutionID: rebindExecutionID,
		Data: &lifecycle.AgentStreamEventData{
			ACPSessionID: rebindResumedNative, SessionStatus: "resumed",
		},
	})
	return svc, repo, session, manager
}

func newLegacyResetTestService(t *testing.T) (*Service, *sqliterepo.Repository, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1", "inc-legacy-rebind")
	seedExecutorRunning(t, repo, "s1", "t1", rebindExecutionID)
	require.NoError(t, repo.UpdateResumeToken(ctx, "s1", rebindExecutionID, rebindOldNative, ""))
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	manager := &nativeSwitchingResetManager{mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo}}
	manager.getACPSessionIDForSessionFunc = func(string) (string, bool) {
		if manager.reset.Load() {
			return rebindFreshNative, true
		}
		return rebindOldNative, true
	}
	steps := newMockStepGetter()
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Name: "Step 1"}
	session.AgentExecutionID = rebindExecutionID
	return createTestServiceWithAgent(repo, steps, newMockTaskRepo(), manager), repo, session
}

type failOnceRebindRepository struct {
	*sqliterepo.Repository
	failures atomic.Int32
}

func (r *failOnceRebindRepository) RebindHarnessGenerationNativeSession(
	ctx context.Context, req models.HarnessNativeRebind,
) (bool, error) {
	if r.failures.Add(-1) >= 0 {
		return false, errors.New("transient rebind failure")
	}
	return r.Repository.RebindHarnessGenerationNativeSession(ctx, req)
}

func requireResetNativeIdentity(t *testing.T, repo *sqliterepo.Repository, session *models.TaskSession, native string, history int) {
	t.Helper()
	requireResetNativeRebindState(t, repo, session, native, native, history)
}

func requireResetNativeRebindState(
	t *testing.T, repo *sqliterepo.Repository, session *models.TaskSession,
	generationNative, token string, history int,
) {
	t.Helper()
	ctx := context.Background()
	current, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, rebindIncarnationID(session))
	require.NoError(t, err)
	require.Equal(t, generationNative, current.NativeSessionID, "the generation must project the live native conversation")
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, token, running.ResumeToken)
	var count int
	require.NoError(t, repo.DB().QueryRowContext(ctx,
		`SELECT COUNT(*) FROM harness_native_session_rebinds WHERE session_id = ?`, session.ID).Scan(&count))
	require.Equal(t, history, count)
}

func TestWorkflowContextResetRebindsCommittedGeneration(t *testing.T) {
	svc, repo, session := newNativeRebindResetService(t)
	require.True(t, svc.resetAgentContext(context.Background(), "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
}

// TestWorkflowContextResetAfterResume reproduces #5846: a provider resume
// reports a native conversation that differs from the committed generation,
// and the next workflow reset must carry both identities into one commit.
func TestWorkflowContextResetAfterResume(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.resumed.Store(true)
	svc.handleSessionStatusEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "t1", SessionID: session.ID, ExecutionID: rebindExecutionID,
		Data: &lifecycle.AgentStreamEventData{
			ACPSessionID: rebindResumedNative, SessionStatus: "resumed",
		},
	})

	current, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, rebindIncarnationID(session))
	require.NoError(t, err)
	require.Equal(t, rebindOldNative, current.NativeSessionID,
		"the resume event must not rewrite the committed generation")
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, rebindResumedNative, running.ResumeToken,
		"the resumed native identity must own the executor token before reset")
	require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, rebindExecutionID, rebindResumedNative, "cursor-before-reset"))

	require.True(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
	running, err = repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, running.LastMessageUUID, "the pre-reset conversation cursor must be cleared")
	var previousNative, native string
	require.NoError(t, repo.DB().QueryRowContext(ctx,
		`SELECT previous_native_session_id, native_session_id FROM harness_native_session_rebinds WHERE session_id = ?`,
		session.ID).Scan(&previousNative, &native))
	require.Equal(t, rebindOldNative, previousNative)
	require.Equal(t, rebindFreshNative, native)
}

func TestWorkflowContextResetReturnsToCommittedNativeAfterResume(t *testing.T) {
	ctx := context.Background()
	svc, repo, session, manager := newResumedNativeRebindResetService(t)
	manager.resetNative = rebindOldNative
	require.NoError(t, repo.UpdateResumeToken(
		ctx, session.ID, rebindExecutionID, rebindResumedNative, "cursor-before-return",
	))

	require.True(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindOldNative, 0)
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, running.LastMessageUUID, "a verified return to the committed identity must clear the cursor")
	require.NoError(t, svc.validatePromptTaskStart(session.ID))
}

func TestWorkflowContextResetRefusesCompetingTokenOnReturn(t *testing.T) {
	ctx := context.Background()
	svc, repo, session, manager := newResumedNativeRebindResetService(t)
	manager.resetNative = rebindOldNative
	const competingToken = "native-competing-return"
	manager.onReset = func() {
		require.NoError(t, repo.UpdateResumeToken(
			ctx, session.ID, rebindExecutionID, competingToken, "competing-cursor",
		))
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeRebindState(t, repo, session, rebindOldNative, competingToken, 0)
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, "competing-cursor", running.LastMessageUUID,
		"a refused return must not clear the competing cursor")
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"a refused commit after a live switch must block dispatch")
}

func TestWorkflowContextResetRefusesPendingRestoreOnReturn(t *testing.T) {
	ctx := context.Background()
	svc, repo, session, manager := newResumedNativeRebindResetService(t)
	manager.resetNative = rebindOldNative
	manager.onReset = func() {
		_, err := repo.DB().ExecContext(ctx, `INSERT INTO session_restore_attempts
			(id, session_id, incarnation_id, expected_generation, action, outcome, created_at)
			VALUES ('attempt-return', 's1', ?, 1, 'silent_restart_restore', 'pending', ?)`,
			rebindIncarnationID(session), time.Now().UTC())
		require.NoError(t, err)
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeRebindState(t, repo, session, rebindOldNative, rebindResumedNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"an incomplete restore must keep admission blocked after the live switch")
}

func TestWorkflowContextResetAfterResumeReconcilesPartialProviderFailure(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.resumed.Store(true)
	svc.handleSessionStatusEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "t1", SessionID: session.ID, ExecutionID: rebindExecutionID,
		Data: &lifecycle.AgentStreamEventData{
			ACPSessionID: rebindResumedNative, SessionStatus: "resumed",
		},
	})
	manager.resetErr = errors.New("runtime config restore failed")

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"),
		"the provider error remains visible even when persistence reconciliation succeeds")
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
	require.NoError(t, svc.validatePromptTaskStart(session.ID),
		"a reconciled resumed reset must release prompt admission")
}

func TestWorkflowContextResetRefusesUnverifiedTokenBeforeProvider(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	const unrelatedToken = "native-unrelated"
	require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, rebindExecutionID, unrelatedToken, ""))

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	require.False(t, manager.reset.Load(), "the provider reset must not start before identity verification")
	requireResetNativeRebindState(t, repo, session, rebindOldNative, unrelatedToken, 0)
	require.NoError(t, svc.validatePromptTaskStart(session.ID),
		"a preflight refusal leaves the live conversation usable")
}

func TestWorkflowContextResetRefusesMissingPriorLiveIdentityWithDifferentToken(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.previousUnavailable = true
	const resumedToken = "native-ambiguous-resume"
	require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, rebindExecutionID, resumedToken, ""))

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"),
		"a missing live identity alone cannot authorize a different token")
	require.False(t, manager.reset.Load())
	requireResetNativeRebindState(t, repo, session, rebindOldNative, resumedToken, 0)
}

func TestWorkflowContextResetRefusesRotatedExecutionDuringReset(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID: session.ID, SessionID: session.ID, TaskID: "t1",
			AgentExecutionID: "exec-rebind-rotated", Status: "ready",
		}))
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	require.Equal(t, rebindFreshNative, svc.currentACPSessionID(session.ID))
	requireResetNativeRebindState(t, repo, session, rebindOldNative, "", 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"a refused commit after the provider moved must keep admission blocked")
}

func TestWorkflowContextResetRefusesAdvancedGenerationDuringReset(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: session.ID, IncarnationID: rebindIncarnationID(session), Generation: 2,
			PredecessorGeneration: 1, NativeSessionID: rebindOldNative, CreationReason: "context_continued",
		}))
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeRebindState(t, repo, session, rebindOldNative, rebindOldNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"a changed generation cannot fall back to the legacy token path")
}

func TestWorkflowContextResetAcceptsAlignedGenerationFromLegacyReset(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newLegacyResetTestService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, rebindExecutionID, rebindFreshNative, "legacy-cursor"))
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: session.ID, IncarnationID: "inc-legacy-rebind", Generation: 1,
			NativeSessionID: rebindFreshNative, CreationReason: "native_started",
		}))
	}

	require.True(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 0)
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, running.LastMessageUUID, "an aligned legacy generation must clear the cursor")
}

func TestWorkflowContextResetRefusesAlignedGenerationDuringPendingRestore(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newLegacyResetTestService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, rebindExecutionID, rebindFreshNative, "pending-legacy-cursor"))
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: session.ID, IncarnationID: "inc-legacy-rebind", Generation: 1,
			NativeSessionID: rebindFreshNative, CreationReason: "native_started",
		}))
		_, err := repo.DB().ExecContext(ctx, `INSERT INTO session_restore_attempts
			(id, session_id, incarnation_id, expected_generation, action, outcome, created_at)
			VALUES ('attempt-legacy-aligned', 's1', 'inc-legacy-rebind', 1, 'silent_restart_restore', 'pending', ?)`,
			time.Now().UTC())
		require.NoError(t, err)
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 0)
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, "pending-legacy-cursor", running.LastMessageUUID)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"an incomplete restore must keep admission blocked")
}

func TestWorkflowContextResetRefusesUnownedGenerationFromLegacyReset(t *testing.T) {
	ctx := context.Background()
	svc, repo, session := newLegacyResetTestService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: session.ID, IncarnationID: "inc-legacy-rebind", Generation: 1,
			NativeSessionID: "native-unowned-legacy", CreationReason: "native_started",
		}))
	}

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	requireResetNativeRebindState(t, repo, session, "native-unowned-legacy", rebindOldNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"an unproven generation that appeared during a legacy reset must keep admission blocked")
}

func TestWorkflowContextResetRetriesPendingReplacementAfterTransientFailure(t *testing.T) {
	ctx := context.Background()
	svc, repo, session, manager := newResumedNativeRebindResetService(t)
	failing := &failOnceRebindRepository{Repository: repo}
	failing.failures.Store(1)
	svc.repo = failing

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	require.Equal(t, int32(1), manager.resetCount.Load())
	requireResetNativeRebindState(t, repo, session, rebindOldNative, rebindResumedNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress)

	require.True(t, svc.resetAgentContext(ctx, "t1", session, "review"),
		"the next explicit reset must finish the verified replacement commit")
	require.Equal(t, int32(1), manager.resetCount.Load(),
		"retrying the durable commit must not replace the provider conversation again")
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
	require.NoError(t, svc.validatePromptTaskStart(session.ID))
}

func TestWorkflowContextResetDiscardsPendingReplacementWhenLiveMoves(t *testing.T) {
	ctx := context.Background()
	svc, repo, session, manager := newResumedNativeRebindResetService(t)
	failing := &failOnceRebindRepository{Repository: repo}
	failing.failures.Store(1)
	svc.repo = failing

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	manager.resetNative = "native-after-other-reset"

	require.False(t, svc.resetAgentContext(ctx, "t1", session, "review"))
	require.Equal(t, int32(1), manager.resetCount.Load(),
		"stale evidence must not authorize another provider replacement")
	require.Equal(t, "native-after-other-reset", svc.currentACPSessionID(session.ID))
	requireResetNativeRebindState(t, repo, session, rebindOldNative, rebindResumedNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress)
}

func TestWorkflowContextResetRefusedRebindFailsReset(t *testing.T) {
	svc, repo, session := newNativeRebindResetService(t)
	manager := svc.agentManager.(*nativeSwitchingResetManager)
	manager.onReset = func() {
		svc.handleSessionStatusEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
			TaskID: "t1", SessionID: session.ID, ExecutionID: rebindExecutionID,
			Data: &lifecycle.AgentStreamEventData{ACPSessionID: rebindFreshNative, SessionStatus: "new"},
		})
	}
	_, err := repo.DB().ExecContext(context.Background(), `INSERT INTO session_restore_attempts
		(id, session_id, incarnation_id, expected_generation, action, outcome, created_at)
		VALUES ('attempt-rebind', 's1', ?, 1, 'silent_restart_restore', 'pending', ?)`,
		rebindIncarnationID(session), time.Now().UTC())
	require.NoError(t, err)
	require.False(t, svc.resetAgentContext(context.Background(), "t1", session, "review"),
		"a refused rebind must fail the reset instead of drifting the token")
	require.Equal(t, rebindFreshNative, svc.currentACPSessionID(session.ID),
		"the provider reset succeeded before the durable rebind was refused")
	requireResetNativeIdentity(t, repo, session, rebindOldNative, 0)
	require.ErrorIs(t, svc.validatePromptTaskStart(session.ID), ErrSessionResetInProgress,
		"an uncommitted native identity must keep prompt admission blocked")
}

func TestWorkflowContextResetRebindsAfterPartialProviderFailure(t *testing.T) {
	svc, repo, session := newNativeRebindResetService(t)
	svc.agentManager.(*nativeSwitchingResetManager).resetErr = errors.New("runtime config restore failed")

	require.False(t, svc.resetAgentContext(context.Background(), "t1", session, "review"),
		"the provider error remains visible even when persistence reconciliation succeeds")
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
	require.NoError(t, svc.validatePromptTaskStart(session.ID),
		"a reconciled partial reset must release prompt admission")
}

func TestWorkflowContextResetUsesCommittedGenerationWhenPreviousSessionIDIsUnavailable(t *testing.T) {
	svc, repo, session := newNativeRebindResetService(t)
	svc.agentManager.(*nativeSwitchingResetManager).previousUnavailable = true

	require.True(t, svc.resetAgentContext(context.Background(), "t1", session, "review"))
	requireResetNativeIdentity(t, repo, session, rebindFreshNative, 1)
}
