package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func runWorkflowJourneyPostgres(t *testing.T) {
	t.Helper()
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	repo, err := sqliterepo.NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-journey", Name: "Journey", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-journey", WorkspaceID: "ws-journey", Name: "Journey", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-journey", WorkspaceID: "ws-journey", WorkflowID: "wf-journey",
		WorkflowStepID: "step-implement", Title: "Journey", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-journey", TaskID: "task-journey", State: models.TaskSessionStateWaitingForInput,
		StartedAt: now, UpdatedAt: now,
	}))
	candidate, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: "task-journey", WorkspaceID: "ws-journey", WorkflowID: "wf-journey",
		SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: "session-journey", ReviewerSessionID: "session-review-journey",
		LineageID: "lineage-journey", SourceSignalID: "signal-journey",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-a",
	})
	require.NoError(t, err)
	require.True(t, inserted)
	finding, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-review-journey", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindCorrection,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.NoError(t, err)
	approved, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-review-journey", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition: models.WorkflowReviewDispositionPass, RelatedFindingIDs: []string{finding.FindingID},
		})
	require.NoError(t, err)
	require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
	restarted, err := sqliterepo.NewWithDB(db, db, nil)
	require.NoError(t, err)
	stored, err := restarted.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowReviewStateApproved, stored.ReviewState)
}
