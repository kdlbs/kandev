package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const (
	historyTask          = "history-task"
	historySession       = "history-session"
	historyBlock         = "history-block"
	historyOldSubmission = "prompt:prior-history"
	historySavedPrompt   = "Continue with this saved context."
)

type historyRecoveryManager struct {
	*continuationAdmissionAgentManager
	launches     int
	nativeID     string
	submissionID string
	peer         *journal.Submission
	evidenceErr  error
}

func (m *historyRecoveryManager) DurableDeliveryCapabilityForExecution(context.Context, string) (agentruntime.DurableDeliveryCapability, bool) {
	return agentruntime.DurableDeliveryCapability{Version: journal.CurrentProtocolVersion, Durable: true}, true
}

func (m *historyRecoveryManager) ReadHistoryContinuationDelivery(context.Context, string, string, string, *models.HarnessSessionGeneration) (*journal.Submission, error) {
	return m.peer, m.evidenceErr
}

func (m *historyRecoveryManager) PromptAgentWithAdmissionCallbackAndSubmissionID(
	ctx context.Context, executionID, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error, onDispatched func(), submissionID string,
) (*executor.PromptResult, error) {
	return m.PromptAgentWithAdmissionCallback(ctx, executionID, prompt, attachments, dispatchOnly,
		func(ctx context.Context, text string, attachments []v1.MessageAttachment) error {
			if err := beforeAdmission(ctx, text, attachments); err != nil {
				return err
			}
			m.submissionID = submissionID
			return nil
		}, onDispatched)
}

type historyRecoveryFixture struct {
	repo    *sqliterepo.Repository
	manager *historyRecoveryManager
	session *models.TaskSession
}

func newHistoryRecoveryFixture(t *testing.T) historyRecoveryFixture {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, historyTask, historySession, models.TaskSessionStateFailed)
	require.NoError(t, repo.CreateExecutor(ctx, &models.Executor{
		ID: "history-ssh", Name: "SSH", Type: models.ExecutorTypeSSH,
		Status: models.ExecutorStatusActive, Resumable: true,
	}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "history-repo", WorkspaceID: "ws1", Name: "backend", SourceType: "local",
		LocalPath: t.TempDir(), DefaultBranch: "main",
	}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "history-task-repo", TaskID: historyTask, RepositoryID: "history-repo", BaseBranch: "main",
	}))
	session, err := repo.GetTaskSession(ctx, historySession)
	require.NoError(t, err)
	session.AgentProfileID = "history-profile"
	session.ExecutorID = "history-ssh"
	session.RepositoryID = "history-repo"
	session.BaseBranch = "main"
	session.WorkspacePath = t.TempDir()
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	commitHistoryGeneration(t, repo, session, 1, "original-native", "fresh_start")
	row := &models.AgentDeliverySubmission{
		ID: historyOldSubmission, SessionID: historySession, IncarnationID: session.QueueIncarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, State: models.DeliverySubmissionInterruptedUnknown,
		Payload: []byte("prior instruction"), PayloadHash: "original-hash",
	}
	_, err = repo.PrepareAgentDeliverySubmission(ctx, row)
	require.NoError(t, err)
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
		ID: historyBlock, SessionID: historySession, IncarnationID: session.QueueIncarnationID,
		ExpectedGeneration: 1, Reason: unknownPromptOutcome, State: models.RecoveryBlockOpen,
		ConsumerReference: "agent_delivery", DeliverySubmissionID: row.ID, DeliveryStreamID: "original-stream",
	}))

	manager := &historyRecoveryManager{continuationAdmissionAgentManager: &continuationAdmissionAgentManager{
		mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo},
		repo:             repo, taskID: historyTask, sessionID: historySession,
	}}
	manager.isAgentReadyFn = func(context.Context, string) bool { return manager.nativeID != "" }
	manager.isAgentRunningFn = manager.isAgentReadyFn
	manager.getACPSessionIDForSessionFunc = func(string) (string, bool) { return manager.nativeID, manager.nativeID != "" }
	manager.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		require.Equal(t, historyTask, req.TaskID)
		require.Equal(t, historySession, req.SessionID)
		require.Equal(t, session.WorkspacePath, req.OriginalWorkspacePath)
		require.Equal(t, string(models.ExecutorTypeSSH), req.ExecutorType)
		require.Empty(t, req.TaskDescription)
		manager.launches++
		manager.nativeID = fmt.Sprintf("replacement-%d", manager.launches)
		return &executor.LaunchAgentResponse{AgentExecutionID: manager.nativeID, WorkspacePath: session.WorkspacePath}, nil
	}
	return historyRecoveryFixture{repo: repo, manager: manager, session: session}
}

