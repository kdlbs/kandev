package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/repositoryfence"
)

// CreateTaskPRObservation inserts one read-only observation association at the
// existing (task_id, repository_id, pr_number) identity key. The insert uses
// ON CONFLICT DO NOTHING so a concurrent detach tombstone or branch
// association is never overwritten: an active existing row wins and a
// detached tombstone suppresses the observation.
func (s *Store) CreateTaskPRObservation(ctx context.Context, observation *TaskPR) (*TaskPR, bool, error) {
	tp, err := prepareTaskPRObservation(observation)
	if err != nil {
		return nil, false, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := repositoryfence.EnsureRepositoryTx(ctx, tx, tp.TaskID, tp.RepositoryID); err != nil {
		return nil, false, err
	}
	inserted, err := insertTaskPRObservationTx(ctx, tx, tp)
	if err != nil {
		return nil, false, err
	}
	if inserted {
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return tp, true, nil
	}
	existing, err := getTaskPRByRepoAndNumberTx(ctx, tx, tp.TaskID, tp.RepositoryID, tp.PRNumber)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return nil, false, errors.New("task PR observation conflict did not resolve to an existing row")
	}
	if existing.DetachedAt != nil {
		return existing, false, ErrTaskPRObservationSuppressed
	}
	return existing, false, nil
}

func prepareTaskPRObservation(observation *TaskPR) (*TaskPR, error) {
	if observation == nil || strings.TrimSpace(observation.TaskID) == "" ||
		strings.TrimSpace(observation.RepositoryID) == "" || observation.PRNumber <= 0 {
		return nil, errors.New("observation requires task, repository and positive PR number")
	}
	tp := *observation
	if tp.Source == "" {
		tp.Source = TaskPRSourceObservation
	}
	if tp.Source != TaskPRSourceObservation {
		return nil, errors.New("observation source is required")
	}
	if tp.ID == "" {
		tp.ID = uuid.NewString()
	}
	if tp.CreatedAt.IsZero() {
		tp.CreatedAt = time.Now().UTC()
	}
	tp.UpdatedAt = time.Now().UTC()
	tp.WorkflowAttentionJSON = marshalWorkflowAttention(tp.WorkflowAttention)
	tp.CheckSummaryJSON = marshalCheckSummary(tp.CheckSummary)
	return &tp, nil
}

func insertTaskPRObservationTx(ctx context.Context, tx *sqlx.Tx, tp *TaskPR) (bool, error) {
	values := taskPRValues(tp)
	columnCount := taskPRColumnCount()
	if len(values) != columnCount {
		return false, fmt.Errorf("task PR insert arity mismatch: %d columns, %d values", columnCount, len(values))
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", columnCount), ",")
	result, err := tx.ExecContext(ctx, tx.Rebind(
		`INSERT INTO github_task_prs (`+taskPRColumns+`) VALUES (`+placeholders+`)
		 ON CONFLICT(task_id, repository_id, pr_number) DO NOTHING`), values...)
	if err != nil {
		return false, fmt.Errorf("insert task PR observation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// AdoptTaskPRObservationForWatch transitions an active observation association
// to watch ownership inside one transaction. The row identity is preserved; a
// detached tombstone is never adopted or resurrected.
func (s *Store) AdoptTaskPRObservationForWatch(
	ctx context.Context, taskID, repositoryID string, prNumber int,
) (*TaskPR, bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := getTaskPRByRepoAndNumberTx(ctx, tx, taskID, repositoryID, prNumber)
	if err != nil {
		return nil, false, err
	}
	adopted, changed, err := adoptTaskPRObservationForWatchTx(ctx, tx, row)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return adopted, changed, nil
}

func adoptTaskPRObservationForWatchTx(
	ctx context.Context, tx *sqlx.Tx, row *TaskPR,
) (*TaskPR, bool, error) {
	if row == nil || row.DetachedAt != nil || row.Source != TaskPRSourceObservation {
		return row, false, nil
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE github_task_prs SET source = ?, updated_at = ?
		WHERE id = ? AND source = ? AND detached_at IS NULL`),
		TaskPRSourceWatch, now, row.ID, TaskPRSourceObservation)
	if err != nil {
		return nil, false, fmt.Errorf("adopt task PR observation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	if affected == 1 {
		adopted := *row
		adopted.Source = TaskPRSourceWatch
		adopted.UpdatedAt = now
		return &adopted, true, nil
	}
	fresh, err := getTaskPRByRepoAndNumberTx(ctx, tx, row.TaskID, row.RepositoryID, row.PRNumber)
	if err != nil {
		return nil, false, err
	}
	return fresh, false, nil
}
