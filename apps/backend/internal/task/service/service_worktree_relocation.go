package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
)

const gitWorktreeToken = "worktree"

// errRelocationDeferred reports that a missing adopted root was left untouched
// because a recovery claim owns the environment rows.
var errRelocationDeferred = errors.New("worktree relocation deferred by a recovery claim")

type movedWorktreeCandidate struct {
	path   string
	branch string
}

// ReconcileMovedWorktrees relocates active adopted roots whose recorded path is
// gone and whose branch is checked out at another linked worktree inside the
// task workspace. It runs a host-side Git worktree list and never retires rows.
func (s *Service) ReconcileMovedWorktrees(ctx context.Context, taskID string) error {
	if taskID == "" || s.taskEnvironments == nil {
		return nil
	}
	unlock := s.lockWorkspaceSources(taskID)
	defer unlock()
	environment, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("load task environment for worktree relocation: %w", err)
	}
	if environment == nil || !supportsWorktreeAdoption(environment.ExecutorType) {
		return nil
	}
	rows, err := s.taskEnvironments.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil {
		return fmt.Errorf("list environment repositories: %w", err)
	}
	_, err = s.relocateAdoptedWorktreeRoots(ctx, taskID, environment, rows, s.hostMovedWorktreeCandidates)
	if errors.Is(err, errRelocationDeferred) {
		return nil
	}
	return err
}

func (s *Service) relocateObservedAdoptedRoots(
	ctx context.Context,
	payload *events.WorktreeInventoryData,
	environment *models.TaskEnvironment,
) (bool, error) {
	if payload == nil || environment == nil {
		return false, nil
	}
	unlock := s.lockWorkspaceSources(payload.TaskID)
	defer unlock()
	rows, err := s.taskEnvironments.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil {
		return false, fmt.Errorf("list environment repositories: %w", err)
	}
	candidates := payloadWorktreeCandidates(payload)
	candidatesFor := func(_ context.Context, row *models.TaskEnvironmentRepo, commonDir string) ([]movedWorktreeCandidate, error) {
		if payload.CommonDir != "" && !sameResolvedPath(payload.CommonDir, commonDir) {
			return nil, nil
		}
		out := make([]movedWorktreeCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.branch != "" && candidate.branch != row.WorktreeBranch {
				continue
			}
			out = append(out, candidate)
		}
		return out, nil
	}
	return s.relocateAdoptedWorktreeRoots(ctx, payload.TaskID, environment, rows, candidatesFor)
}

func payloadWorktreeCandidates(payload *events.WorktreeInventoryData) []movedWorktreeCandidate {
	candidates := make([]movedWorktreeCandidate, 0, len(payload.Entries))
	for _, entry := range payload.Entries {
		resolved, err := filepath.EvalSymlinks(filepath.Clean(entry.Path))
		if err != nil {
			continue
		}
		candidates = append(candidates, movedWorktreeCandidate{path: resolved, branch: entry.Branch})
	}
	return candidates
}

func (s *Service) relocateAdoptedWorktreeRoots(
	ctx context.Context,
	taskID string,
	environment *models.TaskEnvironment,
	rows []*models.TaskEnvironmentRepo,
	candidatesFor func(context.Context, *models.TaskEnvironmentRepo, string) ([]movedWorktreeCandidate, error),
) (bool, error) {
	if !slices.ContainsFunc(rows, movedAdoptedRootIsMissing) {
		return false, nil
	}
	claimed, err := s.environmentHasRecoveryClaim(ctx, environment.ID)
	if err != nil {
		return false, err
	}
	if claimed {
		return false, errRelocationDeferred
	}
	root, err := s.taskWorkspaceRoot(environment, rows)
	if err != nil {
		return false, nil
	}
	changed := false
	for _, row := range rows {
		if !movedAdoptedRootIsMissing(row) {
			continue
		}
		moved, moveErr := s.relocateAdoptedRootRow(ctx, taskID, environment, root, rows, row, candidatesFor)
		if moveErr != nil {
			return changed, moveErr
		}
		changed = changed || moved
	}
	return changed, nil
}

