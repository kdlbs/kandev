package orchestrator

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const workflowCommitEvaluationLimit = 12

func TestWorkflowCommit(t *testing.T) {
	t.Run("commit-1", func(t *testing.T) {
		t.Run("missing fresh proof stays pending", testWorkflowCommitWithoutFreshProof)
		for _, path := range []string{"engine", "legacy"} {
			t.Run(path+" rejects a candidate changed before admission", func(t *testing.T) {
				testWorkflowCommitCandidateChangedBeforeAdmission(t, path == "engine")
			})
		}
	})

	t.Run("commit-2", func(t *testing.T) {
		t.Run("fresh proof commits once", testWorkflowCommitWithFreshProof)
		t.Run("exhaustion stays actionable", testWorkflowCommitExhaustionStaysActionable)
	})

	t.Run("retry without a step reader is safe", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "commit-retry-task", "commit-retry-session", "commit-retry-source")
		task, err := repo.GetTask(ctx, "commit-retry-task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(ctx, "commit-retry-session")
		require.NoError(t, err)
		workflowID, stepID, entryID, err := repo.GetTaskWorkflowStepEntry(ctx, task.ID)
		require.NoError(t, err)

		svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
		svc.workflowStepGetter = nil
		requested := &models.WorkflowCompletionEvaluation{
			TaskID: task.ID, WorkflowID: workflowID, StepID: stepID,
			EntryID: entryID, OwnerSessionID: session.ID,
		}
		require.NotPanics(t, func() {
			svc.runWorkflowCompletionRetry(ctx, task.ID, requested)
		})
	})
}

func testWorkflowCommitWithoutFreshProof(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "commit-task", "commit-session", "commit-source")
	steps := newMockStepGetter()
	steps.steps["commit-source"] = &wfmodels.WorkflowStep{
		ID: "commit-source", WorkflowID: "wf1", Name: "Review", Position: 0,
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady, RequiredCI: true, HumanApproval: true,
		},
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}},
	}
	steps.steps["commit-target"] = &wfmodels.WorkflowStep{ID: "commit-target", WorkflowID: "wf1", Name: "Done", Position: 1}
	task, err := repo.GetTask(ctx, "commit-task")
	require.NoError(t, err)
	_, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		SourceStepID: "previous", DestinationStepID: task.WorkflowStepID,
		SourceSessionID: "author", ReviewerSessionID: "commit-session",
		ReviewState: models.WorkflowReviewStateApproved, Disposition: models.WorkflowReviewDispositionPass,
	})
	require.NoError(t, err)
	require.True(t, inserted)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, task.ID, task.State)
	service := createTestService(repo, steps, taskRepo)
	service.initWorkflowEngine()
	session, err := repo.GetTaskSession(ctx, "commit-session")
	require.NoError(t, err)

	require.False(t, service.processOnTurnCompleteViaEngine(ctx, task.ID, session),
		"an automatic exit with no fresh provider proof must stay pending")
	current, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "commit-source", current.WorkflowStepID)
}

