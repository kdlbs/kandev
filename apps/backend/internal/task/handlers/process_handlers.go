package handlers

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingsdto "github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/portutil"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

const (
	queryValueTrue                              = "true"
	invalidRequestBody                          = "invalid request body"
	sessionConfigurationStatusApplied           = "applied"
	sessionConfigurationStatusSavedForLaunch    = "saved_for_launch"
	sessionConfigurationStatusUnconfirmed       = "unconfirmed"
	sessionConfigurationStatusRejected          = "rejected"
	sessionConfigurationStatusPersistenceFailed = "persistence_failed"
)

// SessionModelConfigResolver resolves a candidate model's provider options
// using the session's effective launch context without mutating the session.
type SessionModelConfigResolver interface {
	ResolveSessionModelConfig(context.Context, string, SessionModelConfigRequest) (*settingsdto.AgentModelConfigResponse, error)
}

type SessionModelConfigRequest struct {
	Model         string
	Mode          string
	ConfigOptions map[string]string
}

type ProcessHandlers struct {
	service                    *service.Service
	sessionModelConfigResolver SessionModelConfigResolver
	lifecycleMgr               *lifecycle.Manager
	cursorMCPRecovery          cursorMCPRecoveryManager
	terminalSvc                cursorMCPRecoveryTerminalService
	cursorMCPRecoveryMu        sync.Mutex
	sessionAdmissionFence      func(context.Context, string) (func(), bool)
	logger                     *logger.Logger
}

func RegisterProcessRoutes(
	router *gin.Engine,
	svc *service.Service,
	lifecycleMgr *lifecycle.Manager,
	log *logger.Logger,
) *ProcessHandlers {
	handlers := &ProcessHandlers{
		service:      svc,
		lifecycleMgr: lifecycleMgr,
		logger:       log.WithFields(zap.String("component", "task-process-handlers")),
	}
	if lifecycleMgr != nil {
		if recovery, ok := any(lifecycleMgr).(cursorMCPRecoveryManager); ok {
			handlers.cursorMCPRecovery = recovery
		}
	}
	api := router.Group("/api/v1")
	processes := api.Group("/task-sessions/:id/processes")
	processes.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		handlers.logger.Debug("process route",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.String("route", c.FullPath()),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", time.Since(start)),
		)
	})
	processes.POST("/start", handlers.httpStartProcess)
	processes.POST("/:processId/stop", handlers.httpStopProcessByID)
	processes.GET("", handlers.httpListProcesses)
	processes.GET("/:processId", handlers.httpGetProcess)

	// Session-level ACP operations (mode/model switching)
	session := api.Group("/task-sessions/:id")
	session.GET("/agentctl/metrics", handlers.httpGetAgentctlMetrics)
	session.POST("/set-mode", handlers.httpSetSessionMode)
	session.POST("/set-model", handlers.httpSetSessionModel)
	session.POST("/set-config-option", handlers.httpSetSessionConfigOption)
	session.POST("/resolve-model-config", handlers.httpResolveSessionModelConfig)
	session.POST("/authenticate", handlers.httpAuthenticate)
	session.POST("/mcp/authenticate", handlers.httpAuthenticateCursorMCP)
	session.POST("/mcp/retry", handlers.httpRetryCursorMCP)
	session.POST("/html-previews", handlers.httpPublishWorkspacePreview)
	return handlers
}

// SetSessionAdmissionFence wires the per-session lifecycle fence that idle
// runtime reclaim holds. Process start admission takes it so a command cannot
// start between reclaim's workspace-process check and its instance stop.
// acquire reports false when the request context ends before the fence is
// held, so a canceled start stops waiting behind a slow reclaim.
func (h *ProcessHandlers) SetSessionAdmissionFence(acquire func(context.Context, string) (func(), bool)) {
	h.sessionAdmissionFence = acquire
}

// SetTerminalService wires first-class ordinary task terminals used by native
// Cursor MCP authentication commands.
func (h *ProcessHandlers) SetTerminalService(terminals cursorMCPRecoveryTerminalService) {
	h.terminalSvc = terminals
}

