package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	kandevdb "github.com/kdlbs/kandev/apps/backend/internal/db"
)

var (
	// ErrSourceIssueLinkConflict reports a task that already has a different
	// source-issue association.
	ErrSourceIssueLinkConflict = errors.New("plugin source issue link conflict")
	// ErrSourceIssueLinkNotFound reports a task without a source-issue link.
	ErrSourceIssueLinkNotFound = errors.New("plugin source issue link was not found")
	// ErrSourceIssueLinkTaskNotFound reports a task that does not exist in the
	// requested workspace.
	ErrSourceIssueLinkTaskNotFound = errors.New("plugin source issue link task was not found")
	// ErrSourceIssueLinkStale reports a task version that changed after the
	// caller observed it.
	ErrSourceIssueLinkStale = errors.New("plugin source issue link task version changed")
)

// SourceIssueLink binds one task to one external issue through the plugin
// installation that declared and linked it.
type SourceIssueLink struct {
	WorkspaceID    string `db:"workspace_id"`
	TaskID         string `db:"task_id"`
	Provider       string `db:"provider"`
	InstallationID string `db:"installation_id"`
	SourceID       string `db:"source_id"`
	SourceURL      string `db:"source_url"`
	CreatedAt      string `db:"created_at"`
	UpdatedAt      string `db:"updated_at"`
}

const sourceIssueLinkColumns = `workspace_id, task_id, provider, installation_id, source_id, source_url, created_at, updated_at`

func (s *CommandStore) initSourceIssueLinkSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS plugin_task_source_issue_links (
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			installation_id TEXT NOT NULL,
			source_id TEXT NOT NULL,
			source_url TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (workspace_id, task_id),
			FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE CASCADE
		);
	`)
	return err
}

// LinkTaskSourceIssue inserts the first association for a task. An identical
// replay returns the stored link; a different association conflicts. The task
// row must exist in the same workspace at expectedTaskVersion. An empty
// expected version skips the version fence for internal callers.
func (s *CommandStore) LinkTaskSourceIssue(ctx context.Context, link SourceIssueLink, expectedTaskVersion string) (SourceIssueLink, bool, error) {
	if err := validateSourceIssueLink(link); err != nil {
		return SourceIssueLink{}, false, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return SourceIssueLink{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := kandevdb.LockTaskRowInTx(ctx, tx, s.db.DriverName(), link.TaskID); err != nil {
		if errors.Is(err, kandevdb.ErrTaskRowNotFound) {
			return SourceIssueLink{}, false, ErrSourceIssueLinkTaskNotFound
		}
		return SourceIssueLink{}, false, err
	}
	var updatedAt time.Time
	err = tx.GetContext(ctx, &updatedAt, tx.Rebind(`
		SELECT updated_at FROM tasks WHERE id = ? AND workspace_id = ?
	`), link.TaskID, link.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceIssueLink{}, false, ErrSourceIssueLinkTaskNotFound
	}
	if err != nil {
		return SourceIssueLink{}, false, err
	}
	if expectedTaskVersion != "" && updatedAt.UTC().Format(time.RFC3339Nano) != expectedTaskVersion {
		return SourceIssueLink{}, false, ErrSourceIssueLinkStale
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO plugin_task_source_issue_links (`+sourceIssueLinkColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, task_id) DO NOTHING
	`), link.WorkspaceID, link.TaskID, link.Provider, link.InstallationID, link.SourceID, link.SourceURL, now, now)
	if err != nil {
		return SourceIssueLink{}, false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return SourceIssueLink{}, false, err
	}
	stored, err := getTaskSourceIssueLink(ctx, tx, link.WorkspaceID, link.TaskID)
	if err != nil {
		return SourceIssueLink{}, false, err
	}
	if !sameSourceIssueLink(stored, link) {
		return SourceIssueLink{}, false, ErrSourceIssueLinkConflict
	}
	if err := tx.Commit(); err != nil {
		return SourceIssueLink{}, false, err
	}
	return stored, affected == 0, nil
}

// GetTaskSourceIssueLink returns the plugin-owned link for a task.
func (s *CommandStore) GetTaskSourceIssueLink(ctx context.Context, workspaceID, taskID string) (SourceIssueLink, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(taskID) == "" {
		return SourceIssueLink{}, errors.New("plugin source issue link: workspace id and task id are required")
	}
	return getTaskSourceIssueLink(ctx, s.ro, workspaceID, taskID)
}

func getTaskSourceIssueLink(ctx context.Context, queryer sqlx.ExtContext, workspaceID, taskID string) (SourceIssueLink, error) {
	var link SourceIssueLink
	err := sqlx.GetContext(ctx, queryer, &link, queryer.Rebind(`
		SELECT `+sourceIssueLinkColumns+`
		FROM plugin_task_source_issue_links WHERE workspace_id = ? AND task_id = ?
	`), workspaceID, taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceIssueLink{}, ErrSourceIssueLinkNotFound
	}
	return link, err
}

// DeleteTaskSourceIssueLink removes one association. It exists for task
// cleanup and store conformance; the Host does not expose relinking.
func (s *CommandStore) DeleteTaskSourceIssueLink(ctx context.Context, workspaceID, taskID string) error {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(taskID) == "" {
		return errors.New("plugin source issue link: workspace id and task id are required")
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		DELETE FROM plugin_task_source_issue_links WHERE workspace_id = ? AND task_id = ?
	`), workspaceID, taskID)
	return err
}

func validateSourceIssueLink(link SourceIssueLink) error {
	for name, value := range map[string]string{
		"workspace_id": link.WorkspaceID, "task_id": link.TaskID, "provider": link.Provider,
		"installation_id": link.InstallationID, "source_id": link.SourceID, "source_url": link.SourceURL,
	} {
		if strings.TrimSpace(value) == "" || len(value) > 4096 || strings.ContainsRune(value, '\x00') {
			return fmt.Errorf("plugin source issue link: invalid %s", name)
		}
	}
	return nil
}

func sameSourceIssueLink(a, b SourceIssueLink) bool {
	return a.WorkspaceID == b.WorkspaceID && a.TaskID == b.TaskID && a.Provider == b.Provider &&
		a.InstallationID == b.InstallationID && a.SourceID == b.SourceID && a.SourceURL == b.SourceURL
}
