package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
)

type sessionRouteAttemptReader interface {
	ListRouteAttempts(ctx context.Context, sessionID string) ([]dynamicruntime.RouteAttempt, error)
}

type sessionRouteEventDTO struct {
	ID                      string `json:"id"`
	ExecutionProfileID      string `json:"execution_profile_id"`
	PriorExecutionProfileID string `json:"prior_execution_profile_id,omitempty"`
	RouteGeneration         int64  `json:"route_generation"`
	Reason                  string `json:"reason"`
	CreatedAt               string `json:"created_at"`
}

type sessionRouteEventsResponse struct {
	Events []sessionRouteEventDTO `json:"events"`
}

func (h *TaskHandlers) httpListSessionRouteEvents(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id is required"})
		return
	}
	if err := h.service.AuthorizeSessionAccess(c.Request.Context(), sessionID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	events := make([]sessionRouteEventDTO, 0)
	reader, ok := h.repo.(sessionRouteAttemptReader)
	if !ok {
		c.JSON(http.StatusOK, sessionRouteEventsResponse{Events: events})
		return
	}
	attempts, err := reader.ListRouteAttempts(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Error("failed to list session route attempts", zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list route events"})
		return
	}
	previous := ""
	for _, attempt := range attempts {
		prior := ""
		if previous != "" && previous != attempt.ExecutionProfileID {
			prior = previous
		}
		createdAt := attempt.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}
		events = append(events, sessionRouteEventDTO{
			ID:                      attempt.ExecutionProfileID + ":" + strconv.FormatInt(attempt.Generation, 10),
			ExecutionProfileID:      attempt.ExecutionProfileID,
			PriorExecutionProfileID: prior,
			RouteGeneration:         attempt.Generation,
			Reason:                  attempt.Reason,
			CreatedAt:               createdAt.UTC().Format(time.RFC3339Nano),
		})
		previous = attempt.ExecutionProfileID
	}
	c.JSON(http.StatusOK, sessionRouteEventsResponse{Events: events})
}
