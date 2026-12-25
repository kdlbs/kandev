package websocket

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	gorillaws "github.com/gorilla/websocket"
	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types"
	terminalservice "github.com/kandev/kandev/internal/terminal/service"
)

func (h *TerminalHandler) connectRemoteUserShell(
	c *gin.Context, execution *runtimeapi.AgentExecution, envID, terminalID string,
) *gorillaws.Conn {
	if !checkWebSocketOrigin(c.Request) {
		c.Status(http.StatusForbidden)
		return nil
	}
	if h.terminalSvc != nil {
		unlock := h.terminalSvc.LockShell(envID, terminalID)
		defer unlock()
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "remote execution not available"})
		return nil
	}
	if !h.startRemoteUserShell(c, execution, client, envID, terminalID) {
		return nil
	}
	conn, err := client.StreamShellTerminal(c.Request.Context(), terminalID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return nil
	}
	return conn
}

func (h *TerminalHandler) remoteShellSettings(
	c *gin.Context, execution *runtimeapi.AgentExecution, envID, terminalID string,
) (types.ShellTerminalStartRequest, bool, int, string) {
	settings := types.ShellTerminalStartRequest{
		TerminalID: terminalID, Cols: 80, Rows: 24,
		Scope: types.ShellTerminalScope{EnvironmentID: envID},
	}
	_, command, message := h.resolveShellLabel(c)
	if message != "" {
		return settings, false, http.StatusBadRequest, message
	}
	if h.terminalSvc != nil && terminalservice.IsManaged(terminalID) {
		ctx := c.Request.Context()
		if err := h.lifecycleMgr.CheckTaskEnvironmentAccess(ctx, execution.TaskID, envID); err != nil {
			return settings, false, http.StatusNotFound, errTerminalNotFound
		}
		info, err := h.terminalSvc.ShellLaunchInfo(ctx, execution.TaskID, envID, terminalID)
		if err != nil {
			return settings, false, http.StatusNotFound, errTerminalNotFound
		}
		settings.Scope.TaskID = execution.TaskID
		settings.WorkingDir, settings.InitialCommand = info.WorkingDir, info.InitialCommand
		return settings, info.InitialCommandOnce, 0, ""
	}
	if command == "" {
		if runner := h.lifecycleMgr.GetInteractiveRunner(); runner != nil {
			command = runner.LookupShellInitialCommand(envID, terminalID)
		}
	}
	if h.terminalSvc != nil && strings.HasPrefix(terminalID, "script-") && command == "" {
		settings.AttachOnly = true
	}
	settings.InitialCommand = command
	return settings, false, 0, ""
}

func (h *TerminalHandler) startRemoteUserShell(
	c *gin.Context, execution *runtimeapi.AgentExecution, client *runtimeapi.AgentCtlClient, envID, terminalID string,
) bool {
	ctx := c.Request.Context()
	settings, oneShot, status, message := h.remoteShellSettings(c, execution, envID, terminalID)
	if status != 0 {
		c.JSON(status, gin.H{"error": message})
		return false
	}
	if !h.checkRemoteShellCapability(c, client, settings, oneShot) {
		return false
	}
	if oneShot {
		info, err := h.terminalSvc.ClaimShellLaunchInfo(ctx, settings.Scope.TaskID, envID, terminalID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": errTerminalNotFound})
			return false
		}
		settings.InitialCommand = info.InitialCommand
		settings.AttachOnly = info.InitialCommand == ""
	}
	result, err := client.StartShellTerminalWithSettings(ctx, settings)
	if err != nil {
		h.reportRemoteShellStartFailure(c, settings, oneShot, err)
		return false
	}
	if oneShot && result.InitialCommandSent {
		h.terminalSvc.MarkCursorMCPAuthenticationAttemptStarted(terminalID)
	}
	return true
}

func (h *TerminalHandler) checkRemoteShellCapability(
	c *gin.Context, client *runtimeapi.AgentCtlClient, settings types.ShellTerminalStartRequest, oneShot bool,
) bool {
	if settings.InitialCommand == "" && settings.WorkingDir == "" && !settings.AttachOnly {
		return true
	}
	err := client.RequireCapability(c.Request.Context(), types.ShellTerminalSettingsCapability)
	switch {
	case err == nil:
		return true
	case errors.Is(err, runtimeapi.ErrCapabilityUnsupported):
		if oneShot {
			h.terminalSvc.MarkCursorMCPAuthenticationAttemptFailed(settings.TerminalID)
		}
		closeUnavailableTerminal(c, http.StatusConflict, "terminal runtime upgrade required",
			gorillaws.CloseNormalClosure, "terminal_runtime_upgrade_required")
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	}
	return false
}

func (h *TerminalHandler) reportRemoteShellStartFailure(
	c *gin.Context, settings types.ShellTerminalStartRequest, oneShot bool, err error,
) {
	var rejected *runtimeapi.ShellTerminalStartError
	if errors.As(err, &rejected) {
		if oneShot && (rejected.StatusCode < 500 || rejected.StatusCode == http.StatusInternalServerError) {
			h.terminalSvc.MarkCursorMCPAuthenticationAttemptFailed(settings.TerminalID)
		}
		if settings.AttachOnly && rejected.StatusCode == http.StatusNotFound {
			closeUnavailableTerminal(c, http.StatusGone, errTerminalNotFound,
				gorillaws.CloseNormalClosure, "initial_command_completed")
			return
		}
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
}
