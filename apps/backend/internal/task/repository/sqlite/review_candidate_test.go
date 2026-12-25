package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func seedReviewCandidate(t *testing.T, repo *Repository, candidateRef, line string) *models.WorkflowReviewCandidate {
	t.Helper()
	candidate, inserted, err := repo.CreateWorkflowReviewCandidate(context.Background(), &models.WorkflowReviewCandidate{
		CandidateRef: candidateRef, TaskID: "task-review", WorkspaceID: "ws-turn-stamp",
		WorkflowID: "wf-turn-stamp", SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
		LineageID: line, SourceSignalID: "signal-" + candidateRef, ReviewState: models.WorkflowReviewStateRequested,
		InputDigest: "digest-a",
	})
	require.NoError(t, err)
	require.True(t, inserted)
	return candidate
}

func TestWorkflowReviewCandidateStore(t *testing.T) {
	ctx := context.Background()
	repo := newTurnStepStampTestRepo(t)
	seedTurnStepStampSession(t, repo, "task-review", "step-review", "session-implementer")
	candidate := seedReviewCandidate(t, repo, "", "lineage-1")

	replayed, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		CandidateRef: "second-ref", TaskID: "task-review", WorkspaceID: "ws-turn-stamp",
		WorkflowID: "wf-turn-stamp", SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
		LineageID: "lineage-1", SourceSignalID: candidate.SourceSignalID,
	})
	require.NoError(t, err)
	require.False(t, inserted)
	require.Equal(t, candidate.CandidateRef, replayed.CandidateRef)

	// Only the assigned reviewer can create findings or verdicts.
	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-implementer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindCorrection,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.ErrorIs(t, err, models.ErrWorkflowReviewForbidden)

	correction, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindCorrection,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.NoError(t, err)
	require.NotEmpty(t, correction.FindingID)
	require.Equal(t, models.WorkflowReviewStateChangesRequested, correction.ReviewState)
	require.Equal(t, []string{correction.FindingID}, correction.OpenFindingIDs)

	// Owner evidence advances the version and retires dispositions for old evidence.
	evidence, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-implementer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindEvidence,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef, EvidenceVersion: 2,
		})
	require.NoError(t, err)
	require.Equal(t, int64(2), evidence.EvidenceVersion)
	require.Equal(t, models.WorkflowReviewStateRequested, evidence.ReviewState)

	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			EvidenceVersion: 1, Disposition: models.WorkflowReviewDispositionPass,
		})
	require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

	// A pass cannot close while findings are unresolved.
	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			EvidenceVersion: 2, Disposition: models.WorkflowReviewDispositionPass,
		})
	require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

	approved, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			EvidenceVersion: 2, Disposition: models.WorkflowReviewDispositionPass,
			RelatedFindingIDs: []string{correction.FindingID},
		})
	require.NoError(t, err)
	require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
	require.Empty(t, approved.OpenFindingIDs)

	// Renewal keeps the lineage open findings and makes the old request stale.
	changed, err := repo.MarkWorkflowReviewCandidateStale(ctx, candidate.CandidateRef)
	require.NoError(t, err)
	require.True(t, changed)
	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition: models.WorkflowReviewDispositionBlocked,
		})
	require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

	renewal, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: "task-review", WorkspaceID: "ws-turn-stamp", WorkflowID: "wf-turn-stamp",
		SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
		LineageID: candidate.LineageID, Generation: 2, SourceSignalID: "signal-renewal",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-b",
	})
	require.NoError(t, err)
	require.True(t, inserted)
	require.NotEqual(t, candidate.RequestID, renewal.RequestID)
	require.NotEqual(t, candidate.CandidateRef, renewal.CandidateRef)
	findings, err := repo.ListOpenWorkflowReviewFindings(ctx, "task-review", candidate.LineageID)
	require.NoError(t, err)
	require.Empty(t, findings, "resolved lineage findings stay closed across renewal")

	// Self-assignment is held for explicit reassignment; a distinct destination binds.
	unbound, _, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		CandidateRef: "unbound-candidate", TaskID: "task-review", WorkspaceID: "ws-turn-stamp",
		WorkflowID: "wf-turn-stamp", SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-implementer", ReviewerSessionID: "",
		LineageID: "lineage-self", SourceSignalID: "signal-unbound",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-self",
	})
	require.NoError(t, err)
	bound, err := repo.BindWorkflowReviewReviewer(ctx, "task-review", "step-review", "session-implementer")
	require.NoError(t, err)
	require.Nil(t, bound)
	stored, err := repo.GetWorkflowReviewCandidate(ctx, unbound.CandidateRef)
	require.NoError(t, err)
	require.Empty(t, stored.ReviewerSessionID)
	boundCoCandidate, err := repo.BindWorkflowReviewReviewer(ctx, "task-review", "step-review", "session-reviewer")
	require.NoError(t, err)
	require.NotNil(t, boundCoCandidate)
	require.Equal(t, "session-reviewer", boundCoCandidate.ReviewerSessionID)
	second, err := repo.BindWorkflowReviewReviewer(ctx, "task-review", "step-review", "session-other")
	require.NoError(t, err)
	require.Nil(t, second)

	_, err = repo.GetWorkflowReviewCandidate(ctx, "missing")
	require.True(t, errors.Is(err, models.ErrWorkflowReviewNotFound))
}
