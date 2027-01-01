package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/user/models"
)

var _ RepositoryRecentUseRepository = (*sqliteRepository)(nil)

const repositoryRecentUseColumns = `user_id, workspace_id, repository_ids, revision, updated_at`

func (r *sqliteRepository) GetRepositoryRecentUse(
	ctx context.Context,
	userID, workspaceID string,
) (*models.RepositoryRecentUse, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT `+repositoryRecentUseColumns+`
		FROM user_repository_recent_use
		WHERE user_id = ? AND workspace_id = ?
	`), userID, workspaceID)
	return scanRepositoryRecentUse(row)
}

func (r *sqliteRepository) ListRepositoryRecentUse(
	ctx context.Context,
	userID string,
) ([]*models.RepositoryRecentUse, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT `+repositoryRecentUseColumns+`
		FROM user_repository_recent_use
		WHERE user_id = ?
		ORDER BY workspace_id ASC
	`), userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	records := make([]*models.RepositoryRecentUse, 0)
	for rows.Next() {
		record, scanErr := scanRepositoryRecentUse(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

func (r *sqliteRepository) UpsertRepositoryRecentUse(
	ctx context.Context,
	record *models.RepositoryRecentUse,
	expectedRevision int64,
) (*models.RepositoryRecentUse, error) {
	if err := validateRepositoryRecentUseRecord(record); err != nil {
		return nil, err
	}
	if expectedRevision < 0 || record.Revision != expectedRevision+1 {
		return nil, errors.New("invalid repository recent-use revision")
	}
	encoded, err := json.Marshal(record.RepositoryIDs)
	if err != nil {
		return nil, fmt.Errorf("marshal repository recent use: %w", err)
	}
	updatedAt := record.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	query := `
		INSERT INTO user_repository_recent_use
			(user_id, workspace_id, repository_ids, revision, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, workspace_id) DO UPDATE SET
			repository_ids = excluded.repository_ids,
			revision = excluded.revision,
			updated_at = excluded.updated_at
		WHERE user_repository_recent_use.revision = ?
		RETURNING ` + repositoryRecentUseColumns
	args := []any{
		record.UserID,
		record.WorkspaceID,
		string(encoded),
		record.Revision,
		updatedAt,
		expectedRevision,
	}
	updated, err := scanRepositoryRecentUse(r.db.QueryRowContext(ctx, r.db.Rebind(query), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRepositoryRecentUseRevisionConflict
	}
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (r *sqliteRepository) DeleteRepositoryRecentUseByWorkspace(ctx context.Context, workspaceID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM user_repository_recent_use WHERE workspace_id = ?
	`), workspaceID)
	return err
}

func validateRepositoryRecentUseRecord(record *models.RepositoryRecentUse) error {
	if record == nil || record.UserID == "" || record.WorkspaceID == "" {
		return errors.New("repository recent-use user and workspace are required")
	}
	if len(record.RepositoryIDs) > models.RepositoryRecentUseMaxRepositories {
		return fmt.Errorf("repository recent-use exceeds %d repositories", models.RepositoryRecentUseMaxRepositories)
	}
	seen := make(map[string]struct{}, len(record.RepositoryIDs))
	for _, repositoryID := range record.RepositoryIDs {
		if repositoryID == "" || len(repositoryID) > models.RepositoryRecentUseMaxIDBytes {
			return errors.New("repository recent-use repository id is invalid")
		}
		if _, exists := seen[repositoryID]; exists {
			return errors.New("repository recent-use repository ids must be distinct")
		}
		seen[repositoryID] = struct{}{}
	}
	return nil
}

func scanRepositoryRecentUse(scanner interface{ Scan(dest ...any) error }) (*models.RepositoryRecentUse, error) {
	record := &models.RepositoryRecentUse{}
	var repositoryIDsJSON string
	if err := scanner.Scan(
		&record.UserID,
		&record.WorkspaceID,
		&repositoryIDsJSON,
		&record.Revision,
		&record.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(repositoryIDsJSON), &record.RepositoryIDs); err != nil {
		return nil, fmt.Errorf("decode repository recent-use ids: %w", err)
	}
	if record.RepositoryIDs == nil {
		record.RepositoryIDs = []string{}
	}
	return record, nil
}
