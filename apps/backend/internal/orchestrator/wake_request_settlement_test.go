package orchestrator

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func wakeSettlementService(t *testing.T) (*Service, *mockMessageCreator, *sqliterepo.Repository) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "")
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	creator := &mockMessageCreator{}
	svc.messageCreator = creator
	return svc, creator, repo
}

func wakeNativeAsyncCompletion(sessionID, streamID string, sequence uint64) watcher.AgentEventData {
	return watcher.AgentEventData{
		TaskID: "task-1", SessionID: sessionID, AgentExecutionID: "execution-1",
		DeliveryStreamID: streamID, DeliverySequence: sequence,
		DeliveryOutcome:       string(models.DeliverySubmissionCompleted),
		NativeAsyncCompletion: true,
	}
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWakeRequestSettlement(t *testing.T) {
	t.Run("permission request turn closes once on synthetic idle", func(t *testing.T) {
		svc, creator, repo := wakeSettlementService(t)
		ctx := context.Background()
		var createdTurnID string
		creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, turnID string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
			createdTurnID = turnID
			return "permission-message-1", nil
		}
		svc.handlePermissionRequest(ctx, watcher.PermissionRequestData{
			TaskID: "task-1", TaskSessionID: "session-1",
			RequestID: "request-1", PendingID: "pending-1", Title: "read",
			DeliveryStreamID: "stream-wake", DeliverySequence: 5,
		})
		require.NotEmpty(t, createdTurnID)
		created, err := repo.GetTurn(ctx, createdTurnID)
		require.NoError(t, err)
		require.NotNil(t, created)
		require.Equal(t, "stream-wake", models.StringFromAny(created.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]))
		require.Equal(t, "5", models.StringFromAny(created.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]))

		svc.markSessionRunningAfterPermission(ctx, "session-1")
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 6))
		closed, err := repo.GetTurn(ctx, createdTurnID)
		require.NoError(t, err)
		require.NotNil(t, closed.CompletedAt, "qualifying synthetic idle must close the request-created turn")

		// Duplicate idle cannot close a successor turn.
		svc.setSessionRunning(ctx, "task-1", "session-1")
		successor, err := svc.turnService.StartTurn(ctx, "session-1")
		require.NoError(t, err)
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 6))
		storedSuccessor, err := repo.GetTurn(ctx, successor.ID)
		require.NoError(t, err)
		require.Nil(t, storedSuccessor.CompletedAt, "duplicate completion must not close a successor turn")
	})

	t.Run("form request turn closes once on synthetic idle", func(t *testing.T) {
		svc, _, repo := wakeSettlementService(t)
		ctx := context.Background()
		turn := seedFormTurn(t, svc, repo, "stream-wake", 8)

		svc.setSessionRunning(ctx, "task-1", "session-1")
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 9))
		closed, err := repo.GetTurn(ctx, turn.ID)
		require.NoError(t, err)
		require.NotNil(t, closed.CompletedAt, "a decline with idle must close the form-created turn")

		// A delayed duplicate of the settling terminal cannot close a successor
		// form turn created after a newer causal position.
		successor := seedFormTurn(t, svc, repo, "stream-wake", 10)
		svc.setSessionRunning(ctx, "task-1", "session-1")
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 9))
		storedSuccessor, err := repo.GetTurn(ctx, successor.ID)
		require.NoError(t, err)
		require.Nil(t, storedSuccessor.CompletedAt,
			"an older delayed terminal must not close a newer successor form turn")

		// The successor still closes once from a terminal after its own origin.
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 11))
		closedSuccessor, err := repo.GetTurn(ctx, successor.ID)
		require.NoError(t, err)
		require.NotNil(t, closedSuccessor.CompletedAt)
	})

	t.Run("form turn requires matching causal origin", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			origin      bool
			stream      string
			originSeq   uint64
			terminalSeq uint64
		}{
			{name: "untagged turn", origin: false, stream: "stream-wake", terminalSeq: 9},
			{name: "foreign stream", origin: true, stream: "old-unrelated-stream", originSeq: 8, terminalSeq: 9},
			{name: "same stream at origin", origin: true, stream: "stream-wake", originSeq: 8, terminalSeq: 8},
			{name: "same stream older", origin: true, stream: "stream-wake", originSeq: 8, terminalSeq: 7},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, _, repo := wakeSettlementService(t)
				ctx := context.Background()
				var turn *models.Turn
				if tc.origin {
					turn = seedFormTurn(t, svc, repo, "stream-wake", tc.originSeq)
				} else {
					turn = seedUntaggedFormTurn(t, svc, repo)
				}
				svc.setSessionRunning(ctx, "task-1", "session-1")
				svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", tc.stream, tc.terminalSeq))
				stored, err := repo.GetTurn(ctx, turn.ID)
				require.NoError(t, err)
				require.Nil(t, stored.CompletedAt, "non-qualifying terminal closed the form turn")
			})
		}
	})

	t.Run("cancellation expires only the matching persisted action", func(t *testing.T) {
		svc, creator, repo := wakeSettlementService(t)
		ctx := context.Background()
		var createdTurnID string
		creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, turnID string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
			createdTurnID = turnID
			return "permission-message-1", nil
		}
		statuses := map[string]models.PermissionStatus{
			"task-1/session-1/request-1/pending-1": models.PermissionStatusPending,
			"task-1/session-1/request-2/pending-1": models.PermissionStatusPending,
		}
		creator.permissionUpdateFn = func(_ context.Context, taskID, sessionID, requestID, pendingID string, status models.PermissionStatus) error {
			key := taskID + "/" + sessionID + "/" + requestID + "/" + pendingID
			if _, ok := statuses[key]; !ok {
				return errors.New("permission message not found")
			}
			statuses[key] = status
			return nil
		}
		svc.handlePermissionRequest(ctx, watcher.PermissionRequestData{
			TaskID: "task-1", TaskSessionID: "session-1",
			RequestID: "request-1", PendingID: "pending-1", Title: "read",
			DeliveryStreamID: "stream-wake", DeliverySequence: 5,
		})
		require.NotEmpty(t, createdTurnID)

		svc.handlePermissionCancelledEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task-1", SessionID: "session-1",
			Data: &lifecycle.AgentStreamEventData{Type: "permission_cancelled", RequestID: "request-1", PendingID: "pending-1"},
		})
		require.Equal(t, models.PermissionStatusExpired, statuses["task-1/session-1/request-1/pending-1"])
		require.Equal(t, models.PermissionStatusPending, statuses["task-1/session-1/request-2/pending-1"])

		// A delayed cancellation for the old request must not expire the reused
		// pending ID's newer action.
		cancelStarted := time.Now()
		svc.handlePermissionCancelledEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task-1", SessionID: "session-1",
			Data: &lifecycle.AgentStreamEventData{Type: "permission_cancelled", RequestID: "request-1", PendingID: "pending-1"},
		})
		require.Less(t, time.Since(cancelStarted), time.Second)
		require.Equal(t, models.PermissionStatusPending, statuses["task-1/session-1/request-2/pending-1"])

		// Expiry alone does not settle the persisted request turn.
		stored, err := repo.GetTurn(ctx, createdTurnID)
		require.NoError(t, err)
		require.Nil(t, stored.CompletedAt)

		// Idle settles it exactly once even though the session is already
		// waiting for input and no explicit RUNNING transition was published.
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 6))
		closed, err := repo.GetTurn(ctx, createdTurnID)
		require.NoError(t, err)
		require.NotNil(t, closed.CompletedAt)
		svc.handleAgentReady(ctx, wakeNativeAsyncCompletion("session-1", "stream-wake", 6))
		again, err := repo.GetTurn(ctx, createdTurnID)
		require.NoError(t, err)
		require.Equal(t, closed.CompletedAt, again.CompletedAt)
	})
}

