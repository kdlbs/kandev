// Package websocket provides WebSocket handlers for the gateway.
package websocket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	gorillaws "github.com/gorilla/websocket"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/scripts"
	"github.com/kandev/kandev/internal/common/wskeepalive"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	terminalservice "github.com/kandev/kandev/internal/terminal/service"
)

// UserService interface for getting user preferences.
type UserService interface {
	PreferredShell(ctx context.Context) (string, error)
}

// TerminalHandler handles dedicated binary WebSocket connections for terminal I/O.
// This bypasses JSON encoding for raw PTY communication via xterm.js AttachAddon.
type TerminalHandler struct {
	lifecycleMgr  *lifecycle.Manager
	userService   UserService
	scriptService scripts.ScriptService
	terminalSvc   *terminalservice.Service
	logger        *logger.Logger
	keepalive     wskeepalive.Timing
}

// SetTerminalService enables server-side recovery of persisted ordinary
// terminal launch commands. Those commands are never sent by the client.
func (h *TerminalHandler) SetTerminalService(svc *terminalservice.Service) {
	h.terminalSvc = svc
}

// NewTerminalHandler creates a new TerminalHandler instance.
func NewTerminalHandler(lifecycleMgr *lifecycle.Manager, userService UserService, scriptService scripts.ScriptService, log *logger.Logger) *TerminalHandler {
	return &TerminalHandler{
		lifecycleMgr:  lifecycleMgr,
		userService:   userService,
		scriptService: scriptService,
		logger:        log.WithFields(zap.String("component", "terminal_handler")),
		keepalive:     wskeepalive.DefaultTiming(),
	}
}

// terminalUpgrader is the WebSocket upgrader for terminal connections.
// Uses larger buffers for better TUI performance.
var terminalUpgrader = gorillaws.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     checkWebSocketOrigin,
}

type terminalRoute struct {
	kind string
	id   string
}

const (
	terminalRouteEnvironment = "environment"
	terminalRouteSession     = "session"
)

func parseTerminalRoute(c *gin.Context) terminalRoute {
	target := strings.Trim(c.Param("target"), "/")
	if target == "" {
		return terminalRoute{}
	}
	if id, ok := strings.CutPrefix(target, "environment/"); ok {
		return terminalRoute{kind: terminalRouteEnvironment, id: id}
	}
	if id, ok := strings.CutPrefix(target, "session/"); ok {
		return terminalRoute{kind: terminalRouteSession, id: id}
	}
	return terminalRoute{}
}

// HandleTerminalWS handles terminal WebSocket connections.
// Explicit routes:
// - /terminal/session/:sessionId?mode=agent for agent passthrough terminals
// - /terminal/environment/:environmentId?terminalId=... for user shell terminals
func (h *TerminalHandler) HandleTerminalWS(c *gin.Context) {
	route := parseTerminalRoute(c)
	if route.id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "terminal route must be /environment/:environmentId for shell terminals or /session/:sessionId?mode=agent for agent terminals"})
		return
	}

	switch route.kind {
	case terminalRouteEnvironment:
		h.handleEnvironmentTerminalRoute(c, route.id)
	case terminalRouteSession:
		h.handleSessionTerminalRoute(c, route.id)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid terminal route"})
	}
}

func (h *TerminalHandler) handleSessionTerminalRoute(c *gin.Context, sessionID string) {
	if c.Query("mode") != "agent" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session terminal route requires mode=agent; shell terminals must use /terminal/environment/:environmentId"})
		return
	}
	h.handleAgentTerminalRoute(c, sessionID)
}

func (h *TerminalHandler) handleEnvironmentTerminalRoute(c *gin.Context, environmentID string) {
	mode := c.Query("mode")
	if mode != "" && mode != "shell" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "environment terminal route only supports shell mode"})
		return
	}
	terminalID := c.Query("terminalId")
	if terminalID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "terminalId required for shell mode"})
		return
	}
	h.handleEnvironmentUserShellWS(c, environmentID, terminalID)
}

