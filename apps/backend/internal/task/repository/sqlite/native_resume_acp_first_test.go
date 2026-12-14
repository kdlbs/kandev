package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestACPFirstNativeSettlementResolvesIncompleteDeliveryRecords(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	fixture := newSilentRestoreFixture(t, repo, "acp-first", models.TaskSessionStateFailed)
	_, err := repo.DB().ExecContext(ctx, `UPDATE agent_delivery_submissions SET state = ? WHERE id = ?`,
		models.DeliverySubmissionDispatching, fixture.recovery.SubmissionID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE task_sessions SET metadata = '{}' WHERE id = ?`, fixture.session.ID)
	require.NoError(t, err)
	otherBlock := &models.SessionRecoveryBlock{ID: "workspace-block", SessionID: fixture.session.ID,
		IncarnationID: fixture.session.QueueIncarnationID, ExpectedGeneration: fixture.generation.Generation,
		Reason: "workspace_incompatible", State: models.RecoveryBlockOpen, ConsumerReference: "workspace"}
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, otherBlock))

	proof := &models.NativeResumeDeliveryEvidence{
		SessionID: fixture.session.ID, IncarnationID: fixture.session.QueueIncarnationID,
		HarnessGeneration: fixture.generation.Generation, ExecutionID: fixture.recovery.AgentExecutionID,
		NativeSessionID: fixture.generation.NativeSessionID, StreamID: fixture.block.DeliveryStreamID,
		ACPFirst: true,
	}
	verified, err := repo.VerifyResolvedSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof)
	require.NoError(t, err)
	require.False(t, verified, "verification must not replace the settlement")
	changed, err := repo.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, changed)
	verified, err = repo.VerifyResolvedSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof)
	require.NoError(t, err)
	require.True(t, verified, "concurrent verification must tolerate an unrelated non-delivery block")

	block, err := repo.GetSessionRecoveryBlock(ctx, fixture.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockResolved, block.State)
	require.Equal(t, "resume", block.AuthorizedAction)
	preserved, err := repo.GetSessionRecoveryBlock(ctx, otherBlock.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockOpen, preserved.State, "non-delivery blocks stay open")

	submission, err := repo.GetAgentDeliverySubmission(ctx, fixture.recovery.SubmissionID)
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, submission.State)
	require.Equal(t, "payload-hash-acp-first", submission.PayloadHash)
	require.Equal(t, []byte("old immutable prompt"), submission.Payload)

	session, err := repo.GetTaskSession(ctx, fixture.session.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	recovery, exists := models.LoadAgentDeliveryRecovery(session.Metadata)
	require.True(t, exists)
	require.Equal(t, models.AgentDeliveryRecoveryRestored, recovery.Phase)
	require.Equal(t, fixture.recovery.SubmissionID, recovery.SubmissionID)
	_, noticePending := session.Metadata[models.SessionMetaKeyRecoveryNoticePending]
	require.True(t, noticePending)

	changed, err = repo.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof, time.Now().UTC())
	require.NoError(t, err)
	require.False(t, changed, "repeated settlement must not emit another notice")
}

func TestACPFirstNativeSettlementRefusesLiveGeneration(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	fixture := newSilentRestoreFixture(t, repo, "acp-first-live", models.TaskSessionStateWaitingForInput)
	proof := &models.NativeResumeDeliveryEvidence{
		SessionID: fixture.session.ID, IncarnationID: fixture.session.QueueIncarnationID,
		HarnessGeneration: fixture.generation.Generation, ExecutionID: "different-execution",
		NativeSessionID: fixture.generation.NativeSessionID, StreamID: fixture.block.DeliveryStreamID,
		ACPFirst: true,
	}
	changed, err := repo.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof, time.Now().UTC())
	require.NoError(t, err)
	require.False(t, changed)
	block, err := repo.GetSessionRecoveryBlock(ctx, fixture.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockOpen, block.State)
}

func TestACPFirstSilentRestoreCommitsWithoutCanonicalSubmission(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	fixture := newSilentRestoreFixture(t, repo, "acp-first-commit", models.TaskSessionStateFailed)
	attemptID, commit := prepareSilentRestoreCandidate(t, repo, fixture, "candidate-acp-first")
	_, err := repo.DB().ExecContext(ctx, `DELETE FROM agent_delivery_submissions WHERE id = ?`, fixture.recovery.SubmissionID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE task_sessions SET metadata = '{}' WHERE id = ?`, fixture.session.ID)
	require.NoError(t, err)

	changed, err := repo.CommitSilentRestore(ctx, commit)
	require.NoError(t, err)
	require.True(t, changed)

	session, err := repo.GetTaskSession(ctx, fixture.session.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	recovery, exists := models.LoadAgentDeliveryRecovery(session.Metadata)
	require.True(t, exists)
	require.Equal(t, models.AgentDeliveryRecoveryRestored, recovery.Phase)
	require.Equal(t, fixture.recovery.Revision+1, recovery.Revision)
	_, noticePending := session.Metadata[models.SessionMetaKeyRecoveryNoticePending]
	require.True(t, noticePending)
	block, err := repo.GetSessionRecoveryBlock(ctx, fixture.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockResolved, block.State)
	attempt, err := repo.GetRestoreAttempt(ctx, attemptID)
	require.NoError(t, err)
	require.Equal(t, models.SilentRestoreOutcomeRestored, attempt.Outcome)
}

func TestNativeResumeStrictSettlementWithoutRecoveryMetadata(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	fixture := newSilentRestoreFixture(t, repo, "strict-generic", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().ExecContext(ctx, `UPDATE task_sessions SET metadata = '{}' WHERE id = ?`, fixture.session.ID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE session_recovery_blocks SET reason = 'unresolved_durable_work', delivery_submission_id = '', delivery_stream_id = '' WHERE id = ?`, fixture.block.ID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE agent_delivery_submissions SET state = 'interrupted_unknown' WHERE id = ?`, fixture.recovery.SubmissionID)
	require.NoError(t, err)
	proof := &models.NativeResumeDeliveryEvidence{
		SessionID: fixture.session.ID, IncarnationID: fixture.session.QueueIncarnationID,
		HarnessGeneration: fixture.generation.Generation, ExecutionID: fixture.recovery.AgentExecutionID,
		NativeSessionID: fixture.generation.NativeSessionID, StreamID: fixture.block.DeliveryStreamID,
		Submissions: []models.NativeResumeSubmissionEvidence{{
			ID: fixture.recovery.SubmissionID, HarnessGeneration: fixture.generation.Generation,
			PayloadHash: "payload-hash-strict-generic", StreamID: fixture.block.DeliveryStreamID,
			State: models.DeliverySubmissionInterruptedUnknown,
		}},
	}
	changed, err := repo.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, changed)
}

func TestACPFirstNativeSettlementUsesFenceIdentityWhenNoSubmissionRemains(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	fixture := newSilentRestoreFixture(t, repo, "acp-first-fence", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().ExecContext(ctx, `DELETE FROM agent_delivery_submissions WHERE id = ?`, fixture.recovery.SubmissionID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE session_recovery_blocks SET delivery_submission_id = '', delivery_stream_id = '' WHERE id = ?`, fixture.block.ID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE task_sessions SET metadata = '{}' WHERE id = ?`, fixture.session.ID)
	require.NoError(t, err)
	proof := &models.NativeResumeDeliveryEvidence{
		SessionID: fixture.session.ID, IncarnationID: fixture.session.QueueIncarnationID,
		HarnessGeneration: fixture.generation.Generation, ExecutionID: fixture.recovery.AgentExecutionID,
		NativeSessionID: fixture.generation.NativeSessionID, StreamID: fixture.block.DeliveryStreamID,
		ACPFirst: true,
	}
	changed, err := repo.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, fixture.block.ID, proof, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, changed)
	session, err := repo.GetTaskSession(ctx, fixture.session.ID)
	require.NoError(t, err)
	recovery, exists := models.LoadAgentDeliveryRecovery(session.Metadata)
	require.True(t, exists)
	require.Equal(t, fixture.block.ID, recovery.SubmissionID)
	require.Equal(t, models.AgentDeliveryRecoveryRestored, recovery.Phase)
}