func TestDeferredFollowUpPreservesRequestCreatedTurn(t *testing.T) {
	svc, creator, repo := wakeSettlementService(t)
	ctx := context.Background()
	var requestTurnID string
	creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, turnID string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
		requestTurnID = turnID
		return "permission-message-1", nil
	}
	svc.handlePermissionRequest(ctx, watcher.PermissionRequestData{
		TaskID: "task-1", TaskSessionID: "session-1",
		RequestID: "request-1", PendingID: "pending-1", Title: "read",
		DeliveryStreamID: "stream-wake", DeliverySequence: 5,
	})
	require.NotEmpty(t, requestTurnID)

	_, err := svc.handlePromptDispatchFailure(
		ctx, "task-1", "session-1", "queued follow-up", false, false, nil,
		promptClaimRollback{
			previousSessionState: models.TaskSessionStateWaitingForInput,
			turnID:               requestTurnID,
		},
		false, false, streams.ErrPromptAdmissionDeferred,
		false, "", "", "", false, nil, false, false,
	)
	require.ErrorIs(t, err, streams.ErrPromptAdmissionDeferred)
	stored, err := repo.GetTurn(ctx, requestTurnID)
	require.NoError(t, err)
	require.Nil(t, stored.CompletedAt, "a deferred follow-up must not settle the request-created turn")
	session, err := repo.GetTaskSession(ctx, "session-1")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

