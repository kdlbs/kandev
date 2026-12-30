package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/system/metrics"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

const resourceWorktreeExecutorName = "Worktree"

type resourceSessionStore interface {
	GetTaskSession(ctx context.Context, id string) (*taskmodels.TaskSession, error)
	GetTask(ctx context.Context, id string) (*taskmodels.Task, error)
}

type resourceExecutorStore interface {
	GetExecutor(ctx context.Context, id string) (*taskmodels.Executor, error)
}

type resourceEnvironmentStore interface {
	GetTaskEnvironment(ctx context.Context, id string) (*taskmodels.TaskEnvironment, error)
}

// resourceSessionLister builds authorized running-session pages from the live
// execution list and stored task/session projections without reading processes.
type resourceSessionLister struct {
	runningSessions func() []string
	sessions        resourceSessionStore
	executors       resourceExecutorStore
	environments    resourceEnvironmentStore
	authorize       func(ctx context.Context, sessionID string) error
}

func (l resourceSessionLister) ListResourceSessions(
	ctx context.Context,
	cursor string,
	limit int,
) (metrics.ResourceSessionPage, error) {
	if limit <= 0 || limit > metrics.MaxResourceListPageSize {
		limit = metrics.MaxResourceListPageSize
	}
	if l.runningSessions == nil || l.sessions == nil {
		return metrics.ResourceSessionPage{Sessions: []metrics.ResourceSessionRow{}}, nil
	}
	rows := make([]metrics.ResourceSessionRow, 0, limit)
	nextCursor := ""
	for _, sessionID := range uniqueSortedStrings(l.runningSessions()) {
		if cursor != "" && sessionID <= cursor {
			continue
		}
		if l.authorize != nil && l.authorize(ctx, sessionID) != nil {
			continue
		}
		row, ok := l.row(ctx, sessionID)
		if !ok {
			continue
		}
		if len(rows) == limit {
			nextCursor = rows[limit-1].SessionID
			break
		}
		rows = append(rows, row)
	}
	return metrics.ResourceSessionPage{Sessions: rows, NextCursor: nextCursor}, nil
}

func (l resourceSessionLister) row(
	ctx context.Context,
	sessionID string,
) (metrics.ResourceSessionRow, bool) {
	session, err := l.sessions.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return metrics.ResourceSessionRow{}, false
	}
	task, err := l.sessions.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return metrics.ResourceSessionRow{}, false
	}
	executorType := resourceExecutorType(session)
	label := resourceExecutorLabel(ctx, l.executors, session, &executorType)
	label, executorType = l.environmentExecutor(ctx, session, label, executorType)
	return metrics.ResourceSessionRow{
		SessionID:     session.ID,
		TaskID:        task.ID,
		TaskTitle:     task.Title,
		SessionName:   resourceSessionName(session),
		ExecutorLabel: label,
		ExecutorType:  executorType,
		ExecutionID:   session.AgentExecutionID,
	}, true
}

func resourceExecutorType(session *taskmodels.TaskSession) string {
	for _, key := range []string{"executor_type", "type"} {
		if value, ok := session.ExecutorSnapshot[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func resourceExecutorLabel(
	ctx context.Context,
	executors resourceExecutorStore,
	session *taskmodels.TaskSession,
	executorType *string,
) string {
	for _, key := range []string{"executor_profile_name", "executor_name"} {
		if value, ok := session.ExecutorSnapshot[key].(string); ok && value != "" {
			return value
		}
	}
	if executors == nil || session.ExecutorID == "" {
		return resourceExecutorDisplayFallback(*executorType)
	}
	executor, err := executors.GetExecutor(ctx, session.ExecutorID)
	if err != nil || executor == nil || executor.Name == "" {
		return resourceExecutorDisplayFallback(*executorType)
	}
	if *executorType == "" {
		*executorType = string(executor.Type)
	}
	return executor.Name
}

func (l resourceSessionLister) environmentExecutor(
	ctx context.Context,
	session *taskmodels.TaskSession,
	label string,
	executorType string,
) (string, string) {
	if session.TaskEnvironmentID == "" || l.environments == nil ||
		(label != "" && executorType != "") {
		return label, executorType
	}
	environment, err := l.environments.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil || environment == nil {
		return label, executorType
	}
	environmentType := resourceEnvironmentType(environment)
	if executorType == "" {
		executorType = environmentType
	}
	if label == "" {
		label = resourceEnvironmentLabel(ctx, l.executors, environment, environmentType)
	}
	return label, executorType
}

func resourceEnvironmentType(environment *taskmodels.TaskEnvironment) string {
	if environment.ExecutorType != "" {
		return environment.ExecutorType
	}
	if executorType, ok := environment.EffectiveExecutorType(); ok {
		return string(executorType)
	}
	return ""
}

func resourceEnvironmentLabel(
	ctx context.Context,
	executors resourceExecutorStore,
	environment *taskmodels.TaskEnvironment,
	environmentType string,
) string {
	if executors != nil && environment.ExecutorID != "" {
		if executor, err := executors.GetExecutor(ctx, environment.ExecutorID); err == nil &&
			executor != nil && executor.Name != "" {
			return executor.Name
		}
	}
	return resourceExecutorTypeName(environmentType)
}

func resourceExecutorTypeName(executorType string) string {
	switch taskmodels.ExecutorType(executorType) {
	case taskmodels.ExecutorTypeLocal, taskmodels.ExecutorTypeLocalPC:
		return "Local"
	case taskmodels.ExecutorTypeWorktree:
		return resourceWorktreeExecutorName
	case taskmodels.ExecutorTypeLocalDocker:
		return "Local Docker"
	case taskmodels.ExecutorTypeRemoteDocker:
		return "Remote Docker"
	case taskmodels.ExecutorTypeSprites:
		return "Sprites"
	case taskmodels.ExecutorTypeSSH:
		return "SSH"
	case taskmodels.ExecutorTypeKubernetes:
		return "Kubernetes"
	case taskmodels.ExecutorTypeMockRemote:
		return "Mock Remote"
	case taskmodels.ExecutorTypePluginRemote:
		return "Plugin Remote"
	default:
		return ""
	}
}

func resourceExecutorDisplayFallback(executorType string) string {
	if name := resourceExecutorTypeName(executorType); name != "" {
		return name
	}
	return executorType
}

func resourceSessionName(session *taskmodels.TaskSession) string {
	if session.Name != "" {
		return session.Name
	}
	for _, key := range []string{"agent_name", "name"} {
		if value, ok := session.AgentProfileSnapshot[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}