func (h *TerminalHandler) handleAgentTerminalRoute(c *gin.Context, sessionID string) {
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}
	h.logger.Info("terminal WebSocket connection request",
		zap.String("session_id", sessionID),
		zap.String("mode", "agent"),
		zap.String("remote_addr", c.Request.RemoteAddr))
	h.handleAgentPassthroughWS(c, sessionID, h.lifecycleMgr.GetInteractiveRunner())
}

func (h *TerminalHandler) handleEnvironmentUserShellWS(c *gin.Context, environmentID, terminalID string) {
	execution, err := h.resolveEnvironmentTerminalExecution(lifecycle.PassiveTerminalAttachment(c.Request.Context()), environmentID, terminalID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
			h.closeMissingEnvironmentTerminal(c)
			return
		}
		if errors.Is(err, lifecycle.ErrSandboxTerminalPaused) {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if errors.Is(err, terminalservice.ErrTaskMismatch) {
			c.JSON(http.StatusNotFound, gin.H{"error": "terminal not found"})
			return
		}
		h.logger.Warn("environment terminal execution not ready",
			zap.String("task_environment_id", environmentID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	if h.shouldUseWorkspaceShell(c.Request.Context(), execution.SessionID) {
		remoteExecution, ok := h.waitForRemoteExecutionReadyWithTimeout(
			c.Request.Context(), execution.SessionID, passthroughReadyTimeout,
		)
		if !ok {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "remote execution not available"})
			return
		}
		execution = remoteExecution
		h.handleRemoteUserShellWS(c, execution, environmentID, terminalID)
		return
	}
	interactiveRunner := h.lifecycleMgr.GetInteractiveRunner()
	if interactiveRunner == nil {
		h.logger.Error("interactive runner not available")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "interactive runner not available"})
		return
	}
	h.logger.Info("terminal WebSocket connection request",
		zap.String("task_environment_id", environmentID),
		zap.String("session_id", execution.SessionID),
		zap.String("mode", "shell"),
		zap.String("terminal_id", terminalID),
		zap.String("remote_addr", c.Request.RemoteAddr))
	h.handleUserShellWS(c, execution, environmentID, terminalID, interactiveRunner)
}

func (h *TerminalHandler) closeMissingEnvironmentTerminal(c *gin.Context) {
	if !gorillaws.IsWebSocketUpgrade(c.Request) {
		c.JSON(http.StatusNotFound, gin.H{"error": "task environment not found"})
		return
	}
	// Browsers hide failed handshake status codes. Complete the upgrade so a
	// retained terminal can distinguish a removed target from a temporary outage.
	conn, err := terminalUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_ = conn.WriteControl(gorillaws.CloseMessage,
		gorillaws.FormatCloseMessage(gorillaws.CloseNormalClosure, "environment_not_found"),
		time.Now().Add(time.Second))
}

