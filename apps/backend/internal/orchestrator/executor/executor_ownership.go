package executor

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func (e *Executor) SetExecutorAdmission(admit func(context.Context, string, string, string) (context.Context, error)) {
	e.executorAdmission = admit
}

func (e *Executor) SetAutonomousExecutorContext(resolve func(context.Context, string, string) (context.Context, error)) {
	e.autonomousExecutorContext = resolve
}

// PreflightSessionExecutorAdmission checks a destination selection without
// creating or attaching a session. An empty session ID keeps admission
// side-effect free while validating the inherited executor bindings.
func (e *Executor) PreflightSessionExecutorAdmission(
	ctx context.Context,
	task *v1.Task,
	executorID, executorProfileID, taskEnvironmentID string,
) error {
	if task == nil {
		return errors.New("task is required for executor admission preflight")
	}
	metadata := cloneMetadata(task.Metadata)
	if executorProfileID != "" {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata["executor_profile_id"] = executorProfileID
	}
	config := e.resolveExecutorConfig(ctx, executorID, task.WorkspaceID, metadata)
	session := &models.TaskSession{
		ExecutorProfileID: executorProfileID,
		TaskEnvironmentID: taskEnvironmentID,
	}
	_, err := e.prepareExecutorAdmission(ctx, task, session, config)
	if err != nil {
		return err
	}
	if err := e.admitConcreteExecutorRuntime(config); err != nil {
		return fmt.Errorf("admit destination executor runtime: %w", err)
	}
	return nil
}

func (e *Executor) prepareExecutorAdmission(ctx context.Context, task *v1.Task, session *models.TaskSession, config executorConfig) (context.Context, error) {
	if e.executorAdmission == nil {
		return ctx, nil
	}
	selectedProfile, _ := config.Metadata["executor_profile_id"].(string)
	if session.ExecutorProfileID != "" {
		selectedProfile = session.ExecutorProfileID
	}
	ctx, err := e.prepareAutonomousExecutorActor(ctx, task, selectedProfile)
	if err != nil {
		return ctx, err
	}
	environment, err := e.resolveEnvironmentForAdmission(ctx, task.ID, session.TaskEnvironmentID)
	if err != nil {
		return ctx, err
	}
	if environment != nil {
		ctx, err = e.executorAdmission(ctx, "", environment.ExecutorID, environment.ExecutorProfileID)
		if err != nil {
			return ctx, err
		}
	}
	session.ExecutorProfileID = selectedProfile
	return e.executorAdmission(ctx, "", config.ExecutorID, selectedProfile)
}

func (e *Executor) prepareAutonomousExecutorActor(ctx context.Context, task *v1.Task, profileID string) (context.Context, error) {
	if _, interactive := authn.IdentityFromContext(ctx); interactive {
		return ctx, nil
	}
	if _, attributed := models.ExecutorActorFromContext(ctx); attributed || e.autonomousExecutorContext == nil {
		return ctx, nil
	}
	creator := ""
	if reader, ok := e.repo.(interface {
		GetTaskExecutorActor(context.Context, string) (string, error)
	}); ok {
		var err error
		creator, err = reader.GetTaskExecutorActor(ctx, task.ID)
		if err != nil {
			return ctx, err
		}
	}
	return e.autonomousExecutorContext(models.WithExecutorWorkspace(ctx, task.WorkspaceID), creator, profileID)
}
