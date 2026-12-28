package remotemachines

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

const (
	errorKey          = "error"
	maxAdminBodyBytes = 64 * 1024
)

// RegisterAdminRoutes exposes the administrator API. The service repeats the
// scope check so direct callers are guarded too.
func RegisterAdminRoutes(router gin.IRoutes, s *Service) {
	if s == nil {
		return
	}
	guard := authz.RequireOrgScope(authz.ScopeOrgConfigManage)
	router.GET("/api/v1/remote-machines", guard, func(c *gin.Context) {
		value, err := s.List(c.Request.Context())
		respond(c, value, err)
	})
	router.POST("/api/v1/remote-machines/links", guard, func(c *gin.Context) {
		var req CreateLinkRequest
		if !decode(c, &req) {
			return
		}
		value, err := s.CreateLink(c.Request.Context(), req)
		respond(c, value, err)
	})
	router.GET("/api/v1/remote-machines/links/:id/secret", guard, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		secret, err := s.LinkSecret(c.Request.Context(), c.Param("id"))
		respond(c, gin.H{"secret": secret}, err)
	})
	router.POST("/api/v1/remote-machines/links/:id/close", guard, func(c *gin.Context) {
		value, err := s.CloseLink(c.Request.Context(), c.Param("id"))
		respond(c, value, err)
	})
	for _, action := range []string{ActionApprove, ActionDeny, ActionRevoke} {
		router.POST("/api/v1/remote-machines/machines/:id/"+action, guard, func(c *gin.Context) {
			value, err := s.Decide(c.Request.Context(), c.Param("id"), action)
			respond(c, value, err)
		})
	}
	router.DELETE("/api/v1/remote-machines/machines/:id", guard, func(c *gin.Context) {
		err := s.Dismiss(c.Request.Context(), c.Param("id"))
		respond(c, gin.H{"dismissed": err == nil}, err)
	})
}

func decode(c *gin.Context, value any) bool {
	if !decodeStrict(c, value, maxAdminBodyBytes) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{errorKey: ErrInvalid.Error()})
		return false
	}
	return true
}

// decodeStrict reads exactly one JSON value with no unknown fields.
func decodeStrict(c *gin.Context, value any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return false
	}
	return errors.Is(decoder.Decode(new(any)), io.EOF)
}

func respond(c *gin.Context, value any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, value)
		return
	}
	if conflict, ok := IsStateConflict(err); ok {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{errorKey: conflict.Error(), "state": conflict.State})
		return
	}
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrInvalid), errors.Is(err, wire.ErrAddress), errors.Is(err, ErrWorkspace), errors.Is(err, ErrInvalidCode):
		status = http.StatusBadRequest
	case errors.Is(err, ErrCodeInUse):
		status = http.StatusConflict
	case errors.Is(err, ErrSecretUnavailable):
		// 500 with its own code: the fix is a new link, not another request.
	default:
		c.AbortWithStatusJSON(status, gin.H{errorKey: "remote_machines_operation_failed"})
		return
	}
	c.AbortWithStatusJSON(status, gin.H{errorKey: err.Error()})
}
