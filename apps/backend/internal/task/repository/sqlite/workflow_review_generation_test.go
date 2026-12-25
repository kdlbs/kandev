package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowReviewInputGenerationABASQLite(t *testing.T) {
	exerciseWorkflowReviewInputGenerationABA(t, newTurnStepStampTestRepo(t), "sqlite")
}

func TestPostgresWorkflowReviewInputGenerationABA(t *testing.T) {
	exerciseWorkflowReviewInputGenerationABA(t, newStepCompletionOutcomePostgresRepo(t), "postgres")
}

func exerciseWorkflowReviewInputGenerationABA(t *testing.T, repo *Repository, suffix string) {
	t.Helper()
	ctx := context.Background()
	taskID := "task-review-aba-" + suffix
	sessionID := "session-review-aba-" + suffix
	const sourceStepID = "step-review"
	targetStepID := "step-done-" + suffix
	seedTurnStepStampSession(t, repo, taskID, sourceStepID, sessionID)
	_, err := repo.DBX().ExecContext(ctx, repo.DBX().Rebind(
		`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, 'wf-turn-stamp', ?, 1)`,
	), targetStepID, targetStepID)
	require.NoError(t, err)

	_, err = repo.DB().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS github_task_prs (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL, head_sha TEXT NOT NULL, state TEXT NOT NULL,
		detached_at TIMESTAMP, inbox_evidence TEXT NOT NULL DEFAULT ''
	)`)
	require.NoError(t, err)
	require.NoError(t, repo.ensureWorkflowReviewInputTriggers(ctx))

	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`
		INSERT INTO github_task_prs (id, workspace_id, task_id, updated_at, head_sha, state, inbox_evidence)
		VALUES ('aba-pr', 'ws-turn-stamp', ?, ?, 'head-a', 'open', '{"base_sha":"base-a"}')
	`), taskID, now)
	require.NoError(t, err)
	_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`
		INSERT INTO task_environments (id, task_id, created_at, updated_at)
		VALUES ('env-1', ?, ?, ?)
	`), taskID, now, now)
	require.NoError(t, err)
	_, err = repo.DBX().ExecContext(ctx, repo.DBX().Rebind(`
		INSERT INTO task_session_git_snapshots (
			id, task_environment_id, session_id, snapshot_type, branch, remote_branch,
			head_commit, base_commit, ahead, behind, files, triggered_by, metadata, created_at, content_digest
		) VALUES ('aba-snapshot', 'env-1', ?, 'status_update', 'main', '', 'head-a', 'base-a',
			0, 0, '{}', 'live_monitor', '{}', ?, 'local-a')
	`), sessionID, now)
	require.NoError(t, err)

	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	snapshot, err := workflowReviewInputSnapshotTx(ctx, tx, repo.db.Rebind, taskID, "wf-turn-stamp", sourceStepID, 0)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	digest := models.WorkflowReviewInputDigest(snapshot)

	candidate, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: taskID, WorkspaceID: "ws-turn-stamp", WorkflowID: "wf-turn-stamp",
		SourceStepID: sourceStepID, DestinationStepID: sourceStepID,
		SourceSessionID: sessionID, ReviewerSessionID: "session-reviewer",
		LineageID: "lineage-" + suffix, ReviewState: models.WorkflowReviewStateRequested,
		InputDigest: digest,
	})
	require.NoError(t, err)
	require.True(t, inserted)
	baselineGeneration := candidate.InputGeneration
	currentGeneration, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, baselineGeneration, currentGeneration)

	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition: models.WorkflowReviewDispositionPass,
		})
	require.NoError(t, err)
	guarded := models.WithWorkflowReviewMoveGuard(ctx, taskID, sourceStepID, digest, baselineGeneration)

	// Provider A -> B -> A restores the digest but must advance the durable
	// observation generation.
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(`UPDATE github_task_prs SET head_sha = 'head-b' WHERE id = 'aba-pr'`))
	require.NoError(t, err)
	afterB, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterB, baselineGeneration)
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(
		`UPDATE github_task_prs SET head_sha = 'head-a', updated_at = CURRENT_TIMESTAMP WHERE id = 'aba-pr'`))
	require.NoError(t, err)
	afterPRReturn, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterPRReturn, afterB)

	// Local content A -> B -> A is fenced the same way.
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(
		`UPDATE task_session_git_snapshots SET content_digest = 'local-b' WHERE id = 'aba-snapshot'`))
	require.NoError(t, err)
	afterLocalB, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterLocalB, afterPRReturn)
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(
		`UPDATE task_session_git_snapshots SET content_digest = 'local-a' WHERE id = 'aba-snapshot'`))
	require.NoError(t, err)
	afterABA, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterABA, afterLocalB)

	// Evidence-only provider updates preserve the generation.
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(
		`UPDATE github_task_prs SET inbox_evidence = ? WHERE id = 'aba-pr'`),
		`{"base_sha":"base-a","checks":"green","observed_at":"2026-12-22T00:00:00Z"}`)
	require.NoError(t, err)
	afterEvidence, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, afterABA, afterEvidence)

	// Completion fallback candidate fields and local snapshot rank inputs also
	// advance the generation; unrelated completion-state updates do not.
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(`
		INSERT INTO task_workflow_completions (
			task_id, workspace_id, updated_at, candidate_id, candidate_head_sha, candidate_base_sha
		) VALUES (?, 'ws-turn-stamp', ?, 'fallback-candidate', 'fallback-head-a', 'fallback-base-a')
	`), taskID, now)
	require.NoError(t, err)
	afterFallbackInsert, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterFallbackInsert, afterEvidence)
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(`
		UPDATE task_workflow_completions SET state = 'checking', proof_id = 'proof-evidence'
		WHERE task_id = ?
	`), taskID)
	require.NoError(t, err)
	afterCompletionEvidence, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, afterFallbackInsert, afterCompletionEvidence)
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(`
		UPDATE task_workflow_completions SET candidate_head_sha = 'fallback-head-b'
		WHERE task_id = ?
	`), taskID)
	require.NoError(t, err)
	afterFallbackHead, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterFallbackHead, afterCompletionEvidence)
	_, err = repo.DB().ExecContext(ctx, repo.DBX().Rebind(`
		UPDATE tasks SET archived_at = ? WHERE id = ?
	`), now, taskID)
	require.NoError(t, err)
	afterArchive, err := repo.GetWorkflowReviewInputGeneration(ctx, taskID)
	require.NoError(t, err)
	require.Greater(t, afterArchive, afterFallbackHead)

	// A late verdict no longer matches the offer generation even though the
	// semantic digest is back to its original value.
	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-reviewer", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition: models.WorkflowReviewDispositionPass,
		})
	require.ErrorIs(t, err, models.ErrWorkflowReviewStale)

	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	applied, err := repo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(guarded, task, sourceStepID, targetStepID, 0)
	require.NoError(t, err)
	require.False(t, applied, "A-B-A input generation must reject final move admission")
}
