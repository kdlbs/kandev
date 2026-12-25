package github

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/repositoryfence"
)

// TaskCIForkCIApprovalError is localized approval feedback tied to one held
// run. It does not share the merge/auto-fix error slot.
type TaskCIForkCIApprovalError struct {
	TaskID       string
	RepositoryID string
	PRNumber     int
	RunID        int64
	RunAttempt   int
	HeadSHA      string
	Code         string
}

// RecordTaskCIForkCIApprovalError stores approval feedback for one held run.
func (s *Store) RecordTaskCIForkCIApprovalError(ctx context.Context, record TaskCIForkCIApprovalError) error {
	return s.mutateTaskCIPRState(ctx, record.TaskID, record.RepositoryID, func(ctx context.Context, tx *sqlx.Tx, now time.Time) error {
		_, err := tx.ExecContext(ctx, tx.Rebind(`
			INSERT INTO github_task_ci_pr_state (
				task_id, repository_id, pr_number, fork_ci_approval_run_id,
				fork_ci_approval_run_attempt, fork_ci_approval_head_sha,
				fork_ci_approval_error_code, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(task_id, repository_id, pr_number) DO UPDATE SET
				fork_ci_approval_run_id = excluded.fork_ci_approval_run_id,
				fork_ci_approval_run_attempt = excluded.fork_ci_approval_run_attempt,
				fork_ci_approval_head_sha = excluded.fork_ci_approval_head_sha,
				fork_ci_approval_error_code = excluded.fork_ci_approval_error_code,
				updated_at = excluded.updated_at`),
			record.TaskID, record.RepositoryID, record.PRNumber, record.RunID,
			record.RunAttempt, record.HeadSHA, record.Code, now, now)
		return err
	})
}

// ClearTaskCIForkCIApprovalError removes approval feedback for one linked PR
// and reports whether anything changed.
func (s *Store) ClearTaskCIForkCIApprovalError(
	ctx context.Context, taskID, repositoryID string, prNumber int,
) (bool, error) {
	var changed bool
	err := s.mutateTaskCIPRState(ctx, taskID, repositoryID, func(ctx context.Context, tx *sqlx.Tx, now time.Time) error {
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE github_task_ci_pr_state
			SET fork_ci_approval_run_id = 0,
				fork_ci_approval_run_attempt = 0,
				fork_ci_approval_head_sha = '',
				fork_ci_approval_error_code = '',
				updated_at = ?
			WHERE task_id = ? AND repository_id = ? AND pr_number = ?
			  AND fork_ci_approval_error_code <> ''`),
			now, taskID, repositoryID, prNumber)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		changed = rows > 0
		return err
	})
	return changed, err
}

// ClearTaskCIForkCIApprovalErrorForRun removes feedback only when it still
// belongs to the named run at the same head. Feedback recorded before the
// provider named a run attempt (attempt 0) is cleared by the first successful
// approval, while feedback for other runs or newer attempts is preserved.
func (s *Store) ClearTaskCIForkCIApprovalErrorForRun(
	ctx context.Context, taskID, repositoryID string, prNumber int, runID int64, runAttempt int, headSHA string,
) (bool, error) {
	var changed bool
	err := s.mutateTaskCIPRState(ctx, taskID, repositoryID, func(ctx context.Context, tx *sqlx.Tx, now time.Time) error {
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE github_task_ci_pr_state
			SET fork_ci_approval_run_id = 0,
				fork_ci_approval_run_attempt = 0,
				fork_ci_approval_head_sha = '',
				fork_ci_approval_error_code = '',
				updated_at = ?
			WHERE task_id = ? AND repository_id = ? AND pr_number = ?
			  AND fork_ci_approval_run_id = ? AND fork_ci_approval_head_sha = ?
			  AND (fork_ci_approval_run_attempt = ? OR fork_ci_approval_run_attempt = 0)`),
			now, taskID, repositoryID, prNumber, runID, headSHA, runAttempt)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		changed = rows > 0
		return err
	})
	return changed, err
}

