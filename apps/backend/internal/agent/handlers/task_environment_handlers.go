package handlers

import (
	"context"
	"errors"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// TaskEnvironmentConflictChecker reports environment keys a launch rejects.
type TaskEnvironmentConflictChecker interface {
	TaskEnvironmentConflicts(ctx context.Context, req agentruntime.TaskEnvironmentConflictRequest) (*agentruntime.TaskEnvironmentConflictResult, error)
	TaskEnvironmentPendingWithRevision(ctx context.Context, sessionID string, req agentruntime.TaskEnvironmentConflictRequest) ([]runtimeenv.KeyChange, string, bool, error)
	EnvironmentReloadEligibility(ctx context.Context, sessionID string) agentruntime.EnvironmentReloadEligibility
}

// TaskEnvironmentReader resolves a session's task, workspace, executor
// profile, and task environment.
type TaskEnvironmentReader interface {
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	GetTask(ctx context.Context, id string) (*models.Task, error)
	// GetSessionTaskEnvironment returns the environment the session runs in,
	// including one inherited from another task, or nil when it has none.
	GetSessionTaskEnvironment(ctx context.Context, session *models.TaskSession) (*models.TaskEnvironment, error)
	// SessionEnvironmentRemoved reports whether the environment the session is
	// bound to was deleted, such as by a reset.
	SessionEnvironmentRemoved(ctx context.Context, session *models.TaskSession) (bool, error)
	// SessionEnvironmentKeptRevision returns the settings revision the user
	// chose to keep old values for, or "".
	SessionEnvironmentKeptRevision(ctx context.Context, sessionID string) (string, error)
	// KeepSessionEnvironment stores revision as kept; "" clears it. It
	// requires task write access.
	KeepSessionEnvironment(ctx context.Context, sessionID, revision string) (bool, error)
}

// TaskEnvironmentHandlers serves the task environment conflict and pending checks.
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
	d.RegisterFunc(ws.ActionTaskEnvironmentPending, h.wsTaskEnvironmentPending)
	d.RegisterFunc(ws.ActionTaskEnvironmentKeep, h.wsTaskEnvironmentKeep)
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

type taskEnvironmentSource struct {
	Key         string                        `json:"key"`
	Origin      taskEnvironmentConflictOrigin `json:"origin"`
	Disposition string                        `json:"disposition"`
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
		return taskEnvironmentConflictOrigin{Kind: conflictOriginOther}
	}
}

type taskEnvironmentConflictsResponse struct {
	Conflicts []taskEnvironmentConflict `json:"conflicts"`
	Sources   []taskEnvironmentSource   `json:"sources"`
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
	envReq, session, errMsg := h.sessionEnvironmentRequest(ctx, msg, req.SessionID)
	if errMsg != nil {
		return errMsg, nil
	}
	executorType, err := h.sessionExecutorType(ctx, session)
	if err != nil {
		h.logger.Warn("task environment executor type unavailable", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment conflicts could not be checked", nil)
	}
	envReq.ExecutorType = executorType
	if req.Draft != nil {
		envReq.Draft = &agentruntime.RepositoryBindingDraft{RepositoryID: req.Draft.RepositoryID, Bindings: req.Draft.SecretBindings}
	}
	result, err := h.checker.TaskEnvironmentConflicts(ctx, envReq)
	if err != nil {
		h.logger.Warn("task environment conflict check failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment conflicts could not be checked", nil)
	}
	if result == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment conflicts could not be checked", nil)
	}
	response := taskEnvironmentConflictsResponse{
		Conflicts: make([]taskEnvironmentConflict, 0, len(result.Conflicts)),
		Sources:   make([]taskEnvironmentSource, 0, len(result.Sources)),
	}
	for _, conflict := range result.Conflicts {
		origins := make([]taskEnvironmentConflictOrigin, 0, len(conflict.Origins))
		for _, origin := range conflict.Origins {
			origins = append(origins, conflictOrigin(origin))
		}
		response.Conflicts = append(response.Conflicts, taskEnvironmentConflict{Key: conflict.Key, Origins: origins})
	}
	for _, source := range result.Sources {
		response.Sources = append(response.Sources, taskEnvironmentSource{
			Key: source.Key, Origin: conflictOrigin(source.Origin), Disposition: source.Disposition,
		})
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

func (h *TaskEnvironmentHandlers) sessionExecutorType(ctx context.Context, session *models.TaskSession) (string, error) {
	if session == nil {
		return "", errors.New("session is unavailable")
	}
	environment, err := h.reader.GetSessionTaskEnvironment(ctx, session)
	if err != nil {
		return "", err
	}
	executorType := ""
	if environment != nil {
		executorType = strings.TrimSpace(environment.ExecutorType)
	}
	if executorType == "" {
		executorType = models.StringFromAny(session.ExecutorSnapshot["executor_type"])
	}
	if executorType == "" {
		executorType = models.StringFromAny(session.ExecutorSnapshot["type"])
	}
	if executorType == "" || models.ExecutorType(executorType).Runtime() == runtimekind.RuntimeUnknown {
		return "", errors.New("session executor type is unavailable")
	}
	return executorType, nil
}

// sessionEnvironmentRequest reads the session and task through the
// caller-scoped reader and returns the launch inputs of that session.
func (h *TaskEnvironmentHandlers) sessionEnvironmentRequest(ctx context.Context, msg *ws.Message, sessionID string) (agentruntime.TaskEnvironmentConflictRequest, *models.TaskSession, *ws.Message) {
	session, err := h.reader.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		errMsg, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
		return agentruntime.TaskEnvironmentConflictRequest{}, nil, errMsg
	}
	task, err := h.reader.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		errMsg, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task not found", nil)
		return agentruntime.TaskEnvironmentConflictRequest{}, nil, errMsg
	}
	return agentruntime.TaskEnvironmentConflictRequest{
		SessionID:         session.ID,
		ExecutorID:        session.ExecutorID,
		TaskID:            task.ID,
		WorkspaceID:       task.WorkspaceID,
		ExecutorProfileID: session.ExecutorProfileID,
		AgentProfileID:    session.AgentProfileID,
	}, session, nil
}