type httpStartProcessRequest struct {
	Kind         string `json:"kind"`
	ScriptName   string `json:"script_name,omitempty"`
	RepositoryID string `json:"repo_id,omitempty"`
}

func (h *ProcessHandlers) httpStartProcess(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		h.logger.Warn("start process missing session id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	var body httpStartProcessRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		h.logger.Warn("start process invalid request body", zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": invalidRequestBody})
		return
	}
	h.logger.Debug("start process request",
		zap.String("session_id", sessionID),
		zap.String("kind", body.Kind),
		zap.String("script_name", body.ScriptName),
		zap.String("repo_id", body.RepositoryID),
	)

	session, err := h.service.GetTaskSession(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Warn("start process session not found", zap.String("session_id", sessionID), zap.Error(err))
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}

	repoID, repo, ok := h.resolveProcessRepository(c, session, body.RepositoryID, sessionID)
	if !ok {
		return
	}

	target, ok := h.resolveScriptTarget(c, session, body, repoID, repo, sessionID)
	if !ok {
		return
	}

	command, portEnv, ok := h.prepareCommandWithPorts(c, sessionID, target.command)
	if !ok {
		return
	}

	h.startPreparedSessionProcess(c, session, sessionID, repoID, *target, command, portEnv)
}

// resolvedScript holds the resolved script command and metadata for a process start request.
type resolvedScript struct {
	command    string
	kind       string
	scriptName string
	workingDir string
}

// resolveScriptTarget resolves the script command and working directory for a process start request.
// Returns the resolved script and true on success; on failure writes the HTTP error response and returns false.
func (h *ProcessHandlers) resolveScriptTarget(
	c *gin.Context,
	session *models.TaskSession,
	body httpStartProcessRequest,
	repoID string,
	repo *models.Repository,
	sessionID string,
) (*resolvedScript, bool) {
	command, kind, scriptName, err := resolveScriptCommand(c.Request.Context(), h.service, repo, body.Kind, body.ScriptName)
	if err != nil {
		h.logger.Warn("start process script resolution failed",
			zap.String("session_id", sessionID),
			zap.String("repo_id", repoID),
			zap.String("kind", body.Kind),
			zap.String("script_name", body.ScriptName),
			zap.Error(err),
		)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return nil, false
	}
	workingDir := repo.LocalPath
	if len(session.Worktrees) > 0 && session.Worktrees[0].WorktreePath != "" {
		workingDir = session.Worktrees[0].WorktreePath
	}
	h.logger.Info("start process resolved command",
		zap.String("session_id", sessionID),
		zap.String("repo_id", repoID),
		zap.String("kind", kind),
		zap.String("script_name", scriptName),
		zap.String("working_dir", workingDir),
		zap.String("command", command),
	)
	return &resolvedScript{command: command, kind: kind, scriptName: scriptName, workingDir: workingDir}, true
}

// prepareCommandWithPorts transforms a command by allocating port placeholders.
// Returns the transformed command, the port environment map, and true on success.
// On failure it writes the HTTP error response itself and returns false.
func (h *ProcessHandlers) prepareCommandWithPorts(c *gin.Context, sessionID, command string) (string, map[string]string, bool) {
	transformed, portEnv, err := portutil.TransformCommand(command)
	if err != nil {
		h.logger.Error("failed to transform command with port placeholders",
			zap.String("session_id", sessionID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "port allocation failed"})
		return "", nil, false
	}
	if len(portEnv) > 0 {
		h.logger.Info("allocated ports for dev process",
			zap.String("session_id", sessionID),
			zap.Any("ports", portEnv))
	}
	return transformed, portEnv, true
}

