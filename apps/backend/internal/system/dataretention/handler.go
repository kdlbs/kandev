package dataretention

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type HTTPLogger func(context.Context, string, error)

// RegisterRoutes keeps status readable while all work requires admin admission.
func RegisterRoutes(read, admin *gin.RouterGroup, service HTTPService, log HTTPLogger) {
	const base = "/database/archived-data-retention"
	read.GET(base, func(c *gin.Context) {
		status, err := service.Get(c.Request.Context())
		if service.Adopted(c.Request.Context()) {
			status.Operation = nil
			status.LastAnalysis = nil
			status.LastRun = nil
			status.Active = false
		}
		respond(c, http.StatusOK, status, err, log)
	})
	admin.PUT(base, rejectAdopted(service, func(c *gin.Context) {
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
		respond(c, http.StatusOK, status, err, log)
	}))
	admin.POST(base+"/analyze", rejectAdopted(service, func(c *gin.Context) {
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
		respond(c, http.StatusAccepted, gin.H{"operation_id": id}, err, log)
	}))
	admin.POST(base+"/run", rejectAdopted(service, func(c *gin.Context) {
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
		respond(c, http.StatusAccepted, gin.H{"operation_id": id}, err, log)
	}))
	admin.POST(base+"/cancel", rejectAdopted(service, func(c *gin.Context) {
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
		respond(c, http.StatusOK, status, err, log)
	}))
	admin.POST(base+"/cancel-preparation", rejectAdopted(service, func(c *gin.Context) {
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
		respond(c, http.StatusOK, status, err, log)
	}))
}

func rejectAdopted(service HTTPService, next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if service.Adopted(c.Request.Context()) {
			c.JSON(http.StatusConflict, gin.H{
				"code": "cleanup_policy_adopted", "settings_path": cleanupSettingsPath,
			})
			return
		}
		next(c)
	}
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

func respond(c *gin.Context, status int, result any, err error, log HTTPLogger) {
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
	case "cleanup_policy_adopted":
		status = http.StatusConflict
		c.JSON(status, gin.H{"code": code, "settings_path": cleanupSettingsPath})
		return
	case "unsupported":
		status = http.StatusNotImplemented
	default:
		if log != nil {
			log(c.Request.Context(), "archived data retention request failed", err)
		}
		status = http.StatusInternalServerError
		code = "internal_error"
	}
	c.JSON(status, gin.H{"code": code})
}
