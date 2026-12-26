package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestWorkflowCommit(t *testing.T) {
	t.Run("commit-1", func(t *testing.T) {
		t.Run("proof admission", func(t *testing.T) {
			exerciseWorkflowCompletionProofAdmissionCases(t, newTurnStepStampTestRepo)
		})

		repo, task := seedTaskTransferFixture(t)
		ctx := context.Background()
		policyUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
		evaluation := &models.WorkflowCompletionEvaluation{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
			StepID: task.WorkflowStepID, State: models.WorkflowCompletionStateChecking,
			EntryID: 1, PolicyUpdatedAt: policyUpdatedAt,
		}
		started, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, evaluation, 0)
		if err != nil || !applied {
			t.Fatalf("start evaluation: applied=%v err=%v", applied, err)
		}

		if err := repo.CreateMessage(ctx, &models.Message{
			ID: "completion-correction", TaskID: task.ID, TaskSessionID: "session-running",
			TurnID: "turn-active", AuthorType: models.MessageAuthorUser, Content: "new correction",
		}); err != nil {
			t.Fatalf("create correction message: %v", err)
		}
		current, err := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
		if err != nil {
			t.Fatalf("read completion state after correction: %v", err)
		}
		if current.Version != started.Version+1 || current.CorrectionSequence != 1 ||
			current.State != models.WorkflowCompletionStateBlocked || current.ProofID != "" {
			t.Fatalf("correction did not retire the pending proof: %+v", current)
		}
		if _, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, evaluation, started.Version); err != nil || applied {
			t.Fatalf("stale provider read applied after correction: applied=%v err=%v", applied, err)
		}
	})

	t.Run("commit-2", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := context.Background()
		evaluation := &models.WorkflowCompletionEvaluation{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
			StepID: task.WorkflowStepID, State: models.WorkflowCompletionStateChecking,
			EntryID: 1, PolicyUpdatedAt: time.Now().UTC(),
		}
		var version int64
		for i := 0; i < workflowCompletionEvaluationLimit; i++ {
			saved, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, evaluation, version)
			if err != nil || !applied {
				t.Fatalf("evaluation %d: applied=%v err=%v", i+1, applied, err)
			}
			version = saved.Version
		}
		if _, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, evaluation, version); !errors.Is(err, ErrWorkflowCompletionRateLimited) || applied {
			t.Fatalf("13th evaluation: applied=%v err=%v, want rate limit", applied, err)
		}
	})

	t.Run("commit-3", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := context.Background()
		evaluation, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
			StepID: task.WorkflowStepID, Version: 0, State: models.WorkflowCompletionStateBlocked,
			Reason: "candidate_ambiguous", Action: "select_change_request", EntryID: 1,
			PolicyUpdatedAt: time.Now().UTC(),
		}, 0)
		if err != nil || !applied {
			t.Fatalf("save blocked evaluation: applied=%v err=%v", applied, err)
		}
		for _, column := range []string{
			`ALTER TABLE github_task_prs ADD COLUMN owner TEXT NOT NULL DEFAULT 'owner'`,
			`ALTER TABLE github_task_prs ADD COLUMN repo TEXT NOT NULL DEFAULT 'repo'`,
			`ALTER TABLE github_task_prs ADD COLUMN state TEXT NOT NULL DEFAULT 'open'`,
			`ALTER TABLE github_task_prs ADD COLUMN detached_at TIMESTAMP`,
			`ALTER TABLE github_task_prs ADD COLUMN pr_url TEXT NOT NULL DEFAULT 'https://github.com/owner/repo/pull/42'`,
		} {
			mustExecTransferTest(t, repo, column)
		}
		request := models.WorkflowCompletionRequest{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, ExpectedVersion: evaluation.Version,
			OperationID: "90000000-0000-4000-8000-000000000001", PayloadDigest: "retry-one",
			SelectedCandidateID: "pr-link-1",
		}
		result, err := repo.RequestWorkflowCompletion(ctx, request)
		if err != nil {
			t.Fatalf("select linked request: %v", err)
		}
		if result.AlreadyApplied || result.Evaluation.State != models.WorkflowCompletionStateReserved ||
			result.Evaluation.SelectedCandidateID != "pr-link-1" || result.Evaluation.SafeURL != "https://github.com/owner/repo/pull/42" ||
			result.Evaluation.ProofID != "" {
			t.Fatalf("selection did not create a fresh retry intent: %+v", result)
		}
		replayed, err := repo.RequestWorkflowCompletion(ctx, request)
		if err != nil || !replayed.AlreadyApplied || replayed.Evaluation.Version != result.Evaluation.Version {
			t.Fatalf("operation replay: result=%+v err=%v", replayed, err)
		}
		request.PayloadDigest = "different-payload"
		if _, err := repo.RequestWorkflowCompletion(ctx, request); !errors.Is(err, repoerrors.ErrTaskOperationConflict) {
			t.Fatalf("reused operation id error = %v, want conflict", err)
		}
	})
}

func exerciseWorkflowCompletionProofAdmissionCases(t *testing.T, openRepo func(*testing.T) *Repository) {
	t.Helper()
	t.Run("unchanged proof commits once", func(t *testing.T) {
		exerciseWorkflowCompletionProofAdmission(t, openRepo(t), "")
	})
	t.Run("repository restart retains proof admission", func(t *testing.T) {
		repo := openRepo(t)
		fixture := seedWorkflowCompletionProofAdmission(t, repo)
		restarted, err := NewWithDB(repo.DBX(), repo.DBX(), nil)
		require.NoError(t, err)
		fixture.repo = restarted
		assertWorkflowCompletionProofAdmission(t, fixture, "")
	})
	for _, mutation := range []string{
		"candidate head changed and returned", "base changed", "policy changed and returned", "link closed", "correction received",
	} {
		t.Run(mutation, func(t *testing.T) {
			exerciseWorkflowCompletionProofAdmission(t, openRepo(t), mutation)
		})
	}
}
