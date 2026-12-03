package agentchat

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/office/agents"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/scheduler"
)

type handler struct{ Service }

func RegisterRoutes(router *gin.RouterGroup, repo *sqlite.Repository, sched *scheduler.SchedulerService) {
	h := handler{Service{repo: repo, scheduler: sched}}
	router.GET("/workspaces/:wsId/chat-status", requireUser, h.statuses)
	chat := router.Group("/workspaces/:wsId/agents/:id/chat", requireUser, h.checkAgent)
	chat.GET("", h.history)
	chat.POST("", h.send)
}

func requireUser(c *gin.Context) {
	id, ok := authn.FromGin(c)
	if !ok || id.UserID == "" || agents.CallerFromContext(c) != nil || agents.ClaimsFromContext(c) != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "workspace manager required"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (h *handler) checkAgent(c *gin.Context) {
	agent, err := h.repo.GetAgentInstance(c.Request.Context(), c.Param("id"))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && agent.WorkspaceID != c.Param("wsId")) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "agent not found"})
		return
	}
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "agent unavailable"})
		return
	}
	c.Next()
}

func (h *handler) statuses(c *gin.Context) {
	states, err := h.repo.AgentChatStatuses(c.Request.Context(), c.Param("wsId"))
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not load chat statuses"})
		return
	}
	c.JSON(http.StatusOK, states)
}

func (h *handler) history(c *gin.Context) {
	ctx := c.Request.Context()
	page, err := h.repo.AgentChatHistory(ctx, c.Param("wsId"), c.Param("id"), c.Query("before"))
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not load conversation"})
		return
	}
	var ids []string
	for _, m := range page.Messages {
		if m.AuthorType == "user" {
			ids = append(ids, m.ID)
		}
	}
	states, err := h.repo.AgentChatDelivery(ctx, ids)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not load message status"})
		return
	}
	delivery := make(map[string]deliveryStatus, len(states))
	for id, state := range states {
		delivery[id] = deliveryStatus{Status: state.Status, RunID: state.RunID, Error: state.ErrorMessage, RetryAt: state.RetryAt, Activity: state.Activity}
	}
	c.JSON(http.StatusOK, gin.H{"messages": page.Messages, "before": page.Before, "delivery": delivery})
}

type deliveryStatus struct {
	Activity *sqlite.ChatActivity `json:"activity,omitempty"`
	RunID    string               `json:"run_id,omitempty"`
	RetryAt  *time.Time           `json:"retry_at,omitempty"`
	Status   string               `json:"status"`
	Error    string               `json:"error,omitempty"`
}

func (h *handler) send(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var req Submission
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid message"})
		return
	}
	identity, _ := authn.FromGin(c)
	id, err := h.Send(c.Request.Context(), c.Param("wsId"), c.Param("id"), identity.UserID, req)
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"message_id": id})
		return
	}
	switch {
	case errors.Is(err, errInvalidMessage):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, sql.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
	case id != "" || errors.Is(err, sqlite.ErrChatMessageConflict):
		c.JSON(http.StatusConflict, gin.H{"message_id": id, "error": err.Error()})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not save message"})
	}
}
