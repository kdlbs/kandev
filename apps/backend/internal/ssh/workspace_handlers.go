package ssh

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/sshconnections"
	"github.com/kandev/kandev/internal/task/models"
)

const errWorkspaceScanFailed = "ssh_workspace_scan_failed"

type WorkspaceService interface {
	ListSSHWorkspaceProfiles(context.Context, string) ([]*models.ExecutorProfile, error)
	AnnotateSSHWorkspaces(context.Context, models.SSHWorkspaceRemovalHost, *models.SSHWorkspaceScan) error
	CheckSSHWorkspaceRemoval(context.Context, models.SSHWorkspaceRemovalHost, []models.SSHWorkspaceRoot, models.SSHWorkspace, bool) (string, error)
}

func (h *Handler) SetWorkspaceService(service WorkspaceService) { h.workspaces = service }

func (h *Handler) SetWorkspaceContext(ctx context.Context) *Handler {
	h.workspaceContext = ctx
	return h
}

func (h *Handler) httpListWorkspaces(c *gin.Context) {
	ctx := c.Request.Context()
	executor, status, err := h.loadSSHExecutor(ctx, c.Param("id"))
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	stamp := executor.Config["ssh_connection_stamp"]
	client, target, cleanup, status, err := h.openExecutorAt(ctx, executor.ID, stamp)
	defer cleanup()
	if err != nil {
		if errors.Is(err, sshconnections.ErrConflict) {
			c.JSON(status, gin.H{"code": "connection_changed", "error": "connection_changed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	if h.workspaces == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "ssh_workspace_scan_unavailable"})
		return
	}
	profiles, err := h.workspaces.ListSSHWorkspaceProfiles(ctx, executor.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": errWorkspaceScanFailed})
		return
	}
	report, err := agentruntime.ScanSSHWorkspaces(ctx, client, executor.Config, profiles)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": errWorkspaceScanFailed})
		return
	}
	host := models.SSHWorkspaceRemovalHost{Host: target.Host, HostFingerprint: target.PinnedFingerprint, Port: target.Port, SSHUser: target.User}
	if err = h.workspaces.AnnotateSSHWorkspaces(ctx, host, &report); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": errWorkspaceScanFailed})
		return
	}
	report.ConnectionStamp = stamp
	c.JSON(http.StatusOK, report)
}
