package backendapp

import (
	"context"
	"fmt"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

type reviewWorkspaceInspector interface {
	InspectSessionWorkspaceInfo(ctx context.Context, taskID, sessionID string) (*agentruntime.WorkspaceInfo, error)
}

// localReviewWorkspace returns the checkouts a local review reads: the
// session's current admitted workspace, the same one a workspace execution
// would use. Persisted session paths can be stale, so they are used only when
// no inspector is wired.
func (r reviewSessionReader) localReviewWorkspace(ctx context.Context, session *models.TaskSession) (*models.TaskSession, []*models.TaskEnvironmentRepo, error) {
	if r.workspaces == nil {
		return session, legacyLocalReviewRepositories(session), nil
	}
	info, err := r.workspaces.InspectSessionWorkspaceInfo(ctx, session.TaskID, session.ID)
	if err != nil {
		return nil, nil, err
	}
	if info == nil || info.TaskID != session.TaskID || info.SessionID != session.ID {
		return nil, nil, fmt.Errorf("current review workspace identity changed")
	}
	// localReviewSession already checked the session's executor. Empty is the
	// legacy default local type, also accepted by workspace validation.
	switch info.ExecutorType {
	case "", string(models.ExecutorTypeLocal), string(models.ExecutorTypeWorktree), legacyLocalPCExecutor:
	default:
		return nil, nil, fmt.Errorf("current review workspace is not local")
	}
	view := *session
	repos := make([]*models.TaskEnvironmentRepo, 0, len(info.WorkspaceRepositories))
	for _, repository := range info.WorkspaceRepositories {
		repos = append(repos, &models.TaskEnvironmentRepo{RepositoryID: repository.RepositoryID,
			WorktreePath: repository.WorktreePath, WorkspaceRelativePath: repository.WorkspaceRelativePath})
	}
	if len(repos) == 0 && info.WorkspacePath != "" {
		// An inherited workspace can deliberately have no repository: the old
		// session's repository must not become the comparison identity.
		if session.RepositoryID != "" {
			view.RepositoryID, view.BaseCommitSHA, view.BaseBranch = "", "", ""
		}
		repos = append(repos, &models.TaskEnvironmentRepo{WorktreePath: info.WorkspacePath})
	}
	return &view, repos, nil
}

// legacyLocalReviewRepositories keeps the persisted paths of a session that is
// not bound to a task environment.
func legacyLocalReviewRepositories(session *models.TaskSession) []*models.TaskEnvironmentRepo {
	if len(session.Worktrees) > 0 {
		return session.Worktrees
	}
	if session.WorkspacePath != "" {
		return []*models.TaskEnvironmentRepo{{WorktreePath: session.WorkspacePath, RepositoryID: session.RepositoryID}}
	}
	return nil
}
