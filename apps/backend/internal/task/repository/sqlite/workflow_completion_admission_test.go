package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowrepo "github.com/kandev/kandev/internal/workflow/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type workflowCompletionProofAdmissionFixture struct {
	repo         *Repository
	task         *models.Task
	proofContext context.Context
	taskID       string
	sourceStepID string
	targetStepID string
	workflowID   string
	candidateID  string
	updatedAt    time.Time
}

func exerciseWorkflowCompletionProofAdmission(t *testing.T, repo *Repository, mutation string) {
	t.Helper()
	fixture := seedWorkflowCompletionProofAdmission(t, repo)
	if mutation != "" {
		applyWorkflowCompletionProofAdmissionMutation(t, repo, t.Context(), mutation,
			fixture.taskID, fixture.workflowID, fixture.sourceStepID, fixture.candidateID, fixture.updatedAt)
	}
	assertWorkflowCompletionProofAdmission(t, fixture, mutation)
}

func seedWorkflowCompletionProofAdmission(t *testing.T, repo *Repository) workflowCompletionProofAdmissionFixture {
	t.Helper()
	ctx := t.Context()
	const workspaceID = "completion-proof-workspace"
	const workflowID = "completion-proof-workflow"
	const taskID = "completion-proof-task"
	const sourceStepID = "completion-proof-source"
	const targetStepID = "completion-proof-target"
	const candidateID = "completion-proof-link"

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Proof"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: workflowID, WorkspaceID: workspaceID, Name: "Proof"}))
	workflows, err := workflowrepo.NewWithDB(repo.DBX(), repo.DBX(), nil)
	require.NoError(t, err)
	require.NoError(t, workflows.CreateStep(ctx, &wfmodels.WorkflowStep{
		ID: sourceStepID, WorkflowID: workflowID, Name: "Review",
		CompletionConditions: &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady,
		},
	}))
	require.NoError(t, workflows.CreateStep(ctx, &wfmodels.WorkflowStep{ID: targetStepID, WorkflowID: workflowID, Name: "Done"}))

	initial := &models.Task{
		ID: taskID, WorkspaceID: workspaceID, WorkflowID: workflowID,
		WorkflowStepID: sourceStepID, Title: "Proof", State: v1.TaskStateInProgress,
	}
	require.NoError(t, repo.CreateTask(ctx, initial))
	entryTx, err := repo.DBX().BeginTxx(ctx, nil)
	require.NoError(t, err)
	_, err = repo.recordStepTransition(ctx, entryTx, stepTransitionInput{
		taskID: taskID, fromWorkflowID: workflowID, fromWorkflowStepID: "completion-proof-before",
		toWorkflowID: workflowID, toWorkflowStepID: sourceStepID, occurredAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	require.NoError(t, entryTx.Commit())
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	persistedWorkflowID, currentStepID, entryID, err := repo.GetTaskWorkflowStepEntry(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, workflowID, persistedWorkflowID)
	require.Equal(t, sourceStepID, currentStepID)
	require.Positive(t, entryID)
	task.WorkflowStepTransitionID = entryID

	policyUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, repo.DBX().QueryRowxContext(ctx,
		repo.DBX().Rebind(`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`), sourceStepID, workflowID,
	).Scan(&policyUpdatedAt))
	candidateUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, createWorkflowCompletionProofCandidate(repo, taskID, workspaceID, candidateID, candidateUpdatedAt))
	ready := &models.WorkflowCompletionEvaluation{
		TaskID: taskID, WorkspaceID: workspaceID, WorkflowID: workflowID, StepID: sourceStepID,
		State: models.WorkflowCompletionStateReady, EntryID: entryID, PolicyUpdatedAt: policyUpdatedAt,
		Cause: "agent_turn", CandidateID: candidateID, CandidateUpdatedAt: candidateUpdatedAt,
		CandidateHeadSHA: "head-a", CandidateBaseSHA: "base-a", ProofID: models.NewWorkflowCompletionProofID(),
	}
	saved, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, ready, 0)
	require.NoError(t, err)
	require.True(t, applied)
	proof := models.WorkflowCompletionProof{
		TaskID: taskID, WorkspaceID: workspaceID, WorkflowID: workflowID, SourceStepID: sourceStepID,
		EntryID: entryID, PolicyUpdatedAt: policyUpdatedAt, CandidateID: candidateID,
		CandidateUpdatedAt: candidateUpdatedAt, CandidateHeadSHA: "head-a", CandidateBaseSHA: "base-a",
		CorrectionSequence: saved.CorrectionSequence, StateVersion: saved.Version, ProofID: saved.ProofID,
	}
	proofContext := models.WithWorkflowCompletionCause(ctx, taskID, "agent_turn")
	proofContext = models.WithWorkflowCompletionProof(proofContext, proof)
	return workflowCompletionProofAdmissionFixture{
		repo: repo, task: task, proofContext: proofContext, taskID: taskID,
		sourceStepID: sourceStepID, targetStepID: targetStepID,
		workflowID: workflowID, candidateID: candidateID, updatedAt: candidateUpdatedAt,
	}
}