func (h *TerminalHandler) handleRemoteUserShellWS(
	c *gin.Context,
	execution *lifecycle.AgentExecution,
	scopeID string,
	terminalID string,
) {
	sessionID := execution.SessionID
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		releaseClient()
		c.JSON(http.StatusNotFound, gin.H{"error": "remote execution not available"})
		return
	}

	label, initialCommand, httpErr := h.resolveShellLabel(c)
	if httpErr != "" {
		releaseClient()
		c.JSON(http.StatusBadRequest, gin.H{"error": httpErr})
		return
	}
	var initialCommandOnce bool
	_, initialCommand, initialCommandOnce, _, httpErr = h.resolveOrdinaryTerminalLaunch(c, execution, scopeID, terminalID, label, initialCommand)
	if httpErr != "" {
		releaseClient()
		c.JSON(http.StatusNotFound, gin.H{"error": httpErr})
		return
	}
	// The per-terminal WS URL carries only env + terminalId, so recover the
	// command pre-registered by wsUserShellCreate for script/dev terminals.
	if initialCommand == "" && !initialCommandOnce {
		if runner := h.lifecycleMgr.GetInteractiveRunner(); runner != nil {
			initialCommand = runner.LookupShellInitialCommand(scopeID, terminalID)
		}
	}

	// Create a per-terminal shell on agentctl (idempotent if already exists)
	if err := client.StartShellTerminal(c.Request.Context(), terminalID, 80, 24); err != nil {
		releaseClient()
		h.logger.Error("failed to start remote terminal shell",
			zap.String("session_id", sessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}

	// Open binary WS to the per-terminal shell on agentctl
	agentctlConn, err := client.StreamShellTerminal(c.Request.Context(), terminalID)
	releaseClient()
	if err != nil {
		h.logger.Error("failed to connect to remote terminal shell stream",
			zap.String("session_id", sessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}

	// Upgrade the client-facing WebSocket
	clientConn, err := terminalUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		_ = agentctlConn.Close()
		h.logger.Error("failed to upgrade remote shell websocket",
			zap.String("session_id", sessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		return
	}

	defer func() {
		_ = agentctlConn.Close()
		_ = clientConn.Close()
	}()

	h.logger.Info("remote terminal shell WebSocket connected",
		zap.String("task_environment_id", scopeID),
		zap.String("session_id", sessionID),
		zap.String("terminal_id", terminalID))

	// Send initial command if specified
	if initialCommand != "" {
		if err := agentctlConn.WriteMessage(gorillaws.BinaryMessage, []byte(initialCommand+"\n")); err != nil {
			h.logger.Debug("failed to send initial command to remote terminal shell",
				zap.String("terminal_id", terminalID),
				zap.Error(err))
		} else if h.terminalSvc != nil {
			h.terminalSvc.MarkCursorMCPAuthenticationAttemptStarted(terminalID)
		}
	}

	h.bridgeBinaryWebSockets(clientConn, agentctlConn, terminalID)
}

// handleAgentPassthroughWS handles WebSocket connections for agent passthrough terminals.
// It ensures a passthrough execution exists, upgrades to WebSocket, and bridges I/O.
func (h *TerminalHandler) handleAgentPassthroughWS(
	c *gin.Context,
	sessionID string,
	interactiveRunner *process.InteractiveRunner,
) {
	// Ensure passthrough execution exists and is running.
	// This handles:
	// 1. Normal case: execution exists with running process
	// 2. Backend restart: no execution, need to create and start
	// 3. Process died: execution exists but process not running, need to restart
	execution, err := h.ensurePassthroughExecutionReady(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Warn("failed to ensure passthrough execution",
			zap.String("session_id", sessionID),
			zap.Error(err))
		if errors.Is(err, lifecycle.ErrSessionWorkspaceNotReady) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if execution.RuntimeName == agentruntime.RuntimeSSH {
		h.handleRemoteAgentTerminal(c, execution)
		return
	}
	if interactiveRunner == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "interactive runner not available"})
		return
	}

	processID := execution.PassthroughProcessID
	if processID == "" {
		h.logger.Error("passthrough process ID is empty after ensure",
			zap.String("session_id", sessionID))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "passthrough process not started"})
		return
	}

	// Verify the process exists (either running or pending start for deferred-start processes)
	if !interactiveRunner.IsProcessReadyOrPending(processID) {
		h.logger.Error("passthrough process not found or exited",
			zap.String("session_id", sessionID),
			zap.String("process_id", processID))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "passthrough process failed to start"})
		return
	}

	// Upgrade to WebSocket - we'll get PTY access after the first resize
	// triggers the lazy process start
	conn, err := terminalUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Error("failed to upgrade to WebSocket",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}

	h.logger.Info("terminal WebSocket connected",
		zap.String("session_id", sessionID),
		zap.String("process_id", processID))

	// Create WebSocket writer for output
	wsw := newWsWriter(conn)
	interactiveRunner.TrackSessionWebSocket(sessionID, wsw)

	// Run the terminal bridge
	h.runTerminalBridge(conn, sessionID, processID, interactiveRunner, wsw)
}

// shellScriptInfo holds the label and initial command resolved from a script.
type shellScriptInfo struct {
	label          string
	initialCommand string
}