func commitHistoryGeneration(t *testing.T, repo *sqliterepo.Repository, session *models.TaskSession, generation int64, nativeID, reason string) {
	t.Helper()
	now := time.Now().UTC()
	committed, err := repo.CommitHarnessSessionGeneration(t.Context(), &models.HarnessSessionGeneration{
		SessionID: session.ID, IncarnationID: session.QueueIncarnationID, Generation: generation,
		PredecessorGeneration: generation - 1, NativeSessionID: nativeID, CreationReason: reason,
		OriginalWorkspace: session.WorkspacePath, CurrentWorkspace: session.WorkspacePath,
		CreatedAt: now, CommittedAt: now,
	}, generation-1)
	require.NoError(t, err)
	require.True(t, committed)
}

func (f historyRecoveryFixture) service() *Service {
	svc := createTestServiceWithAgent(f.repo, newMockStepGetter(), newMockTaskRepo(), f.manager)
	svc.executor = withTestExecutorActor(executor.NewExecutor(f.manager, f.repo, testLogger(), executor.ExecutorConfig{}))
	return svc
}

func recoverHistory(t *testing.T, svc *Service) (*LaunchSessionResponse, error) {
	t.Helper()
	response, err := svc.RecoverSessionWithOptions(t.Context(), historyTask, historySession, sessionRecoveryActionContinueFromHistory, RecoverSessionOptions{})
	var refusal *sessionRecoveryRequiredError
	if errors.As(err, &refusal) {
		t.Logf("Recovery refused: block=%+v cause=%v", refusal.Block, refusal.internalCause)
	}
	return response, err
}

// @covers AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.4
func TestRecoverSession_HistoryContinuationRetainedBlock(t *testing.T) {
	f := newHistoryRecoveryFixture(t)
	svc := f.service()
	_, err := svc.PromptTask(t.Context(), historyTask, historySession, "ordinary", "", false, nil, true)
	require.ErrorIs(t, err, ErrSessionRecoveryRequired)
	f.manager.promptAgentFunc = func(ctx context.Context, executionID, _ string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		block, err := f.repo.GetSessionRecoveryBlock(ctx, historyBlock)
		require.NoError(t, err)
		require.Equal(t, int64(2), block.ExpectedGeneration)
		require.Equal(t, models.RecoveryBlockOpen, block.State)
		require.Equal(t, f.manager.nativeID, executionID)
		return &executor.PromptResult{}, nil
	}
	response, err := recoverHistory(t, svc)
	require.NoError(t, err)
	require.True(t, response.Success)
	require.Equal(t, historySession, response.SessionID)
	require.Equal(t, 1, f.manager.launches)
	require.Len(t, f.manager.capturedPrompts, 1)
	require.NotEqual(t, "prior instruction", f.manager.capturedPrompts[0])
	require.NotEqual(t, historyOldSubmission, f.manager.submissionID)
	f.assertBlock(t, models.RecoveryBlockResolved)
}

func (f historyRecoveryFixture) assertBlock(t *testing.T, state string) {
	t.Helper()
	block, err := f.repo.GetSessionRecoveryBlock(t.Context(), historyBlock)
	require.NoError(t, err)
	require.Equal(t, int64(2), block.ExpectedGeneration)
	require.Equal(t, state, block.State)
	require.Equal(t, historyOldSubmission, block.DeliverySubmissionID)
	original, err := f.repo.GetAgentDeliverySubmission(t.Context(), historyOldSubmission)
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, original.State)
}

func TestRecoverSession_HistoryContinuationRepeat(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		_, err := recoverHistory(t, f.service())
		require.NoError(t, err)
		_, err = recoverHistory(t, f.service())
		require.NoError(t, err)
		require.Equal(t, 1, f.manager.launches)
		require.Len(t, f.manager.capturedPrompts, 1)
	})
	t.Run("concurrent", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		svc := f.service()
		entered, release := make(chan struct{}, 1), make(chan struct{})
		f.manager.promptAdmissionEntered = entered
		f.manager.promptAdmissionRelease = release
		result := make(chan error, 1)
		go func() {
			_, err := svc.RecoverSessionWithOptions(t.Context(), historyTask, historySession, sessionRecoveryActionContinueFromHistory, RecoverSessionOptions{})
			result <- err
		}()
		defer func() {
			close(release)
			require.NoError(t, <-result)
			require.Equal(t, 1, f.manager.launches)
			require.Len(t, f.manager.capturedPrompts, 1)
		}()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("first recovery did not enter admission")
		}
		_, err := recoverHistory(t, svc)
		require.ErrorIs(t, err, ErrSessionRecoveryRequired)
	})
	t.Run("ambiguous dispatch", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		f.manager.promptErr = errors.New("connection dropped after dispatch")
		_, err := recoverHistory(t, f.service())
		require.Error(t, err)
		f.assertBlock(t, models.RecoveryBlockOpen)
		_, err = recoverHistory(t, f.service())
		require.ErrorIs(t, err, ErrSessionRecoveryRequired)
		require.Equal(t, 1, f.manager.launches)
		require.Len(t, f.manager.capturedPrompts, 1)
		f.assertBlock(t, models.RecoveryBlockOpen)
	})
}

