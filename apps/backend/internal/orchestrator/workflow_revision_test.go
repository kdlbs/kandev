package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func nowUTC() time.Time { return time.Now().UTC() }

func launchReviewOffer(t *testing.T, fixture *profileSwitchFixture, reviewRequest bool) *models.WorkflowReviewCandidate {
	t.Helper()
	configureReviewDestination(t, fixture, "step-review", "Review the change.")
	fixture.svc.initWorkflowEngine()
	ctx := context.Background()
	turn := &models.Turn{
		ID: "turn-review-offer", TaskID: "t1", TaskSessionID: fixture.current.ID,
		StartedAt: nowUTC(), CreatedAt: nowUTC(), UpdatedAt: nowUTC(),
	}
	_, err := fixture.repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)
	entry := signalEntryForSession(t, fixture.repo, fixture.current.ID)
	_, claimed, err := fixture.repo.ClaimStepCompletionSignal(ctx, "t1", fixture.current.ID, models.PendingStepCompletionSignal{
		StepID: "step-a", WorkflowStepTransitionID: entry, SourceTurnID: turn.ID,
		Summary: "implementation complete", Handoff: "review this candidate", ReviewRequest: reviewRequest,
	})
	require.NoError(t, err)
	require.True(t, claimed)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	done := armOnEnterWait(fixture)
	require.True(t, fixture.svc.processOnTurnCompleteViaEngine(ctx, "t1", session))
	waitForOnEnter(t, done)
	candidate, err := fixture.repo.GetLatestWorkflowReviewCandidate(ctx, "t1")
	require.NoError(t, err)
	return candidate
}