// ensureAgentctlReady ensures the workspace execution exists and agentctl is responsive.
// Returns true when ready; on failure it writes the HTTP error response itself and returns false.
func (h *ProcessHandlers) ensureAgentctlReady(c *gin.Context, session *models.TaskSession, sessionID string) bool {
	if _, err := h.lifecycleMgr.EnsureWorkspaceExecutionForSession(
		c.Request.Context(),
		session.TaskID,
		session.ID,
	); err != nil {
		h.logger.Error("failed to ensure workspace execution for process", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return false
	}
	readyCtx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := h.lifecycleMgr.WaitForAgentctlReadyForSession(readyCtx, session.ID); err != nil {
		h.logger.Warn("agentctl not ready for process start",
			zap.String("session_id", sessionID),
			zap.Error(err),
		)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agentctl not ready"})
		return false
	}
	return true
}

// resolveProcessRepository resolves the repository ID and fetches the repository for a
// start-process request. Returns the repo ID, repo model, and false (writing the HTTP
// error itself) when the repository cannot be determined.
func (h *ProcessHandlers) resolveProcessRepository(
	c *gin.Context,
	session *models.TaskSession,
	requestedRepoID, sessionID string,
) (string, *models.Repository, bool) {
	repoID := requestedRepoID
	if repoID == "" {
		repoID = session.RepositoryID
	}
	if repoID == "" {
		if task, err := h.service.GetTask(c.Request.Context(), session.TaskID); err == nil {
			if len(task.Repositories) > 0 {
				repoID = task.Repositories[0].RepositoryID
			}
		}
	}
	if repoID == "" {
		h.logger.Warn("start process missing repository",
			zap.String("session_id", sessionID),
			zap.String("task_id", session.TaskID),
		)
		c.JSON(http.StatusBadRequest, gin.H{"error": "session has no repository"})
		return "", nil, false
	}
	repo, err := h.service.GetRepository(c.Request.Context(), repoID)
	if err != nil {
		h.logger.Warn("start process repository not found",
			zap.String("session_id", sessionID),
			zap.String("repo_id", repoID),
			zap.Error(err),
		)
		handleNotFound(c, h.logger, err, "repository not found")
		return "", nil, false
	}
	return repoID, repo, true
}

// getRunningDevProcess returns an already-running dev process for the session, or nil.
func (h *ProcessHandlers) getRunningDevProcess(ctx context.Context, sessionID string) *agentctlclient.ProcessInfo {
	existing, err := h.lifecycleMgr.ListProcesses(ctx, sessionID)
	if err != nil {
		h.logger.Warn("failed to list processes for dev check",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return nil
	}
	for i := range existing {
		proc := &existing[i]
		if proc.Kind != streams.ProcessKindDev {
			continue
		}
		if proc.Status == agentctltypes.ProcessStatusRunning || proc.Status == agentctltypes.ProcessStatusStarting {
			return proc
		}
	}
	return nil
}

func (h *ProcessHandlers) startPreparedSessionProcess(
	c *gin.Context,
	session *models.TaskSession,
	sessionID, repoID string,
	target resolvedScript,
	command string,
	portEnv map[string]string,
) {
	if h.sessionAdmissionFence != nil {
		release, ok := h.sessionAdmissionFence(c.Request.Context(), sessionID)
		if !ok {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "process start was canceled while waiting for the session runtime"})
			return
		}
		defer release()
	}
	if !h.ensureAgentctlReady(c, session, sessionID) {
		return
	}
	workingDir, ok := h.resolveWorkingDirForStart(c, sessionID, target.workingDir)
	if !ok {
		return
	}
	h.startSessionProcess(c, sessionID, repoID, target.kind, target.scriptName, command, workingDir, portEnv)
}

