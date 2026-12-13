package dashboard

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/office/agents"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"go.uber.org/zap"
)

// -- Comments --
//
// Split out of handler.go so that file stays under revive's
// file-length-limit. All handlers below hang off *Handler and share its
// service, logger, and DTO shapes (CommentDTO, CreateCommentRequest, etc.,
// declared in dto.go).

func (h *Handler) listComments(c *gin.Context) {
	taskID := c.Param("id")

	if claims := agents.ClaimsFromContext(c); claims != nil {
		h.listCommentsForAgent(c, taskID, claims)
		return
	}

	ctx := c.Request.Context()
	comments, err := h.svc.ListComments(ctx, taskID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	runByComment := h.fetchRunStatusForComments(ctx, comments)
	dtos := make([]*CommentDTO, len(comments))
	for i, cm := range comments {
		dto := commentToDTO(cm)
		if r, ok := runByComment[cm.ID]; ok {
			dto.RunID = r.RunID
			dto.RunAgentID = r.AgentID
			dto.RunStatus = r.Status
			dto.RunError = r.ErrorMessage
		}
		dtos[i] = dto
	}
	c.JSON(http.StatusOK, CommentListResponse{Comments: dtos})
}

// listCommentsForAgent serves the guarded, bounded, reduced-projection
// comment window for an in-sandbox agent caller
// (REQ-OFFICE-AGENT-COMMENT-READS-001/002/003/004/005). The caller task
// identity comes only from the validated JWT claims, never from the
// request path or query string.
func (h *Handler) listCommentsForAgent(c *gin.Context, taskID string, claims *agents.AgentClaims) {
	if h.handoff == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "comment reads not configured"})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	ctx := c.Request.Context()

	var window *taskservice.CommentWindow
	var err error
	var chatProject string
	if resolver, ok := h.svc.repo.(interface {
		AgentChatReadProject(ctx context.Context, runID, agentID, workspaceID, chatID, targetID string) (string, error)
	}); ok {
		chatProject, err = resolver.AgentChatReadProject(ctx, claims.RunID, claims.AgentProfileID, claims.WorkspaceID, claims.TaskID, taskID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not check chat project access"})
			return
		}
	}
	switch {
	case chatProject != "":
		window, err = h.handoff.ListCommentsForProject(ctx, claims.WorkspaceID, chatProject, taskID, limit)
	case strings.TrimSpace(claims.TaskID) == "" && claims.RunID != "" && strings.TrimSpace(claims.WorkspaceID) != "":
		window, err = h.handoff.ListCommentsForTasklessRun(ctx, claims.WorkspaceID, taskID, limit)
	default:
		window, err = h.handoff.ListCommentsForCaller(ctx, claims.TaskID, taskID, limit)
	}
	if err != nil {
		if errors.Is(err, taskservice.ErrAccessDenied) {
			h.svc.appendDeniedCommentReadEvent(ctx, claims.RunID, taskID, claims.AgentProfileID, claims.SessionID, err)
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, window)
}

// fetchRunStatusForComments batches a per-comment run-status lookup.
// Returns an empty map when no comments are passed or the lookup
// fails — the handler degrades to the legacy run-less DTO shape so
// the comments list never errors on a missing index/table.
func (h *Handler) fetchRunStatusForComments(
	ctx context.Context, comments []*models.TaskComment,
) map[string]sqlite.CommentRunStatus {
	if len(comments) == 0 {
		return map[string]sqlite.CommentRunStatus{}
	}
	ids := make([]string, len(comments))
	for i, cm := range comments {
		ids[i] = cm.ID
	}
	runs, err := h.svc.GetRunsByCommentIDs(ctx, ids)
	if err != nil {
		h.logger.Warn("fetch run status for comments failed", zap.Error(err))
		return map[string]sqlite.CommentRunStatus{}
	}
	return runs
}