func testWorkflowCommitCandidateChangedBeforeAdmission(t *testing.T, useEngine bool) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "commit-stale-task", "commit-stale-session", "commit-stale-source")
	steps := newMockStepGetter()
	steps.steps["commit-stale-source"] = &wfmodels.WorkflowStep{
		ID: "commit-stale-source", WorkflowID: "wf1", Name: "Review", Position: 0,
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady, RequiredCI: true,
		},
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}},
	}
	steps.steps["commit-stale-target"] = &wfmodels.WorkflowStep{ID: "commit-stale-target", WorkflowID: "wf1", Name: "Review", Position: 1}
	steps.steps["commit-stale-final"] = &wfmodels.WorkflowStep{ID: "commit-stale-final", WorkflowID: "wf1", Name: "Done", Position: 2}
	persistTestWorkflowSteps(t, repo,
		steps.steps["commit-stale-source"], steps.steps["commit-stale-target"], steps.steps["commit-stale-final"])
	var policyUpdatedAt time.Time
	require.NoError(t, repo.DBX().QueryRowxContext(ctx,
		`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`, "commit-stale-source", "wf1",
	).Scan(&policyUpdatedAt))
	steps.steps["commit-stale-source"].UpdatedAt = policyUpdatedAt
	candidateUpdatedAt := seedWorkflowCommitCandidate(t, repo, "commit-stale-task")

	verifierStarted := make(chan struct{})
	continueVerification := make(chan struct{})
	var releaseOnce sync.Once
	releaseVerifier := func() { releaseOnce.Do(func() { close(continueVerification) }) }
	t.Cleanup(releaseVerifier)
	service := createTestService(repo, steps, newMockTaskRepo())
	if useEngine {
		service.initWorkflowEngine()
	}
	service.SetWorkflowCompletionStateStore(repo)
	service.SetWorkflowCompletionVerifier(workflowCommitVerifierFunc(func(
		context.Context, string, *wfmodels.WorkflowStep, string,
	) (WorkflowCompletionVerification, error) {
		close(verifierStarted)
		<-continueVerification
		return WorkflowCompletionVerification{
			Satisfied: true, CandidateKnown: true, CandidateID: "linked-change-1",
			CandidateUpdatedAt: candidateUpdatedAt,
			CandidateHead:      "head-1", CandidateBase: "base-1",
		}, nil
	}))

	task, err := repo.GetTask(ctx, "commit-stale-task")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(ctx, "commit-stale-session")
	require.NoError(t, err)
	var transitionsBefore int
	require.NoError(t, repo.DBX().GetContext(ctx, &transitionsBefore,
		`SELECT COUNT(*) FROM task_step_transitions WHERE task_id = ?`, task.ID))
	completed := make(chan bool, 1)
	go func() {
		if useEngine {
			completed <- service.processOnTurnCompleteViaEngine(ctx, task.ID, session)
			return
		}
		completed <- service.processOnTurnComplete(ctx, task, session)
	}()
	select {
	case <-verifierStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("provider verification did not reach the admission barrier")
	}
	_, err = repo.DBX().ExecContext(ctx, `UPDATE github_task_prs SET head_sha = ? WHERE id = ?`, "head-2", "linked-change-1")
	require.NoError(t, err)
	releaseVerifier()
	advanced := <-completed
	evaluation, evaluationErr := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
	require.False(t, advanced, "stale provider evidence must not move or queue the task")

	current, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "commit-stale-source", current.WorkflowStepID, "stale provider evidence must not move or queue the task")
	var transitionsAfter int
	require.NoError(t, repo.DBX().GetContext(ctx, &transitionsAfter,
		`SELECT COUNT(*) FROM task_step_transitions WHERE task_id = ?`, task.ID))
	require.Equal(t, transitionsBefore, transitionsAfter, "stale admission must not write transition history")
	require.NoError(t, evaluationErr)
	require.Equal(t, models.WorkflowCompletionStateStale, evaluation.State)
	require.Empty(t, evaluation.ProofID)
	require.Equal(t, "retry", evaluation.Action)
}

func seedWorkflowCommitCandidate(t *testing.T, repo *sqliterepo.Repository, taskID string) time.Time {
	t.Helper()
	candidateUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
	_, err := repo.DBX().ExecContext(t.Context(), `CREATE TABLE IF NOT EXISTS github_task_prs (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL, head_sha TEXT NOT NULL, state TEXT NOT NULL,
		detached_at TIMESTAMP, inbox_evidence TEXT NOT NULL DEFAULT ''
	)`)
	require.NoError(t, err)
	_, err = repo.DBX().ExecContext(t.Context(), `INSERT INTO github_task_prs
		(id, workspace_id, task_id, updated_at, head_sha, state, inbox_evidence)
		VALUES (?, ?, ?, ?, ?, 'open', ?)
	`, "linked-change-1", "ws1", taskID, candidateUpdatedAt, "head-1", `{"base_sha":"base-1"}`)
	require.NoError(t, err)
	return candidateUpdatedAt
}

type workflowCommitVerifierFunc func(
	context.Context, string, *wfmodels.WorkflowStep, string,
) (WorkflowCompletionVerification, error)

func (f workflowCommitVerifierFunc) VerifyWorkflowCompletion(
	ctx context.Context,
	taskID string,
	step *wfmodels.WorkflowStep,
	selectedCandidateID string,
) (WorkflowCompletionVerification, error) {
	return f(ctx, taskID, step, selectedCandidateID)
}