type taskEnvironmentPendingKey struct {
	Key    string `json:"key"`
	Change string `json:"change"`
	Cause  string `json:"cause,omitempty"`
}

type taskEnvironmentPendingResponse struct {
	// Environment is false when the task has no environment, such as after a
	// reset: the next launch receives every current definition.
	Environment bool                        `json:"environment"`
	Recorded    bool                        `json:"recorded"`
	Keys        []taskEnvironmentPendingKey `json:"keys"`
	// Reload is present when the session's current environment was checked.
	Reload *taskEnvironmentReload `json:"reload,omitempty"`
	// EnvironmentRemoved is true when the environment the session is bound to
	// was deleted, such as by a reset. The session cannot continue; a new
	// session launches into a new environment.
	EnvironmentRemoved bool `json:"environment_removed,omitempty"`
	// Revision identifies the current settings; Keep old values stores it.
	Revision string `json:"revision,omitempty"`
	// Kept is true when the user kept old values for Revision.
	Kept bool `json:"kept,omitempty"`
}

type taskEnvironmentReload struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// reloadReasonSharedEnvironment replaces a reason that calls for a reset when
// the session runs in an environment that its own task's reset does not reach.
const reloadReasonSharedEnvironment = "shared_environment"

func newTaskEnvironmentReload(eligibility agentruntime.EnvironmentReloadEligibility, resettable bool) *taskEnvironmentReload {
	switch eligibility {
	case agentruntime.EnvironmentReloadAvailable:
		return &taskEnvironmentReload{Available: true}
	case agentruntime.EnvironmentReloadCannotRestore, agentruntime.EnvironmentReloadPassthrough,
		agentruntime.EnvironmentReloadUnsupportedExecutor:
		if !resettable {
			return &taskEnvironmentReload{Reason: reloadReasonSharedEnvironment}
		}
	}
	return &taskEnvironmentReload{Reason: string(eligibility)}
}

// resetReachesSession reports whether resetting the session's task resets the
// environment the session runs in.
func resetReachesSession(session *models.TaskSession, environment *models.TaskEnvironment) bool {
	return environment.TaskID == session.TaskID &&
		(session.TaskEnvironmentID == "" || session.TaskEnvironmentID == environment.ID)
}

