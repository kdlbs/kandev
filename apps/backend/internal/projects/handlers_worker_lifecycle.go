package projects

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func decodeStrictJSON(c *gin.Context, dest interface{}) error {
	body, err := c.GetRawData()
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func (h *Handler) createWorkerByOperator(c *gin.Context) {
	var req CreateWorkerRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		h.writeError(c, invalidInputError(err))
		return
	}
	worker, err := h.service.CreateWorkerByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, worker)
}

func (h *Handler) history(c *gin.Context) {
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		var parsed int
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed <= 0 || parsed > 100 {
			h.writeError(c, invalidInputError(errors.New("invalid limit")))
			return
		}
		limit = parsed
	}
	items, nextCursor, err := h.service.WorkerHistory(c.Request.Context(), c.Param("id"), c.Param("projectID"), c.Query("cursor"), limit)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": nextCursor})
}

func (h *Handler) parseWorkerAction(c *gin.Context) (WorkerActionRequest, bool) {
	var req WorkerActionRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		h.writeError(c, invalidInputError(err))
		return req, false
	}
	workerID := c.Param("workerID")
	if strings.TrimSpace(req.WorkerTaskID) != "" && req.WorkerTaskID != workerID {
		h.writeError(c, invalidInputError(errors.New("worker_task_id does not match the route")))
		return req, false
	}
	req.WorkerTaskID = workerID
	return req, true
}

func (h *Handler) acceptWorker(c *gin.Context) {
	req, ok := h.parseWorkerAction(c)
	if !ok {
		return
	}
	view, err := h.service.AcceptWorkerByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req.WorkerTaskID, req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) requestWorkerChanges(c *gin.Context) {
	req, ok := h.parseWorkerAction(c)
	if !ok {
		return
	}
	view, err := h.service.RequestChangesByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req.WorkerTaskID, req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) cancelWorkerCleanup(c *gin.Context) {
	req, ok := h.parseWorkerAction(c)
	if !ok {
		return
	}
	view, err := h.service.CancelCleanupByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req.WorkerTaskID, req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) retryWorkerCleanup(c *gin.Context) {
	req, ok := h.parseWorkerAction(c)
	if !ok {
		return
	}
	view, err := h.service.RetryCleanupByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req.WorkerTaskID, req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func invalidInputError(err error) error {
	return &inputError{cause: err}
}

type inputError struct{ cause error }

func (e *inputError) Error() string {
	if e == nil || e.cause == nil {
		return "invalid request"
	}
	return e.cause.Error()
}

func (e *inputError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *inputError) IsInvalidInput() bool { return true }
