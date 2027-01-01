package executor

import (
	"context"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

// EnvironmentSetupLaunchRequest identifies the launch whose applicable setup
// the reader should resolve. The reader owns eligibility, persisted-run
// authority, and repository filtering.
type EnvironmentSetupLaunchRequest struct {
	TaskID            string
	TaskOrigin        string
	ExecutorProfileID string
	ExecutorType      string
}

// EnvironmentSetupReader is the narrow contract between the orchestrator and
// the environment setup service. Implemented by *environmentsetup.Service.
type EnvironmentSetupReader interface {
	// ResolveEnvironmentSetupLaunch returns the setup to run for this launch:
	// nil for a setup task, the candidate for a check task, and the active
	// revision for every other eligible task.
	ResolveEnvironmentSetupLaunch(ctx context.Context, req EnvironmentSetupLaunchRequest) (*agentruntime.EnvironmentSetupLaunch, error)
	// EnvironmentSetupSessionAuthorized reports whether this exact persisted
	// task+session pair is the active environment setup run and may propose.
	EnvironmentSetupSessionAuthorized(ctx context.Context, taskID, sessionID string) (bool, error)
}

type environmentSetupLaunchAuthorizer interface {
	EnvironmentSetupLaunchSessionAuthorized(context.Context, string, *models.TaskSession) (bool, error)
}

// SetEnvironmentSetupReader wires the environment setup reader. Nil keeps the
// feature disabled.
func (e *Executor) SetEnvironmentSetupReader(reader EnvironmentSetupReader) {
	if e == nil {
		return
	}
	e.environmentSetupReader = reader
}

func (e *Executor) resolveEnvironmentSetupForLaunch(
	ctx context.Context,
	taskID, taskOrigin, executorProfileID, executorType string,
) (*agentruntime.EnvironmentSetupLaunch, error) {
	if e == nil || e.environmentSetupReader == nil || executorProfileID == "" {
		return nil, nil
	}
	return e.environmentSetupReader.ResolveEnvironmentSetupLaunch(ctx, EnvironmentSetupLaunchRequest{
		TaskID:            taskID,
		TaskOrigin:        taskOrigin,
		ExecutorProfileID: executorProfileID,
		ExecutorType:      executorType,
	})
}
