package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.5
func TestRestartRecoveryRecreateDoesNotAddCompanionFence(t *testing.T) {
	ctx := context.Background()
	service, repo, _, session, _ := newSilentRestoreEligibilityFixture(t, "native", "companion-fence")
	initial, err := repo.GetOpenSessionRecoveryBlock(ctx, session.ID, session.QueueIncarnationID, 1)
	require.NoError(t, err)
	changed, err := repo.ResolveSessionRecoveryBlock(ctx, initial.ID, "resume", time.Now().UTC())
	require.NoError(t, err)
	require.True(t, changed)
	currentGeneration := &models.HarnessSessionGeneration{
		SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
		Generation: 2, PredecessorGeneration: 1, NativeSessionID: "native",
		CreationReason: models.SilentRestoreAction,
	}
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, currentGeneration))
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: "current-submission", SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
		HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: "current-hash",
		Payload: []byte("current prompt"), State: models.DeliverySubmissionInterruptedUnknown,
	})
	require.NoError(t, err)
	currentBlock := &models.SessionRecoveryBlock{
		ID: "current-bound-block", SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
		ExpectedGeneration: 2, Reason: unknownPromptOutcome, State: models.RecoveryBlockOpen,
		ConsumerReference: agentDeliveryConsumer, DeliverySubmissionID: "current-submission",
		DeliveryStreamID: "current-stream",
	}
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, currentBlock))
	storedSession, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	historical, exists := models.LoadAgentDeliveryRecovery(storedSession.Metadata)
	require.True(t, exists)
	current, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, session.QueueIncarnationID)
	require.NoError(t, err)
	got, created, err := service.recreateRestartRecoveryBlock(ctx, storedSession, current, historical, true)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, currentBlock.ID, got.ID)
	require.False(t, created)
	blocks, err := repo.ListOpenSessionRecoveryBlocks(ctx, session.ID, session.QueueIncarnationID, 2)
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	require.Equal(t, currentBlock.ID, blocks[0].ID)
}

func TestRestartMissingOwnerSkipsRunningAgent(t *testing.T) {
	ctx := context.Background()
	service, repo, manager, session, _ := newSilentRestoreEligibilityFixture(t, "native", "running-owner")
	generation, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, session.QueueIncarnationID)
	require.NoError(t, err)
	root := t.TempDir()
	store, err := journal.Open(journal.Config{Path: journal.CheckStorage(root, session.ID).Path})
	require.NoError(t, err)
	_, err = store.PutSubmission(ctx, journal.Submission{
		ID: "dispatching-prompt", SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
		HarnessGeneration: 1, StreamID: "dispatching-stream", Hash: "dispatching-hash",
		Payload: []byte("running instruction"), State: journal.SubmissionInterruptedUnknown,
	})
	require.NoError(t, err)
	require.NoError(t, store.Close())
	inspector := &retainedJournalRecoveryManager{mockAgentManager: manager, root: root, terminated: true}
	service.agentManager = inspector

	manager.isAgentRunning = true
	require.False(t, service.restartMissingOwnerProvenDead(ctx, session, generation))
	require.Zero(t, inspector.inspectCalls, "a running agent needs no owner evidence")

	manager.isAgentRunning = false
	require.True(t, service.restartMissingOwnerProvenDead(ctx, session, generation))
	require.Equal(t, 1, inspector.inspectCalls)
}

func TestSettledRestartSnapshotDoesNotHideMissingCanonicalSubmission(t *testing.T) {
	ctx := context.Background()
	service, repo, manager, session, _ := newSilentRestoreEligibilityFixture(t, "native", "missing-after-settlement")
	session, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	recovery, exists := models.LoadAgentDeliveryRecovery(session.Metadata)
	require.True(t, exists)
	recovery.Phase = models.AgentDeliveryRecoverySettled
	require.NoError(t, repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyAgentDeliveryRecovery, recovery))

	root := t.TempDir()
	store, err := journal.Open(journal.Config{Path: journal.CheckStorage(root, session.ID).Path})
	require.NoError(t, err)
	_, err = store.PutSubmission(ctx, journal.Submission{
		ID: "newer-journal-only-submission", SessionID: session.ID,
		IncarnationID: session.QueueIncarnationID, HarnessGeneration: 1,
		StreamID: "newer-journal-only-stream", Hash: "newer-journal-only-hash",
		Payload: []byte("interrupted instruction"), State: journal.SubmissionInterruptedUnknown,
	})
	require.NoError(t, err)
	require.NoError(t, store.Close())
	service.agentManager = &retainedJournalRecoveryManager{mockAgentManager: manager, root: root, terminated: true}
	current, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	generation, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, session.QueueIncarnationID)
	require.NoError(t, err)
	evidence, err := service.agentManager.(deliveryRecordEvidenceClient).InspectDeliveryRecordEvidence(ctx, agentruntime.DeliveryRecordEvidenceRequest{
		TaskID: current.TaskID, SessionID: current.ID, IncarnationID: current.QueueIncarnationID,
		HarnessGeneration: uint64(generation.Generation),
	})
	require.NoError(t, err)
	require.NotNil(t, evidence)
	require.NotEmpty(t, evidence.Descriptor.Submissions)
	require.True(t, service.hasNewRestartJournalSubmission(ctx, current, generation, recovery.SubmissionID))
	require.True(t, service.hasMissingCanonicalNewRestartJournalSubmission(ctx, current, generation, recovery.SubmissionID))

	_, exists, err = service.currentRestartRecoverySnapshot(ctx, current, generation)

	require.NoError(t, err)
	require.False(t, exists, "the settled history must not hide a journal prompt without its SQL row")
}

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.11
func TestRestartPresentationDefersLoadedProofWithoutExecution(t *testing.T) {
	ctx := context.Background()
	service, manager, block, submission, _, _ := nativeResumeFixture(t, "unknown_prompt_outcome", false, false)
	repo := service.repo.(*sqliterepo.Repository)
	require.NoError(t, repo.UpdateTaskSessionState(ctx, submission.SessionID, models.TaskSessionStateWaitingForInput, ""))

	var reconcileCalls int
	service.agentManager = &loadedNativeProofTestManager{&nativeProofTestManager{
		nativeResumeTestManager: manager,
		proof: func(context.Context, string) (*models.NativeResumeDeliveryEvidence, error) {
			reconcileCalls++
			return nil, errors.New("durable adoption evidence unavailable")
		},
	}}
	session, err := repo.GetTaskSession(ctx, submission.SessionID)
	require.NoError(t, err)

	_, err = service.repairRestartRecoveryPresentation(ctx, session)
	require.NoError(t, err)
	require.Zero(t, reconcileCalls, "restart recovery must not require a loaded runtime")
	open, err := repo.GetSessionRecoveryBlock(ctx, block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockOpen, open.State)
}

