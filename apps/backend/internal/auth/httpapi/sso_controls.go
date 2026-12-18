package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
)

func (h *Handlers) ssoControlBindings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	bindings, err := h.svc.SSOControlBindings(c.Request.Context(), identity)
	if errors.Is(err, auth.ErrSSODenied) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO control access denied"})
		return
	}
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "SSO controls temporarily unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"bindings": bindings})
}

type updateSSOPolicyRequest struct {
	Revision         int64               `json:"revision"`
	Password         string              `json:"password"`
	Enabled          *bool               `json:"enabled"`
	AdmissionDomains []string            `json:"admission_domains"`
	AdmissionGroups  []string            `json:"admission_groups"`
	RoleRules        []store.SSORoleRule `json:"role_rules"`
}

func (h *Handlers) updateSSOPolicy(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	bindings, err := h.svc.SSOControlBindings(c.Request.Context(), identity)
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	var canonicalOrigin string
	for _, binding := range bindings {
		if binding.ID == c.Param("binding") {
			canonicalOrigin = binding.CanonicalOrigin
			break
		}
	}
	if canonicalOrigin == "" {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "SSO binding not found"})
		return
	}
	if !ssoEffectiveOriginMatches(c.Request, canonicalOrigin) || !ssoMutationOriginMatches(c.Request, canonicalOrigin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
	var req updateSSOPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" || req.Enabled == nil ||
		req.AdmissionDomains == nil || req.AdmissionGroups == nil || req.RoleRules == nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO policy"})
		return
	}
	updated, err := h.svc.UpdateSSOPolicy(c.Request.Context(), identity, req.Password, c.Param("binding"), req.Revision,
		auth.SSOPolicyUpdate{
			AdmissionDomains: req.AdmissionDomains, AdmissionGroups: req.AdmissionGroups,
			RoleRules: req.RoleRules, Enabled: *req.Enabled,
		})
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"binding": updated})
}

func (h *Handlers) writeSSOControlError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrSSODenied), errors.Is(err, auth.ErrInvalidCredentials):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO control access denied"})
	case errors.Is(err, auth.ErrSSOControlConflict):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "SSO policy changed; reload and retry"})
	case errors.Is(err, auth.ErrSSOPolicyInvalid):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO policy"})
	case errors.Is(err, store.ErrNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "SSO binding not found"})
	default:
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "SSO controls temporarily unavailable"})
	}
}