// ClaimForkCIApproval reserves one provider mutation for a workspace, base
// repository, and Actions run attempt. The first caller wins; later callers
// must not submit the same attempt again.
func (s *Store) ClaimForkCIApproval(ctx context.Context, claim ForkCIApprovalClaim) (bool, error) {
	if s == nil || s.db == nil {
		return false, fmt.Errorf("GitHub store is unavailable")
	}
	claim = normalizeForkCIApprovalClaim(claim)
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("claim fork CI approval: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := repositoryfence.EnsureRepositoryTx(ctx, tx, claim.TaskID, claim.RepositoryID); err != nil {
		return false, err
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO github_fork_ci_approval_claims (
			workspace_id, owner, repo, run_id, run_attempt, head_sha,
			task_id, repository_id, pr_number, state, error, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)
		ON CONFLICT(workspace_id, owner, repo, run_id, run_attempt) DO NOTHING`),
		claim.WorkspaceID, claim.Owner, claim.Repo, claim.RunID, claim.RunAttempt, claim.HeadSHA,
		claim.TaskID, claim.RepositoryID, claim.PRNumber, ForkCIApprovalStateClaimed, now, now)
	if err != nil {
		return false, fmt.Errorf("claim fork CI approval: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("claim fork CI approval: %w", err)
	}
	return rows == 1, nil
}

// ReleaseForkCIApprovalClaim removes a claim only while it is still pending.
// Call it when delivery was proven not to leave Kandev (local admission or a
// client that could not start), so a later eligible sync can retry.
func (s *Store) ReleaseForkCIApprovalClaim(ctx context.Context, claim ForkCIApprovalClaim) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("GitHub store is unavailable")
	}
	claim = normalizeForkCIApprovalClaim(claim)
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		DELETE FROM github_fork_ci_approval_claims
		WHERE workspace_id = ? AND owner = ? AND repo = ? AND run_id = ? AND run_attempt = ?
		  AND state = ?`),
		claim.WorkspaceID, claim.Owner, claim.Repo, claim.RunID, claim.RunAttempt,
		ForkCIApprovalStateClaimed)
	if err != nil {
		return fmt.Errorf("release fork CI approval: %w", err)
	}
	return nil
}

// HasForkCIApprovalClaim reports whether this workspace already claimed the
// exact run attempt, regardless of its terminal state.
func (s *Store) HasForkCIApprovalClaim(
	ctx context.Context, workspaceID, owner, repo string, runID int64, runAttempt int,
) (bool, error) {
	if s == nil || s.ro == nil {
		return false, fmt.Errorf("GitHub store is unavailable")
	}
	owner = strings.ToLower(strings.TrimSpace(owner))
	repo = strings.ToLower(strings.TrimSpace(repo))
	if runAttempt <= 0 {
		runAttempt = 1
	}
	var exists int
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT 1 FROM github_fork_ci_approval_claims
		WHERE workspace_id = ? AND owner = ? AND repo = ? AND run_id = ? AND run_attempt = ?
		LIMIT 1`), strings.TrimSpace(workspaceID), owner, repo, runID, runAttempt).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read fork CI approval claim: %w", err)
	}
	return true, nil
}

// CompleteForkCIApproval records the terminal state of a claimed attempt. A
// lost or failed request keeps the claim; manual approval stays available in
// GitHub and Kandev does not retry the same run attempt.
func (s *Store) CompleteForkCIApproval(
	ctx context.Context, claim ForkCIApprovalClaim, state, message string,
) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("GitHub store is unavailable")
	}
	switch state {
	case ForkCIApprovalStateApproved, ForkCIApprovalStateFailed:
	default:
		return fmt.Errorf("invalid fork CI approval state %q", state)
	}
	claim = normalizeForkCIApprovalClaim(claim)
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE github_fork_ci_approval_claims
		SET state = ?, error = ?, updated_at = ?
		WHERE workspace_id = ? AND owner = ? AND repo = ? AND run_id = ? AND run_attempt = ?`),
		state, strings.TrimSpace(message), time.Now().UTC(),
		claim.WorkspaceID, claim.Owner, claim.Repo, claim.RunID, claim.RunAttempt)
	if err != nil {
		return fmt.Errorf("complete fork CI approval: %w", err)
	}
	return nil
}

func normalizeForkCIApprovalClaim(claim ForkCIApprovalClaim) ForkCIApprovalClaim {
	claim.WorkspaceID = strings.TrimSpace(claim.WorkspaceID)
	claim.Owner = strings.ToLower(strings.TrimSpace(claim.Owner))
	claim.Repo = strings.ToLower(strings.TrimSpace(claim.Repo))
	if claim.RunAttempt <= 0 {
		claim.RunAttempt = 1
	}
	claim.HeadSHA = strings.TrimSpace(claim.HeadSHA)
	claim.TaskID = strings.TrimSpace(claim.TaskID)
	claim.RepositoryID = strings.TrimSpace(claim.RepositoryID)
	return claim
}
