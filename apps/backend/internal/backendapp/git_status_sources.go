package backendapp

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/workspacesource"
)

type gitStatusSources struct {
	environmentID   string
	workspacePath   string
	workspacePaths  map[string]struct{}
	repositoryCount int
	sessionIDs      []string
}

func resolveGitStatusSources(
	ctx context.Context,
	taskRepo *sqliterepo.Repository,
	requested *models.TaskSession,
	log *logger.Logger,
) (*gitStatusSources, bool) {
	resolved, ok := workspacesource.Resolve(ctx, taskRepo, requested, log)
	if !ok {
		return nil, false
	}
	return &gitStatusSources{
		environmentID:   resolved.EnvironmentID,
		workspacePath:   resolved.WorkspacePath,
		workspacePaths:  resolved.WorkspacePaths,
		repositoryCount: resolved.RepositoryCount,
		sessionIDs:      resolved.SessionIDs,
	}, true
}

func newestGitStatusSnapshotsByRepository(snapshots []*models.GitSnapshot) map[string]*models.GitSnapshot {
	newest := make(map[string]*models.GitSnapshot)
	for _, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		repositoryName := gitStatusRepositoryName(snapshot)
		current := newest[repositoryName]
		if current == nil || newerGitStatusSnapshot(snapshot, current) {
			newest[repositoryName] = snapshot
		}
	}
	return newest
}

func gitStatusRepositoryName(snapshot *models.GitSnapshot) string {
	if snapshot != nil && snapshot.Metadata != nil {
		if repositoryName, ok := snapshot.Metadata["repository_name"].(string); ok {
			return repositoryName
		}
	}
	return ""
}

func newerGitStatusSnapshot(candidate, current *models.GitSnapshot) bool {
	candidateAt := gitStatusObservationTime(candidate)
	currentAt := gitStatusObservationTime(current)
	if !candidateAt.Equal(currentAt) {
		return candidateAt.After(currentAt)
	}
	if !candidate.CreatedAt.Equal(current.CreatedAt) {
		return candidate.CreatedAt.After(current.CreatedAt)
	}
	return candidate.ID > current.ID
}

func gitStatusObservationTime(snapshot *models.GitSnapshot) time.Time {
	if snapshot != nil && snapshot.Metadata != nil {
		if timestamp, ok := snapshot.Metadata["timestamp"].(string); ok {
			if parsed, err := time.Parse(time.RFC3339Nano, timestamp); err == nil {
				return parsed
			}
		}
	}
	if snapshot == nil {
		return time.Time{}
	}
	return snapshot.CreatedAt
}