// startSessionProcess handles starting a process on a local/worktree/docker executor.
// It deduplicates running dev processes and starts the new process via the lifecycle manager.
func (h *ProcessHandlers) startSessionProcess(
	c *gin.Context,
	sessionID, repoID, kind, scriptName, command, workingDir string,
	portEnv map[string]string,
) {
	if streams.ProcessKind(kind) == streams.ProcessKindDev {
		if proc := h.getRunningDevProcess(c.Request.Context(), sessionID); proc != nil {
			c.JSON(http.StatusOK, gin.H{"process": proc})
			return
		}
	}
	proc, err := h.lifecycleMgr.StartProcess(c.Request.Context(), lifecycle.StartProcessRequest{
		SessionID:  sessionID,
		Kind:       kind,
		ScriptName: scriptName,
		Command:    command,
		WorkingDir: workingDir,
		Env:        portEnv,
	})
	if err != nil {
		h.logger.Error("failed to start process",
			zap.String("session_id", sessionID),
			zap.String("repo_id", repoID),
			zap.String("kind", kind),
			zap.String("script_name", scriptName),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.logger.Info("process started",
		zap.String("session_id", sessionID),
		zap.String("process_id", proc.ID),
		zap.String("kind", kind),
		zap.String("script_name", scriptName),
	)
	c.JSON(http.StatusOK, gin.H{"process": proc})
}

// resolveWorkingDirForStart picks the working directory for a process start.
// It prefers the active execution workspace path (works for local and remote runtimes),
// and falls back to legacy local repo/worktree path when execution data is unavailable.
func (h *ProcessHandlers) resolveWorkingDirForStart(c *gin.Context, sessionID, fallback string) (string, bool) {
	if execution, found := h.lifecycleMgr.GetExecutionBySessionID(sessionID); found {
		if workspace := strings.TrimSpace(execution.WorkspacePath); workspace != "" {
			return workspace, true
		}
	}
	if trimmed := strings.TrimSpace(fallback); trimmed != "" {
		return trimmed, true
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace path unavailable for session"})
	return "", false
}

func (h *ProcessHandlers) httpStopProcessByID(c *gin.Context) {
	sessionID := c.Param("id")
	processID := c.Param("processId")
	if sessionID == "" || processID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id and process_id are required"})
		return
	}
	if h.denySessionAccess(c, sessionID) {
		return
	}
	h.logger.Debug("stop process request (path)",
		zap.String("session_id", sessionID),
		zap.String("process_id", processID),
	)

	// Idempotent stop for sessions with no active execution.
	if _, found := h.lifecycleMgr.GetExecutionBySessionID(sessionID); !found {
		c.Status(http.StatusNoContent)
		return
	}

	proc, err := h.lifecycleMgr.GetProcessForSession(c.Request.Context(), sessionID, processID, false)
	if err != nil {
		if errors.Is(err, models.ErrWorkflowProcessLost) || errors.Is(err, models.ErrWorkflowProcessUnsupported) {
			err = fmt.Errorf("process not found")
		}
		handleNotFound(c, h.logger, err, "process not found")
		return
	}
	if proc.SessionID != sessionID {
		handleNotFound(c, h.logger, fmt.Errorf("process not found"), "process not found")
		return
	}
	if err := h.lifecycleMgr.StopProcessForSession(c.Request.Context(), sessionID, processID); err != nil {
		h.logger.Warn("failed to stop process (path)",
			zap.String("session_id", sessionID),
			zap.String("process_id", processID),
			zap.Error(err))
	}
	c.Status(http.StatusNoContent)
}

func (h *ProcessHandlers) httpListProcesses(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}
	session, err := h.service.GetTaskSession(c.Request.Context(), sessionID)
	if err != nil {
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}

	listCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	procs, err := h.lifecycleMgr.ListProcesses(listCtx, session.ID)
	if err != nil {
		var netErr net.Error
		// Handle expected "no processes" conditions gracefully:
		// - ErrNoExecutionForSession: agent hasn't started yet (async launch)
		// - connection refused: agent not running
		// - deadline exceeded: agent not responding
		if errors.Is(err, context.DeadlineExceeded) ||
			errors.Is(err, syscall.ECONNREFUSED) ||
			errors.Is(err, lifecycle.ErrNoExecutionForSession) ||
			errors.As(err, &netErr) {
			h.logger.Debug("process list unavailable (agent not ready)", zap.String("session_id", sessionID), zap.Error(err))
			c.JSON(http.StatusOK, []agentctlclient.ProcessInfo{})
			return
		}
		h.logger.Error("failed to list processes", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, procs)
}

func (h *ProcessHandlers) httpGetProcess(c *gin.Context) {
	sessionID := c.Param("id")
	processID := c.Param("processId")
	if sessionID == "" || processID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id and process_id are required"})
		return
	}
	if _, err := h.service.GetTaskSession(c.Request.Context(), sessionID); err != nil {
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}
	includeOutput := c.Query("include_output") == queryValueTrue
	proc, err := h.lifecycleMgr.GetProcessForSession(c.Request.Context(), sessionID, processID, includeOutput)
	if err != nil {
		if errors.Is(err, models.ErrWorkflowProcessLost) || errors.Is(err, models.ErrWorkflowProcessUnsupported) {
			err = fmt.Errorf("process not found")
		}
		handleNotFound(c, h.logger, err, "process not found")
		return
	}
	if proc.SessionID != sessionID {
		handleNotFound(c, h.logger, fmt.Errorf("process not found"), "process not found")
		return
	}
	c.JSON(http.StatusOK, proc)
}

func resolveScriptCommand(
	ctx context.Context,
	svc *service.Service,
	repo *models.Repository,
	kind string,
	scriptName string,
) (string, string, string, error) {
	switch strings.ToLower(kind) {
	case "setup":
		if strings.TrimSpace(repo.SetupScript) == "" {
			return "", "", "", fmt.Errorf("setup script not configured")
		}
		return repo.SetupScript, "setup", "", nil
	case "cleanup":
		if strings.TrimSpace(repo.CleanupScript) == "" {
			return "", "", "", fmt.Errorf("cleanup script not configured")
		}
		return repo.CleanupScript, "cleanup", "", nil
	case "dev":
		if strings.TrimSpace(repo.DevScript) == "" {
			return "", "", "", fmt.Errorf("dev script not configured")
		}
		return repo.DevScript, "dev", "", nil
	case "custom":
		if strings.TrimSpace(scriptName) == "" {
			return "", "", "", fmt.Errorf("script_name is required for custom scripts")
		}
		scripts, err := svc.ListRepositoryScripts(ctx, repo.ID)
		if err != nil {
			return "", "", "", err
		}
		for _, script := range scripts {
			if script.Name == scriptName {
				if strings.TrimSpace(script.Command) == "" {
					return "", "", "", fmt.Errorf("script command is empty")
				}
				return script.Command, "custom", script.Name, nil
			}
		}
		return "", "", "", fmt.Errorf("custom script not found")
	default:
		return "", "", "", fmt.Errorf("invalid script kind")
	}
}

// denySessionAccess reports whether the caller may not touch sessionID, having
// already written the 404 response.
//
// The session-keyed routes in this file resolve their execution with a bare
// in-memory lookup (GetExecutionBySessionID / *BySessionID), which skips the
// GetOrEnsure* paths where the lifecycle manager runs the per-user check
// internally — so they have to ask explicitly. Routes that call
// service.GetTaskSession first are already covered by its scoping.
func (h *ProcessHandlers) denySessionAccess(c *gin.Context, sessionID string) bool {
	if err := h.service.AuthorizeSessionAccess(c.Request.Context(), sessionID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return true
	}
	return false
}

func (h *ProcessHandlers) denySessionExecutionAccess(c *gin.Context, sessionID string) bool {
	if err := h.service.AuthorizeSessionScope(c.Request.Context(), sessionID, authz.ScopeSessionExec); err != nil {
		if service.IsForbidden(err) {
			c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions for this action"})
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		}
		return true
	}
	return false
}

type sessionConfigurationFeedback struct {
	Status      string `json:"status"`
	ConfigID    string `json:"config_id,omitempty"`
	Requested   string `json:"requested"`
	Effective   string `json:"effective,omitempty"`
	Confirmed   bool   `json:"confirmed"`
	ExecutionID string `json:"execution_id,omitempty"`
}

func newSessionConfigurationFeedback(
	configID, requested string,
	result lifecycle.SessionConfigurationResult,
	live bool,
) sessionConfigurationFeedback {
	status := sessionConfigurationStatusSavedForLaunch
	if live {
		status = sessionConfigurationStatusUnconfirmed
		if result.Confirmed {
			status = sessionConfigurationStatusApplied
		}
	}
	return sessionConfigurationFeedback{
		Status: status, ConfigID: configID, Requested: requested,
		Effective: result.Effective, Confirmed: result.Confirmed,
		ExecutionID: result.ExecutionID,
	}
}

func sessionConfigurationSetterErrorStatus(operation string, err error) string {
	if err == nil {
		return sessionConfigurationStatusUnconfirmed
	}
	var notSent *agentctlclient.RequestNotSentError
	if errors.As(err, &notSent) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, agentctlclient.ErrAgentStreamNotConnected) {
		return sessionConfigurationStatusUnconfirmed
	}
	if strings.HasPrefix(err.Error(), "set "+operation+" failed:") {
		return sessionConfigurationStatusRejected
	}
	return sessionConfigurationStatusUnconfirmed
}

