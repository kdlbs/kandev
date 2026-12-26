package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// transferTaskCreator is a source-workspace record that creates tasks and later
// archives or deletes them by ID. A task names its creator in metadata written
// with the task row, before the creator records the task.
type transferTaskCreator struct {
	table, metadataKey, condition string
}

func transferTaskCreators() []transferTaskCreator {
	// Only the automation that keeps one task per pull request ends that task.
	creators := []transferTaskCreator{{table: transferTableAutomations, metadataKey: "automation_id", condition: " AND continuation_policy = 'reuse_per_pr'"}}
	for _, watch := range []string{
		"github_issue_watch", "github_review_watch", "gitlab_issue_watch", "gitlab_review_watch",
		"jira_issue_watch", "linear_issue_watch", "sentry_issue_watch",
	} {
		// GitHub watches came first and their keys do not name the provider.
		creators = append(creators, transferTaskCreator{table: watch + "es", metadataKey: strings.TrimPrefix(watch, "github_") + "_id"})
	}
	return creators
}

func (r *Repository) presentTransferTaskCreators(ctx context.Context) ([]transferTaskCreator, error) {
	var present []transferTaskCreator
	for _, creator := range transferTaskCreators() {
		columns := []string{"id"}
		if creator.condition != "" {
			columns = append(columns, "continuation_policy")
		}
		ok, err := r.relationHasColumns(ctx, creator.table, columns...)
		if err != nil {
			return nil, err
		}
		if ok {
			present = append(present, creator)
		}
	}
	return present, nil
}

// validateTransferTaskOwner refuses a task whose lifecycle belongs to something
// that stays in the source workspace: a hidden system task, or a task whose
// creator still exists.
func (r *Repository) validateTransferTaskOwner(
	ctx context.Context, tx *sqlx.Tx, creators []transferTaskCreator, taskID string,
) error {
	var task struct {
		Origin   string `db:"origin"`
		Metadata string `db:"metadata"`
	}
	if err := tx.GetContext(ctx, &task, r.db.Rebind(`SELECT COALESCE(origin, '') AS origin,
		COALESCE(CAST(metadata AS TEXT), '') AS metadata FROM tasks WHERE id = ?`), taskID); err != nil {
		return err
	}
	switch task.Origin {
	case models.TaskOriginAutomationRun, models.TaskOriginCoordinator, models.TaskOriginOfficeAgentChat:
		return repositoryTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "task belongs to "+task.Origin)
	}
	if task.Metadata == "" {
		return nil
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(task.Metadata), &metadata); err != nil {
		return repositoryTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "task metadata is unreadable")
	}
	for _, creator := range creators {
		id, _ := metadata[creator.metadataKey].(string)
		if id == "" {
			continue
		}
		var exists bool
		if err := tx.GetContext(ctx, &exists, r.db.Rebind(
			`SELECT EXISTS (SELECT 1 FROM "`+creator.table+`" WHERE id = ?`+creator.condition+`)`), id); err != nil {
			return err
		}
		if exists {
			return repositoryTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "task is owned through "+creator.table)
		}
	}
	return nil
}