// resolveShellScript looks up a script by ID and returns its label and command.
// Returns an error if the script cannot be retrieved.
func (h *TerminalHandler) resolveShellScript(ctx context.Context, scriptID string) (*shellScriptInfo, error) {
	script, err := h.scriptService.GetRepositoryScript(ctx, scriptID)
	if err != nil {
		h.logger.Error("failed to get repository script",
			zap.String("script_id", scriptID),
			zap.Error(err))
		return nil, err
	}
	h.logger.Info("handleUserShellWS: resolved script",
		zap.String("script_id", scriptID),
		zap.String("script_name", script.Name),
		zap.String("script_command", script.Command))
	return &shellScriptInfo{label: script.Name, initialCommand: script.Command}, nil
}

// resolvePreferredShell returns the user's preferred shell, or empty string on error.
func (h *TerminalHandler) resolvePreferredShell(ctx context.Context) string {
	if h.userService == nil {
		return ""
	}
	shell, err := h.userService.PreferredShell(ctx)
	if err != nil {
		h.logger.Debug("failed to get preferred shell, using default", zap.Error(err))
		return ""
	}
	return shell
}

// resolveWorkingDir returns the workspace path from the environment execution.
func (h *TerminalHandler) resolveWorkingDir(execution *lifecycle.AgentExecution, requested string) (string, error) {
	if execution == nil {
		return "", fmt.Errorf("environment execution is not ready")
	}
	if execution.WorkspacePath == "" {
		return "", fmt.Errorf("%w: task environment %s has no workspace path configured",
			lifecycle.ErrSessionWorkspaceNotReady, execution.TaskEnvironmentID)
	}
	if requested != "" && (workingDirWithinWorkspace(requested, execution.WorkspacePath) ||
		workingDirWithinRoots(requested, execution.WorkspaceSourceRoots)) {
		return requested, nil
	}
	h.logger.Info("handleUserShellWS: got working directory from environment execution",
		zap.String("working_dir", execution.WorkspacePath))
	return execution.WorkspacePath, nil
}

// workingDirWithinWorkspace keeps a user-requested terminal directory inside
// the live agent workspace. Adopted worktrees are nested inside that root.
func workingDirWithinRoots(requested string, roots []string) bool {
	for _, root := range roots {
		if workingDirWithinWorkspace(requested, root) {
			return true
		}
	}
	return false
}

func workingDirWithinWorkspace(requested, workspace string) bool {
	requested = resolvePathForContainment(requested)
	workspace = resolvePathForContainment(workspace)
	if !filepath.IsAbs(requested) || !filepath.IsAbs(workspace) {
		return false
	}
	rel, err := filepath.Rel(workspace, requested)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// resolvePathForContainment canonicalizes both sides of a containment check.
// Missing leaves are resolved through their parent so a symlinked ancestor
// cannot make an in-workspace path look external.
func resolvePathForContainment(path string) string {
	cleaned := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved
	}
	parent := filepath.Dir(cleaned)
	if resolvedParent, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolvedParent, filepath.Base(cleaned))
	}
	return cleaned
}

// resolveShellLabel returns the label and initial command for a user shell, derived
// from either a script ID lookup or a plain label query parameter.
// Returns an HTTP error string (non-empty) when the script lookup fails.
func (h *TerminalHandler) resolveShellLabel(c *gin.Context) (label, initialCommand, httpErr string) {
	scriptID := c.Query("scriptId")
	labelParam := c.Query("label")

	if scriptID != "" && h.scriptService != nil {
		info, err := h.resolveShellScript(c.Request.Context(), scriptID)
		if err != nil {
			return "", "", "invalid script ID"
		}
		return info.label, info.initialCommand, ""
	}
	if labelParam != "" {
		return labelParam, "", ""
	}
	return "", "", ""
}

