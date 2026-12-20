package sqlite

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// Match the earliest live registration chosen by dedupeRepositoriesByIdentity,
// even when only a later registration has task associations.
func (r *Repository) repositoryUsageIDs(ctx context.Context, workspaceID string) (map[string]string, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT id, local_path, provider, provider_scope, provider_repo_id,
		       provider_host, provider_owner, provider_name
		FROM repositories
		WHERE workspace_id = ? AND deleted_at IS NULL
		ORDER BY created_at, id`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	winners := make(map[string]string)
	ids := make(map[string]string)
	for rows.Next() {
		var repo models.Repository
		if err := rows.Scan(&repo.ID, &repo.LocalPath, &repo.Provider, &repo.ProviderScope, &repo.ProviderRepoID,
			&repo.ProviderHost, &repo.ProviderOwner, &repo.ProviderName); err != nil {
			return nil, err
		}
		key := repo.IdentityKey()
		if _, ok := winners[key]; !ok {
			winners[key] = repo.ID
		}
		ids[repo.ID] = winners[key]
	}
	return ids, rows.Err()
}

func (r *Repository) ListRepositoryUsage(ctx context.Context, workspaceID, actorID string) ([]models.RepositoryUsage, error) {
	ids, err := r.repositoryUsageIDs(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT tr.task_id, tr.repository_id, tr.created_at
		FROM tasks t
		JOIN task_repositories tr ON tr.task_id = t.id
		JOIN repositories r ON r.id = tr.repository_id
		WHERE t.workspace_id = ? AND t.executor_actor_user_id = ? AND t.is_ephemeral = 0
		  AND r.workspace_id = ? AND r.deleted_at IS NULL
		ORDER BY tr.task_id, tr.created_at`), workspaceID, actorID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// Stream in task order so each repository needs only one previous task ID.
	lastTask := make(map[string]string)
	positions := make(map[string]int)
	usage := make([]models.RepositoryUsage, 0)
	for rows.Next() {
		var taskID, repoID string
		var added time.Time
		if err := rows.Scan(&taskID, &repoID, &added); err != nil {
			return nil, err
		}
		id, ok := ids[repoID]
		if !ok || lastTask[id] == taskID {
			continue
		}
		lastTask[id] = taskID
		i, found := positions[id]
		if !found {
			i = len(usage)
			positions[id] = i
			usage = append(usage, models.RepositoryUsage{RepositoryID: id})
		}
		usage[i].TaskCount++
		if added.After(usage[i].LastUsedAt) {
			usage[i].LastUsedAt = added.UTC()
		}
	}
	return usage, rows.Err()
}