func (s *Service) environmentHasRecoveryClaim(ctx context.Context, environmentID string) (bool, error) {
	reader, ok := s.taskEnvironments.(taskrepository.TaskEnvironmentRecoveryClaimReader)
	if !ok {
		return false, nil
	}
	claim, err := reader.GetTaskEnvironmentRecoveryClaim(ctx, environmentID)
	if err != nil {
		return false, fmt.Errorf("read environment recovery claim: %w", err)
	}
	return claim != nil, nil
}

func movedAdoptedRootIsMissing(row *models.TaskEnvironmentRepo) bool {
	if !taskEnvironmentRepoActive(row) || row.WorktreeOrigin != models.WorktreeOriginAdopted || row.WorktreePath == "" {
		return false
	}
	_, err := os.Stat(row.WorktreePath)
	return errors.Is(err, os.ErrNotExist)
}

func (s *Service) relocateAdoptedRootRow(
	ctx context.Context,
	taskID string,
	environment *models.TaskEnvironment,
	root string,
	rows []*models.TaskEnvironmentRepo,
	row *models.TaskEnvironmentRepo,
	candidatesFor func(context.Context, *models.TaskEnvironmentRepo, string) ([]movedWorktreeCandidate, error),
) (bool, error) {
	commonDir, err := s.adoptedRootCommonDir(ctx, row)
	if err != nil || commonDir == "" {
		return false, nil
	}
	candidates, err := candidatesFor(ctx, row, commonDir)
	if err != nil {
		return false, err
	}
	target, ok := s.selectMovedWorktreeCandidate(ctx, taskID, root, row, rows, commonDir, candidates)
	if !ok {
		return false, nil
	}
	taskRepo := s.taskRepositoryForEnvironmentRow(ctx, taskID, row)
	if taskRepo == nil {
		return false, nil
	}
	relativePath, err := relativeWorkspacePath(root, target)
	if err != nil {
		return false, nil
	}
	if err := s.commitRelocatedAdoptedRoot(ctx, taskID, environment, rows, row, taskRepo, target, relativePath); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) adoptedRootCommonDir(ctx context.Context, row *models.TaskEnvironmentRepo) (string, error) {
	if row.WorktreeSourceCommonDir != "" {
		if resolved, err := filepath.EvalSymlinks(filepath.Clean(row.WorktreeSourceCommonDir)); err == nil {
			return resolved, nil
		}
		return filepath.Clean(row.WorktreeSourceCommonDir), nil
	}
	repository, err := s.repoEntities.GetRepository(ctx, row.RepositoryID)
	if err != nil || repository == nil {
		return "", err
	}
	return repositoryCommonDir(ctx, repository, row)
}

func (s *Service) selectMovedWorktreeCandidate(
	ctx context.Context,
	taskID string,
	root string,
	row *models.TaskEnvironmentRepo,
	rows []*models.TaskEnvironmentRepo,
	commonDir string,
	candidates []movedWorktreeCandidate,
) (string, bool) {
	found := map[string]struct{}{}
	for _, candidate := range candidates {
		path := strings.TrimSpace(candidate.path)
		if path == "" || sameResolvedPath(path, row.WorktreePath) {
			continue
		}
		if environmentRepoByPath(rows, path) != nil {
			continue
		}
		detached, err := s.isWorktreeDetached(ctx, taskID, path)
		if err != nil || detached {
			continue
		}
		state, err := s.resolveAdoptionCandidate(ctx, root, path)
		if err != nil {
			continue
		}
		if state.Branch != row.WorktreeBranch || !sameResolvedPath(state.CommonDir, commonDir) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
		if err != nil {
			continue
		}
		found[resolved] = struct{}{}
	}
	if len(found) != 1 {
		return "", false
	}
	for path := range found {
		return path, true
	}
	return "", false
}

