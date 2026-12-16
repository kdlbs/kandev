package testharness

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type scheduledStreamEventData struct {
	Type        string                     `json:"type"`
	Text        string                     `json:"text,omitempty"`
	Role        string                     `json:"role,omitempty"`
	ToolCallID  string                     `json:"tool_call_id,omitempty"`
	ToolTitle   string                     `json:"tool_title,omitempty"`
	ToolStatus  string                     `json:"tool_status,omitempty"`
	Normalized  *streams.NormalizedPayload `json:"normalized,omitempty"`
	MessageID   string                     `json:"message_id,omitempty"`
	MessageType string                     `json:"message_type,omitempty"`
	IsAppend    bool                       `json:"is_append,omitempty"`
	Data        map[string]any             `json:"data,omitempty"`
}

type scheduledStreamEventPayload struct {
	Type        string                    `json:"type"`
	Timestamp   string                    `json:"timestamp"`
	AgentID     string                    `json:"agent_id"`
	ExecutionID string                    `json:"execution_id"`
	TaskID      string                    `json:"task_id"`
	SessionID   string                    `json:"session_id"`
	Data        *scheduledStreamEventData `json:"data"`
}

type scheduledAgentReadyPayload struct {
	AgentExecutionID        string `json:"agent_execution_id"`
	TaskID                  string `json:"task_id"`
	SessionID               string `json:"session_id"`
	Status                  string `json:"status"`
	ScheduledTurnCompletion bool   `json:"scheduled_turn_completion,omitempty"`
	ScheduledTurnError      string `json:"scheduled_turn_error,omitempty"`
}

type openCodeScheduledFixtureRequest struct {
	SessionID  string `json:"session_id"`
	ToolCallID string `json:"tool_call_id"`
	ToolTitle  string `json:"tool_title"`
	Text       string `json:"text"`
	Error      string `json:"error"`
}

func openCodeScheduledTurnStartHandler(
	repo *sqliterepo.Repository, eventBus bus.EventBus, log *logger.Logger,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req openCodeScheduledFixtureRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			errJSON(c, http.StatusBadRequest, errInvalidJSONPrefix+err.Error())
			return
		}
		session, ok := loadFixtureSession(c, repo, req.SessionID)
		if !ok {
			return
		}
		toolCallID := strings.TrimSpace(req.ToolCallID)
		if toolCallID == "" {
			toolCallID = "scheduled-tool-1"
		}
		toolTitle := strings.TrimSpace(req.ToolTitle)
		if toolTitle == "" {
			toolTitle = "Check review threads"
		}
		ctx := c.Request.Context()
		publishScheduledStreamEvent(ctx, eventBus, session, scheduledStreamEventData{
			Type: streams.EventTypeTurnStarted,
			Data: scheduledFixtureMarker(),
		})
		publishScheduledStreamEvent(ctx, eventBus, session, scheduledStreamEventData{
			Type:       "tool_call",
			ToolCallID: toolCallID,
			ToolTitle:  toolTitle,
			ToolStatus: "running",
			Normalized: streams.NewGeneric("shell", map[string]any{"command": "gh pr checks 42"}),
			Data:       scheduledFixtureMarker(),
		})
		publishScheduledStreamEvent(ctx, eventBus, session, scheduledStreamEventData{
			Type:        "message_streaming",
			MessageID:   "scheduled-assistant-message",
			MessageType: "message",
			IsAppend:    false,
			Text:        "Checking CI…",
			Role:        "assistant",
			Data:        scheduledFixtureMarker(),
		})
		if log != nil {
			log.Debug("seeded scheduled turn start", zap.String("session_id", session.ID))
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "session_id": session.ID, "tool_call_id": toolCallID})
	}
}

func openCodeScheduledTurnFinishHandler(
	repo *sqliterepo.Repository, eventBus bus.EventBus, log *logger.Logger,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req openCodeScheduledFixtureRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			errJSON(c, http.StatusBadRequest, errInvalidJSONPrefix+err.Error())
			return
		}
		session, ok := loadFixtureSession(c, repo, req.SessionID)
		if !ok {
			return
		}
		toolCallID := strings.TrimSpace(req.ToolCallID)
		if toolCallID == "" {
			toolCallID = "scheduled-tool-1"
		}
		ctx := c.Request.Context()
		status := "completed"
		if strings.TrimSpace(req.Error) != "" {
			status = "failed"
		}
		output := "all checks passed"
		if req.Text != "" {
			output = req.Text
		}
		normalized := streams.NewGeneric("shell", map[string]any{"command": "gh pr checks 42"})
		if generic := normalized.Generic(); generic != nil {
			generic.Output = output
		}
		publishScheduledStreamEvent(ctx, eventBus, session, scheduledStreamEventData{
			Type:       "tool_update",
			ToolCallID: toolCallID,
			ToolStatus: status,
			Normalized: normalized,
			Data:       scheduledFixtureMarker(),
		})
		if status == "completed" {
			publishScheduledStreamEvent(ctx, eventBus, session, scheduledStreamEventData{
				Type:        "message_streaming",
				MessageID:   "scheduled-assistant-message",
				MessageType: "message",
				IsAppend:    true,
				Text:        " Scheduled run complete.",
				Role:        "assistant",
				Data:        scheduledFixtureMarker(),
			})
		}
		publishScheduledReady(ctx, eventBus, session, strings.TrimSpace(req.Error))
		if log != nil {
			log.Debug("seeded scheduled turn finish", zap.String("session_id", session.ID))
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "session_id": session.ID, "status": status})
	}
}

func loadFixtureSession(
	c *gin.Context, repo *sqliterepo.Repository, sessionID string,
) (*models.TaskSession, bool) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		errJSON(c, http.StatusBadRequest, "session_id is required")
		return nil, false
	}
	session, err := repo.GetTaskSession(c.Request.Context(), sessionID)
	if err != nil || session == nil {
		errJSON(c, http.StatusNotFound, "task session not found")
		return nil, false
	}
	return session, true
}

func scheduledFixtureMarker() map[string]any {
	return map[string]any{
		streams.AgentEventDataSynthetic:       true,
		streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
		streams.AgentEventDataScheduledTurn:   true,
	}
}

func publishScheduledStreamEvent(
	ctx context.Context,
	eventBus bus.EventBus,
	session *models.TaskSession,
	data scheduledStreamEventData,
) {
	if eventBus == nil || session == nil {
		return
	}
	payload := scheduledStreamEventPayload{
		Type:        "agent/event",
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
		AgentID:     session.AgentExecutionID,
		ExecutionID: session.AgentExecutionID,
		TaskID:      session.TaskID,
		SessionID:   session.ID,
		Data:        &data,
	}
	_ = eventBus.Publish(
		ctx,
		events.BuildAgentStreamSubject(session.ID),
		bus.NewEvent(events.AgentStream, "testharness", payload),
	)
}

func publishScheduledReady(
	ctx context.Context,
	eventBus bus.EventBus,
	session *models.TaskSession,
	errorMessage string,
) {
	if eventBus == nil || session == nil {
		return
	}
	payload := scheduledAgentReadyPayload{
		AgentExecutionID:        session.AgentExecutionID,
		TaskID:                  session.TaskID,
		SessionID:               session.ID,
		Status:                  "ready",
		ScheduledTurnCompletion: true,
		ScheduledTurnError:      errorMessage,
	}
	_ = eventBus.Publish(
		ctx,
		events.AgentReady,
		bus.NewEvent(events.AgentReady, "testharness", payload),
	)
}
