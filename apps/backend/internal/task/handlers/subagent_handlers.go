package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type subagentMessagesResponse struct {
	Card     *v1.Message   `json:"card,omitempty"`
	Messages []*v1.Message `json:"messages"`
	Total    int           `json:"total"`
	HasMore  bool          `json:"has_more"`
	Cursor   string        `json:"cursor"`
}

func (h *TaskHandlers) httpListSubagents(c *gin.Context) {
	sessionID := strings.TrimSpace(c.Param("id"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id is required"})
		return
	}
	if h.service == nil {
		c.JSON(http.StatusOK, service.SubagentRunsResponse{Subagents: []service.SubagentRunDTO{}})
		return
	}
	runs, err := h.service.ListSubagentRuns(c.Request.Context(), sessionID)
	if err != nil {
		handleNotFound(c, h.logger, err, "session not found", zap.String("session_id", sessionID))
		return
	}
	if runs == nil {
		runs = []service.SubagentRunDTO{}
	}
	c.JSON(http.StatusOK, service.SubagentRunsResponse{Subagents: runs})
}

func (h *TaskHandlers) httpListSubagentMessages(c *gin.Context) {
	sessionID := strings.TrimSpace(c.Param("id"))
	callID := c.Param("message_id")
	if sessionID == "" || callID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id and call id are required"})
		return
	}
	limit, ok := parseSubagentMessagesLimit(c)
	if !ok {
		return
	}
	if h.service == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subagent not found"})
		return
	}
	page, err := h.service.ListSubagentMessages(c.Request.Context(), service.SubagentMessagesRequest{
		SessionID: sessionID,
		CallID:    callID,
		Before:    c.Query("before"),
		Limit:     limit,
	})
	if err != nil {
		handleNotFound(c, h.logger, err, "subagent not found",
			zap.String("session_id", sessionID), zap.String("call_id", callID))
		return
	}
	response := subagentMessagesResponse{
		Messages: make([]*v1.Message, 0, len(page.Messages)),
		HasMore:  page.HasMore,
	}
	if page.Card != nil {
		response.Card = toSubagentMessageDTO(page.Card)
	}
	for _, message := range page.Messages {
		response.Messages = append(response.Messages, toSubagentMessageDTO(message))
	}
	response.Total = len(response.Messages)
	if response.Total > 0 {
		response.Cursor = response.Messages[response.Total-1].ID
	}
	c.JSON(http.StatusOK, response)
}

func parseSubagentMessagesLimit(c *gin.Context) (int, bool) {
	raw, provided := c.GetQuery("limit")
	if !provided {
		return 0, true
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || parsed <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
		return 0, false
	}
	return parsed, true
}

// toSubagentMessageDTO keeps the rehydrated payload on externally stored
// messages; the standard DTO projection would strip it back to a summary.
func toSubagentMessageDTO(message *models.Message) *v1.Message {
	if message == nil {
		return nil
	}
	api := message.ToAPI()
	if models.ToolPayloadRemoved(message.Metadata) {
		return api
	}
	if message.PayloadDigest == "" && !models.HasIncrementalShellOutput(message.Metadata) {
		return api
	}
	metadata := make(map[string]any, len(message.Metadata)+1)
	for key, value := range message.Metadata {
		if key == models.ShellOutputStorageKey {
			continue
		}
		metadata[key] = value
	}
	if hidden, ok := api.Metadata["has_hidden_prompts"]; ok {
		metadata["has_hidden_prompts"] = hidden
	}
	api.Metadata = metadata
	return api
}