func TestWorkflowRevision(t *testing.T) {
	t.Run("revision-1/review_offer_binds_independent_reviewer_and_carries_reference", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		require.Equal(t, "step-a", candidate.SourceStepID)
		require.Equal(t, "step-review", candidate.DestinationStepID)
		require.Equal(t, fixture.current.ID, candidate.SourceSessionID)
		require.Equal(t, "session-review", candidate.ReviewerSessionID)
		require.NotEqual(t, candidate.SourceSessionID, candidate.ReviewerSessionID)
		require.NotEmpty(t, candidate.ReviewState)
		fixture.agentMgr.mu.Lock()
		calls := append([]promptCall(nil), fixture.agentMgr.capturedPromptCalls...)
		fixture.agentMgr.mu.Unlock()
		require.Len(t, calls, 1)
		require.Contains(t, calls[0].Prompt, candidate.CandidateRef)
		require.Contains(t, calls[0].Prompt, candidate.RequestID)
		require.Contains(t, calls[0].Prompt, candidate.LineageID)
		require.Contains(t, calls[0].Prompt, "Workflow review reference")
	})

	t.Run("revision-1/plain_and_skipped_review_stay_neutral", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, false)
		require.Nil(t, candidate)
		store, ok := fixture.svc.repo.(workflowReviewStore)
		require.True(t, ok)
		latest, err := store.GetLatestWorkflowReviewCandidate(context.Background(), "t1")
		require.NoError(t, err)
		require.Nil(t, latest)
	})

	t.Run("revision-1/messages_validate_actor_version_and_stale_dispositions", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		ctx := context.Background()

		// Plain legacy message without workflow_message is accepted by validation.
		legacy, err := models.ParseWorkflowReviewMessage(nil)
		require.NoError(t, err)
		require.Nil(t, legacy)

		correction, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)
		require.NotEmpty(t, correction.FindingID)
		require.Equal(t, models.WorkflowReviewStateChangesRequested, correction.ReviewState)

		// A reviewer verdict with unresolved findings cannot pass or advance.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: candidate.EvidenceVersion, Disposition: models.WorkflowReviewDispositionPass,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-review", task.WorkflowStepID, "a verdict alone never advances a step")

		// Revised proof advances the evidence version.
		evidence, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			fixture.current.ID, &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindEvidence,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: candidate.EvidenceVersion + 1,
			})
		require.NoError(t, err)
		require.Equal(t, candidate.EvidenceVersion+1, evidence.EvidenceVersion)

		// Old evidence disposition is stale.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: candidate.EvidenceVersion, Disposition: models.WorkflowReviewDispositionBlocked,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

		// Forged actor cannot issue a verdict.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			fixture.current.ID, &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: evidence.EvidenceVersion, Disposition: models.WorkflowReviewDispositionChangesRequested,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewForbidden)

		approved, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: evidence.EvidenceVersion, Disposition: models.WorkflowReviewDispositionPass,
				RelatedFindingIDs: []string{correction.FindingID},
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		require.Empty(t, approved.OpenFindingIDs)
	})

	t.Run("revision-1/changed_input_renews_request_and_preserves_unaffected_approval", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		ctx := context.Background()
		store, ok := fixture.svc.repo.(workflowReviewStore)
		require.True(t, ok)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)

		// Approve the candidate.
		approved, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				EvidenceVersion: candidate.EvidenceVersion, Disposition: models.WorkflowReviewDispositionPass,
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)

		// Delivery-only evidence outside reviewed inputs leaves approval intact.
		require.NoError(t, fixture.svc.reconcileWorkflowReviewInputChange(ctx, task, nil, ""))
		unchanged, err := store.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, unchanged.ReviewState)
		require.Equal(t, candidate.RequestID, unchanged.RequestID)

		// Head change A -> B reopens a fresh request with the same reviewer and lineage.
		changedEval := &models.WorkflowCompletionEvaluation{CandidateHeadSHA: "head-b", CandidateBaseSHA: "base-a"}
		require.NoError(t, fixture.svc.reconcileWorkflowReviewInputChange(ctx, task, changedEval, ""))
		old, err := fixture.repo.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateStale, old.ReviewState)
		gen2, err := store.GetLatestWorkflowReviewCandidate(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, candidate.LineageID, gen2.LineageID)
		require.Equal(t, candidate.ReviewerSessionID, gen2.ReviewerSessionID)
		require.NotEqual(t, candidate.RequestID, gen2.RequestID)
		require.NotEqual(t, candidate.CandidateRef, gen2.CandidateRef)
		require.Equal(t, int64(2), gen2.Generation)
		require.Equal(t, models.WorkflowReviewStateRequested, gen2.ReviewState)

		// Old verdict and old evidence version are rejected.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, old.CandidateRef, old.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: old.RequestID, CandidateRef: old.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

		// A new finding persists across A -> B -> A renewal and old approval returns stale.
		finding, err := fixture.repo.RecordWorkflowReviewMessage(ctx, gen2.CandidateRef, gen2.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: gen2.RequestID, CandidateRef: gen2.CandidateRef,
			})
		require.NoError(t, err)
		originalEval := &models.WorkflowCompletionEvaluation{CandidateHeadSHA: "head-a", CandidateBaseSHA: "base-a"}
		require.NoError(t, fixture.svc.reconcileWorkflowReviewInputChange(ctx, task, originalEval, ""))
		gen3, err := store.GetLatestWorkflowReviewCandidate(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, candidate.LineageID, gen3.LineageID)
		require.Equal(t, int64(3), gen3.Generation)
		require.NotEqual(t, candidate.CandidateRef, gen3.CandidateRef)
		open, err := fixture.repo.ListOpenWorkflowReviewFindings(ctx, "t1", gen3.LineageID)
		require.NoError(t, err)
		require.Len(t, open, 1)
		require.Equal(t, finding.FindingID, open[0].FindingID)

		// Returning to original content does not resurrect the original approval.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)
		stored, err := fixture.repo.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateStale, stored.ReviewState)
	})

	t.Run("revision-1/changed_input_dispatches_renewal_to_idle_reviewer", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, candidate.ReviewerSessionID,
			models.TaskSessionStateWaitingForInput, ""))

		fixture.agentMgr.mu.Lock()
		before := len(fixture.agentMgr.capturedPromptCalls)
		fixture.agentMgr.mu.Unlock()

		require.NoError(t, fixture.svc.reconcileWorkflowReviewInputChange(ctx, task,
			&models.WorkflowCompletionEvaluation{CandidateHeadSHA: "head-b", CandidateBaseSHA: "base-a"}, ""))

		require.Eventually(t, func() bool {
			fixture.agentMgr.mu.Lock()
			defer fixture.agentMgr.mu.Unlock()
			for _, call := range fixture.agentMgr.capturedPromptCalls[before:] {
				if strings.Contains(call.Prompt, "A revised workflow candidate is ready for review") {
					return true
				}
			}
			return false
		}, 2*time.Second, 10*time.Millisecond, "idle reviewer did not receive the renewal prompt")
		require.Equal(t, 0, fixture.svc.messageQueue.GetStatus(ctx, candidate.ReviewerSessionID).Count,
			"renewal prompt must not stay stuck in the idle reviewer queue")
	})

	t.Run("revision-1/postgres_two_connections_restart_and_revalidation", func(t *testing.T) {
		ctx := context.Background()
		dsn := testutil.PostgresDSNFromEnv(t)
		schema := "kandev_test_revision_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		setup, err := sqlx.Open("pgx", dsn)
		require.NoError(t, err)
		_, err = setup.Exec("CREATE SCHEMA " + schema)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = setup.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
			_ = setup.Close()
		})
		open := func() *sqlx.DB {
			db, openErr := sqlx.Open("pgx", dsn)
			require.NoError(t, openErr)
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			t.Cleanup(func() { _ = db.Close() })
			_, execErr := db.Exec("SET search_path TO " + schema)
			require.NoError(t, execErr)
			return db
		}
		dbA, dbB := open(), open()
		repoA, err := sqliterepo.NewWithDB(dbA, dbA, nil)
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, repoA.CreateWorkspace(ctx, &models.Workspace{ID: "ws-revision", Name: "Revision", CreatedAt: now, UpdatedAt: now}))
		require.NoError(t, repoA.CreateWorkflow(ctx, &models.Workflow{ID: "wf-revision", WorkspaceID: "ws-revision", Name: "Revision", CreatedAt: now, UpdatedAt: now}))
		require.NoError(t, repoA.CreateTask(ctx, &models.Task{
			ID: "task-revision", WorkspaceID: "ws-revision", WorkflowID: "wf-revision",
			WorkflowStepID: "step-review", Title: "Revision", CreatedAt: now, UpdatedAt: now,
		}))
		require.NoError(t, repoA.CreateTaskSession(ctx, &models.TaskSession{
			ID: "session-implementer", TaskID: "task-revision", State: models.TaskSessionStateWaitingForInput,
			StartedAt: now, UpdatedAt: now,
		}))
		candidate, inserted, err := repoA.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
			TaskID: "task-revision", WorkspaceID: "ws-revision", WorkflowID: "wf-revision",
			SourceStepID: "step-implement", DestinationStepID: "step-review",
			SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
			LineageID: "lineage-revision", SourceSignalID: "signal-revision",
			ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-a",
		})
		require.NoError(t, err)
		require.True(t, inserted)
		repoB, err := sqliterepo.NewWithDB(dbB, dbB, nil)
		require.NoError(t, err)
		finding, err := repoA.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-reviewer", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)
		approved, err := repoB.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-reviewer", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition: models.WorkflowReviewDispositionPass, RelatedFindingIDs: []string{finding.FindingID},
			})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, approved.ReviewState)
		staled, err := repoA.MarkWorkflowReviewCandidateStale(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.True(t, staled)
		_, err = repoB.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-reviewer", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition: models.WorkflowReviewDispositionBlocked,
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)
		// Restart replays schema initialization idempotently and reads committed state.
		restarted, err := sqliterepo.NewWithDB(dbA, dbA, nil)
		require.NoError(t, err)
		stored, err := restarted.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateStale, stored.ReviewState)
	})
}
