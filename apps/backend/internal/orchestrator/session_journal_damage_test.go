package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const (
	damagedTaskID    = "task-damaged"
	damagedSessionID = "session-damaged"
	damagedNativeID  = "native-damaged"
)

type damagedJournalFixture struct {
	repo          *sqliterepo.Repository
	service       *Service
	messages      *mockMessageCreator
	incarnationID string
	launches      []executor.LaunchAgentRequest
}

func newDamagedJournalFixture(t *testing.T) *damagedJournalFixture {
	t.Helper()
	ctx := context.Background()
	f := &damagedJournalFixture{repo: setupTestRepo(t), messages: &mockMessageCreator{}}
	taskRepo := newMockTaskRepo()
	manager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			f.launches = append(f.launches, *req)
			if req.DeliveryJournalSetAsideID == "" {
				return nil, fmt.Errorf("create instance: %w", agentruntime.ErrDeliveryJournalDamaged)
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-damaged", Status: v1.AgentStatusStarting}, nil
		},
	}
	f.service = createTestServiceWithAgent(f.repo, newMockStepGetter(), taskRepo, manager)
	f.service.executor = withTestCapabilities(executor.NewExecutor(manager, f.repo, testLogger(), executor.ExecutorConfig{}))
	f.service.messageCreator = f.messages
	seedRetryableResumeSession(t, f.repo, damagedTaskID, damagedSessionID, damagedNativeID)
	taskRepo.tasks[damagedTaskID] = &v1.Task{ID: damagedTaskID, WorkspaceID: "ws1", WorkflowID: "wf1", State: v1.TaskStateReview}
	session, err := f.repo.GetTaskSession(ctx, damagedSessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	f.incarnationID = session.QueueIncarnationID
	if f.incarnationID == "" {
		f.incarnationID = session.ID
	}
	f.commitGeneration(t, 1)
	return f
}

func (f *damagedJournalFixture) commitGeneration(t *testing.T, generation int64) {
	t.Helper()
	require.NoError(t, f.repo.CreateHarnessSessionGeneration(context.Background(), &models.HarnessSessionGeneration{
		SessionID: damagedSessionID, IncarnationID: f.incarnationID, Generation: generation,
		NativeSessionID: damagedNativeID, CreationReason: "test",
	}))
}

func TestUnreadableJournalNeverAutomatic(t *testing.T) {
	f := newDamagedJournalFixture(t)

	_, err := f.service.RecoverSession(context.Background(), damagedTaskID, damagedSessionID, recoveryActionResume)

	require.Error(t, err)
	require.NotEmpty(t, f.launches)
	for _, launch := range f.launches {
		require.Empty(t, launch.DeliveryJournalSetAsideID)
	}
}

func TestUnreadableJournalResumeIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newDamagedJournalFixture(t)
	require.NoError(t, f.service.recordJournalDamage(ctx, damagedSessionID))
	first, err := f.service.damagedJournalReplacement(ctx, damagedSessionID)
	require.NoError(t, err)
	second, err := f.service.damagedJournalReplacement(ctx, damagedSessionID)
	require.NoError(t, err)
	require.Equal(t, first, second, "a repeated Resume finds the same preserved copy")
	require.Equal(t, damagedNativeID, first.nativeID)

	_, err = f.repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: "prompt:message-damaged", SessionID: damagedSessionID, IncarnationID: f.incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, PayloadHash: "hash",
		Payload: []byte("prompt"), State: models.DeliverySubmissionPrepared, CreatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	var marked []string
	f.messages.userMessageStatusFn = func(messageID, _, status string) (bool, error) {
		marked = append(marked, messageID+"="+status)
		return true, nil
	}
	f.commitGeneration(t, 2)

	require.NoError(t, f.service.finishDamagedJournalRecovery(ctx, damagedSessionID))
	require.NoError(t, f.service.finishDamagedJournalRecovery(ctx, damagedSessionID))

	submission, err := f.repo.GetAgentDeliverySubmission(ctx, "prompt:message-damaged")
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, submission.State)
	require.Equal(t, []string{"message-damaged=" + models.MessageDeliveryStatusInterrupted}, marked)
	require.Equal(t, 1, f.messages.sessionMessageAttempts)
	session, err := f.repo.GetTaskSession(ctx, damagedSessionID)
	require.NoError(t, err)
	require.NotContains(t, session.Metadata, models.SessionMetaKeyDeliveryJournalDamage)
}

// A settlement that fails part way is reported and finishes the earlier
// generation's message on the next attempt.
func TestUnreadableJournalSettlementRetriesMessageStatus(t *testing.T) {
	ctx := context.Background()
	f := newDamagedJournalFixture(t)
	f.commitGeneration(t, 2)
	require.NoError(t, f.service.recordJournalDamage(ctx, damagedSessionID))
	_, err := f.repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: "prompt:message-earlier", SessionID: damagedSessionID, IncarnationID: f.incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, PayloadHash: "hash",
		Payload: []byte("prompt"), State: models.DeliverySubmissionPrepared, CreatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	f.commitGeneration(t, 3)
	var marked []string
	failure := errors.New("database is busy")
	f.messages.userMessageStatusFn = func(messageID, _, _ string) (bool, error) {
		if failure != nil {
			return false, failure
		}
		marked = append(marked, messageID)
		return true, nil
	}

	require.ErrorIs(t, f.service.finishDamagedJournalRecovery(ctx, damagedSessionID), failure)
	failure = nil
	require.NoError(t, f.service.finishDamagedJournalRecovery(ctx, damagedSessionID))

	require.Equal(t, []string{"message-earlier"}, marked)
}
