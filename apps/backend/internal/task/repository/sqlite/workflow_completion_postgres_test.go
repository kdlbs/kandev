package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestPostgresWorkflowCommit(t *testing.T) {
	t.Run("commit-1", func(t *testing.T) {
		t.Run("correction race", testPostgresWorkflowCommitCorrectionRace)
		t.Run("proof admission", func(t *testing.T) {
			exerciseWorkflowCompletionProofAdmissionCases(t, openPostgresRepo)
		})
	})
}

func testPostgresWorkflowCommitCorrectionRace(t *testing.T) {
	repo := newStepCompletionOutcomePostgresRepo(t)
	db := repo.DBX()
	db.SetMaxOpenConns(2)
	seedTurnStepStampSession(t, repo, "workflow-commit-pg-task", "step-a", "workflow-commit-pg-session")
	task, err := repo.GetTask(context.Background(), "workflow-commit-pg-task")
	require.NoError(t, err)
	workflowID, stepID, entryID, err := repo.GetTaskWorkflowStepEntry(context.Background(), task.ID)
	require.NoError(t, err)
	started, applied, err := repo.SaveWorkflowCompletionEvaluation(context.Background(), &models.WorkflowCompletionEvaluation{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: workflowID, StepID: stepID,
		State: models.WorkflowCompletionStateChecking, EntryID: entryID,
	}, 0)
	require.NoError(t, err)
	require.True(t, applied)

	tx, err := db.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, repo.lockTaskRowInTx(context.Background(), tx, task.ID))
	result := make(chan struct {
		applied bool
		err     error
	}, 1)
	ready := *started
	ready.State = models.WorkflowCompletionStateReady
	go func() {
		_, saved, saveErr := repo.SaveWorkflowCompletionEvaluation(context.Background(), &ready, started.Version)
		result <- struct {
			applied bool
			err     error
		}{applied: saved, err: saveErr}
	}()
	require.Eventually(t, func() bool { return db.Stats().InUse == 2 }, time.Second, 10*time.Millisecond)
	select {
	case outcome := <-result:
		t.Fatalf("provider result passed the task lock: applied=%t err=%v", outcome.applied, outcome.err)
	case <-time.After(25 * time.Millisecond):
	}
	require.NoError(t, repo.markWorkflowCompletionCorrectionTx(context.Background(), tx, task.ID))
	require.NoError(t, tx.Commit())
	outcome := <-result
	require.NoError(t, outcome.err)
	require.False(t, outcome.applied, "a correction committed before provider readback must retire it")

	restarted, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	require.NoError(t, restarted.initWorkflowCompletionSchema())
	current, err := restarted.GetWorkflowCompletionEvaluation(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowCompletionStateBlocked, current.State)
	require.Equal(t, int64(1), current.CorrectionSequence)
	require.Empty(t, current.ProofID)
}
