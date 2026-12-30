package environmentsetup

import (
	"context"

	"github.com/kandev/kandev/internal/authz"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// SetupTaskStage is the step an active setup task is waiting on.
type SetupTaskStage string

const (
	SetupTaskStageAgent  SetupTaskStage = "agent"
	SetupTaskStageReview SetupTaskStage = "review"
	SetupTaskStageCheck  SetupTaskStage = "check"
)

// SetupTaskView is one active setup task shown in task navigation.
type SetupTaskView struct {
	TaskID            string         `json:"task_id"`
	ExecutorProfileID string         `json:"executor_profile_id"`
	Title             string         `json:"title"`
	Stage             SetupTaskStage `json:"stage"`
	CheckFailed       bool           `json:"check_failed,omitempty"`
}

// ListSetupTasks returns the workspace's active setup tasks the caller can
// read. A task with an inaccessible repository is left out.
func (s *Service) ListSetupTasks(ctx context.Context, workspaceID string) ([]SetupTaskView, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, ErrNotFound
	}
	runs, err := s.store.ListActiveEnvironmentSetupRuns(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	views := make([]SetupTaskView, 0, len(runs))
	for _, run := range runs {
		if s.visibleActiveRun(ctx, run) == nil {
			continue
		}
		task, err := s.tasks.GetTask(ctx, run.TaskID)
		if err != nil {
			continue
		}
		open, err := s.store.GetOpenEnvironmentSetupRevision(ctx, run.ExecutorProfileID)
		if err != nil {
			return nil, err
		}
		view := SetupTaskView{
			TaskID:            run.TaskID,
			ExecutorProfileID: run.ExecutorProfileID,
			Title:             task.Title,
			Stage:             SetupTaskStageAgent,
		}
		if open != nil && open.RunID == run.ID {
			view.Stage, view.CheckFailed = setupTaskStage(open.Status)
		}
		views = append(views, view)
	}
	return views, nil
}

func setupTaskStage(status taskmodels.EnvironmentSetupRevisionStatus) (SetupTaskStage, bool) {
	switch status {
	case taskmodels.EnvironmentSetupRevisionProposed:
		return SetupTaskStageReview, false
	case taskmodels.EnvironmentSetupRevisionChecking:
		return SetupTaskStageCheck, false
	case taskmodels.EnvironmentSetupRevisionFailed:
		return SetupTaskStageCheck, true
	default:
		return SetupTaskStageAgent, false
	}
}
