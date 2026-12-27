package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/service"
)

const (
	responseKeySuccess = "success"
	responseKeyPending = "pending"
)

func (h *TaskHandlers) httpGetTaskEnvironment(c *gin.Context) {
	taskID := c.Param("id")
	env, err := h.service.GetTaskEnvironmentByTaskID(c.Request.Context(), taskID)
	if err != nil {
		handleNotFound(c, h.logger, err, "task environment not found")
		return
	}
	if env == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no environment for this task"})
		return
	}
	c.JSON(http.StatusOK, env.ToAPI())
}

// httpGetTaskEnvironmentLive returns the recorded TaskEnvironment row plus a
// real-time snapshot of the underlying container (when applicable). Designed
// to be polled from the Executor Settings popover so users see state changes
// without a page reload.
func (h *TaskHandlers) httpGetTaskEnvironmentLive(c *gin.Context) {
	taskID := c.Param("id")
	env, err := h.service.GetTaskEnvironmentByTaskID(c.Request.Context(), taskID)
	if err != nil {
		handleNotFound(c, h.logger, err, "task environment not found")
		return
	}
	if env == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no environment for this task"})
		return
	}
	live, err := h.service.GetTaskEnvironmentLiveStatus(c.Request.Context(), taskID)
	if err != nil {
		h.logger.Warn("failed to fetch live container status",
			zap.String("task_id", taskID),
			zap.Error(err))
	}
	resp := gin.H{"environment": env.ToAPI()}
	if live != nil {
		resp["container"] = live
	}
	// SSH-backed environments get a parallel `ssh` block with the runtime
	// fields (host/user/workdir/forward ports) the popover surfaces. Service
	// returns nil on non-SSH environments, so this is a no-op for the other
	// executor types.
	if ssh, err := h.service.GetSSHLiveStatus(c.Request.Context(), taskID); err != nil {
		h.logger.Warn("failed to fetch live ssh status",
			zap.String("task_id", taskID),
			zap.Error(err))
	} else if ssh != nil {
		resp["ssh"] = ssh
	}
	if pluginExecutor, err := h.service.GetPluginExecutorEnvironmentStatus(c.Request.Context(), taskID); err != nil {
		h.logger.Warn("failed to fetch live plugin executor status", zap.String("task_id", taskID), zap.Error(err))
	} else if pluginExecutor != nil {
		resp["plugin_executor"] = pluginExecutor
	}
	if remoteMetrics, err := h.service.GetTaskRemoteExecutionMetrics(c.Request.Context(), taskID, c.Query("session_id")); err != nil {
		h.logger.Warn("failed to fetch scoped remote metrics", zap.String("task_id", taskID), zap.Error(err))
	} else if remoteMetrics != nil {
		resp["remote_metrics"] = remoteMetrics
	}
	c.JSON(http.StatusOK, resp)
}

type resetEnvironmentRequest struct {
	PushBranch bool `json:"push_branch"`
}

func (h *TaskHandlers) httpResetTaskEnvironment(c *gin.Context) {
	taskID := c.Param("id")
	var body resetEnvironmentRequest
	// The body is optional (an empty POST is valid: defaults to push_branch=false),
	// but a malformed JSON payload should be rejected loudly rather than silently
	// proceeding with a destructive reset.
	if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body: " + err.Error()})
		return
	}

	err := h.service.ResetTaskEnvironment(c.Request.Context(), taskID, service.ResetOptions{
		PushBranch: body.PushBranch,
	})
	if err == nil {
		c.JSON(http.StatusOK, gin.H{responseKeySuccess: true})
		return
	}
	status, response := resetEnvironmentErrorResponse(err)
	if status >= http.StatusInternalServerError || errors.Is(err, service.ErrBranchPushFailed) {
		h.logger.Error("reset task environment failed",
			zap.String("task_id", taskID),
			zap.Error(err))
	}
	c.JSON(status, response)
}

// resetEnvironmentErrorResponse maps a reset failure to a client response.
// Wrapped causes (git output, paths) stay in the server log, never the body.
func resetEnvironmentErrorResponse(err error) (int, gin.H) {
	switch {
	case errors.Is(err, service.ErrNoEnvironment):
		return http.StatusNotFound, gin.H{"error": service.ErrNoEnvironment.Error()}
	case errors.Is(err, service.ErrSessionRunning):
		return http.StatusConflict, gin.H{"error": service.ErrSessionRunning.Error()}
	case errors.Is(err, service.ErrBranchPushFailed):
		return http.StatusConflict, gin.H{
			"error":      service.ErrBranchPushFailed.Error(),
			"error_code": "branch_push_failed",
		}
	default:
		return http.StatusInternalServerError, gin.H{"error": "failed to reset task environment"}
	}
}