func TestExpiredWakePermissionIdleSettlesTurnAndDrainsQueuedSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-expire", "session-expire", models.TaskSessionStateWaitingForInput)
	mgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptDone:             make(chan struct{}),
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	svc.turnService = &repoTurnService{repo: repo}
	creator := &mockMessageCreator{}
	svc.messageCreator = creator
	svc.executor = withTestCapabilities(executor.NewExecutor(mgr, repo, testLogger(), executor.ExecutorConfig{}))
	seedExecutorRunning(t, repo, "session-expire", "task-expire", "exec-expire")

	var requestTurnID string
	creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, turnID string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
		requestTurnID = turnID
		return "permission-message-expire", nil
	}
	svc.handlePermissionRequest(ctx, watcher.PermissionRequestData{
		TaskID: "task-expire", TaskSessionID: "session-expire",
		RequestID: "request-expire", PendingID: "pending-expire", Title: "read",
		DeliveryStreamID: "stream-expire", DeliverySequence: 1,
	})
	require.NotEmpty(t, requestTurnID)
	session, err := repo.GetTaskSession(ctx, "session-expire")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)

	_, err = svc.messageQueue.QueueMessage(
		ctx, "session-expire", "task-expire", "queued successor", "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)

	svc.handlePermissionCancelledEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-expire", SessionID: "session-expire",
		Data: &lifecycle.AgentStreamEventData{Type: "permission_cancelled", RequestID: "request-expire", PendingID: "pending-expire"},
	})

	svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: "task-expire", SessionID: "session-expire", AgentExecutionID: "exec-expire",
		DeliveryStreamID: "stream-expire", DeliverySequence: 2,
		DeliveryOutcome:       string(models.DeliverySubmissionCompleted),
		NativeAsyncCompletion: true,
	})
	closed, err := repo.GetTurn(ctx, requestTurnID)
	require.NoError(t, err)
	require.NotNil(t, closed.CompletedAt, "idle recovery must settle the request-created turn")
	select {
	case <-mgr.promptDone:
	case <-time.After(2 * time.Second):
		t.Fatal("idle recovery did not dispatch the queued successor")
	}
	require.Eventually(t, func() bool {
		return svc.messageQueue.GetStatus(ctx, "session-expire").Count == 0
	}, 2*time.Second, 10*time.Millisecond)
}

func TestWakeFailedOriginFormRecoveryDrainsQueuedSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-recover", "session-recover", models.TaskSessionStateWaitingForInput)
	mgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptDone:             make(chan struct{}),
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(mgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}
	seedExecutorRunning(t, repo, "session-recover", "task-recover", "exec-recover")
	_, err := svc.messageQueue.QueueMessage(
		ctx, "session-recover", "task-recover", "queued successor", "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)

	// The wake form failed its delivery-origin fence, so no clarification
	// message or unowned turn exists. The provider still sends one idle boundary
	// with no output; it must release the queued successor.
	svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: "task-recover", SessionID: "session-recover", AgentExecutionID: "exec-recover",
		DeliveryStreamID: "stream-recover", DeliverySequence: 2,
		DeliveryOutcome:       string(models.DeliverySubmissionCompleted),
		NativeAsyncCompletion: true,
	})
	select {
	case <-mgr.promptDone:
	case <-time.After(2 * time.Second):
		t.Fatal("idle recovery did not dispatch the queued successor")
	}
	require.Eventually(t, func() bool {
		return svc.messageQueue.GetStatus(ctx, "session-recover").Count == 0
	}, 2*time.Second, 10*time.Millisecond)
}

func TestWakeFailedOriginFormDoesNotAdvanceWorkflowOnIdle(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-recover-no-queue", "session-recover-no-queue", "step-recover")
	require.NoError(t, repo.UpdateTaskSessionState(
		ctx, "session-recover-no-queue", models.TaskSessionStateWaitingForInput, "",
	))
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-recover"] = &wfmodels.WorkflowStep{
		ID: "step-recover", WorkflowID: "wf1", Name: "Work",
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
			Type: wfmodels.OnTurnCompleteMoveToNext,
		}}},
	}
	stepGetter.steps["next"] = &wfmodels.WorkflowStep{ID: "next", WorkflowID: "wf1", Name: "Next"}
	svc := createTestServiceWithScheduler(repo, stepGetter, newMockTaskRepo(), &mockAgentManager{repoForExecutionLookup: repo})
	svc.turnService = &repoTurnService{repo: repo}
	svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: "task-recover-no-queue", SessionID: "session-recover-no-queue",
		DeliveryStreamID: "stream-recover", DeliverySequence: 2,
		DeliveryOutcome:       string(models.DeliverySubmissionCompleted),
		NativeAsyncCompletion: true,
	})
	task, err := repo.GetTask(ctx, "task-recover-no-queue")
	require.NoError(t, err)
	require.Equal(t, "step-recover", task.WorkflowStepID,
		"idle recovery without a turn must not advance workflow")
}

