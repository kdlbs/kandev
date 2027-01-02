package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
	"go.uber.org/zap"
)

const archivePreflightInspectionTimeout = 5 * time.Second

type TaskArchivePreflight struct {
	Repositories    []TaskArchivePreflightRepository `json:"repositories"`
	BlockedSubtasks int                              `json:"blocked_subtasks"`
}

type TaskArchivePreflightRepository struct {
	RepositoryID string `json:"repository_id"`
	Name         string `json:"name"`
	Branch       string `json:"branch,omitempty"`
	State        string `json:"state"`
	ChangedFiles int    `json:"changed_files"`
}

type worktreeReferenceCountError struct {
	WorktreeID string
	Err        error
}

func (e *worktreeReferenceCountError) Error() string {
	return fmt.Sprintf("count active references for worktree %s: %v", e.WorktreeID, e.Err)
}

func (e *worktreeReferenceCountError) Unwrap() error { return e.Err }

func (s *Service) GetTaskArchivePreflight(
	ctx context.Context,
	taskID string,
) (TaskArchivePreflight, error) {
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		return TaskArchivePreflight{}, err
	}
	if task == nil {
		return TaskArchivePreflight{}, repoerrors.ErrTaskNotFound
	}

	children, err := s.tasks.ListChildren(ctx, taskID)
	if err != nil {
		return TaskArchivePreflight{}, fmt.Errorf("list task children for archive preflight: %w", err)
	}
	result := TaskArchivePreflight{Repositories: []TaskArchivePreflightRepository{}}
	result.BlockedSubtasks = s.blockedArchiveSubtaskCount(ctx, taskID, children)

	provider, ok := s.worktreeCleanup.(WorktreeProvider)
	if !ok {
		return TaskArchivePreflight{}, errors.New("worktree inventory is unavailable")
	}
	worktrees, err := provider.GetAllByTaskID(ctx, taskID)
	if err != nil {
		return TaskArchivePreflight{}, fmt.Errorf("list task worktrees for archive preflight: %w", err)
	}
	if len(worktrees) == 0 {
		return result, nil
	}

	sessions, err := s.sessions.ListActiveTaskSessionsByTaskID(ctx, taskID)
	if err != nil {
		return TaskArchivePreflight{}, fmt.Errorf("list active task sessions for archive preflight: %w", err)
	}
	repositoryNames := s.archivePreflightRepositoryNames(ctx, worktrees)
	result.Repositories = s.archivePreflightWorktreeEntries(ctx, taskID, sessions, worktrees, repositoryNames)
	return result, nil
}

func (s *Service) blockedArchiveSubtaskCount(
	ctx context.Context,
	parentID string,
	children []*models.Task,
) int {
	count := 0
	for _, child := range children {
		blocked, err := isUnmaterializedInheritParentChild(ctx, s.taskEnvironments, child)
		if err != nil {
			s.logger.Warn("check child task environment for archive preflight failed",
				zap.String("task_id", child.ID), zap.String("parent_task_id", parentID), zap.Error(err))
			continue
		}
		if blocked {
			count++
		}
	}
	return count
}

func (s *Service) archivePreflightRepositoryNames(
	ctx context.Context,
	worktrees []*worktree.Worktree,
) map[string]string {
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
			if err == nil && repository != nil && strings.TrimSpace(repository.Name) != "" {
				name = repository.Name
			} else if err != nil {
				s.logger.Warn("load repository name for archive preflight failed",
					zap.String("repository_id", wt.RepositoryID), zap.Error(err))
			}
		}
		names[wt.RepositoryID] = name
	}
	return names
}

