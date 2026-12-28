package orchestrator

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

type automaticCompletionFixture struct {
	repo      *sqliterepo.Repository
	service   *Service
	task      *models.Task
	session   *models.TaskSession
	step      *wfmodels.WorkflowStep
	target    *wfmodels.WorkflowStep
	verifier  *atomic.Bool
	calls     *atomic.Int32
	candidate string
	updatedAt time.Time
}

func prepareAutomaticCompletionFixture(t *testing.T, taskID, sessionID, stepID, targetID string) *automaticCompletionFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, taskID, sessionID, stepID)
	stepGetter := newMockStepGetter()
	source := &wfmodels.WorkflowStep{
		ID: stepID, WorkflowID: "wf1", Name: "Review", Position: 0,
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady,
			RequiredCI: true,
		},
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}},
	}
	target := &wfmodels.WorkflowStep{ID: targetID, WorkflowID: "wf1", Name: "Done", Position: 1}
	persistTestWorkflowSteps(t, repo, source, target)
	require.NoError(t, repo.DBX().QueryRowxContext(ctx,
		`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`, stepID, "wf1",
	).Scan(&source.UpdatedAt))
	stepGetter.steps[stepID] = source
	stepGetter.steps[targetID] = target
	candidateUpdatedAt := seedWorkflowCommitCandidate(t, repo, taskID)
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, task.ID, task.State)
	service := createTestService(repo, stepGetter, taskRepo)
	service.initWorkflowEngine()
	service.SetWorkflowCompletionStateStore(repo)
	verifier := &atomic.Bool{}
	calls := &atomic.Int32{}
	service.SetWorkflowCompletionVerifier(workflowCommitVerifierFunc(func(
		context.Context, string, *wfmodels.WorkflowStep, string,
	) (WorkflowCompletionVerification, error) {
		calls.Add(1)
		if !verifier.Load() {
			return WorkflowCompletionVerification{
				Reason: "checks_pending", Expected: "required checks pass",
				Observed: "required checks are pending", Action: "retry",
			}, nil
		}
		return WorkflowCompletionVerification{
			Satisfied: true, CandidateKnown: true, CandidateID: "linked-change-1",
			CandidateUpdatedAt: candidateUpdatedAt, CandidateHead: "head-1", CandidateBase: "base-1",
		}, nil
	}))
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	return &automaticCompletionFixture{
		repo: repo, service: service, task: task, session: session, step: source, target: target,
		verifier: verifier, calls: calls, candidate: "linked-change-1", updatedAt: candidateUpdatedAt,
	}
}

