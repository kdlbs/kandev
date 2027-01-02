package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

// BranchRecovery reports, after an unarchive, whether a repo's prior
// worktree branch still exists somewhere and can be picked back up by the
// next session launch. Status values are worktree.BranchStatus*.
type BranchRecovery struct {
	TaskID         string `json:"task_id"`
	RepositoryID   string `json:"repository_id"`
	RepositoryName string `json:"repository_name"`
	Branch         string `json:"branch"`
	Status         string `json:"status"`
}

// BranchStatusProber reports where a worktree branch still exists.
// Implemented by *worktree.Manager (BranchRecoveryStatus).
type BranchStatusProber interface {
	BranchRecoveryStatus(ctx context.Context, repoPath, branch string) string
}

type ExactBranchStatusProber interface {
	RecoverBranchStatus(ctx context.Context, wt *worktree.Worktree) string
}

type branchRecoveryIdentity struct {
	repositoryID string
	branchSlug   string
}

// RecoverTaskBranches reports the newest record for each attached branch
// identity. A singly attached repository has one identity; multiply attached
// repositories keep one identity per recorded branch slug.
func (s *Service) RecoverTaskBranches(ctx context.Context, taskID string) ([]BranchRecovery, error) {
	attachmentCounts, reposByID, err := s.taskRepositoryRecoveryTargets(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if len(attachmentCounts) == 0 {
		return nil, nil
	}
	worktrees, err := s.branchRecoveryHistory(ctx, taskID)
	if err != nil {
		return nil, err
	}
	latest := latestWorktreePerBranch(attachedBranchHistory(worktrees, attachmentCounts), attachmentCounts)
	if len(latest) == 0 {
		return nil, nil
	}
	out, statusByIdentity, err := s.branchRecoveryEntries(ctx, taskID, latest)
	if err != nil {
		return nil, err
	}
	s.restoreRecoveredCheckoutBranches(ctx, taskID, latest, attachmentCounts, reposByID, statusByIdentity)
	return out, nil
}

func (s *Service) branchRecoveryHistory(ctx context.Context, taskID string) ([]*worktree.Worktree, error) {
	historyProvider, hasHistoryProvider := s.worktreeCleanup.(WorktreeBranchHistoryProvider)
	if !hasHistoryProvider {
		return nil, errors.New("branch recovery is unavailable")
	}
	worktrees, err := historyProvider.ListBranchHistoryByTaskID(ctx, taskID)
	if err != nil {
		s.logger.Warn("branch recovery: failed to list branch history",
			zap.String("task_id", taskID), zap.Error(err))
		return nil, fmt.Errorf("list branch history for task %s: %w", taskID, err)
	}
	return worktrees, nil
}

func (s *Service) branchRecoveryEntries(
	ctx context.Context,
	taskID string,
	latest map[branchRecoveryIdentity]*worktree.Worktree,
) ([]BranchRecovery, map[branchRecoveryIdentity]string, error) {
	exactProber, hasExactProber := s.worktreeCleanup.(ExactBranchStatusProber)
	prober, hasProber := s.worktreeCleanup.(BranchStatusProber)
	if !hasExactProber && !hasProber {
		return nil, nil, errors.New("branch recovery is unavailable")
	}
	statusByIdentity := make(map[branchRecoveryIdentity]string, len(latest))
	out := make([]BranchRecovery, 0, len(latest))
	repositoryNames := s.repositoryNamesByRepoID(ctx, valuesOf(latest))
	for identity, wt := range latest {
		var status string
		if hasExactProber {
			status = exactProber.RecoverBranchStatus(ctx, wt)
		} else {
			status = prober.BranchRecoveryStatus(ctx, wt.RepositoryPath, wt.Branch)
		}
		if status == "" {
			status = worktree.BranchStatusUnknown
		}
		statusByIdentity[identity] = status
		out = append(out, BranchRecovery{
			TaskID:         taskID,
			RepositoryID:   wt.RepositoryID,
			RepositoryName: repositoryNames[wt.RepositoryID],
			Branch:         wt.Branch,
			Status:         status,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RepositoryName != out[j].RepositoryName {
			return out[i].RepositoryName < out[j].RepositoryName
		}
		if out[i].Branch != out[j].Branch {
			return out[i].Branch < out[j].Branch
		}
		return out[i].RepositoryID < out[j].RepositoryID
	})
	return out, statusByIdentity, nil
}

func valuesOf(latest map[branchRecoveryIdentity]*worktree.Worktree) []*worktree.Worktree {
	worktrees := make([]*worktree.Worktree, 0, len(latest))
	for _, wt := range latest {
		worktrees = append(worktrees, wt)
	}
	return worktrees
}

func (s *Service) restoreRecoveredCheckoutBranches(
	ctx context.Context,
	taskID string,
	latest map[branchRecoveryIdentity]*worktree.Worktree,
	attachmentCounts map[string]int,
	reposByID map[string]*models.TaskRepository,
	statusByIdentity map[branchRecoveryIdentity]string,
) {
	restored := false
	for identity, wt := range latest {
		if attachmentCounts[wt.RepositoryID] != 1 {
			continue
		}
		status := statusByIdentity[identity]
		if status != worktree.BranchStatusLocal && status != worktree.BranchStatusRemote {
			continue
		}
		restored = s.restoreCheckoutBranch(ctx, reposByID[wt.RepositoryID], wt.Branch) || restored
	}
	// checkout_branch rides along on task events (taskRepositoriesForEvent),
	// so a successful restore must re-publish task.updated — the unarchive
	// event already went out with the pre-restore repository rows. Mirrors
	// the UpdateRepositoryBaseBranch flow.
	if restored {
		if task, err := s.tasks.GetTask(ctx, taskID); err == nil && task != nil {
			s.publishTaskEvent(ctx, events.TaskUpdated, task, nil)
		}
	}
}

func latestWorktreePerBranch(
	worktrees []*worktree.Worktree,
	attachmentCounts map[string]int,
) map[branchRecoveryIdentity]*worktree.Worktree {
	latest := make(map[branchRecoveryIdentity]*worktree.Worktree)
	for _, wt := range worktrees {
		if wt == nil || wt.RepositoryID == "" || wt.Branch == "" ||
			wt.Status == models.TaskEnvironmentRepoStatusDetached {
			continue
		}
		identity := worktreeRecoveryIdentity(wt, attachmentCounts)
		if current, ok := latest[identity]; !ok || newerRecoveryWorktree(wt, current) {
			latest[identity] = wt
		}
	}
	return latest
}

func worktreeRecoveryIdentity(wt *worktree.Worktree, attachmentCounts map[string]int) branchRecoveryIdentity {
	branchSlug := ""
	if attachmentCounts[wt.RepositoryID] > 1 {
		branchSlug = worktree.SanitizeBranchSlug(wt.BranchSlug)
	}
	return branchRecoveryIdentity{
		repositoryID: wt.RepositoryID,
		branchSlug:   branchSlug,
	}
}

func newerRecoveryWorktree(candidate, current *worktree.Worktree) bool {
	candidateDeleted := isDeletedRecoveryWorktree(candidate)
	currentDeleted := isDeletedRecoveryWorktree(current)
	if candidateDeleted != currentDeleted {
		return !candidateDeleted
	}
	if !candidate.CreatedAt.Equal(current.CreatedAt) {
		return candidate.CreatedAt.After(current.CreatedAt)
	}
	if candidate.ID != current.ID {
		return candidate.ID > current.ID
	}
	return candidate.Branch > current.Branch
}

func isDeletedRecoveryWorktree(wt *worktree.Worktree) bool {
	return wt.Status == worktree.StatusDeleted || wt.DeletedAt != nil
}

func attachedBranchHistory(worktrees []*worktree.Worktree, attachmentCounts map[string]int) []*worktree.Worktree {
	filtered := make([]*worktree.Worktree, 0, len(worktrees))
	for _, wt := range worktrees {
		if wt == nil || attachmentCounts[wt.RepositoryID] == 0 {
			continue
		}
		filtered = append(filtered, wt)
	}
	return filtered
}

func (s *Service) repositoryNamesByRepoID(ctx context.Context, worktrees []*worktree.Worktree) map[string]string {
	names := make(map[string]string)
	for _, wt := range worktrees {
		if wt == nil || wt.RepositoryID == "" {
			continue
		}
		if _, ok := names[wt.RepositoryID]; ok {
			continue
		}
		name := wt.RepositoryID
		if s.repoEntities != nil {
			repository, err := s.repoEntities.GetRepository(ctx, wt.RepositoryID)
			if err != nil {
				s.logger.Warn("branch recovery: failed to load repository name",
					zap.String("task_id", wt.TaskID),
					zap.String("repository_id", wt.RepositoryID), zap.Error(err))
			} else if repository != nil && strings.TrimSpace(repository.Name) != "" {
				name = repository.Name
			}
		}
		names[wt.RepositoryID] = name
	}
	return names
}

func (s *Service) taskRepositoryRecoveryTargets(
	ctx context.Context,
	taskID string,
) (map[string]int, map[string]*models.TaskRepository, error) {
	attachmentCounts := make(map[string]int)
	byID := map[string]*models.TaskRepository{}
	if s.taskRepos == nil {
		return nil, nil, errors.New("task repository reader is unavailable for branch recovery")
	}
	taskRepos, err := s.taskRepos.ListTaskRepositories(ctx, taskID)
	if err != nil {
		s.logger.Warn("branch recovery: failed to list task repositories",
			zap.String("task_id", taskID), zap.Error(err))
		return nil, nil, fmt.Errorf("list task repositories for branch recovery: %w", err)
	}
	for _, tr := range taskRepos {
		if tr != nil && tr.RepositoryID != "" {
			attachmentCounts[tr.RepositoryID]++
		}
	}
	for _, tr := range taskRepos {
		if tr == nil || tr.RepositoryID == "" {
			continue
		}
		if attachmentCounts[tr.RepositoryID] > 1 {
			continue
		}
		byID[tr.RepositoryID] = tr
	}
	return attachmentCounts, byID, nil
}

// restoreCheckoutBranch writes the recovered branch back as the task
// repository's checkout_branch so the next session launch checks it out
// (executor CheckoutBranch flow) instead of creating a new branch. An
// already-set checkout_branch (e.g. a PR head) is never overwritten.
// Returns whether the row was updated.
func (s *Service) restoreCheckoutBranch(ctx context.Context, tr *models.TaskRepository, branch string) bool {
	if tr == nil || tr.CheckoutBranch != "" || branch == "" {
		return false
	}
	tr.CheckoutBranch = branch
	if err := s.taskRepos.UpdateTaskRepository(ctx, tr); err != nil {
		s.logger.Warn("branch recovery: failed to restore checkout_branch",
			zap.String("task_id", tr.TaskID),
			zap.String("repository_id", tr.RepositoryID),
			zap.String("branch", branch),
			zap.Error(err))
		return false
	}
	return true
}
