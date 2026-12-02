package dataretention

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/common/logger"
)

// RegisterRoutes keeps status readable while all work requires admin admission.
func RegisterRoutes(read, admin *gin.RouterGroup, service HTTPService, log *logger.Logger) {
	const base = "/database/archived-data-retention"
	read.GET(base, func(c *gin.Context) {
		status, err := service.Get(c.Request.Context())
		respond(c, log, http.StatusOK, status, err)
	})
	admin.PUT(base, func(c *gin.Context) {
		var req policyRequest
		if !decodeBody(c, &req) {
			return
		}
		policy, ok := req.policy()
		if !ok {
			badRequest(c)
			return
		}
		status, err := service.Save(c.Request.Context(), Update{Policy: policy, BackupChoice: req.BackupChoice})
		respond(c, log, http.StatusOK, status, err)
	})
	admin.POST(base+"/analyze", func(c *gin.Context) {
		var req policyRequest
		if !decodeBody(c, &req) {
			return
		}
		if req.BackupChoice != "" {
			badRequest(c)
			return
		}
		req.allowMissingRevision()
		policy, ok := req.policy()
		if !ok {
			badRequest(c)
			return
		}
		id, err := service.Analyze(c.Request.Context(), policy)
		respond(c, log, http.StatusAccepted, gin.H{"operation_id": id}, err)
	})
	admin.POST(base+"/run", func(c *gin.Context) {
		var req struct {
			Revision *int64 `json:"revision"`
		}
		if !decodeBody(c, &req) {
			return
		}
		if req.Revision == nil || *req.Revision < 0 {
			badRequest(c)
			return
		}
		id, err := service.Run(c.Request.Context(), *req.Revision)
		respond(c, log, http.StatusAccepted, gin.H{"operation_id": id}, err)
	})
	admin.POST(base+"/cancel", func(c *gin.Context) {
		var req struct {
			OperationID string `json:"operation_id"`
		}
		if !decodeBody(c, &req) {
			return
		}
		if req.OperationID == "" {
			badRequest(c)
			return
		}
		status, err := service.Cancel(c.Request.Context(), req.OperationID)
		respond(c, log, http.StatusOK, status, err)
	})
	admin.POST(base+"/cancel-preparation", func(c *gin.Context) {
		var req struct {
			Revision *int64 `json:"revision"`
		}
		if !decodeBody(c, &req) {
			return
		}
		if req.Revision == nil || *req.Revision < 0 {
			badRequest(c)
			return
		}
		status, err := service.CancelPreparation(c.Request.Context(), *req.Revision)
		respond(c, log, http.StatusOK, status, err)
	})
}

// policyRequest requires every target to be present, so a client that does not
// know a target cannot silently reset it.
type policyRequest struct {
	CleanupSnapshots *targetPolicyRequest `json:"cleanup_snapshots"`
	Messages         *targetPolicyRequest `json:"message_metadata"`
	Revision         *int64               `json:"revision"`
	BackupChoice     string               `json:"backup_choice,omitempty"`
}

type targetPolicyRequest struct {
	Enabled *bool `json:"enabled"`
	Age     *Age  `json:"age"`
}

func (r *targetPolicyRequest) policy() (TargetPolicy, bool) {
	if r == nil || r.Enabled == nil || r.Age == nil {
		return TargetPolicy{}, false
	}
	return TargetPolicy{Enabled: *r.Enabled, Age: *r.Age}, true
}

func (r *policyRequest) allowMissingRevision() {
	if r.Revision == nil {
		zero := int64(0)
		r.Revision = &zero
	}
}

func (r *policyRequest) policy() (Policy, bool) {
	cleanupSnapshots, ok := r.CleanupSnapshots.policy()
	if !ok {
		return Policy{}, false
	}
	messages, ok := r.Messages.policy()
	if !ok || r.Revision == nil || *r.Revision < 0 {
		return Policy{}, false
	}
	return Policy{CleanupSnapshots: cleanupSnapshots, Messages: messages, Revision: *r.Revision}, true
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

func badRequest(c *gin.Context) { c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request"}) }

func respond(c *gin.Context, log *logger.Logger, status int, result any, err error) {
	if err == nil {
		c.JSON(status, result)
		return
	}
	code := err.Error()
	switch code {
	case "invalid_age", "invalid_backup_choice", "backup_choice_required":
		status = http.StatusBadRequest
	case "not_found":
		status = http.StatusNotFound
	case "conflict", "busy", "preparation_required":
		status = http.StatusConflict
	case "unsupported":
		status = http.StatusNotImplemented
	default:
		status = http.StatusInternalServerError
		code = "internal_error"
		if log != nil {
			log.WithContext(c.Request.Context()).WithError(err).Error("archived data retention request failed")
		}
	}
	c.JSON(status, gin.H{"code": code})
}
