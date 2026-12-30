package service

import (
	"context"
	"path/filepath"

	"github.com/kandev/kandev/internal/task/models"
)

type taskArtifactCleaner interface {
	RemoveTaskArtifacts(ctx context.Context, taskID, taskDirName string) error
}

// prepareTaskDirectoryCleanup handles the task root before worktrees go away:
// archive records it for removal, deletion drops only its artifact folder.
func (s *Service) prepareTaskDirectoryCleanup(ctx context.Context, job *models.TaskResourceCleanupJob, snapshot *taskResourceCleanupSnapshot) error {
	if taskResourceCleanupDeletesTask(job.Trigger) {
		return s.removeDeletedTaskArtifacts(ctx, job.TaskID, snapshot)
	}
	return s.captureArchiveTaskDirectory(ctx, job, snapshot)
}

func (s *Service) removeDeletedTaskArtifacts(ctx context.Context, taskID string, snapshot *taskResourceCleanupSnapshot) error {
	cleaner, ok := s.worktreeCleanup.(taskArtifactCleaner)
	env := snapshot.TaskEnvironment
	if !ok || env == nil || env.TaskID != taskID || env.ExecutorType != taskDirectoryExecutorType {
		return nil
	}
	current, err := s.taskEnvironmentCleanupOwnershipIsCurrent(ctx, env)
	if err != nil || !current {
		return err
	}
	shared, err := s.hasActiveOtherTaskSessionsForEnvironment(ctx, taskID, env)
	if err != nil || shared {
		return err
	}
	name := env.TaskDirName
	for _, wt := range snapshot.Worktrees {
		if name == "" && wt != nil && wt.TaskID == taskID {
			name = filepath.Base(filepath.Dir(wt.Path))
		}
	}
	if name == "" {
		return nil
	}
	return cleaner.RemoveTaskArtifacts(ctx, taskID, name)
}