func assertWorkflowCompletionProofAdmission(
	t *testing.T,
	fixture workflowCompletionProofAdmissionFixture,
	mutation string,
) {
	t.Helper()
	repo, ctx, task := fixture.repo, t.Context(), fixture.task
	var transitionsBefore int
	require.NoError(t, repo.DBX().GetContext(ctx, &transitionsBefore,
		repo.DBX().Rebind(`SELECT COUNT(*) FROM task_step_transitions WHERE task_id = ?`), fixture.taskID))
	task.WorkflowStepID = fixture.targetStepID
	_, applied, err := repo.UpdateTaskWithWorkflowStepAdmissionReportingApplied(
		fixture.proofContext, task, fixture.sourceStepID, fixture.targetStepID, 0)
	require.NoError(t, err)
	if mutation == "" {
		require.True(t, applied, "unchanged fresh proof should admit once")
		current, readErr := repo.GetTask(ctx, fixture.taskID)
		require.NoError(t, readErr)
		require.Equal(t, fixture.targetStepID, current.WorkflowStepID)
	} else {
		require.False(t, applied, "changed workflow completion evidence must reject admission")
		current, readErr := repo.GetTask(ctx, fixture.taskID)
		require.NoError(t, readErr)
		require.Equal(t, fixture.sourceStepID, current.WorkflowStepID)
		require.Empty(t, current.QueuedForStepID, "rejected proof must not reserve destination capacity")
	}
	var transitionsAfter int
	require.NoError(t, repo.DBX().GetContext(ctx, &transitionsAfter,
		repo.DBX().Rebind(`SELECT COUNT(*) FROM task_step_transitions WHERE task_id = ?`), fixture.taskID))
	if mutation == "" {
		require.Equal(t, transitionsBefore+1, transitionsAfter)
		current, readErr := repo.GetWorkflowCompletionEvaluation(ctx, fixture.taskID)
		require.NoError(t, readErr)
		require.Equal(t, models.WorkflowCompletionStateComplete, current.State)
		require.Positive(t, current.TransitionID)
	} else {
		require.Equal(t, transitionsBefore, transitionsAfter, "rejected proof must not write transition history")
	}
}

func createWorkflowCompletionProofCandidate(
	repo *Repository,
	taskID, workspaceID, candidateID string,
	updatedAt time.Time,
) error {
	_, err := repo.DBX().Exec(`CREATE TABLE IF NOT EXISTS github_task_prs (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL, head_sha TEXT NOT NULL, state TEXT NOT NULL,
		detached_at TIMESTAMP, inbox_evidence TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		return err
	}
	_, err = repo.DBX().Exec(repo.DBX().Rebind(`INSERT INTO github_task_prs
		(id, workspace_id, task_id, updated_at, head_sha, state, inbox_evidence)
		VALUES (?, ?, ?, ?, ?, 'open', ?)`), candidateID, workspaceID, taskID, updatedAt, "head-a", `{"base_sha":"base-a"}`)
	return err
}

func applyWorkflowCompletionProofAdmissionMutation(
	t *testing.T,
	repo *Repository,
	ctx context.Context,
	mutation, taskID, workflowID, sourceStepID, candidateID string,
	candidateUpdatedAt time.Time,
) {
	t.Helper()
	now := time.Now().UTC().Add(time.Second).Truncate(time.Microsecond)
	switch mutation {
	case "candidate head changed and returned":
		_, err := repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE github_task_prs SET head_sha = ?, updated_at = ? WHERE id = ?`), "head-b", now, candidateID)
		require.NoError(t, err)
		_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE github_task_prs SET head_sha = ?, updated_at = ? WHERE id = ?`), "head-a", now.Add(time.Second), candidateID)
		require.NoError(t, err)
	case "base changed":
		_, err := repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE github_task_prs SET inbox_evidence = ? WHERE id = ?`), `{"base_sha":"base-b"}`, candidateID)
		require.NoError(t, err)
	case "policy changed and returned":
		policy, err := json.Marshal(&wfmodels.CompletionConditions{Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen})
		require.NoError(t, err)
		_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE workflow_steps SET completion_conditions = ?, updated_at = ? WHERE id = ? AND workflow_id = ?`), string(policy), now, sourceStepID, workflowID)
		require.NoError(t, err)
		policy, err = json.Marshal(&wfmodels.CompletionConditions{Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady})
		require.NoError(t, err)
		_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE workflow_steps SET completion_conditions = ?, updated_at = ? WHERE id = ? AND workflow_id = ?`), string(policy), now.Add(time.Second), sourceStepID, workflowID)
		require.NoError(t, err)
	case "link closed":
		_, err := repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`UPDATE github_task_prs SET state = ? WHERE id = ?`), "closed", candidateID)
		require.NoError(t, err)
	case "correction received":
		tx, err := repo.DBX().BeginTxx(ctx, nil)
		require.NoError(t, err)
		require.NoError(t, repo.markWorkflowCompletionCorrectionTx(ctx, tx, taskID))
		require.NoError(t, tx.Commit())
	case "unchanged":
		require.True(t, candidateUpdatedAt.Before(now))
	default:
		t.Fatalf("unknown proof mutation %q", mutation)
	}
}
