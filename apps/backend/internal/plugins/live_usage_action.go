package plugins

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/analytics/models"
	"github.com/kdlbs/kandev/apps/backend/internal/common/usagehistory"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/pluginsdk"
)

type liveUsageSourceReader interface {
	ReadLiveUsageSource(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error)
}

// SetLiveUsageSource wires the action-only reader during backend composition.
func (s *Service) SetLiveUsageSource(source liveUsageSourceReader) {
	s.liveUsageSource = source
}

func (c *Controller) prepareLiveUsageAction(ctx context.Context, httpCtx *gin.Context, record *store.Record, action manifest.Action, verified *pluginsdk.VerifiedActionContext) (*models.LiveUsageSource, bool) {
	if c.svc.liveUsageSource == nil || !action.LiveUsageSource || verified.SessionID == "" {
		return nil, true
	}
	if action.ResourceScope != manifest.ActionScopeTask || !record.CanRead(resourceSessionUsage) {
		httpCtx.JSON(http.StatusForbidden, gin.H{actionErrorField: "live usage is not permitted for this action"})
		return nil, false
	}
	source, err := c.svc.liveUsageSource.ReadLiveUsageSource(ctx, verified.WorkspaceID, verified.TaskID, verified.SessionID)
	if err != nil {
		writeLiveUsageSourceError(ctx, httpCtx, err)
		return nil, false
	}
	switch {
	case source.Ineligible:
		verified.LiveUsageSource = &pluginsdk.LiveUsageSource{Status: pluginsdk.LiveUsageSourceIneligible}
	case source.TranscriptID == "":
		verified.LiveUsageSource = &pluginsdk.LiveUsageSource{Status: pluginsdk.LiveUsageSourceNoTranscript}
	default:
		verified.LiveUsageSource = &pluginsdk.LiveUsageSource{Status: pluginsdk.LiveUsageSourceEligible, TranscriptID: source.TranscriptID}
	}
	return &source, true
}

func (c *Controller) revalidateLiveUsageAction(ctx context.Context, httpCtx *gin.Context, verified pluginsdk.VerifiedActionContext, expected models.LiveUsageSource) bool {
	task, err := c.svc.taskData.GetTask(ctx, verified.TaskID)
	if err != nil {
		writeLiveUsageSourceError(ctx, httpCtx, err)
		return false
	}
	if task == nil || task.WorkspaceID != verified.WorkspaceID {
		writeLiveUsageSourceError(ctx, httpCtx, usagehistory.ErrNotVisible)
		return false
	}
	current, err := c.svc.liveUsageSource.ReadLiveUsageSource(ctx, verified.WorkspaceID, verified.TaskID, verified.SessionID)
	if err != nil {
		writeLiveUsageSourceError(ctx, httpCtx, err)
		return false
	}
	if current != expected {
		httpCtx.JSON(http.StatusConflict, gin.H{actionErrorField: "live usage source changed"})
		return false
	}
	return true
}

func writeLiveUsageSourceError(ctx context.Context, httpCtx *gin.Context, err error) {
	switch {
	case errors.Is(httpCtx.Request.Context().Err(), context.Canceled):
		return
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		httpCtx.JSON(http.StatusGatewayTimeout, gin.H{actionErrorField: "plugin action timed out"})
	case errors.Is(err, usagehistory.ErrNotVisible), errors.Is(err, repoerrors.ErrTaskNotFound), taskservice.IsForbidden(err):
		httpCtx.JSON(http.StatusNotFound, gin.H{actionErrorField: "session not found"})
	default:
		httpCtx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "live usage source unavailable"})
	}
}