func (h *ProcessHandlers) applyIfSessionReady(
	sessionID string,
	allowPassthrough bool,
	apply func() (lifecycle.SessionConfigurationResult, error),
) (lifecycle.SessionConfigurationResult, bool, error) {
	execution, running := h.lifecycleMgr.GetExecutionBySessionID(sessionID)
	if !running {
		return lifecycle.SessionConfigurationResult{}, false, nil
	}
	if !h.lifecycleMgr.WasSessionInitialized(execution.ID) &&
		(!allowPassthrough || execution.PassthroughProcessID == "") {
		return lifecycle.SessionConfigurationResult{}, false, nil
	}
	result, err := apply()
	if err != nil {
		if _, stillRunning := h.lifecycleMgr.GetExecutionBySessionID(sessionID); !stillRunning {
			return lifecycle.SessionConfigurationResult{}, false, nil
		}
		return result, true, err
	}
	return result, true, nil
}

func (h *ProcessHandlers) sessionRuntimeConfigOwner(
	ctx context.Context,
	sessionID string,
) (models.SessionRuntimeConfigOwner, error) {
	session, err := h.service.GetTaskSession(ctx, sessionID)
	if err != nil {
		return models.SessionRuntimeConfigOwner{}, err
	}
	return models.SessionRuntimeConfigOwner{
		ExecutionProfileID: session.ExecutionProfileID,
		RouteGeneration:    session.RouteGeneration,
	}, nil
}

