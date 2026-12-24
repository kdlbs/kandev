package runtimeflags

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/org"
)

const organizationRequiresAuthCode = "organization_requires_auth"

type Handler struct {
	svc *Service
}

func RegisterRoutes(router gin.IRouter, svc *Service) {
	h := &Handler{svc: svc}
	api := router.Group("/api/v1/runtime-flags")
	api.GET("", h.list)
	// Coordinator levels are install-wide; only admins may change them. With
	// auth disabled the synthetic identity is an admin (no behavior change).
	api.PUT("/coordinator-level", authz.RequireOrgScope(authz.ScopeOrgSettingsManage), h.putCoordinatorLevel)
	api.PATCH("/:key", authz.RequireOrgScope(authz.ScopeOrgSettingsManage), h.patch)
}

func (h *Handler) list(c *gin.Context) {
	states, level, err := h.svc.Snapshot(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read runtime flags"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flags": states, "coordinator_level": level})
}

type coordinatorLevelRequest struct {
	Level json.RawMessage `json:"level"`
}

func (h *Handler) putCoordinatorLevel(c *gin.Context) {
	var req coordinatorLevelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid coordinator level payload"})
		return
	}
	raw := bytes.TrimSpace(req.Level)
	if len(raw) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "coordinator level is required"})
		return
	}
	var level *CoordinatorLevel
	if string(raw) != "null" {
		var token string
		if err := json.Unmarshal(raw, &token); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "coordinator level must be a string or null"})
			return
		}
		parsed, ok := ParseCoordinatorLevel(token)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown coordinator level"})
			return
		}
		level = &parsed
	}
	states, state, err := h.svc.SetCoordinatorLevel(c.Request.Context(), level)
	if err != nil {
		status := http.StatusInternalServerError
		msg := "failed to update coordinator level"
		switch {
		case errors.Is(err, ErrEnvLocked):
			status = http.StatusConflict
			msg = "coordinator level is controlled by environment"
		case errors.Is(err, ErrInvalidCoordinatorLevel):
			status = http.StatusBadRequest
			msg = "unknown coordinator level"
		case errors.Is(err, ErrStoreUnset):
			status = http.StatusInternalServerError
		}
		c.JSON(status, gin.H{"error": msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flags": states, "coordinator_level": state})
}

type patchRequest struct {
	Override *bool `json:"override"`
}

func (h *Handler) patch(c *gin.Context) {
	var req patchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid runtime flag payload"})
			return
		}
	}
	states, level, err := h.svc.SetOverride(c.Request.Context(), c.Param("key"), req.Override)
	if err != nil {
		status := http.StatusInternalServerError
		msg := "failed to update runtime flag"
		switch {
		case errors.Is(err, ErrEnvLocked):
			status = http.StatusConflict
			msg = "runtime flag is controlled by environment"
		case errors.Is(err, ErrUnknownFlag):
			status = http.StatusNotFound
			msg = "runtime flag not found"
		case errors.Is(err, ErrFlagUnavailable):
			status = http.StatusConflict
			msg = "runtime flag is unavailable on this host"
		case errors.Is(err, ErrCoordinatorLevelKey):
			status = http.StatusBadRequest
			msg = ErrCoordinatorLevelKey.Error()
		case errors.Is(err, ErrSSOControlDenied):
			status = http.StatusForbidden
			msg = "forbidden"
		case errors.Is(err, ErrSSOControlUnavailable):
			status = http.StatusServiceUnavailable
			msg = "authentication temporarily unavailable"
		case errors.Is(err, org.ErrTenancyRequiresAuth):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "error_code": organizationRequiresAuthCode})
			return
		}
		c.JSON(status, gin.H{"error": msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flags": states, "coordinator_level": level})
}
