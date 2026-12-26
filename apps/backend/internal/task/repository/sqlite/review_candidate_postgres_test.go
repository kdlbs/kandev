package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresWorkflowReviewCandidateTwoConnectionsAndRestart(t *testing.T) {
	repo := newStepCompletionOutcomePostgresRepo(t)
	ctx := context.Background()
	seedTurnStepStampSession(t, repo, "task-review-pg", "step-review", "session-implementer")
	candidate, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: "task-review-pg", WorkspaceID: "ws-turn-stamp", WorkflowID: "wf-turn-stamp",
		SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
		LineageID: "lineage-pg", SourceSignalID: "signal-pg",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-a",
	})
	require.NoError(t, err)
	require.True(t, inserted)

	secondDB := openSecondPostgresConnection(t, testutil.PostgresDSNFromEnv(t), repo.DBX())
	secondRepo, err := NewWithDB(secondDB, secondDB, nil)
	require.NoError(t, err)

	correction, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindCorrection,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.NoError(t, err)
	loaded, err := secondRepo.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowReviewStateChangesRequested, loaded.ReviewState)

	_, err = secondRepo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition:       models.WorkflowReviewDispositionPass,
			RelatedFindingIDs: []string{correction.FindingID},
		})
	require.NoError(t, err)

	// Simulate restart: a fresh repository over the same database reads the
	// committed state and can replay schema initialization idempotently.
	require.NoError(t, repo.initWorkflowCompletionSchema())
	restarted, err := NewWithDB(repo.DBX(), repo.DBX(), nil)
	require.NoError(t, err)
	stored, err := restarted.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowReviewStateApproved, stored.ReviewState)
	require.Equal(t, int64(1), stored.Generation)
}