// httpSetSessionMode applies the session mode now or records it for the next launch.
func (h *ProcessHandlers) httpSetSessionMode(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	var req struct {
		ModeID string `json:"mode_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	owner, err := h.sessionRuntimeConfigOwner(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Error("failed to load session route for mode update",
			zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session runtime configuration"})
		return
	}
	result, live, err := h.applyIfSessionReady(sessionID, false, func() (lifecycle.SessionConfigurationResult, error) {
		return h.lifecycleMgr.SetSessionModeBySessionIDWithResult(c.Request.Context(), sessionID, req.ModeID)
	})
	if err != nil {
		h.logger.Error("failed to set session mode",
			zap.String("session_id", sessionID),
			zap.String("mode_id", req.ModeID),
			zap.Error(err))
		feedback := sessionConfigurationFeedback{
			Status: sessionConfigurationSetterErrorStatus("mode", err), ConfigID: "mode",
			Requested: req.ModeID, ExecutionID: result.ExecutionID,
		}
		c.JSON(500, gin.H{"error": err.Error(), "configuration_result": feedback})
		return
	}
	feedback := newSessionConfigurationFeedback("mode", req.ModeID, result, live)
	writeCtx := context.WithoutCancel(c.Request.Context())
	if err := h.service.PersistSessionRuntimeMode(writeCtx, sessionID, req.ModeID, owner); err != nil {
		h.logger.Error("failed to persist session mode",
			zap.String("session_id", sessionID),
			zap.String("mode_id", req.ModeID),
			zap.Error(err))
		if errors.Is(err, service.ErrSessionRuntimeConfigRouteChanged) {
			feedback.Status = sessionConfigurationStatusUnconfirmed
			c.JSON(http.StatusConflict, gin.H{"error": "session changed while applying configuration; retry the update", "configuration_result": feedback})
			return
		}
		feedback.Status = sessionConfigurationStatusPersistenceFailed
		c.JSON(500, gin.H{"error": "failed to persist session runtime config", "configuration_result": feedback})
		return
	}
	c.JSON(200, gin.H{"ok": true, "configuration_result": feedback})
}

// httpSetSessionModel applies the session model now or records it for the next launch.
func (h *ProcessHandlers) httpSetSessionModel(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	var req struct {
		ModelID string `json:"model_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	owner, err := h.sessionRuntimeConfigOwner(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Error("failed to load session route for model update",
			zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session runtime configuration"})
		return
	}
	result, live, err := h.applyIfSessionReady(sessionID, true, func() (lifecycle.SessionConfigurationResult, error) {
		return h.lifecycleMgr.SetSessionModelBySessionIDWithResult(c.Request.Context(), sessionID, req.ModelID)
	})
	if err != nil {
		h.logger.Error("failed to set session model",
			zap.String("session_id", sessionID),
			zap.String("model_id", req.ModelID),
			zap.Error(err))
		feedback := sessionConfigurationFeedback{
			Status: sessionConfigurationSetterErrorStatus("model", err), ConfigID: "model",
			Requested: req.ModelID, ExecutionID: result.ExecutionID,
		}
		c.JSON(500, gin.H{"error": err.Error(), "configuration_result": feedback})
		return
	}
	feedback := newSessionConfigurationFeedback("model", req.ModelID, result, live)
	writeCtx := context.WithoutCancel(c.Request.Context())
	if err := h.service.PersistSessionRuntimeModel(writeCtx, sessionID, req.ModelID, owner); err != nil {
		h.logger.Error("failed to persist session model",
			zap.String("session_id", sessionID),
			zap.String("model_id", req.ModelID),
			zap.Error(err))
		if errors.Is(err, service.ErrSessionRuntimeConfigRouteChanged) {
			feedback.Status = sessionConfigurationStatusUnconfirmed
			c.JSON(http.StatusConflict, gin.H{"error": "session changed while applying configuration; retry the update", "configuration_result": feedback})
			return
		}
		feedback.Status = sessionConfigurationStatusPersistenceFailed
		c.JSON(500, gin.H{"error": "failed to persist session runtime config", "configuration_result": feedback})
		return
	}
	c.JSON(200, gin.H{"ok": true, "configuration_result": feedback})
}