func testWorkflowCommitWithFreshProof(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "commit-proof-task", "commit-proof-session", "commit-proof-source")
	stepGetter := newMockStepGetter()
	stepGetter.steps["commit-proof-source"] = &wfmodels.WorkflowStep{
		ID: "commit-proof-source", WorkflowID: "wf1", Name: "Review", Position: 0,
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady,
			RequiredCI: true,
		},
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}},
	}
	stepGetter.steps["commit-proof-target"] = &wfmodels.WorkflowStep{
		ID: "commit-proof-target", WorkflowID: "wf1", Name: "Done", Position: 1,
	}
	stepGetter.steps["commit-proof-final"] = &wfmodels.WorkflowStep{
		ID: "commit-proof-final", WorkflowID: "wf1", Name: "Complete", Position: 2,
	}
	persistTestWorkflowSteps(t, repo, stepGetter.steps["commit-proof-source"], stepGetter.steps["commit-proof-target"], stepGetter.steps["commit-proof-final"])
	var persistedPolicyUpdatedAt time.Time
	require.NoError(t, repo.DBX().QueryRowxContext(ctx,
		`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`,
		"commit-proof-source", "wf1").Scan(&persistedPolicyUpdatedAt))
	stepGetter.steps["commit-proof-source"].UpdatedAt = persistedPolicyUpdatedAt
	_, err := repo.DBX().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS github_task_prs (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL, head_sha TEXT NOT NULL, state TEXT NOT NULL,
		detached_at TIMESTAMP, inbox_evidence TEXT NOT NULL DEFAULT ''
	)`)
	require.NoError(t, err)
	candidateUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
	_, err = repo.DBX().ExecContext(ctx, `INSERT INTO github_task_prs
		(id, workspace_id, task_id, updated_at, head_sha, state, inbox_evidence)
		VALUES (?, ?, ?, ?, ?, 'open', ?)
	`, "linked-change-1", "ws1", "commit-proof-task", candidateUpdatedAt, "head-1", `{"base_sha":"base-1"}`)
	require.NoError(t, err)

	task, err := repo.GetTask(ctx, "commit-proof-task")
	require.NoError(t, err)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, task.ID, task.State)
	svc := createTestService(repo, stepGetter, taskRepo)
	processOnEnterDone := make(chan struct{})
	svc.onProcessOnEnterComplete = func() { close(processOnEnterDone) }
	svc.initWorkflowEngine()
	svc.SetWorkflowCompletionStateStore(repo)
	svc.SetWorkflowCompletionVerifier(workflowCommitVerifierFunc(func(
		context.Context, string, *wfmodels.WorkflowStep, string,
	) (WorkflowCompletionVerification, error) {
		return WorkflowCompletionVerification{
			Satisfied: true, CandidateKnown: true, CandidateID: "linked-change-1",
			CandidateUpdatedAt: candidateUpdatedAt, CandidateHead: "head-1", CandidateBase: "base-1",
		}, nil
	}))
	session, err := repo.GetTaskSession(ctx, "commit-proof-session")
	require.NoError(t, err)

	advanced := svc.processOnTurnCompleteViaEngine(ctx, task.ID, session)
	if advanced {
		select {
		case <-processOnEnterDone:
		case <-time.After(5 * time.Second):
			t.Fatal("destination on_enter did not complete")
		}
	}
	evaluation, err := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.True(t, advanced, "fresh proof should commit the transition; evaluation=%+v", evaluation)
	current, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "commit-proof-target", current.WorkflowStepID)
	require.Equal(t, models.WorkflowCompletionStateComplete, evaluation.State)
	require.Positive(t, evaluation.TransitionID)
}

func testWorkflowCommitExhaustionStaysActionable(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "commit-exhausted-task", "commit-exhausted-session", "commit-exhausted-source")
	step := &wfmodels.WorkflowStep{
		ID: "commit-exhausted-source", WorkflowID: "wf1", Name: "Review",
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady, RequiredCI: true,
		},
	}
	persistTestWorkflowSteps(t, repo, step)
	require.NoError(t, repo.DBX().QueryRowxContext(ctx,
		`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`, step.ID, step.WorkflowID,
	).Scan(&step.UpdatedAt))
	task, err := repo.GetTask(ctx, "commit-exhausted-task")
	require.NoError(t, err)
	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	service.SetWorkflowCompletionStateStore(repo)
	service.SetWorkflowCompletionVerifier(workflowCommitVerifierFunc(func(
		context.Context, string, *wfmodels.WorkflowStep, string,
	) (WorkflowCompletionVerification, error) {
		return WorkflowCompletionVerification{
			Reason: "checks_pending", Expected: "required checks pass",
			Observed: "required checks are pending", Action: "retry",
		}, nil
	}))

	for range workflowCommitEvaluationLimit {
		_, ready := service.verifyAutomaticWorkflowCompletion(ctx, task.ID, task, step)
		require.False(t, ready)
	}
	current, err := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, workflowCommitEvaluationLimit, current.Evaluations)
	require.Equal(t, models.WorkflowCompletionStateExhausted, current.State)
	require.Equal(t, "budget_exhausted", current.Reason)
	require.Equal(t, "retry", current.Action)
	require.Equal(t, current.StartedAt.Add(30*time.Minute), current.RetryAt)

	_, ready := service.verifyAutomaticWorkflowCompletion(ctx, task.ID, task, step)
	require.False(t, ready)
	current, err = repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowCompletionStateExhausted, current.State)
}
