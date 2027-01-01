package ssh

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/sshconnections"
	"github.com/kandev/kandev/internal/sshtransport"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
	cryptossh "golang.org/x/crypto/ssh"
)

type workspaceRemoveRequest struct {
	ExpectedStamp      string `json:"expected_stamp"`
	Root               string `json:"root"`
	Name               string `json:"name"`
	RemovalID          string `json:"removal_id"`
	AcknowledgeUnknown bool   `json:"acknowledge_unknown"`
}

type workspaceRemoveResult struct {
	Removed bool   `json:"removed"`
	Reason  string `json:"reason,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

func (r workspaceRemoveRequest) valid() bool {
	if r.ExpectedStamp == "" {
		return false
	}
	if r.RemovalID != "" {
		return r.Root == "" && r.Name == ""
	}
	return r.Root != "" && r.Name != "" && r.Name != "." && r.Name != ".." && !strings.ContainsAny(r.Name, "/\x00") && !strings.ContainsRune(r.Root, '\x00')
}

func (h *Handler) httpRemoveWorkspace(c *gin.Context) {
	var req workspaceRemoveRequest
	if err := c.ShouldBindJSON(&req); err != nil || !req.valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_workspace_removal"})
		return
	}
	requestCtx := c.Request.Context()
	executor, status, err := h.loadSSHExecutor(requestCtx, c.Param("id"))
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	client, target, cleanup, status, err := h.openExecutorAt(requestCtx, executor.ID, req.ExpectedStamp)
	defer cleanup()
	if err != nil {
		if errors.Is(err, sshconnections.ErrConflict) {
			c.JSON(status, gin.H{"error": "connection_changed", "code": "connection_changed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	if h.workspaceContext == nil || h.workspaces == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "ssh_workspace_removal_unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(requestCtx), 2*time.Minute)
	defer cancel()
	stop := context.AfterFunc(h.workspaceContext, cancel)
	defer stop()
	if h.workspaceContext.Err() != nil {
		cancel()
	}
	result, status, err := h.removeWorkspace(ctx, client, target, executor, req)
	identity, _ := authn.IdentityFromContext(requestCtx)
	h.logger.Info("manual SSH workspace removal", zap.String("executor_id", executor.ID), zap.String("user_id", identity.UserID), zap.String("host", target.Host), zap.String("root", req.Root), zap.String("directory", req.Name), zap.Bool("removed", result.Removed), zap.String("reason", result.Reason), zap.Error(err))
	if err != nil {
		c.JSON(status, gin.H{"error": "ssh_workspace_removal_failed"})
		return
	}
	if status == http.StatusConflict {
		c.JSON(status, gin.H{"error": "workspace_busy", "code": "workspace_busy"})
		return
	}
	c.JSON(status, result)
}

func (h *Handler) removeWorkspace(ctx context.Context, client *cryptossh.Client, target *sshtransport.SSHTarget, executor *models.Executor, req workspaceRemoveRequest) (workspaceRemoveResult, int, error) {
	if req.RemovalID != "" {
		return workspaceRemoveResult{Reason: agentruntime.SSHUnsupportedPlatformReason}, http.StatusOK, nil
	}
	directory := path.Join(req.Root, "tasks", req.Name)
	unlock, ok := agentruntime.TryLockSSHWorkspaceRemoval(directory)
	if !ok {
		return workspaceRemoveResult{}, http.StatusConflict, nil
	}
	defer unlock()
	shell, supported, err := agentruntime.SSHWorkspaceRemovalShell(ctx, client, executor.Config["ssh_shell"])
	if err != nil {
		return workspaceRemoveResult{}, http.StatusBadGateway, err
	}
	if !supported {
		return workspaceRemoveResult{Reason: agentruntime.SSHUnsupportedPlatformReason}, http.StatusOK, nil
	}
	row, roots, err := h.findWorkspaceForRemoval(ctx, client, target, executor, req)
	if err != nil {
		return workspaceRemoveResult{}, http.StatusBadGateway, err
	}
	if row == nil {
		return workspaceRemoveResult{Reason: "probe_failed", Detail: "workspace is not present in the configured roots"}, http.StatusOK, nil
	}
	host := models.SSHWorkspaceRemovalHost{Host: target.Host, HostFingerprint: target.PinnedFingerprint, Port: target.Port, SSHUser: target.User}
	reason, err := h.workspaces.CheckSSHWorkspaceRemoval(ctx, host, roots, *row, req.AcknowledgeUnknown)
	if err != nil {
		return workspaceRemoveResult{}, http.StatusInternalServerError, err
	}
	if reason != "" {
		return workspaceRemoveResult{Reason: reason}, http.StatusOK, nil
	}
	if err := ctx.Err(); err != nil {
		return workspaceRemoveResult{}, http.StatusBadGateway, err
	}
	outcome, err := agentruntime.RemoveSSHWorkspace(ctx, client, shell, req.Root, directory, h.logger)
	if err != nil {
		return workspaceRemoveResult{}, http.StatusBadGateway, err
	}
	return workspaceRemoveResult{Removed: outcome.Removed, Reason: outcome.SkipReason, Detail: outcome.Detail}, http.StatusOK, nil
}

func (h *Handler) findWorkspaceForRemoval(ctx context.Context, client *cryptossh.Client, target *sshtransport.SSHTarget, executor *models.Executor, req workspaceRemoveRequest) (*models.SSHWorkspace, []models.SSHWorkspaceRoot, error) {
	profiles, err := h.workspaces.ListSSHWorkspaceProfiles(ctx, executor.ID)
	if err != nil {
		return nil, nil, err
	}
	report, err := agentruntime.ScanSSHWorkspaces(ctx, client, executor.Config, profiles)
	if err != nil {
		return nil, nil, err
	}
	host := models.SSHWorkspaceRemovalHost{Host: target.Host, HostFingerprint: target.PinnedFingerprint, Port: target.Port, SSHUser: target.User}
	if err = h.workspaces.AnnotateSSHWorkspaces(ctx, host, &report); err != nil {
		return nil, nil, err
	}
	for i := range report.Workspaces {
		row := &report.Workspaces[i]
		if row.Root == req.Root && row.Name == req.Name && row.RemovalID == "" {
			return row, report.Roots, nil
		}
	}
	return nil, report.Roots, nil
}
