package cleanup

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
)

// HTTPService is the cleanup surface used by the HTTP handlers.
type HTTPService interface {
	Get(context.Context, bool) (Status, error)
	Analyze(context.Context, Selection) (string, error)
	Run(context.Context, RunRequest, string) (RunView, error)
	Cancel(context.Context, string) (Status, error)
	Shrink(context.Context, string) (RunView, error)
	SaveSchedule(context.Context, ScheduleUpdate) (*ScheduleView, error)
}

type HTTPLogger func(context.Context, string, error)

// RegisterRoutes mounts authenticated reads and administrator mutations.
func RegisterRoutes(read, admin *gin.RouterGroup, service HTTPService, log HTTPLogger) {
	const base = "/database/cleanup"
	read.GET(base, getCleanupStatus(service, log))
	admin.POST(base+"/analyze", analyzeCleanup(service, log))
	admin.POST(base+"/runs", runCleanup(service, log))
	admin.POST(base+"/shrink", shrinkCleanup(service, log))
	admin.PUT(base+"/schedule", saveCleanupSchedule(service, log))
	admin.POST(base+"/cancel", cancelCleanup(service, log))
}

type runLookupService interface {
	GetRun(context.Context, string) (Status, error)
}

func getCleanupStatus(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		adminView := false
		if identity, ok := authn.IdentityFromContext(ctx); ok && identity.IsAdmin() {
			adminView = true
		}
		if adminView {
			if runID := c.Query("run_id"); runID != "" {
				if lookup, ok := service.(runLookupService); ok {
					status, err := lookup.GetRun(ctx, runID)
					respond(c, http.StatusOK, status, err, log)
					return
				}
			}
		}
		status, err := service.Get(ctx, adminView)
		respond(c, http.StatusOK, status, err, log)
	}
}

func analyzeCleanup(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		selection, ok := decodeSelection(c)
		if !ok {
			return
		}
		id, err := service.Analyze(c.Request.Context(), selection)
		if err != nil {
			respond(c, http.StatusAccepted, nil, err, log)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"operation_id": id, "preview_id": id})
	}
}

func runCleanup(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req RunRequest
		if !decodeBody(c, &req) {
			return
		}
		actor := ""
		if identity, ok := authn.FromGin(c); ok {
			actor = identity.UserID
		}
		view, err := service.Run(c.Request.Context(), req, actor)
		if err != nil {
			respond(c, http.StatusAccepted, nil, err, log)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{
			"operation_id": view.ID, "run_id": view.ID,
			"state": view.State, "phase": view.Phase,
		})
	}
}

func shrinkCleanup(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		operationID, ok := decodeOperationID(c)
		if !ok {
			return
		}
		view, err := service.Shrink(c.Request.Context(), operationID)
		if err != nil {
			respond(c, http.StatusAccepted, nil, err, log)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"operation_id": view.ID, "run_id": view.ID, "phase": view.Phase})
	}
}

func saveCleanupSchedule(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req ScheduleUpdate
		if !decodeBody(c, &req) {
			return
		}
		view, err := service.SaveSchedule(c.Request.Context(), req)
		respond(c, http.StatusOK, view, err, log)
	}
}

func cancelCleanup(service HTTPService, log HTTPLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		operationID, ok := decodeOperationID(c)
		if !ok {
			return
		}
		status, err := service.Cancel(c.Request.Context(), operationID)
		respond(c, http.StatusOK, status, err, log)
	}
}

func decodeOperationID(c *gin.Context) (string, bool) {
	var req struct {
		OperationID string `json:"operation_id"`
	}
	if !decodeBody(c, &req) {
		return "", false
	}
	if req.OperationID == "" {
		badRequest(c)
		return "", false
	}
	return req.OperationID, true
}

func decodeSelection(c *gin.Context) (Selection, bool) {
	raw, ok := readBody(c)
	if !ok {
		return Selection{}, false
	}
	var envelope struct {
		Selection *Selection `json:"selection"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Selection != nil {
		return *envelope.Selection, true
	}
	var selection Selection
	if err := json.Unmarshal(raw, &selection); err != nil || selection.Age.Value <= 0 {
		badRequest(c)
		return Selection{}, false
	}
	return selection, true
}

func readBody(c *gin.Context) ([]byte, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		badRequest(c)
		return nil, false
	}
	return raw, true
}

func decodeBody(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		badRequest(c)
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		badRequest(c)
		return false
	}
	return true
}

func badRequest(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request"})
}

func respond(c *gin.Context, status int, result any, err error, log HTTPLogger) {
	if err == nil {
		c.JSON(status, result)
		return
	}
	code := err.Error()
	switch code {
	case "invalid_age", "invalid_scope", "invalid_selection", "invalid_request",
		"invalid_backup_choice", "backup_choice_required":
		status = http.StatusBadRequest
	case "busy", "conflict", "shrink_in_progress", "quiesced":
		status = http.StatusConflict
	case "preview_required", "preview_incomplete", "preview_expired", "stale_preview", "preview_consumed", "cleanup_required":
		status = http.StatusConflict
	case errorCodeUnsupported:
		status = http.StatusNotImplemented
	default:
		if log != nil {
			log(c.Request.Context(), "database cleanup request failed", err)
		}
		status = http.StatusInternalServerError
		code = "internal_error"
	}
	c.JSON(status, gin.H{"code": code})
}
