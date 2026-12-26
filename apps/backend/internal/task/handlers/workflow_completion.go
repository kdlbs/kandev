package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
)

type workflowCompletionRecoveryRequest struct {
	Version     string `json:"version"`
	OperationID string `json:"operation_id"`
	LinkID      string `json:"link_id,omitempty"`
}

func (h *TaskHandlers) httpGetWorkflowCompletionRecovery(c *gin.Context) {
	snapshot, err := h.service.GetWorkflowCompletionRecovery(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.writeWorkflowCompletionRecoveryError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

func (h *TaskHandlers) httpRetryWorkflowCompletion(c *gin.Context) {
	request, ok := decodeWorkflowCompletionRecoveryRequest(c)
	if !ok {
		return
	}
	if request.LinkID != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
		return
	}
	result, err := h.service.RequestWorkflowCompletionRecovery(
		c.Request.Context(), c.Param("id"), service.WorkflowCompletionRequestRetry,
		request.Version, request.OperationID, "",
	)
	if err != nil {
		h.writeWorkflowCompletionRecoveryError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, result)
}

func (h *TaskHandlers) httpSelectWorkflowCompletionLink(c *gin.Context) {
	request, ok := decodeWorkflowCompletionRecoveryRequest(c)
	if !ok || request.LinkID == "" {
		if ok {
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
		}
		return
	}
	result, err := h.service.RequestWorkflowCompletionRecovery(
		c.Request.Context(), c.Param("id"), service.WorkflowCompletionRequestSelect,
		request.Version, request.OperationID, request.LinkID,
	)
	if err != nil {
		h.writeWorkflowCompletionRecoveryError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, result)
}

func decodeWorkflowCompletionRecoveryRequest(c *gin.Context) (workflowCompletionRecoveryRequest, bool) {
	var request workflowCompletionRecoveryRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Version == "" || request.OperationID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
		return workflowCompletionRecoveryRequest{}, false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
		return workflowCompletionRecoveryRequest{}, false
	}
	return request, true
}

func (h *TaskHandlers) writeWorkflowCompletionRecoveryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrWorkflowCompletionRateLimited):
		retryAfter := 1800
		if snapshot, readErr := h.service.GetWorkflowCompletionRecovery(c.Request.Context(), c.Param("id")); readErr == nil &&
			snapshot.Summary != nil && snapshot.Summary.RetryAt != nil {
			if seconds := int(time.Until(*snapshot.Summary.RetryAt).Seconds()); seconds > 0 {
				retryAfter = seconds
			}
		}
		c.Header("Retry-After", strconv.Itoa(retryAfter))
		c.JSON(http.StatusTooManyRequests, gin.H{"code": "workflow_completion_rate_limited"})
	case errors.Is(err, repoerrors.ErrWorkflowCompletionVersionConflict),
		errors.Is(err, repoerrors.ErrTaskOperationConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "workflow_completion_changed"})
	case errors.Is(err, repoerrors.ErrWorkflowCompletionLinkNotFound):
		c.JSON(http.StatusConflict, gin.H{"code": "workflow_completion_link_stale"})
	case errors.Is(err, repoerrors.ErrWorkflowCompletionRequestInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
	case service.IsForbidden(err):
		c.JSON(http.StatusForbidden, gin.H{"code": "forbidden"})
	case errors.Is(err, repoerrors.ErrTaskNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "task_not_found"})
	case isValidationError(err):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_workflow_completion_request"})
	default:
		h.logger.Error("workflow completion recovery request failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "workflow completion recovery request failed"})
	}
}
