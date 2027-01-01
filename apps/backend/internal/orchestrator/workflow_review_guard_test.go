package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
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

		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))

		approved, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))

		// A changed persisted PR identity renews the request even though this
		// workflow step has no optional completion conditions.
		seedReviewGuardPRRow(t, fixture, "guard-pr", "head-b", `{"base_sha":"base-b"}`)
		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))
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
		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))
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
		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))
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
		require.NoError(t, fixture.svc.RefreshWorkflowReview(ctx, task, "session-review"))
	})

	for _, disposition := range []string{"ordinary", "requested", "correction", "blocked", "changes_requested", "pass"} {
		t.Run(disposition, func(t *testing.T) {
			ctx := t.Context()
			fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
			if disposition == "requested" {
				seedReviewGuardPRRow(t, fixture, "review-pr", "head-a", "{}")
			}
			candidate := launchReviewOffer(t, fixture, disposition != "ordinary")
			if disposition != "ordinary" {
				require.NotNil(t, candidate)
			}
			if disposition != "ordinary" && disposition != "requested" {
				msg := &models.WorkflowReviewMessage{
					Version: 1, Kind: models.WorkflowReviewKindVerdict,
					RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef, Disposition: disposition,
				}
				if disposition == "correction" {
					msg.Kind = models.WorkflowReviewKindCorrection
					msg.Disposition = ""
				}
				_, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID, "session-review", msg)
				require.NoError(t, err)
			}
			review := fixture.stepGetter.steps["step-review"]
			review.Events.OnTurnComplete = []wfmodels.OnTurnCompleteAction{{
				Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "delivery"},
			}}
			delivery := &wfmodels.WorkflowStep{ID: "delivery", WorkflowID: "wf1", Name: "Delivery", Position: 2}
			fixture.stepGetter.steps[delivery.ID] = delivery
			persistTestWorkflowSteps(t, fixture.repo, delivery)
			requireReviewTransition(t, fixture, review, disposition == "requested")
			if candidate != nil {
				stored, err := fixture.repo.GetLatestWorkflowReviewCandidate(ctx, "t1")
				require.NoError(t, err)
				require.Equal(t, candidate.CandidateRef, stored.CandidateRef)
				if disposition == "correction" {
					open, err := fixture.repo.ListOpenWorkflowReviewFindings(ctx, "t1", candidate.LineageID)
					require.NoError(t, err)
					require.Len(t, open, 1)
				}
			}
		})
	}
}

func requireReviewTransition(t *testing.T, fixture *profileSwitchFixture, review *wfmodels.WorkflowStep, gated bool) {
	t.Helper()
	ctx := t.Context()
	review.AutoAdvanceRequiresSignal = gated
	repo, err := sqliterepo.NewWithDB(fixture.repo.DBX(), fixture.repo.DBX(), nil)
	require.NoError(t, err)
	task, err := repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	if gated {
		_, err = repo.DBX().ExecContext(ctx, "UPDATE github_task_prs SET head_sha = 'head-b' WHERE id = 'review-pr'")
		require.NoError(t, err)
		offer, err := repo.GetLatestWorkflowReviewCandidate(ctx, task.ID)
		require.NoError(t, err)
		_, err = repo.RecordWorkflowReviewMessage(ctx, offer.CandidateRef, offer.RequestID, offer.ReviewerSessionID, &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict, CandidateRef: offer.CandidateRef, RequestID: offer.RequestID,
			EvidenceVersion: offer.EvidenceVersion, Disposition: models.WorkflowReviewDispositionPass,
		})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)
	}
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, task.ID, task.State)
	svc := createTestServiceWithScheduler(repo, fixture.stepGetter, tasks, fixture.agentMgr)
	svc.initWorkflowEngine()
	turn := &models.Turn{ID: "review-turn", TaskID: task.ID, TaskSessionID: "session-review", StartedAt: nowUTC(), CreatedAt: nowUTC()}
	_, err = repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)
	ctx = models.WithWorkflowCompletionTurnID(ctx, task.ID, turn.TaskSessionID, turn.ID)
	if gated {
		route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
		require.True(t, ok)
		_, claimed, err := repo.ClaimStepCompletionSignal(ctx, task.ID, turn.TaskSessionID, models.PendingStepCompletionSignal{
			StepID: review.ID, WorkflowStepTransitionID: signalEntryForSession(t, repo, turn.TaskSessionID),
			SourceTurnID: turn.ID, WorkflowSessionOwnerEpoch: route.OwnerEpoch, Summary: "review complete", Handoff: "continue delivery",
		})
		require.NoError(t, err)
		require.True(t, claimed)
	}
	before, err := repo.ListTaskStepTransitions(ctx, task.ID, 0, 10)
	require.NoError(t, err)
	session := mustGetSession(t, repo, turn.TaskSessionID)
	done := make(chan struct{})
	svc.onProcessOnEnterComplete = func() { close(done) }
	require.True(t, svc.processOnTurnCompleteViaEngine(ctx, task.ID, session))
	waitForOnEnter(t, done)
	require.False(t, svc.processOnTurnCompleteViaEngine(ctx, task.ID, session))
	current, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "delivery", current.WorkflowStepID)
	history, err := repo.ListTaskStepTransitions(ctx, task.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, history, len(before)+1, "replay must not duplicate the owner transition")
	require.Equal(t, "delivery", *history[0].ToWorkflowStepID)
	require.Equal(t, review.ID, *history[0].FromWorkflowStepID)
}