func (f historyRecoveryFixture) seedPartial(t *testing.T) *models.ContinuationSnapshot {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC()
	f.manager.nativeID = "retained-native"
	attempt := &models.RestoreAttempt{
		ID: "old-attempt", SessionID: historySession, IncarnationID: f.session.QueueIncarnationID,
		ExpectedGeneration: 1, Action: sessionRecoveryActionContinueFromHistory,
		Outcome: "blocked", TargetWorkspace: f.session.WorkspacePath, Authorized: true, CreatedAt: now,
	}
	require.NoError(t, f.repo.CreateRestoreAttempt(ctx, attempt))
	snapshot := &models.ContinuationSnapshot{
		ID: "old-snapshot", AttemptID: attempt.ID, SessionID: historySession, TargetGeneration: 2,
		SubmissionID: "prompt:saved-context", Content: historySavedPrompt, ContentHash: journal.SubmissionHash([]byte(historySavedPrompt)),
		Status: models.ContinuitySnapshotUncertain, CreatedAt: now,
	}
	require.NoError(t, f.repo.CreateContinuationSnapshot(ctx, snapshot))
	require.NoError(t, f.manager.StartAgentProcess(ctx, "retained-execution"))
	commitHistoryGeneration(t, f.repo, f.session, 2, f.manager.nativeID, "context_continued")
	require.NoError(t, f.repo.CompleteRestoreAttempt(ctx, attempt.ID, "blocked", time.Now().UTC()))
	return snapshot
}

// @covers AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.5
func TestRecoverSession_HistoryContinuationPartialReplacement(t *testing.T) {
	t.Run("proven unsent", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		snapshot := f.seedPartial(t)
		_, err := recoverHistory(t, f.service())
		require.NoError(t, err)
		require.Equal(t, 0, f.manager.launches)
		require.Equal(t, []string{historySavedPrompt}, f.manager.capturedPrompts)
		require.Equal(t, snapshot.SubmissionID, f.manager.submissionID)
		f.assertBlock(t, models.RecoveryBlockResolved)
	})
	t.Run("persisted receipt", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		snapshot := f.seedPartial(t)
		require.NoError(t, f.repo.CompleteContinuationSnapshot(t.Context(), snapshot.ID, models.ContinuitySnapshotConsumed, time.Now().UTC()))
		_, err := recoverHistory(t, f.service())
		require.NoError(t, err)
		require.Zero(t, f.manager.launches)
		require.Empty(t, f.manager.capturedPrompts)
		f.assertBlock(t, models.RecoveryBlockResolved)
	})
	for _, peer := range []struct {
		name             string
		state            journal.SubmissionState
		terminalSequence uint64
	}{
		{name: "durably accepted", state: journal.SubmissionAccepted},
		{name: "proven terminal delivery", state: journal.SubmissionCompleted, terminalSequence: 4},
	} {
		t.Run(peer.name, func(t *testing.T) {
			f := newHistoryRecoveryFixture(t)
			snapshot := f.seedPartial(t)
			payload, err := marshalAgentDeliveryPromptPayload(snapshot.Content, nil)
			require.NoError(t, err)
			hash := journal.SubmissionHash(payload)
			_, err = f.repo.PrepareAgentDeliverySubmission(t.Context(), &models.AgentDeliverySubmission{
				ID: snapshot.SubmissionID, SessionID: historySession, IncarnationID: f.session.QueueIncarnationID,
				HarnessGeneration: 2, OwnerGeneration: 2, Payload: payload, PayloadHash: hash,
				State: models.DeliverySubmissionDispatching,
			})
			require.NoError(t, err)
			f.manager.peer = &journal.Submission{
				ID: snapshot.SubmissionID, SessionID: historySession, IncarnationID: f.session.QueueIncarnationID,
				HarnessGeneration: 2, Hash: hash, StreamID: "replacement-stream",
				State: peer.state, TerminalSequence: peer.terminalSequence,
			}
			_, err = recoverHistory(t, f.service())
			require.NoError(t, err)
			require.Zero(t, f.manager.launches)
			require.Empty(t, f.manager.capturedPrompts)
			f.assertBlock(t, models.RecoveryBlockResolved)
		})
	}
	t.Run("independent block", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		f.seedPartial(t)
		require.NoError(t, f.repo.UpsertSessionRecoveryBlock(t.Context(), &models.SessionRecoveryBlock{
			ID: "independent-block", SessionID: historySession, IncarnationID: f.session.QueueIncarnationID,
			ExpectedGeneration: 2, Reason: "recovery_identity_incomplete", State: models.RecoveryBlockOpen,
		}))
		_, err := recoverHistory(t, f.service())
		require.ErrorIs(t, err, ErrSessionRecoveryRequired)
		require.Zero(t, f.manager.launches)
		require.Empty(t, f.manager.capturedPrompts)
		f.assertBlock(t, models.RecoveryBlockOpen)
		block, err := f.repo.GetSessionRecoveryBlock(t.Context(), "independent-block")
		require.NoError(t, err)
		require.Equal(t, models.RecoveryBlockOpen, block.State)
	})
	t.Run("unavailable proof", func(t *testing.T) {
		f := newHistoryRecoveryFixture(t)
		f.seedPartial(t)
		f.manager.evidenceErr = errors.New("journal unavailable")
		_, err := recoverHistory(t, f.service())
		require.ErrorIs(t, err, ErrSessionRecoveryRequired)
		require.Zero(t, f.manager.launches)
		require.Empty(t, f.manager.capturedPrompts)
		f.assertBlock(t, models.RecoveryBlockOpen)
	})
}