func (s *Service) commitRelocatedAdoptedRoot(
	ctx context.Context,
	taskID string,
	environment *models.TaskEnvironment,
	rows []*models.TaskEnvironmentRepo,
	row *models.TaskEnvironmentRepo,
	taskRepo *models.TaskRepository,
	newPath string,
	relativePath string,
) error {
	store, ok := s.taskEnvironments.(taskrepository.TaskDetachedWorktreeRepository)
	if !ok {
		return fmt.Errorf("relocate repository attachment: relocation storage is unavailable")
	}
	oldPath := row.WorktreePath
	if err := store.RelocateTaskRepositoryAttachment(ctx, taskID, taskRepo.ID, row.ID, newPath, relativePath); err != nil {
		return fmt.Errorf("relocate repository attachment: %w", err)
	}
	row.WorktreePath = newPath
	row.WorkspaceRelativePath = relativePath
	taskRepo.WorkspaceRelativePath = relativePath
	s.moveNestedExclusionAfterRelocation(ctx, rows, oldPath, newPath)
	s.PublishTaskUpdatedByID(context.WithoutCancel(ctx), taskID)
	s.rescanAdoptedWorkspace(context.WithoutCancel(ctx), taskID, environment)
	s.logger.Info("relocated adopted worktree root",
		zap.String("task_id", taskID),
		zap.String("task_environment_id", environment.ID),
		zap.String("task_repository_id", taskRepo.ID),
		zap.String("from", oldPath),
		zap.String("to", newPath),
		zap.String("branch", row.WorktreeBranch))
	return nil
}

func (s *Service) moveNestedExclusionAfterRelocation(ctx context.Context, rows []*models.TaskEnvironmentRepo, oldPath, newPath string) {
	background := context.WithoutCancel(ctx)
	s.removeNestedWorkspaceExclusion(background, rows, oldPath)
	if _, err := s.ensureNestedWorkspaceExclusion(background, rows, newPath); err != nil {
		s.logger.Warn("relocated worktree is nested in a checkout without an effective exclusion",
			zap.String("path", newPath), zap.Error(err))
	}
}

func (s *Service) hostMovedWorktreeCandidates(ctx context.Context, row *models.TaskEnvironmentRepo, commonDir string) ([]movedWorktreeCandidate, error) {
	output, err := runGitValue(ctx, commonDir, gitWorktreeToken, "list", "--porcelain", "-z")
	if err != nil {
		return nil, fmt.Errorf("list host worktrees: %w", err)
	}
	return parseHostWorktreeCandidates(output, row.WorktreeBranch), nil
}

func parseHostWorktreeCandidates(output, branch string) []movedWorktreeCandidate {
	records := parseHostWorktreePorcelain(output)
	candidates := make([]movedWorktreeCandidate, 0, len(records))
	for _, record := range records {
		if record.path == "" || record.bare || record.prunable || record.detached {
			continue
		}
		name := strings.TrimPrefix(record.branch, "refs/heads/")
		if name == "" || name != branch {
			continue
		}
		candidates = append(candidates, movedWorktreeCandidate{path: record.path, branch: name})
	}
	return candidates
}

type hostWorktreeRecord struct {
	path     string
	branch   string
	bare     bool
	prunable bool
	detached bool
}

func parseHostWorktreePorcelain(output string) []hostWorktreeRecord {
	var records []hostWorktreeRecord
	var current hostWorktreeRecord
	started := false
	flush := func() {
		if started {
			records = append(records, current)
		}
		current = hostWorktreeRecord{}
		started = false
	}
	for _, field := range strings.Split(output, "\x00") {
		if field == "" {
			flush()
			continue
		}
		key, value, _ := strings.Cut(field, " ")
		switch key {
		case gitWorktreeToken:
			flush()
			started = true
			current.path = value
		case "branch":
			current.branch = value
		case "detached":
			current.detached = true
		case "bare":
			current.bare = true
		case "prunable":
			current.prunable = true
		}
	}
	flush()
	return records
}