func (s *Service) archivePreflightWorktreeEntries(
	ctx context.Context,
	taskID string,
	sessions []*models.TaskSession,
	worktrees []*worktree.Worktree,
	repositoryNames map[string]string,
) []TaskArchivePreflightRepository {
	recordedByRepository := make(map[string]int)
	for _, wt := range worktrees {
		if wt != nil && wt.ID != "" && wt.RepositoryID != "" {
			recordedByRepository[wt.RepositoryID]++
		}
	}

	eligible, referenceErrors := s.filterSharedWorktreesForTaskCleanup(ctx, taskID, sessions, append([]*worktree.Worktree(nil), worktrees...))
	eligibleIDs := make(map[string]struct{}, len(eligible))
	for _, wt := range eligible {
		if wt != nil && wt.ID != "" {
			eligibleIDs[wt.ID] = struct{}{}
		}
	}
	unknownIDs := archivePreflightReferenceErrors(referenceErrors)
	inspector, canInspect := s.worktreeCleanup.(WorktreeDirtyInspector)
	inspectionCtx, cancel := context.WithTimeout(ctx, archivePreflightInspectionTimeout)
	defer cancel()

	entries := make([]TaskArchivePreflightRepository, 0, len(unknownIDs)+len(eligibleIDs))
	added := make(map[string]struct{}, len(unknownIDs)+len(eligibleIDs))
	for _, wt := range worktrees {
		if !archivePreflightWorktreeNeedsEntry(wt, added) {
			continue
		}
		entry, include := s.archivePreflightEntryForWorktree(
			inspectionCtx,
			wt,
			repositoryNames,
			recordedByRepository,
			eligibleIDs,
			unknownIDs,
			inspector,
			canInspect,
		)
		if include {
			entries = append(entries, entry)
			added[wt.ID] = struct{}{}
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Name != entries[j].Name {
			return entries[i].Name < entries[j].Name
		}
		if entries[i].Branch != entries[j].Branch {
			return entries[i].Branch < entries[j].Branch
		}
		return entries[i].RepositoryID < entries[j].RepositoryID
	})
	return entries
}

func archivePreflightWorktreeNeedsEntry(wt *worktree.Worktree, added map[string]struct{}) bool {
	if wt == nil || wt.ID == "" || wt.RepositoryID == "" {
		return false
	}
	_, exists := added[wt.ID]
	return !exists
}

func (s *Service) archivePreflightEntryForWorktree(
	ctx context.Context,
	wt *worktree.Worktree,
	repositoryNames map[string]string,
	recordedByRepository map[string]int,
	eligibleIDs map[string]struct{},
	unknownIDs map[string]struct{},
	inspector WorktreeDirtyInspector,
	canInspect bool,
) (TaskArchivePreflightRepository, bool) {
	if _, failed := unknownIDs[wt.ID]; failed {
		return archivePreflightEntry(wt, repositoryNames, recordedByRepository, "unknown", 0), true
	}
	if _, ok := eligibleIDs[wt.ID]; !ok {
		return TaskArchivePreflightRepository{}, false
	}
	if !canInspect || ctx.Err() != nil {
		return archivePreflightEntry(wt, repositoryNames, recordedByRepository, "unknown", 0), true
	}
	dirty, err := inspector.InspectDirtyWorktrees(ctx, []*worktree.Worktree{wt})
	if err != nil {
		return archivePreflightEntry(wt, repositoryNames, recordedByRepository, "unknown", 0), true
	}
	changedFiles := dirtyFileCountForWorktree(dirty, wt.ID)
	if changedFiles == 0 {
		return TaskArchivePreflightRepository{}, false
	}
	return archivePreflightEntry(wt, repositoryNames, recordedByRepository, "dirty", changedFiles), true
}

func archivePreflightReferenceErrors(referenceErrors []error) map[string]struct{} {
	unknownIDs := make(map[string]struct{}, len(referenceErrors))
	for _, err := range referenceErrors {
		var referenceErr *worktreeReferenceCountError
		if errors.As(err, &referenceErr) {
			unknownIDs[referenceErr.WorktreeID] = struct{}{}
		}
	}
	return unknownIDs
}

func archivePreflightEntry(
	wt *worktree.Worktree,
	repositoryNames map[string]string,
	recordedByRepository map[string]int,
	state string,
	changedFiles int,
) TaskArchivePreflightRepository {
	entry := TaskArchivePreflightRepository{
		RepositoryID: wt.RepositoryID,
		Name:         repositoryNames[wt.RepositoryID],
		State:        state,
		ChangedFiles: changedFiles,
	}
	if entry.Name == "" {
		entry.Name = wt.RepositoryID
	}
	if recordedByRepository[wt.RepositoryID] > 1 {
		entry.Branch = wt.Branch
	}
	return entry
}

func dirtyFileCountForWorktree(dirty []worktree.DirtyWorktree, worktreeID string) int {
	for _, result := range dirty {
		if result.WorktreeID == worktreeID {
			return len(result.DirtyFiles)
		}
	}
	return 0
}