func TestRestartRecoveryRecreateReusesCurrentFenceControl(t *testing.T) {
	ctx := context.Background()
	service, repo, _, session, _ := newSilentRestoreEligibilityFixture(t, "native", "existing-fence-control")
	block, err := repo.GetOpenSessionRecoveryBlock(ctx, session.ID, session.QueueIncarnationID, 1)
	require.NoError(t, err)
	storedSession, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	recovery, exists := models.LoadAgentDeliveryRecovery(storedSession.Metadata)
	require.True(t, exists)
	generation, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, session.QueueIncarnationID)
	require.NoError(t, err)
	got, created, err := service.recreateRestartRecoveryBlock(ctx, storedSession, generation, recovery, true)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, block.ID, got.ID)
	require.False(t, created)
	blocks, err := repo.ListOpenSessionRecoveryBlocks(ctx, session.ID, session.QueueIncarnationID, 1)
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	require.Equal(t, block.ID, blocks[0].ID)
}

func TestRestartRecoveryRecreatesMissingPresentationFence(t *testing.T) {
	ctx := context.Background()
	service, repo, _, session, _ := newSilentRestoreEligibilityFixture(t, "native", "missing-fence")
	block, err := repo.GetOpenSessionRecoveryBlock(ctx, session.ID, session.QueueIncarnationID, 1)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `DELETE FROM session_recovery_blocks WHERE id = ?`, block.ID)
	require.NoError(t, err)
	inputs, err := service.loadSilentRestoreInputs(ctx, models.SilentRestoreCandidate{
		TaskID: session.TaskID, SessionID: session.ID, WorkspaceID: "ws1"})
	require.NoError(t, err)
	require.NotNil(t, inputs, "an exact complete snapshot must repair its missing fence without browser interaction")
	require.Equal(t, inputs.recovery.SubmissionID, inputs.block.DeliverySubmissionID)
	require.Equal(t, inputs.recovery.StreamID, inputs.block.DeliveryStreamID)
	require.Empty(t, service.agentManager.(*mockAgentManager).capturedPromptCalls)
}

func TestRestartInventoryPreservesLiveAndUnknownPromptOwners(t *testing.T) {
	for _, condition := range []string{"live", "unknown"} {
		t.Run(condition, func(t *testing.T) {
			ctx := context.Background()
			service, repo, base, session, _ := newSilentRestoreEligibilityFixture(t, "native", "live-inventory")
			_, err := repo.DB().ExecContext(ctx, `UPDATE task_sessions SET metadata = '{}', state = 'RUNNING' WHERE id = ?`, session.ID)
			require.NoError(t, err)
			_, err = repo.DB().ExecContext(ctx, `DELETE FROM session_recovery_blocks WHERE session_id = ?`, session.ID)
			require.NoError(t, err)
			_, err = repo.DB().ExecContext(ctx, `UPDATE agent_delivery_submissions SET state = 'dispatching' WHERE session_id = ?`, session.ID)
			require.NoError(t, err)
			root := t.TempDir()
			store, err := journal.Open(journal.Config{Path: journal.CheckStorage(root, session.ID).Path})
			require.NoError(t, err)
			_, err = store.PutSubmission(ctx, journal.Submission{ID: "live-inventory-submission", SessionID: session.ID,
				IncarnationID: session.QueueIncarnationID, HarnessGeneration: 1, StreamID: "live-inventory-stream", Hash: "hash", State: journal.SubmissionDispatching})
			require.NoError(t, err)
			require.NoError(t, store.Close())
			manager := &retainedJournalRecoveryManager{mockAgentManager: base, root: root}
			service.agentManager = manager
			if condition == "live" {
				service.agentManager = &terminatedRestartJournalManager{manager}
			}
			inputs, err := service.loadSilentRestoreInputs(ctx, models.SilentRestoreCandidate{TaskID: session.TaskID, SessionID: session.ID, WorkspaceID: "ws1"})
			require.NoError(t, err)
			require.Nil(t, inputs)
			blocks, err := repo.ListOpenSessionRecoveryBlocks(ctx, session.ID, session.QueueIncarnationID, 1)
			require.NoError(t, err)
			require.Empty(t, blocks, "scanning a normal live prompt must not create a recovery admission fence")
			sql, err := repo.GetAgentDeliverySubmission(ctx, "live-inventory-submission")
			require.NoError(t, err)
			require.Equal(t, models.DeliverySubmissionDispatching, sql.State)
		})
	}
}
