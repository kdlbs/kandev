package handlers

import (
	"context"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// TaskEnvironmentConflictChecker reports environment keys a launch rejects.
type TaskEnvironmentConflictChecker interface {
	TaskEnvironmentConflicts(ctx context.Context, req agentruntime.TaskEnvironmentConflictRequest) ([]*runtimeenv.ConflictError, error)
}

// TaskEnvironmentReader resolves a session's task, workspace, and executor profile.
type TaskEnvironmentReader interface {
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	GetTask(ctx context.Context, id string) (*models.Task, error)
}

// TaskEnvironmentHandlers serves the task environment manager: env file
// discovery and edits, and the launch conflict check.
type TaskEnvironmentHandlers struct {
	lifecycle ExecutionLookup
	checker   TaskEnvironmentConflictChecker
	reader    TaskEnvironmentReader
	logger    *logger.Logger
}

// NewTaskEnvironmentHandlers creates task environment handlers.
func NewTaskEnvironmentHandlers(lm ExecutionLookup, checker TaskEnvironmentConflictChecker, reader TaskEnvironmentReader, log *logger.Logger) *TaskEnvironmentHandlers {
	return &TaskEnvironmentHandlers{
		lifecycle: lm,
		checker:   checker,
		reader:    reader,
		logger:    log.WithFields(zap.String("component", "task-environment-handlers")),
	}
}

// RegisterHandlers registers task environment actions with the dispatcher.
func (h *TaskEnvironmentHandlers) RegisterHandlers(d *ws.Dispatcher) {
	d.RegisterFunc(ws.ActionTaskEnvironmentConflicts, h.wsTaskEnvironmentConflicts)
	d.RegisterFunc(ws.ActionWorkspaceEnvFilesList, h.wsListEnvFiles)
	d.RegisterFunc(ws.ActionWorkspaceEnvFilesEdit, h.wsEditEnvFile)
}

// Conflict origin kinds sent to the web client, which localizes them.
const (
	conflictOriginRepository      = "repository"
	conflictOriginExecutorProfile = "executor_profile"
	conflictOriginAgentProfile    = "agent_profile"
	conflictOriginOther           = "other"
)

type taskEnvironmentConflictOrigin struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

type taskEnvironmentConflict struct {
	Key     string                          `json:"key"`
	Origins []taskEnvironmentConflictOrigin `json:"origins"`
}

func conflictOrigin(origin string) taskEnvironmentConflictOrigin {
	switch {
	case origin == runtimeenv.OriginExecutorProfile:
		return taskEnvironmentConflictOrigin{Kind: conflictOriginExecutorProfile}
	case origin == runtimeenv.OriginAgentProfile:
		return taskEnvironmentConflictOrigin{Kind: conflictOriginAgentProfile}
	case runtimeenv.IsRepositoryOrigin(origin):
		name := strings.TrimSpace(strings.TrimPrefix(origin, runtimeenv.OriginRepositoryPrefix))
		return taskEnvironmentConflictOrigin{Kind: conflictOriginRepository, Name: name}
	default:
		return taskEnvironmentConflictOrigin{Kind: conflictOriginOther, Name: origin}
	}
}

type taskEnvironmentConflictsResponse struct {
	Conflicts []taskEnvironmentConflict `json:"conflicts"`
}

type taskEnvironmentConflictsRequest struct {
	SessionID string `json:"session_id"`
	Draft     *struct {
		RepositoryID   string                           `json:"repository_id"`
		SecretBindings []models.RepositorySecretBinding `json:"secret_bindings"`
	} `json:"draft,omitempty"`
}

func (h *TaskEnvironmentHandlers) wsTaskEnvironmentConflicts(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req taskEnvironmentConflictsRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	session, err := h.reader.GetTaskSession(ctx, req.SessionID)
	if err != nil || session == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
	}
	task, err := h.reader.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task not found", nil)
	}
	var draft *agentruntime.RepositoryBindingDraft
	if req.Draft != nil {
		draft = &agentruntime.RepositoryBindingDraft{RepositoryID: req.Draft.RepositoryID, Bindings: req.Draft.SecretBindings}
	}
	conflicts, err := h.checker.TaskEnvironmentConflicts(ctx, agentruntime.TaskEnvironmentConflictRequest{
		TaskID:            task.ID,
		WorkspaceID:       task.WorkspaceID,
		ExecutorProfileID: session.ExecutorProfileID,
		AgentProfileID:    session.AgentProfileID,
		Draft:             draft,
	})
	if err != nil {
		h.logger.Warn("task environment conflict check failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment conflicts could not be checked", nil)
	}
	response := taskEnvironmentConflictsResponse{Conflicts: make([]taskEnvironmentConflict, 0, len(conflicts))}
	for _, conflict := range conflicts {
		origins := make([]taskEnvironmentConflictOrigin, 0, len(conflict.Origins))
		for _, origin := range conflict.Origins {
			origins = append(origins, conflictOrigin(origin))
		}
		response.Conflicts = append(response.Conflicts, taskEnvironmentConflict{Key: conflict.Key, Origins: origins})
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}