func TestWorkflowCompletionAutomaticRecovery(t *testing.T) {
	t.Run("blocked gate retries automatically and commits on fresh proof", func(t *testing.T) {
		ctx := context.Background()
		fixture := prepareAutomaticCompletionFixture(t, "recovery-auto-task", "recovery-auto-session", "recovery-auto-source", "recovery-auto-target")
		store := fixture.service.workflowCompletionStateStore.(interface {
			GetWorkflowCompletionEvaluation(context.Context, string) (*models.WorkflowCompletionEvaluation, error)
		})
		require.False(t, fixture.service.processOnTurnCompleteViaEngine(ctx, fixture.task.ID, fixture.session))
		blocked, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.NotNil(t, blocked)
		require.Equal(t, models.WorkflowCompletionStateBlocked, blocked.State)
		require.Equal(t, 1, blocked.Evaluations)
		require.True(t, blocked.RetryAt.After(time.Now().UTC()))
		require.False(t, blocked.RetryAt.After(time.Now().UTC().Add(5*time.Minute)))

		// Persist an elapsed retry boundary and restart the recovery worker.
		_, err = fixture.repo.DBX().ExecContext(ctx,
			`UPDATE task_workflow_completions SET retry_at = ? WHERE task_id = ?`,
			time.Now().UTC().Add(-time.Second), fixture.task.ID)
		require.NoError(t, err)
		fixture.verifier.Store(true)
		fixture.service.runWorkflowCompletionRecovery(ctx)
		fixture.service.runWorkflowCompletionRecovery(ctx)

		current, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-auto-target", current.WorkflowStepID)
		final, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateComplete, final.State)
		require.EqualValues(t, 2, fixture.calls.Load())
	})

	t.Run("expired checking lease recovers and rejects late provider result", func(t *testing.T) {
		ctx := models.WithWorkflowCompletionCause(context.Background(), "recovery-checking-task",
			string(turnCompletionCauseAgentTurn))
		fixture := prepareAutomaticCompletionFixture(t, "recovery-checking-task", "recovery-checking-session", "recovery-checking-source", "recovery-checking-target")
		attempt, ready := fixture.service.prepareWorkflowCompletionAttempt(ctx, fixture.task.ID, fixture.task, fixture.step)
		require.True(t, ready)
		started, startedOK := fixture.service.startWorkflowCompletionAttempt(attempt)
		require.True(t, startedOK)
		require.Equal(t, models.WorkflowCompletionStateChecking, started.State)
		_, err := fixture.repo.DBX().ExecContext(context.Background(),
			`UPDATE task_workflow_completions SET deadline = ? WHERE task_id = ?`,
			time.Now().UTC().Add(-time.Second), fixture.task.ID)
		require.NoError(t, err)

		fixture.verifier.Store(true)
		fixture.service.runWorkflowCompletionRecovery(ctx)

		current, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-checking-target", current.WorkflowStepID)
		final, err := fixture.repo.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateComplete, final.State)
		require.Greater(t, final.Version, started.Version)
		require.NotEqual(t, started.Version, final.Version)

		late := *started
		late.State = models.WorkflowCompletionStateReady
		late.ProofID = "late-provider-result"
		_, applied, err := fixture.repo.SaveWorkflowCompletionEvaluation(context.Background(), &late, started.Version)
		require.NoError(t, err)
		require.False(t, applied, "late provider result must fail CAS after expired checking recovery")
	})

	t.Run("expired ready before commit recovers with fresh proof", func(t *testing.T) {
		ctx := models.WithWorkflowCompletionCause(context.Background(), "recovery-ready-task",
			string(turnCompletionCauseAgentTurn))
		fixture := prepareAutomaticCompletionFixture(t, "recovery-ready-task", "recovery-ready-session", "recovery-ready-source", "recovery-ready-target")
		fixture.verifier.Store(true)
		_, allowed := fixture.service.verifyAutomaticWorkflowCompletion(ctx, fixture.task.ID, fixture.task, fixture.step)
		require.True(t, allowed)
		ready, err := fixture.repo.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateReady, ready.State)
		require.NotEmpty(t, ready.ProofID)
		require.Equal(t, int32(1), fixture.calls.Load())

		// Simulate a crash after persisting the ready proof and before commit,
		// followed by lease expiry across a worker restart.
		_, err = fixture.repo.DBX().ExecContext(context.Background(),
			`UPDATE task_workflow_completions SET deadline = ? WHERE task_id = ?`,
			time.Now().UTC().Add(-time.Second), fixture.task.ID)
		require.NoError(t, err)
		task, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-ready-source", task.WorkflowStepID)

		fixture.service.runWorkflowCompletionRecovery(ctx)

		current, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-ready-target", current.WorkflowStepID)
		final, err := fixture.repo.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateComplete, final.State)
		require.Greater(t, final.Version, ready.Version)
		require.Greater(t, fixture.calls.Load(), int32(1), "recovery must re-verify fresh proof")
	})

	t.Run("reserved intent recovers after crash without publish", func(t *testing.T) {
		ctx := context.Background()
		fixture := prepareAutomaticCompletionFixture(t, "recovery-reserved-task", "recovery-reserved-session", "recovery-reserved-source", "recovery-reserved-target")
		require.False(t, fixture.service.processOnTurnCompleteViaEngine(ctx, fixture.task.ID, fixture.session))
		store := fixture.repo
		blocked, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		operationID := uuid.NewString()
		reserved, err := store.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, OperationID: operationID,
			PayloadDigest: "reserved-crash-digest", ExpectedVersion: blocked.Version,
		})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateReserved, reserved.Evaluation.State)

		fixture.verifier.Store(true)
		fixture.service.runWorkflowCompletionRecovery(ctx)
		current, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-reserved-target", current.WorkflowStepID)
	})

	t.Run("stale reserved retry after correction is ignored", func(t *testing.T) {
		ctx := context.Background()
		fixture := prepareAutomaticCompletionFixture(t, "recovery-stale-task", "recovery-stale-session", "recovery-stale-source", "recovery-stale-target")
		require.False(t, fixture.service.processOnTurnCompleteViaEngine(ctx, fixture.task.ID, fixture.session))
		store := fixture.repo
		blocked, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		reserved, err := store.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, OperationID: uuid.NewString(),
			PayloadDigest: "stale-digest", ExpectedVersion: blocked.Version,
		})
		require.NoError(t, err)
		require.NoError(t, store.MarkWorkflowCompletionCorrection(ctx, fixture.task.ID))
		fixture.verifier.Store(true)
		before := fixture.calls.Load()
		fixture.service.runWorkflowCompletionRecovery(ctx)
		require.Equal(t, before, fixture.calls.Load())
		fixture.service.runWorkflowCompletionRetry(ctx, fixture.task.ID, reserved.Evaluation)
		require.Equal(t, before, fixture.calls.Load())
		current, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateBlocked, current.State)
		require.Equal(t, "review_input", current.Action)
		require.Greater(t, current.CorrectionSequence, reserved.Evaluation.CorrectionSequence)
	})

	t.Run("correction during in-flight retry verification blocks movement", func(t *testing.T) {
		ctx := context.Background()
		fixture := prepareAutomaticCompletionFixture(t, "recovery-race-task", "recovery-race-session", "recovery-race-source", "recovery-race-target")
		require.False(t, fixture.service.processOnTurnCompleteViaEngine(ctx, fixture.task.ID, fixture.session))
		store := fixture.repo
		blocked, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		reserved, err := store.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, OperationID: uuid.NewString(),
			PayloadDigest: "race-digest", ExpectedVersion: blocked.Version,
		})
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateReserved, reserved.Evaluation.State)

		started := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once
		fixture.service.SetWorkflowCompletionVerifier(workflowCommitVerifierFunc(func(
			context.Context, string, *wfmodels.WorkflowStep, string,
		) (WorkflowCompletionVerification, error) {
			once.Do(func() { close(started) })
			<-release
			return WorkflowCompletionVerification{
				Satisfied: true, CandidateKnown: true, CandidateID: "linked-change-1",
				CandidateUpdatedAt: fixture.updatedAt, CandidateHead: "head-1", CandidateBase: "base-1",
			}, nil
		}))
		done := make(chan struct{})
		go func() {
			defer close(done)
			fixture.service.runWorkflowCompletionRecovery(ctx)
		}()
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("retry verification did not start")
		}
		now := time.Now().UTC()
		require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
			ID: "recovery-race-turn", TaskID: fixture.task.ID, TaskSessionID: fixture.session.ID,
			StartedAt: now, CreatedAt: now, UpdatedAt: now,
		}))
		require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
			ID: "recovery-race-correction", TaskID: fixture.task.ID, TaskSessionID: fixture.session.ID,
			TurnID: "recovery-race-turn", AuthorType: models.MessageAuthorUser,
			Content: "New blocker arrived while checks were re-evaluated",
		}))
		close(release)
		<-done

		currentTask, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "recovery-race-source", currentTask.WorkflowStepID)
		current, err := store.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateBlocked, current.State)
		require.Equal(t, "new_input", current.Reason)
		require.Greater(t, current.CorrectionSequence, reserved.Evaluation.CorrectionSequence)
	})
}