// startUserShellProcess resolves shell parameters and starts (or reconnects to) the
// user shell process. Returns the process ID on success, or an HTTP status + message on failure.
func (h *TerminalHandler) startUserShellProcess(
	c *gin.Context,
	execution *lifecycle.AgentExecution,
	scopeID string,
	terminalID string,
	interactiveRunner *process.InteractiveRunner,
) (string, int, string) {
	sessionID := execution.SessionID
	label, initialCommand, httpErr := h.resolveShellLabel(c)
	if httpErr != "" {
		return "", http.StatusBadRequest, httpErr
	}
	var initialCommandOnce bool
	var requestedWorkingDir string
	label, initialCommand, initialCommandOnce, requestedWorkingDir, httpErr = h.resolveOrdinaryTerminalLaunch(c, execution, scopeID, terminalID, label, initialCommand)
	if httpErr != "" {
		return "", http.StatusNotFound, httpErr
	}
	if initialCommandOnce && initialCommand == "" && !interactiveRunner.IsUserShellAlive(scopeID, terminalID) {
		if h.terminalSvc != nil && h.terminalSvc.CursorMCPAuthenticationAttemptPending(terminalID) {
			return "", http.StatusConflict, "terminal_command_starting"
		}
		if h.terminalSvc != nil {
			h.terminalSvc.MarkCursorMCPAuthenticationAttemptFailed(terminalID)
		}
		return "", http.StatusGone, "terminal_command_completed"
	}
	launchFailed := initialCommandOnce
	if launchFailed {
		defer func() {
			if launchFailed && h.terminalSvc != nil {
				h.terminalSvc.MarkCursorMCPAuthenticationAttemptFailed(terminalID)
			}
		}()
	}
	h.logger.Info("handleUserShellWS: starting user shell handling",
		zap.String("session_id", sessionID),
		zap.String("terminal_id", terminalID),
		zap.String("label", label),
		zap.Bool("has_initial_command", initialCommand != ""))

	preferredShell := h.resolvePreferredShell(c.Request.Context())
	workingDir, err := h.resolveWorkingDir(execution, requestedWorkingDir)
	if err != nil {
		h.logger.Warn("handleUserShellWS: workspace path not ready",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return "", http.StatusServiceUnavailable, err.Error()
	}

	shellEnv := execution.RuntimeEnvironment()
	profileEnv := map[string]string(nil)
	if shellEnv == nil {
		// The runtime snapshot is authoritative for a live execution. Only
		// older/recovered executions without a snapshot need profile lookup.
		var err error
		profileEnv, err = h.lifecycleMgr.ExecutorProfileEnvForSession(c.Request.Context(), sessionID, scopeID)
		if err != nil {
			h.logger.Warn("failed to resolve executor profile environment for terminal",
				zap.String("session_id", sessionID), zap.Error(err))
			return "", http.StatusServiceUnavailable, "executor profile environment unavailable"
		}
		shellEnv = make(map[string]string, len(profileEnv))
	}
	// The effective runtime environment is authoritative: it includes managed
	// Git credentials and the shim-first PATH selected for this execution.
	// Profile resolution remains a fallback for recovered or older executions
	// that do not have an in-memory runtime snapshot.
	for key, value := range profileEnv {
		if _, exists := shellEnv[key]; !exists {
			shellEnv[key] = value
		}
	}

	opts := &process.UserShellOptions{
		Label: label, InitialCommand: initialCommand, InitialCommandOnce: initialCommandOnce, Env: shellEnv,
	}

	h.logger.Info("handleUserShellWS: calling StartUserShell",
		zap.String("session_id", sessionID),
		zap.String("terminal_id", terminalID),
		zap.String("working_dir", workingDir),
		zap.String("preferred_shell", preferredShell),
		zap.String("label", opts.Label),
		zap.Bool("has_initial_command", opts.InitialCommand != ""),
		zap.Int("profile_env_count", len(profileEnv)),
		zap.Int("shell_env_count", len(shellEnv)))

	info, err := interactiveRunner.StartUserShell(
		c.Request.Context(), scopeID, sessionID, terminalID, workingDir, preferredShell, opts,
	)
	if err != nil {
		h.logger.Error("failed to start user shell",
			zap.String("session_id", sessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		return "", http.StatusServiceUnavailable, err.Error()
	}
	if h.terminalSvc != nil {
		h.terminalSvc.MarkCursorMCPAuthenticationAttemptStarted(terminalID)
	}
	launchFailed = false

	h.logger.Info("handleUserShellWS: user shell started successfully",
		zap.String("session_id", sessionID),
		zap.String("terminal_id", terminalID),
		zap.String("process_id", info.ID),
		zap.Int("os_pid", info.OSPID))

	return info.ID, 0, ""
}

// errTerminalNotFound is the non-disclosing launch error. Missing metadata,
// a foreign environment, and an unauthorized owner share it so a caller
// cannot distinguish them.
const errTerminalNotFound = "terminal not found"

func (h *TerminalHandler) resolveOrdinaryTerminalLaunch(
	c *gin.Context,
	execution *lifecycle.AgentExecution,
	scopeID, terminalID, label, initialCommand string,
) (string, string, bool, string, string) {
	if h.terminalSvc == nil || !terminalservice.IsManaged(terminalID) {
		return label, initialCommand, false, "", ""
	}
	// Ownership comes from persisted terminal metadata, never from the
	// execution that happens to serve this environment. Tasks can share one
	// environment, so execution.TaskID may name a sibling task.
	owner, err := h.terminalSvc.OwnerForTerminal(c.Request.Context(), scopeID, terminalID)
	if err != nil {
		h.logger.Warn("failed to resolve persisted terminal owner",
			zap.String("session_id", execution.SessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		return "", "", false, "", errTerminalNotFound
	}
	if err := h.lifecycleMgr.CheckTaskEnvironmentAccess(c.Request.Context(), owner, scopeID); err != nil {
		h.logger.Warn("terminal owner is not authorized for this environment",
			zap.String("session_id", execution.SessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		return "", "", false, "", errTerminalNotFound
	}
	// The one-shot command is consumed only after the task/environment pair
	// above is authorized.
	info, err := h.terminalSvc.ClaimShellLaunchInfo(c.Request.Context(), owner, scopeID, terminalID)
	if err != nil {
		h.logger.Warn("failed to resolve persisted terminal launch info",
			zap.String("session_id", execution.SessionID), zap.Error(err))
		return "", "", false, "", errTerminalNotFound
	}
	return info.Label, info.InitialCommand, info.InitialCommandOnce, info.WorkingDir, ""
}

// handleUserShellWS handles WebSocket connections for user shell terminals.
// Each terminal tab gets its own independent shell process.
func (h *TerminalHandler) handleUserShellWS(
	c *gin.Context,
	execution *lifecycle.AgentExecution,
	scopeID string,
	terminalID string,
	interactiveRunner *process.InteractiveRunner,
) {
	sessionID := execution.SessionID
	processID, httpStatus, errMsg := h.startUserShellProcess(
		c, execution, scopeID, terminalID, interactiveRunner,
	)
	if errMsg != "" {
		if httpStatus == http.StatusGone && errMsg == "terminal_command_completed" {
			conn, err := terminalUpgrader.Upgrade(c.Writer, c.Request, nil)
			if err != nil {
				h.logger.Debug("failed to upgrade completed terminal websocket", zap.Error(err))
				return
			}
			closeFrame := gorillaws.FormatCloseMessage(gorillaws.CloseNormalClosure, "initial_command_completed")
			_ = conn.WriteControl(gorillaws.CloseMessage, closeFrame, time.Now().Add(time.Second))
			_ = conn.Close()
			return
		}
		c.JSON(httpStatus, gin.H{"error": errMsg})
		return
	}

	conn, err := terminalUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Error("failed to upgrade to WebSocket",
			zap.String("session_id", sessionID),
			zap.String("terminal_id", terminalID),
			zap.Error(err))
		return
	}

	h.logger.Info("user shell WebSocket connected",
		zap.String("session_id", sessionID),
		zap.String("terminal_id", terminalID),
		zap.String("process_id", processID),
		zap.Int("os_pid", osPIDForInteractiveProcess(interactiveRunner, processID)))

	wsw := newWsWriter(conn)
	h.runUserShellBridge(conn, sessionID, scopeID, terminalID, processID, interactiveRunner, wsw)
}

func osPIDForInteractiveProcess(runner *process.InteractiveRunner, processID string) int {
	if runner == nil || processID == "" {
		return 0
	}
	pid, ok := runner.GetOSPID(processID)
	if !ok {
		return 0
	}
	return pid
}
