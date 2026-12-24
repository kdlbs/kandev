package environmentsetup

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/securityutil"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// Recover interrupts checks that were running when the backend stopped,
// returns candidate revisions to review, and retries removal of their check
// environments using the stored task IDs. It never searches for environments
// by name.
func (s *Service) Recover(ctx context.Context) error {
	if !s.Enabled() || s.store == nil {
		return nil
	}
	if err := s.recoverStartingRuns(ctx); err != nil {
		return err
	}
	checks, err := s.store.ListRunningEnvironmentSetupChecks(ctx)
	if err != nil {
		return err
	}
	for _, check := range checks {
		if check == nil {
			continue
		}
		s.recoverInterruptedCheck(ctx, check)
	}
	return nil
}

func (s *Service) recoverInterruptedCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) {
	check.Status = taskmodels.EnvironmentSetupCheckInterrupted
	check.ErrorMessage = "the backend restarted during this check"
	now := s.now()
	check.FinishedAt = &now
	if err := s.store.UpdateEnvironmentSetupCheck(ctx, check); err != nil {
		s.logger.Warn("failed to mark interrupted environment check",
			zap.String("check_id", check.ID), zap.Error(err))
	}
	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate && check.RevisionID != "" {
		_ = s.store.UpdateEnvironmentSetupRevisionStatus(ctx, check.RevisionID,
			[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
			taskmodels.EnvironmentSetupRevisionProposed)
	}
	s.removeInterruptedCheckTask(ctx, check)
	s.publishUpdated(ctx, check.ExecutorProfileID)
	s.logger.Info("recovered interrupted environment check",
		zap.String("profile_id", check.ExecutorProfileID), zap.String("check_id", check.ID))
}

func (s *Service) removeInterruptedCheckTask(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) {
	if check.TaskID == "" || s.tasks == nil {
		return
	}
	cleanupCtx, cancel := s.newCleanupContext(ctx)
	err := s.tasks.DeleteTaskWithLifecycle(cleanupCtx, check.TaskID)
	cancel()
	check.CleanupError = ""
	if err != nil && !errors.Is(err, repoerrors.ErrTaskNotFound) {
		check.CleanupError = securityutil.SanitizeCredentialsUnbounded(err.Error())
	}
	if saveErr := s.persistCheckCleanupError(ctx, check.ID, check.CleanupError); saveErr != nil {
		s.logger.Warn("failed to record interrupted check cleanup result",
			zap.String("check_id", check.ID), zap.Error(saveErr))
	}
}

func (s *Service) recoverStartingRuns(ctx context.Context) error {
	runs, err := s.store.ListStartingEnvironmentSetupRuns(ctx)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run == nil {
			continue
		}
		if err := s.store.SetEnvironmentSetupRunLaunchError(ctx, run.ID,
			"the backend restarted before the setup session started"); err != nil {
			if !errors.Is(err, taskmodels.ErrEnvironmentSetupRunNotStarting) {
				return err
			}
			continue
		}
		if run.TaskID != "" && s.tasks != nil {
			cleanupCtx, cancel := s.newCleanupContext(ctx)
			cleanupErr := s.tasks.DeleteTaskWithLifecycle(cleanupCtx, run.TaskID)
			cancel()
			if cleanupErr != nil && !errors.Is(cleanupErr, repoerrors.ErrTaskNotFound) {
				message := securityutil.SanitizeCredentialsUnbounded(cleanupErr.Error())
				if err := s.persistRunCleanupError(ctx, run.ID, message); err != nil {
					s.logger.Warn("failed to record setup launch cleanup error",
						zap.String("run_id", run.ID), zap.Error(err))
				}
				run.CleanupError = message
			}
		}
		s.publishUpdated(ctx, run.ExecutorProfileID)
	}
	return nil
}
