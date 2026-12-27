package environmentsetup

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// Start subscribes to deletions so a setup run never outlives its task or its
// executor profile.
func (s *Service) Start(ctx context.Context) {
	if s.store == nil || s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.TaskDeleted, func(subCtx context.Context, event *bus.Event) error {
		taskID := eventSubjectID(event)
		if taskID == "" {
			return nil
		}
		cleanupCtx := context.WithoutCancel(subCtx)
		run, runErr := s.store.GetActiveEnvironmentSetupRunByTask(cleanupCtx, taskID)
		if runErr != nil {
			s.logger.Warn("failed to read environment setup run after task deletion", zap.String("task_id", taskID), zap.Error(runErr))
		}
		if err := s.store.CancelEnvironmentSetupRunsForTask(cleanupCtx, taskID); err != nil {
			s.logger.Warn("failed to cancel environment setup run after task deletion", zap.String("task_id", taskID), zap.Error(err))
		} else if run != nil {
			s.publishUpdated(cleanupCtx, run.ExecutorProfileID)
		}
		return nil
	}); err != nil {
		s.logger.Warn("failed to subscribe to task deletion", zap.Error(err))
	}
	if _, err := s.eventBus.Subscribe(events.ExecutorProfileDeleted, s.onProfileDeleted); err != nil {
		s.logger.Warn("failed to subscribe to executor profile deletion", zap.Error(err))
	}
}

// onProfileDeleted stops the profile's active run and removes the task a failed
// launch left behind, since neither is reachable without the profile.
func (s *Service) onProfileDeleted(ctx context.Context, event *bus.Event) error {
	profileID := eventSubjectID(event)
	if profileID == "" {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	run, err := s.store.GetLatestEnvironmentSetupRun(ctx, profileID)
	if err != nil || run == nil {
		return err
	}
	switch run.Status {
	case taskmodels.EnvironmentSetupRunStarting, taskmodels.EnvironmentSetupRunActive:
		if err := s.cancelRun(ctx, run); err != nil {
			s.logger.Warn("failed to stop environment setup after profile deletion",
				zap.String("profile_id", profileID), zap.String("run_id", run.ID), zap.Error(err))
		}
	default:
		s.deleteFailedRunTask(ctx, run)
	}
	s.publishUpdated(ctx, profileID)
	return nil
}

// Shutdown cancels and joins setup-launch workers before their stores close.
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.runLaunchMu.Lock()
	s.runLaunchClosed = true
	cancels := make([]context.CancelFunc, 0, len(s.runLaunchCancel))
	for _, cancel := range s.runLaunchCancel {
		cancels = append(cancels, cancel)
	}
	s.runLaunchMu.Unlock()
	s.checkMu.Lock()
	s.checkClosed = true
	checkCancels := make([]context.CancelFunc, 0, len(s.checkCancel))
	for _, cancel := range s.checkCancel {
		checkCancels = append(checkCancels, cancel)
	}
	s.checkMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	for _, cancel := range checkCancels {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.runLaunchWorkers.Wait()
		s.runningChecks.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return errors.Join(errors.New("environment setup launch workers did not stop"), ctx.Err())
	}
}

func eventSubjectID(event *bus.Event) string {
	if event == nil {
		return ""
	}
	switch data := event.Data.(type) {
	case map[string]interface{}:
		if id, _ := data["task_id"].(string); id != "" {
			return id
		}
		if id, _ := data["id"].(string); id != "" {
			return id
		}
	case interface{ GetTaskID() string }:
		return data.GetTaskID()
	}
	return ""
}