type failOnceHistorySnapshotStore struct {
	*sqliterepo.Repository
	fail bool
}

func (s *failOnceHistorySnapshotStore) CompleteContinuationSnapshot(ctx context.Context, id, status string, at time.Time) error {
	if s.fail && status == models.ContinuitySnapshotConsumed {
		s.fail = false
		return errors.New("snapshot store unavailable")
	}
	return s.Repository.CompleteContinuationSnapshot(ctx, id, status, at)
}

func TestRecoverSession_HistoryContinuationSnapshotSettlementRetry(t *testing.T) {
	f := newHistoryRecoveryFixture(t)
	svc := f.service()
	svc.repo = &failOnceHistorySnapshotStore{Repository: f.repo, fail: true}

	_, err := recoverHistory(t, svc)
	require.ErrorContains(t, err, "snapshot store unavailable")
	f.assertBlock(t, models.RecoveryBlockOpen)
	ctx := t.Context()
	generation, err := f.repo.GetCurrentHarnessSessionGeneration(ctx, historySession, f.session.QueueIncarnationID)
	require.NoError(t, err)
	snapshot, err := f.repo.FindHistoryContinuationSnapshot(ctx, generation)
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	require.Equal(t, models.ContinuitySnapshotPrepared, snapshot.Status)
	row, err := f.repo.GetAgentDeliverySubmissionMetadata(ctx, snapshot.SubmissionID)
	require.NoError(t, err)
	f.manager.peer = &journal.Submission{
		ID: row.ID, SessionID: row.SessionID, IncarnationID: row.IncarnationID,
		HarnessGeneration: 2, Hash: row.PayloadHash, StreamID: "replacement-stream", State: journal.SubmissionAccepted,
	}

	_, err = recoverHistory(t, f.service())
	require.NoError(t, err)
	f.assertBlock(t, models.RecoveryBlockResolved)
	require.Equal(t, 1, f.manager.launches)
	require.Len(t, f.manager.capturedPrompts, 1)
}

func TestRecoverSession_HistoryContinuationFinalizesOnRetry(t *testing.T) {
	f := newHistoryRecoveryFixture(t)
	svc := f.service()
	svc.messageCreator = &failOnceRecoveryNoticeCreator{MessageCreator: newServiceBackedMessageCreator(f.repo), fail: true}
	ctx := t.Context()
	pending := models.RecoveryNoticeSourceIdentity(models.AgentDeliveryRecovery{
		SessionID: historySession, IncarnationID: f.session.QueueIncarnationID, HarnessGeneration: 1,
	})
	require.NoError(t, f.repo.SetSessionMetadataKey(ctx, historySession, models.SessionMetaKeyRecoveryNoticePending, pending))

	_, err := recoverHistory(t, svc)
	require.ErrorContains(t, err, "message store unavailable")
	f.assertBlock(t, models.RecoveryBlockResolved)
	_, err = recoverHistory(t, svc)
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(ctx, historySession)
	require.NoError(t, err)
	require.NotContains(t, session.Metadata, models.SessionMetaKeyRecoveryNoticePending)
	messages, err := f.repo.ListMessages(ctx, historySession)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, sessionRecoveryNoticeContent, messages[0].Content)
	require.Equal(t, 1, f.manager.launches)
	require.Len(t, f.manager.capturedPrompts, 1)
}
