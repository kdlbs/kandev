package agentchat

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/office/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

type handler struct{ Service }

func RegisterRoutes(router *gin.RouterGroup, repo *sqlite.Repository, sched *scheduler.SchedulerService) {
	h := handler{Service{repo: repo, scheduler: sched}}
	router.GET("/workspaces/:wsId/chat-status", requireUser, h.statuses)
	chat := router.Group("/workspaces/:wsId/agents/:id/chat", requireUser, h.checkAgent)
	chat.GET("", h.history)
	chat.POST("", h.send)
	chat.GET("/project-access", h.projectAccess)
	chat.PUT("/project-access/:projectId", h.setProjectAccess)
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
	c.Set("agentChatCanReply", chatReplyAvailable(agent))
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
		delivery[id] = projectDelivery(state)
	}
	canReply, _ := c.Get("agentChatCanReply")
	c.JSON(http.StatusOK, gin.H{"messages": page.Messages, "before": page.Before, "delivery": delivery, "can_reply": canReply})
}

type deliveryStatus struct {
	Activity *sqlite.ChatActivity `json:"activity,omitempty"`
	RunID    string               `json:"run_id,omitempty"`
	Outcome  string               `json:"outcome,omitempty"`
	RetryAt  *time.Time           `json:"retry_at,omitempty"`
	Status   string               `json:"status"`
	Error    string               `json:"error,omitempty"`
}

func projectDelivery(state sqlite.ChatDelivery) deliveryStatus {
	status := state.Status
	if retryUnlaunchedPause(state) {
		status = "paused"
	}
	return deliveryStatus{Status: status, Outcome: state.Outcome, RunID: state.RunID, Error: state.ErrorMessage, RetryAt: state.RetryAt, Activity: state.Activity}
}

func (h *handler) send(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var req Submission
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_message", "error": "invalid message"})
		return
	}
	identity, _ := authn.FromGin(c)
	id, err := h.Send(c.Request.Context(), c.Param("wsId"), c.Param("id"), identity.UserID, req)
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"message_id": id})
		return
	}
	writeSendError(c, id, err)
}

func writeSendError(c *gin.Context, id string, err error) {
	status, code := sendErrorStatus(err)
	body := gin.H{"code": code, "error": err.Error()}
	if status == http.StatusServiceUnavailable {
		body["error"] = "chat service unavailable"
	}
	if id != "" {
		body["message_id"] = id
	}
	c.JSON(status, body)
}

func sendErrorStatus(err error) (int, string) {
	var agent *scheduler.AgentUnavailableError
	switch {
	case errors.Is(err, errInvalidMessage):
		return http.StatusBadRequest, "invalid_message"
	case errors.Is(err, sqlite.ErrInvalidChatProject):
		return http.StatusBadRequest, "invalid_project"
	case errors.Is(err, errMessageNotFound):
		return http.StatusNotFound, "message_not_found"
	case errors.Is(err, errUnsupportedExecutor):
		return http.StatusConflict, "unsupported_executor"
	case errors.Is(err, sqlite.ErrChatMessageConflict):
		return http.StatusConflict, "submission_conflict"
	case errors.Is(err, shared.ErrWorkspacePaused):
		return http.StatusConflict, workspacePausedOutcome
	case errors.As(err, &agent):
		return http.StatusConflict, "agent_" + string(agent.Status)
	case errors.Is(err, errAdmissionRefused):
		return http.StatusConflict, "admission_refused"
	default:
		return http.StatusServiceUnavailable, "service_unavailable"
	}
}
