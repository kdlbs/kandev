package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func seedReviewGuardPRRow(t *testing.T, fixture *profileSwitchFixture, id, headSHA, inboxEvidence string) {
	t.Helper()
	ctx := context.Background()
	_, err := fixture.repo.DBX().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS github_task_prs (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL, head_sha TEXT NOT NULL, state TEXT NOT NULL,
		detached_at TIMESTAMP, inbox_evidence TEXT NOT NULL DEFAULT ''
	)`)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err = fixture.repo.DBX().ExecContext(ctx, fixture.repo.DBX().Rebind(`
		INSERT INTO github_task_prs (id, workspace_id, task_id, updated_at, head_sha, state, inbox_evidence)
		VALUES (?, 'ws1', 't1', ?, ?, 'open', ?)
	`), id, now, headSHA, inboxEvidence)
	require.NoError(t, err)
}

func TestWorkflowReviewMoveGuard(t *testing.T) {
	t.Run("actual inputs renew even without optional PR gates and evidence updates preserve approval", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-review", task.WorkflowStepID)

		_, allowed, err := fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.False(t, allowed, "a requested review cannot authorize movement")

		approved, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		guarded, allowed, err := fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.True(t, allowed)
		digest, hasDigest := models.WorkflowReviewMoveDigestFromContext(guarded, task.ID, "step-review")
		require.True(t, hasDigest)
		require.NotEmpty(t, digest)

		// A changed persisted PR identity renews the request even though this
		// workflow step has no optional completion conditions.
		seedReviewGuardPRRow(t, fixture, "guard-pr", "head-b", `{"base_sha":"base-b"}`)
		_, allowed, err = fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.False(t, allowed)
		store, ok := fixture.svc.repo.(workflowReviewStore)
		require.True(t, ok)
		renewed, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
		require.NoError(t, err)
		require.NotNil(t, renewed)
		require.NotEqual(t, candidate.CandidateRef, renewed.CandidateRef)
		require.Equal(t, int64(2), renewed.Generation)
		require.Equal(t, models.WorkflowReviewStateRequested, renewed.ReviewState)
		old, err := store.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateStale, old.ReviewState)

		approved, err = fixture.repo.RecordWorkflowReviewMessage(ctx, renewed.CandidateRef, renewed.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: renewed.RequestID, CandidateRef: renewed.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)

		// Evidence-only provider fields (checks/comments/observation metadata)
		// preserve reviewed semantic inputs and approval.
		_, err = fixture.repo.DBX().ExecContext(ctx, fixture.repo.DBX().Rebind(`
			UPDATE github_task_prs SET inbox_evidence = ? WHERE id = 'guard-pr'
		`), `{"base_sha":"base-b","checks":"green","observed_at":"2026-12-22T00:00:00Z"}`)
		require.NoError(t, err)
		_, allowed, err = fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.True(t, allowed, "evidence-only updates must not reopen review")
		unchanged, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
		require.NoError(t, err)
		require.Equal(t, renewed.CandidateRef, unchanged.CandidateRef)
		require.Equal(t, models.WorkflowReviewStateApproved, unchanged.ReviewState)

		// Local workspace content changes are part of the same semantic input.
		_, err = fixture.repo.DB().ExecContext(ctx, fixture.repo.DBX().Rebind(`
			INSERT INTO task_session_git_snapshots
				(id, task_environment_id, session_id, snapshot_type, branch, remote_branch,
				 head_commit, base_commit, ahead, behind, files, triggered_by, metadata, created_at, content_digest)
			VALUES ('guard-snapshot', 'env-1', ?, 'status_update', 'main', '', 'head-b', 'base-b',
			 0, 0, '{}', 'live_monitor', '{}', ?, 'local-content-a')
		`), fixture.current.ID, time.Now().UTC())
		require.NoError(t, err)
		_, allowed, err = fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.False(t, allowed)
		latest, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
		require.NoError(t, err)
		require.Equal(t, int64(3), latest.Generation)
		require.Equal(t, models.WorkflowReviewStateRequested, latest.ReviewState)
		approved, err = fixture.repo.RecordWorkflowReviewMessage(ctx, latest.CandidateRef, latest.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: latest.RequestID, CandidateRef: latest.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		_, allowed, err = fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.True(t, allowed)
	})

	t.Run("stale verdict and unresolved findings reject final move", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)
		_, allowed, err := fixture.svc.prepareWorkflowReviewMoveGuard(ctx, task, "step-review")
		require.NoError(t, err)
		require.False(t, allowed, "unresolved findings must block movement")

		// Changing input before approval invalidates the old candidate at the
		// final repository admission barrier.
		fixture2 := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate2 := launchReviewOffer(t, fixture2, true)
		require.NotNil(t, candidate2)
		task2, err := fixture2.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		_, err = fixture2.repo.RecordWorkflowReviewMessage(ctx, candidate2.CandidateRef, candidate2.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate2.RequestID, CandidateRef: candidate2.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		guarded, allowed, err := fixture2.svc.prepareWorkflowReviewMoveGuard(ctx, task2, "step-review")
		require.NoError(t, err)
		require.True(t, allowed)
		seedReviewGuardPRRow(t, fixture2, "barrier-pr", "head-a", `{"base_sha":"base-a"}`)
		_, err = fixture2.repo.DB().ExecContext(ctx, fixture2.repo.DBX().Rebind(`
			UPDATE github_task_prs SET head_sha = 'head-b' WHERE id = 'barrier-pr'
		`))
		require.NoError(t, err)
		// Build a task snapshot at the review step and attempt repository
		// admission after the input change; the recomputed semantic digest no
		// longer matches the approved candidate.
		task2.WorkflowStepID = "step-review"
		applied, err := fixture2.repo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(guarded, task2, "step-review", "step-review-next", 0)
		require.NoError(t, err)
		require.False(t, applied, "changed actual input must block final admission")
	})
}