func (h *Handler) createComment(c *gin.Context) {
	var req CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Body == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "body is required"})
		return
	}
	taskID := c.Param("id")
	if agents.CallerFromContext(c) != nil ||
		(req.AuthorType != "" && req.AuthorType != userSentinel) {
		h.logger.Warn("reject agent comment on dashboard endpoint",
			zap.String("task_id", taskID))
		c.JSON(http.StatusForbidden, gin.H{
			"error": "agent comments must use the runtime comments endpoint",
		})
		return
	}
	ctx := c.Request.Context()
	commentID := strings.TrimSpace(req.ClientSubmissionID)
	if commentID == "" {
		commentID = uuid.New().String()
	}
	comment := &models.TaskComment{
		ID:                   commentID,
		TaskID:               taskID,
		AuthorType:           userSentinel,
		AuthorID:             userSentinel,
		Body:                 req.Body,
		Source:               userSentinel,
		TargetAgentProfileID: req.ExpectedAssigneeAgentProfileID,
		TargetSessionID:      strings.TrimSpace(req.SessionID),
	}
	// Replay an identical committed submission before checking mutable
	// recipient state: a lost response must not fail because the task moved.
	if existing, getErr := h.svc.GetTaskComment(ctx, commentID); getErr == nil && existing != nil {
		if !sameDashboardSubmission(existing, comment) {
			c.JSON(http.StatusConflict, gin.H{
				"error":      "submission id was already used for different content",
				"error_code": "submission_conflict",
			})
			return
		}
		c.JSON(http.StatusOK, CommentResponse{Comment: commentToDTO(existing)})
		return
	}
	if expected := req.ExpectedAssigneeAgentProfileID; expected != "" {
		fields, err := h.svc.GetTaskExecutionFields(ctx, taskID)
		if err != nil || fields == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": errTaskNotFound})
			return
		}
		if fields.AssigneeAgentProfileID != expected {
			c.JSON(http.StatusConflict, gin.H{
				"error":                     "task assignee changed before the message was sent",
				"error_code":                "assignee_changed",
				"assignee_agent_profile_id": fields.AssigneeAgentProfileID,
			})
			return
		}
		comment.TargetAgentProfileID = expected
	}
	if sessionID := strings.TrimSpace(req.SessionID); sessionID != "" {
		sessionTaskID, sessionAgentID, err := h.svc.GetTaskSessionBinding(ctx, sessionID)
		if err != nil || sessionTaskID != taskID {
			c.JSON(http.StatusConflict, gin.H{
				"error":      "the selected session is no longer valid for this task",
				"error_code": "session_stale",
			})
			return
		}
		if comment.TargetAgentProfileID != "" && sessionAgentID != comment.TargetAgentProfileID {
			c.JSON(http.StatusConflict, gin.H{
				"error":      "the selected session belongs to a different recipient",
				"error_code": "recipient_changed",
			})
			return
		}
		if comment.TargetAgentProfileID == "" {
			comment.TargetAgentProfileID = sessionAgentID
		}
		comment.TargetSessionID = sessionID
	}
	committed, created, err := h.svc.CreateCommentIdempotent(ctx, comment)
	if err != nil {
		switch {
		case errors.Is(err, errChatCommentForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case errors.Is(err, ErrCommentSubmissionConflict):
			c.JSON(http.StatusConflict, gin.H{
				"error":      err.Error(),
				"error_code": "submission_conflict",
			})
		case errors.Is(err, ErrCommentRecipientChanged):
			c.JSON(http.StatusConflict, gin.H{
				"error":      err.Error(),
				"error_code": "recipient_changed",
			})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
		if committed != nil {
			comment = committed
		}
	}
	c.JSON(status, CommentResponse{Comment: commentToDTO(comment)})
}

func sameDashboardSubmission(existing, submitted *models.TaskComment) bool {
	return existing.TaskID == submitted.TaskID &&
		existing.AuthorType == submitted.AuthorType &&
		existing.AuthorID == submitted.AuthorID &&
		existing.Body == submitted.Body &&
		existing.TargetAgentProfileID == submitted.TargetAgentProfileID &&
		existing.TargetSessionID == submitted.TargetSessionID
}

func commentToDTO(cm *models.TaskComment) *CommentDTO {
	return &CommentDTO{
		ID:         cm.ID,
		TaskID:     cm.TaskID,
		AuthorType: cm.AuthorType,
		AuthorID:   cm.AuthorID,
		Body:       cm.Body,
		Source:     cm.Source,
		// RFC3339Nano keeps sub-second precision so per-comment turn windows
		// in the UI can correctly include the agent message that triggered
		// the bridge — both timestamps are written within the same second
		// in office sessions, so seconds-only formatting collapses the
		// agent_message > comment ordering and excludes the reply.
		CreatedAt: cm.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}
