package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowJourney(t *testing.T) {
	t.Run("journey-1/routed_review_revision_and_wait_interruption", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		require.Equal(t, "step-review", candidate.DestinationStepID)
		require.Equal(t, "session-review", candidate.ReviewerSessionID)

		// Reviewer finding -> owner revised proof -> stale verdict refusal -> approval.
		correction, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)
		evidence, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			fixture.current.ID, &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindEvidence,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: candidate.EvidenceVersion + 1,
			})
		require.NoError(t, err)
		approved, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion:   evidence.EvidenceVersion,
				Disposition:       models.WorkflowReviewDispositionPass,
				RelatedFindingIDs: []string{correction.FindingID},
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-review", task.WorkflowStepID, "a verdict never moves the task")

		// A wait correction produces exactly one delivery and no orphan wake.
		waitFixture, wait, service, update := workflowWaitEventFixture(t)
		service.installWorkflowWaitInputObserver(service.messageQueue)
		identity := messagequeue.QueueSessionIdentity{
			TaskID: wait.TaskID, SessionID: wait.SessionID, SessionIncarnationID: wait.SessionIncarnationID,
		}
		_, _, err = service.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueID(
			ctx, identity, "journey-correction", "please revise", "", "user", false, nil,
			map[string]interface{}{"sender_task_id": wait.TaskID}, nil,
		)
		require.NoError(t, err)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		stored, err := waitFixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
	})

	t.Run("journey-1/postgres_multi_connection_review_candidate_replay", func(t *testing.T) {
		runWorkflowJourneyPostgres(t)
	})
}
