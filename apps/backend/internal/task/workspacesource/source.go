package workspacesource

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
)

// Repository is the durable task-environment projection needed to resolve
// canonical workspace source sessions.
type Repository interface {
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	ListTaskSessionsByTaskEnvironment(ctx context.Context, environmentID string) ([]*models.TaskSession, error)
	GetTaskSessionWorkspacePathsByTaskEnvironment(ctx context.Context, environmentID string) (map[string]string, error)
}

// Sources describes the canonical task-environment workspace and its eligible
// session sources in stable sibling order.
type Sources struct {
	EnvironmentID   string
	WorkspacePath   string
	WorkspacePaths  map[string]struct{}
	RepositoryCount int
	SessionIDs      []string
}

// MatchesExecution verifies the exact environment and canonical workspace path
// invariants before another session's execution may serve workspace reads.
func (s *Sources) MatchesExecution(taskEnvironmentID, workspacePath string) bool {
	if s == nil || s.EnvironmentID == "" || taskEnvironmentID != s.EnvironmentID {
		return false
	}
	if workspacePath == s.WorkspacePath {
		return true
	}
	_, allowed := s.WorkspacePaths[workspacePath]
	return allowed
}

// Resolve returns the canonical workspace sources for the requested session.
func Resolve(
	ctx context.Context,
	repo Repository,
	requested *models.TaskSession,
	log *logger.Logger,
) (*Sources, bool) {
	if requested == nil || requested.ID == "" {
		return nil, false
	}
	if requested.TaskEnvironmentID == "" {
		debug(log, "cannot resolve task environment for git status",
			zap.String("session_id", requested.ID),
			zap.String("reason", "session_environment_missing"))
		return nil, false
	}
	if repo == nil {
		debug(log, "cannot resolve task environment for git status",
			zap.String("session_id", requested.ID),
			zap.String("reason", "task_repository_unavailable"))
		return nil, false
	}
	env, ok := loadEnvironment(ctx, repo, requested, log)
	if !ok {
		return nil, false
	}
	sessions, recordedPaths, ok := loadCandidates(ctx, repo, requested, env.ID, log)
	if !ok {
		return nil, false
	}
	sourceIDs := collectSourceIDs(sessions, env, recordedPaths, log)
	if len(sourceIDs) == 0 {
		debug(log, "no eligible workspace source for git status",
			zap.String("session_id", requested.ID),
			zap.String("task_environment_id", env.ID),
			zap.String("reason", "no_matching_session"))
		return nil, false
	}
	ordered := orderSourceIDs(sourceIDs, requested.ID)
	debug(log, "resolved task-environment git status sources",
		zap.String("session_id", requested.ID),
		zap.String("task_environment_id", env.ID),
		zap.Int("sources", len(ordered)))
	return &Sources{
		EnvironmentID:   env.ID,
		WorkspacePath:   env.WorkspacePath,
		WorkspacePaths:  workspacePaths(env),
		RepositoryCount: repositoryCount(env),
		SessionIDs:      ordered,
	}, true
}

func loadEnvironment(
	ctx context.Context,
	repo Repository,
	requested *models.TaskSession,
	log *logger.Logger,
) (*models.TaskEnvironment, bool) {
	env, err := repo.GetTaskEnvironment(ctx, requested.TaskEnvironmentID)
	if err != nil {
		debug(log, "cannot resolve task environment for git status",
			zap.String("session_id", requested.ID),
			zap.String("task_environment_id", requested.TaskEnvironmentID),
			zap.String("reason", "environment_lookup_failed"),
			zap.Error(err))
		return nil, false
	}
	if env == nil || env.WorkspacePath == "" {
		debug(log, "cannot resolve canonical workspace for git status",
			zap.String("session_id", requested.ID),
			zap.String("task_environment_id", requested.TaskEnvironmentID),
			zap.String("reason", "canonical_workspace_missing"))
		return nil, false
	}
	return env, true
}