// wsTaskEnvironmentPending reports keys whose definitions changed since the
// session's latest launch. Only key names, change kinds, and causes are
// returned.
func (h *TaskEnvironmentHandlers) wsTaskEnvironmentPending(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	envReq, session, errMsg := h.sessionEnvironmentRequest(ctx, msg, req.SessionID)
	if errMsg != nil {
		return errMsg, nil
	}
	removed, err := h.reader.SessionEnvironmentRemoved(ctx, session)
	if err != nil {
		h.logger.Warn("session environment lookup failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	if removed {
		return ws.NewResponse(msg.ID, msg.Action, taskEnvironmentPendingResponse{
			Keys: []taskEnvironmentPendingKey{}, EnvironmentRemoved: true,
		})
	}
	environment, err := h.reader.GetSessionTaskEnvironment(ctx, session)
	if err != nil {
		h.logger.Warn("task environment lookup failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	if environment == nil {
		return ws.NewResponse(msg.ID, msg.Action, taskEnvironmentPendingResponse{Keys: []taskEnvironmentPendingKey{}})
	}
	envReq.TaskEnvironmentID = environment.ID
	executorType, err := h.sessionExecutorType(ctx, session)
	if err != nil {
		h.logger.Warn("task environment executor type unavailable",
			zap.String("session_id", req.SessionID), zap.String("operation", "pending_check"))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	envReq.ExecutorType = executorType
	changes, revision, recorded, err := h.checker.TaskEnvironmentPendingWithRevision(ctx, req.SessionID, envReq)
	if err != nil {
		h.logger.Warn("task environment pending check failed",
			zap.String("session_id", req.SessionID), zap.String("operation", "pending_check"))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	latestSession, err := h.reader.GetTaskSession(ctx, req.SessionID)
	if err != nil || latestSession == nil || latestSession.TaskID != session.TaskID {
		h.logger.Warn("task environment pending session changed",
			zap.String("session_id", req.SessionID), zap.String("operation", "pending_check"))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	latestEnvironment, err := h.reader.GetSessionTaskEnvironment(ctx, latestSession)
	if err != nil {
		h.logger.Warn("task environment pending environment changed",
			zap.String("session_id", req.SessionID), zap.String("operation", "pending_check"))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment changes could not be checked", nil)
	}
	if latestEnvironment == nil {
		return ws.NewResponse(msg.ID, msg.Action, taskEnvironmentPendingResponse{Keys: []taskEnvironmentPendingKey{}})
	}
	if latestEnvironment.ID != environment.ID {
		return ws.NewResponse(msg.ID, msg.Action, taskEnvironmentPendingResponse{
			Environment: true, Recorded: false, Keys: []taskEnvironmentPendingKey{},
		})
	}
	response := taskEnvironmentPendingResponse{
		Environment: true, Recorded: recorded, Keys: make([]taskEnvironmentPendingKey, 0, len(changes)),
		Reload: newTaskEnvironmentReload(
			h.checker.EnvironmentReloadEligibility(ctx, req.SessionID),
			resetReachesSession(latestSession, latestEnvironment),
		),
	}
	for _, change := range changes {
		response.Keys = append(response.Keys, taskEnvironmentPendingKey{Key: change.Key, Change: change.Change, Cause: change.Cause})
	}
	if recorded && revision != "" {
		response.Revision = revision
		response.Kept = h.sessionKeptRevision(ctx, req.SessionID) == revision
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

// sessionKeptRevision returns "" when the lookup fails, so the warning shows.
func (h *TaskEnvironmentHandlers) sessionKeptRevision(ctx context.Context, sessionID string) string {
	kept, err := h.reader.SessionEnvironmentKeptRevision(ctx, sessionID)
	if err != nil {
		h.logger.Warn("kept environment revision lookup failed", zap.String("session_id", sessionID), zap.Error(err))
		return ""
	}
	return kept
}

func (h *TaskEnvironmentHandlers) wsTaskEnvironmentKeep(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		SessionID string `json:"session_id"`
		Revision  string `json:"revision"`
		Keep      bool   `json:"keep"`
	}
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" || (req.Keep && req.Revision == "") {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id and revision are required", nil)
	}
	if _, _, errMsg := h.sessionEnvironmentRequest(ctx, msg, req.SessionID); errMsg != nil {
		return errMsg, nil
	}
	revision := ""
	if req.Keep {
		revision = req.Revision
	}
	stored, err := h.reader.KeepSessionEnvironment(ctx, req.SessionID, revision)
	if errors.Is(err, repoerrors.ErrTaskNotFound) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
	}
	if err != nil {
		h.logger.Warn("keep old environment values failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "The choice could not be saved", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"kept": req.Keep && stored})
}