// SetSessionModelConfigResolver wires the settings-owned candidate resolver.
func (h *ProcessHandlers) SetSessionModelConfigResolver(resolver SessionModelConfigResolver) {
	h.sessionModelConfigResolver = resolver
}

// httpResolveSessionModelConfig resolves provider options for a candidate model
// with the session's launch context. It never mutates the live session.
func (h *ProcessHandlers) httpResolveSessionModelConfig(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	if h.sessionModelConfigResolver == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "model configuration resolution is unavailable"})
		return
	}
	var req struct {
		Model         string            `json:"model"`
		Mode          string            `json:"mode,omitempty"`
		ConfigOptions map[string]string `json:"config_options,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Model) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model is required"})
		return
	}
	response, err := h.sessionModelConfigResolver.ResolveSessionModelConfig(
		c.Request.Context(), sessionID,
		SessionModelConfigRequest{Model: req.Model, Mode: req.Mode, ConfigOptions: req.ConfigOptions},
	)
	if err != nil {
		h.logger.Warn("failed to resolve session model configuration",
			zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to resolve model configuration"})
		return
	}
	c.JSON(http.StatusOK, response)
}

// httpSetSessionConfigOption applies an option now or records it for the next launch.
func (h *ProcessHandlers) httpSetSessionConfigOption(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	var req struct {
		ConfigID        string `json:"config_id"`
		Value           string `json:"value"`
		ExpectedModelID string `json:"expected_model_id,omitempty"`
		ConfigCategory  string `json:"config_category,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	owner, err := h.sessionRuntimeConfigOwner(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Error("failed to load session route for config option update",
			zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session runtime configuration"})
		return
	}
	result, live, err := h.applyIfSessionReady(sessionID, false, func() (lifecycle.SessionConfigurationResult, error) {
		if req.ExpectedModelID != "" {
			return h.lifecycleMgr.SetSessionConfigOptionBySessionIDWithExpectedModelWithResult(
				c.Request.Context(), sessionID, req.ConfigID, req.Value, req.ExpectedModelID,
			)
		}
		return h.lifecycleMgr.SetSessionConfigOptionBySessionIDWithResult(c.Request.Context(), sessionID, req.ConfigID, req.Value)
	})
	if err == nil && req.ExpectedModelID != "" && !live {
		err = lifecycle.ErrSessionConfigurationModelChanged
	}
	if err != nil {
		h.logger.Error("failed to set session config option",
			zap.String("session_id", sessionID),
			zap.String("config_id", req.ConfigID),
			zap.Error(err))
		feedback := sessionConfigurationFeedback{
			Status: sessionConfigurationSetterErrorStatus("config option", err), ConfigID: req.ConfigID,
			Requested: req.Value, ExecutionID: result.ExecutionID,
		}
		status := http.StatusInternalServerError
		if errors.Is(err, lifecycle.ErrSessionConfigurationModelChanged) {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"error": err.Error(), "configuration_result": feedback})
		return
	}
	feedback := newSessionConfigurationFeedback(req.ConfigID, req.Value, result, live)
	writeCtx := context.WithoutCancel(c.Request.Context())
	category := h.sessionConfigOptionCategory(sessionID, req.ConfigID, req.ConfigCategory)
	if err := h.service.PersistSessionRuntimeConfigOptionWithCategory(writeCtx, sessionID, req.ConfigID, category, req.Value, owner); err != nil {
		h.logger.Error("failed to persist session config option",
			zap.String("session_id", sessionID),
			zap.String("config_id", req.ConfigID),
			zap.Error(err))
		if errors.Is(err, service.ErrSessionRuntimeConfigRouteChanged) {
			feedback.Status = sessionConfigurationStatusUnconfirmed
			c.JSON(http.StatusConflict, gin.H{"error": "session changed while applying configuration; retry the update", "configuration_result": feedback})
			return
		}
		feedback.Status = sessionConfigurationStatusPersistenceFailed
		c.JSON(500, gin.H{"error": "failed to persist session runtime config", "configuration_result": feedback})
		return
	}
	c.JSON(200, gin.H{"ok": true, "configuration_result": feedback})
}