func seedFormTurn(
	t *testing.T,
	svc *Service,
	repo *sqliterepo.Repository,
	streamID string,
	sequence uint64,
) *models.Turn {
	t.Helper()
	turn := seedUntaggedFormTurn(t, svc, repo)
	updated, _, err := repo.PatchTurnMetadata(context.Background(), "session-1", turn.ID, map[string]interface{}{
		models.TurnMetaKeyDeliveryStreamIDAtStart: streamID,
		models.TurnMetaKeyDeliverySequenceAtStart: strconv.FormatUint(sequence, 10),
	})
	require.NoError(t, err)
	require.True(t, updated)
	return turn
}

func seedUntaggedFormTurn(t *testing.T, svc *Service, repo *sqliterepo.Repository) *models.Turn {
	t.Helper()
	ctx := context.Background()
	turn, err := svc.turnService.StartTurn(ctx, "session-1")
	require.NoError(t, err)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "clarification-message-" + turn.ID, TaskID: "task-1", TaskSessionID: "session-1",
		TurnID: turn.ID, AuthorType: "agent", Type: models.MessageTypeClarificationRequest,
		Content: "Continue?", Metadata: map[string]interface{}{"pending_id": "pending-form", "status": "answered"},
	}))
	return turn
}

type patchFailTurnService struct {
	TurnService
	failures int
	calls    int
}

func (s *patchFailTurnService) PatchTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
) error {
	s.calls++
	if s.calls <= s.failures {
		return errors.New("turn metadata unavailable")
	}
	return s.TurnService.PatchTurnMetadata(ctx, sessionID, turnID, updates)
}

func TestPermissionRequestTurnOriginStampRetriesAfterTransientFailure(t *testing.T) {
	svc, creator, repo := wakeSettlementService(t)
	turns := &patchFailTurnService{TurnService: &repoTurnService{repo: repo}, failures: 1}
	svc.turnService = turns
	var createdTurnID string
	creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, turnID string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
		createdTurnID = turnID
		return "permission-message-1", nil
	}

	svc.handlePermissionRequest(context.Background(), watcher.PermissionRequestData{
		TaskID: "task-1", TaskSessionID: "session-1",
		RequestID: "request-1", PendingID: "pending-1", Title: "read",
		DeliveryStreamID: "stream-wake", DeliverySequence: 5,
	})

	require.NotEmpty(t, createdTurnID)
	require.Equal(t, 2, turns.calls, "the origin stamp must be retried once before accepting the turn")
	turn, err := repo.GetTurn(context.Background(), createdTurnID)
	require.NoError(t, err)
	require.Equal(t, "stream-wake", models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]))
	require.Equal(t, "5", models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]))
}

func TestPermissionRequestTurnOriginStampFailureClosesCreatedTurn(t *testing.T) {
	svc, creator, repo := wakeSettlementService(t)
	turns := &patchFailTurnService{TurnService: &repoTurnService{repo: repo}, failures: 100}
	svc.turnService = turns
	created := false
	creator.permissionMessageCreateFn = func(context.Context, string, string, string, string, string, string, string, []map[string]interface{}, string, map[string]interface{}, models.PermissionRequestMessageOptions) (string, error) {
		created = true
		return "permission-message-1", nil
	}

	svc.handlePermissionRequest(context.Background(), watcher.PermissionRequestData{
		TaskID: "task-1", TaskSessionID: "session-1",
		RequestID: "request-1", PendingID: "pending-1", Title: "read",
		DeliveryStreamID: "stream-wake", DeliverySequence: 5,
	})

	require.False(t, created, "a turn without persisted origin must not accept the permission message")
	require.Equal(t, 2, turns.calls)
	turnsList, err := repo.ListTurnsBySession(context.Background(), "session-1")
	require.NoError(t, err)
	require.Len(t, turnsList, 1)
	require.NotNil(t, turnsList[0].CompletedAt, "the unstamped turn must be compensated before returning")
	active, err := svc.peekActiveTurnID(context.Background(), "session-1")
	require.NoError(t, err)
	require.Empty(t, active)
}
