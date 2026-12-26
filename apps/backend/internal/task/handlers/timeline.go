package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type timelineResponse struct {
	*service.TimelineWindow
	Turns []dto.TurnDTO `json:"turns"`
}

func timelineDTO(window *service.TimelineWindow) timelineResponse {
	out := timelineResponse{TimelineWindow: window, Turns: []dto.TurnDTO{}}
	for _, turn := range window.Turns {
		out.Turns = append(out.Turns, dto.FromTurn(turn))
	}
	return out
}

func (h *MessageHandlers) httpTimelineMembers(c *gin.Context) {
	params, ok := h.parseListMessageParams(c)
	if ok {
		h.httpTimeline(c, params)
	}
}

func (h *MessageHandlers) httpTimeline(c *gin.Context, p listMessagesParams) {
	if p.authorType != "" || p.sort == "asc" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timeline filters"})
		return
	}
	window, err := h.service.ReadTimeline(c.Request.Context(), service.TimelineRequest{
		SummaryOnly: c.Query("summary_only") == "true",
		SessionID:   c.Param("id"), Before: p.before, After: p.after, Around: p.around, Limit: p.limit,
		GroupID: c.Param("group_id"), ParentID: c.Param("message_id"), Epoch: c.Query("epoch"),
	})
	switch {
	case err == nil:
		c.JSON(http.StatusOK, timelineDTO(window))
	case errors.Is(err, repoerrors.ErrTaskNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
	case errors.Is(err, service.ErrTimelineChanged):
		c.JSON(http.StatusConflict, gin.H{"error": "timeline membership changed"})
	case errors.Is(err, service.ErrTimelineRequest):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timeline request"})
	default:
		h.logger.Error("failed to read timeline", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read timeline"})
	}
}

func (h *MessageHandlers) wsTimeline(ctx context.Context, msg *ws.Message, req wsListMessagesRequest) (*ws.Message, error) {
	if req.Sort == messageSortAsc {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid timeline sort", nil)
	}
	window, err := h.service.ReadTimeline(ctx, service.TimelineRequest{SessionID: req.TaskSessionID, Before: req.Before,
		After: req.After, Around: req.Around, Limit: req.Limit})
	switch {
	case err == nil:
		return ws.NewResponse(msg.ID, msg.Action, timelineDTO(window))
	case errors.Is(err, repoerrors.ErrTaskNotFound):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "message not found", nil)
	case errors.Is(err, service.ErrTimelineRequest):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid timeline request", nil)
	default:
		h.logger.Error("failed to read timeline", zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read timeline", nil)
	}
}
