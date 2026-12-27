package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func (s *Server) handleBackgroundWorkAction(c *gin.Context) {
	var req streams.BackgroundWorkActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, streams.BackgroundWorkActionResponse{
			Success: false,
			Error:   "invalid request body: " + err.Error(),
		})
		return
	}
	if req.Action == streams.SessionActionWakeups {
		c.JSON(http.StatusOK, s.procMgr.ControlWakeups(c.Request.Context(), req))
		return
	}
	handle, isProcessGroupStop := streams.ParseTurnProcessGroupStopData(req.Data)
	if req.Action == streams.WorkloadActionStop && isProcessGroupStop {
		c.JSON(http.StatusOK, s.stopTurnProcessGroup(c.Request.Context(), req, handle))
		return
	}
	adpt := s.procMgr.GetAdapter()
	if adpt == nil {
		c.JSON(http.StatusOK, streams.BackgroundWorkActionResponse{
			Success: false,
			WorkID:  req.WorkID,
			RunID:   req.RunID,
			Action:  req.Action,
			Error:   "agent process not running or adapter not connected",
		})
		return
	}
	bwp, ok := adpt.(adapter.BackgroundWorkProvider)
	if !ok {
		c.JSON(http.StatusOK, streams.BackgroundWorkActionResponse{
			Success: false,
			WorkID:  req.WorkID,
			RunID:   req.RunID,
			Action:  req.Action,
			Error:   "background actions unsupported by agent adapter",
		})
		return
	}
	resp, err := bwp.PerformBackgroundWorkAction(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, streams.BackgroundWorkActionResponse{
			Success: false,
			WorkID:  req.WorkID,
			RunID:   req.RunID,
			Action:  req.Action,
			Error:   err.Error(),
		})
		return
	}
	if resp == nil {
		c.JSON(http.StatusOK, streams.BackgroundWorkActionResponse{
			Success: true,
			WorkID:  req.WorkID,
			RunID:   req.RunID,
			Action:  req.Action,
		})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) stopTurnProcessGroup(
	ctx context.Context,
	req streams.BackgroundWorkActionRequest,
	handle string,
) streams.BackgroundWorkActionResponse {
	resp := streams.BackgroundWorkActionResponse{
		WorkID: req.WorkID, RunID: req.RunID, Action: req.Action,
	}
	if s.procMgr == nil {
		resp.Error = "agent process manager unavailable"
		resp.Uncertain = true
		return resp
	}
	if err := s.procMgr.StopTurnProcessGroup(ctx, handle); err != nil {
		resp.Error = err.Error()
		resp.Uncertain = true
		return resp
	}
	resp.Success = true
	return resp
}

func (s *Server) handleTurnProcessGroupList(c *gin.Context) {
	var req streams.TurnProcessGroupListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	resp := streams.TurnProcessGroupListResponse{Status: streams.TurnProcessGroupListUnknown}
	if s.procMgr != nil {
		resp = s.procMgr.ListTurnProcessGroups(c.Request.Context(), req)
	}
	c.JSON(http.StatusOK, resp)
}