func loadCandidates(
	ctx context.Context,
	repo Repository,
	requested *models.TaskSession,
	environmentID string,
	log *logger.Logger,
) ([]*models.TaskSession, map[string]string, bool) {
	sessions, err := repo.ListTaskSessionsByTaskEnvironment(ctx, environmentID)
	if err != nil {
		debug(log, "cannot load sibling sessions for git status",
			zap.String("session_id", requested.ID),
			zap.String("task_environment_id", environmentID),
			zap.String("reason", "session_lookup_failed"),
			zap.Error(err))
		return nil, nil, false
	}
	recordedPaths, err := repo.GetTaskSessionWorkspacePathsByTaskEnvironment(ctx, environmentID)
	if err != nil {
		debug(log, "cannot load recorded session workspaces for git status",
			zap.String("session_id", requested.ID),
			zap.String("task_environment_id", environmentID),
			zap.String("reason", "workspace_lookup_failed"),
			zap.Error(err))
		return nil, nil, false
	}
	return sessions, recordedPaths, true
}

func collectSourceIDs(
	sessions []*models.TaskSession,
	env *models.TaskEnvironment,
	recordedPaths map[string]string,
	log *logger.Logger,
) []string {
	sourceIDs := make([]string, 0, len(sessions))
	seen := make(map[string]struct{}, len(sessions))
	allowedPaths := workspacePaths(env)
	for _, candidate := range sessions {
		if !eligibleSession(candidate, env.ID, allowedPaths, recordedPaths, log) {
			continue
		}
		if _, exists := seen[candidate.ID]; exists {
			continue
		}
		seen[candidate.ID] = struct{}{}
		sourceIDs = append(sourceIDs, candidate.ID)
	}
	return sourceIDs
}

func eligibleSession(
	candidate *models.TaskSession,
	environmentID string,
	allowedPaths map[string]struct{},
	recordedPaths map[string]string,
	log *logger.Logger,
) bool {
	if candidate == nil {
		return false
	}
	if candidate.TaskEnvironmentID != environmentID {
		debug(log, "rejecting git status source",
			zap.String("source_session_id", candidate.ID),
			zap.String("task_environment_id", environmentID),
			zap.String("reason", "environment_mismatch"))
		return false
	}
	workspacePath, recorded := recordedPaths[candidate.ID]
	if !recorded || workspacePath == "" {
		debug(log, "rejecting git status source",
			zap.String("source_session_id", candidate.ID),
			zap.String("task_environment_id", environmentID),
			zap.String("reason", "workspace_unverified"))
		return false
	}
	if _, allowed := allowedPaths[workspacePath]; !allowed {
		debug(log, "rejecting git status source",
			zap.String("source_session_id", candidate.ID),
			zap.String("task_environment_id", environmentID),
			zap.String("reason", "workspace_mismatch"))
		return false
	}
	return true
}

func orderSourceIDs(sourceIDs []string, requestedID string) []string {
	ordered := make([]string, 0, len(sourceIDs))
	for _, sourceID := range sourceIDs {
		if sourceID == requestedID {
			ordered = append([]string{requestedID}, ordered...)
			continue
		}
		ordered = append(ordered, sourceID)
	}
	return ordered
}

func repositoryCount(env *models.TaskEnvironment) int {
	count := 0
	for _, repo := range env.Repos {
		if repo == nil || repo.WorktreePath == "" || repo.DeletedAt != nil || repo.Status == "failed" || repo.Status == "deleted" {
			continue
		}
		count++
	}
	return count
}

func workspacePaths(env *models.TaskEnvironment) map[string]struct{} {
	paths := map[string]struct{}{env.WorkspacePath: {}}
	for _, repo := range env.Repos {
		if repo == nil || repo.WorktreePath == "" || repo.DeletedAt != nil || repo.Status == "failed" || repo.Status == "deleted" {
			continue
		}
		paths[repo.WorktreePath] = struct{}{}
	}
	return paths
}

func debug(log *logger.Logger, message string, fields ...zap.Field) {
	if log == nil {
		return
	}
	log.Debug(message, fields...)
}