// sessionConfigOptionCategory resolves model-category aliases from the caller
// or the live model catalog so persistence never stores them as ordinary options.
func (h *ProcessHandlers) sessionConfigOptionCategory(sessionID, configID, requested string) string {
	if category := strings.TrimSpace(requested); category != "" {
		return category
	}
	if strings.EqualFold(strings.TrimSpace(configID), "model") {
		return "model"
	}
	if h.lifecycleMgr == nil {
		return ""
	}
	state := h.lifecycleMgr.GetModelStateForSession(sessionID)
	if state == nil {
		return ""
	}
	for _, option := range state.ConfigOptions {
		if !strings.EqualFold(strings.TrimSpace(option.ID), strings.TrimSpace(configID)) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(option.Category), "model") ||
			strings.EqualFold(strings.TrimSpace(option.ID), "model") {
			return "model"
		}
		return option.Category
	}
	return ""
}

// httpAuthenticate triggers authentication for a given auth method on a running agent.
func (h *ProcessHandlers) httpAuthenticate(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	var req struct {
		MethodID string `json:"method_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	if err := h.lifecycleMgr.AuthenticateBySessionID(c.Request.Context(), sessionID, req.MethodID); err != nil {
		h.logger.Error("failed to authenticate",
			zap.String("session_id", sessionID),
			zap.String("method_id", req.MethodID),
			zap.Error(err))
		if errors.Is(err, acpcompat.ErrTaskAuthenticationDenied) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
