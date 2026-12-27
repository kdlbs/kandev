package backendapp

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowReviewDiscoveryRetriesFailedRenewal(t *testing.T) {
	f := newPublicJourneyFixture(t, "renew")
	ctx := t.Context()
	repo := f.harness.taskRepo
	original, _, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: f.task.ID, WorkspaceID: f.task.WorkspaceID, WorkflowID: f.task.WorkflowID,
		SourceStepID: "previous", DestinationStepID: f.task.WorkflowStepID,
		SourceSessionID: f.source.ID, ReviewerSessionID: f.reviewer.ID, InputDigest: "previous-inputs",
	})
	require.NoError(t, err)
	finding, err := repo.RecordWorkflowReviewMessage(ctx, original.CandidateRef, original.RequestID, f.reviewer.ID, &models.WorkflowReviewMessage{
		Version: 1, Kind: models.WorkflowReviewKindCorrection, RequestID: original.RequestID, CandidateRef: original.CandidateRef,
	})
	require.NoError(t, err)
	f.createOpenTurn(t, f.reviewer.ID, "turn-public-wait")
	client, _ := f.startMCPClient(t, f.reviewer)
	discover := func() (map[string]any, error) {
		return callPublicJourneyTool(t, ctx, client, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "reviewer_reply",
		})
	}
	_, err = repo.DBX().ExecContext(ctx, `CREATE TRIGGER reject_review_renewal BEFORE INSERT ON workflow_review_candidates
 BEGIN SELECT RAISE(ABORT, 'injected renewal failure'); END`)
	require.NoError(t, err)
	_, err = discover()
	require.ErrorContains(t, err, "failed to refresh review candidates")
	previous, err := repo.GetWorkflowReviewCandidate(ctx, original.CandidateRef)
	require.NoError(t, err)
	require.NotEqual(t, models.WorkflowReviewStateStale, previous.ReviewState)
	_, err = repo.DBX().ExecContext(ctx, "DROP TRIGGER reject_review_renewal")
	require.NoError(t, err)
	var ref string
	for range 2 {
		result, err := discover()
		require.NoError(t, err)
		sources := result["sources"].([]any)
		require.Len(t, sources, 1)
		source := sources[0].(map[string]any)
		require.Equal(t, []any{finding.FindingID}, source["open_finding_ids"])
		require.NotEqual(t, original.RequestID, source["request_id"])
		if ref == "" {
			ref = source["candidate_ref"].(string)
		}
		require.NotEqual(t, original.CandidateRef, ref)
		require.Equal(t, ref, source["candidate_ref"])
	}
}
