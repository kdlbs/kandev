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

type ssoControlActionRequest struct {
	Password          string `json:"password"`
	Revision          int64  `json:"revision,omitempty"`
	CoverageSHA256    string `json:"coverage_sha256,omitempty"`
	CoverageConfirmed bool   `json:"coverage_confirmed,omitempty"`
}

func (h *Handlers) ssoControlLinks(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	links, err := h.svc.SSOControlLinks(c.Request.Context(), identity, c.Param("binding"))
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"links": links})
}

func (h *Handlers) ssoControlBindingOrigin(c *gin.Context, identity authn.Identity) (string, bool) {
	bindings, err := h.svc.SSOControlBindings(c.Request.Context(), identity)
	if err != nil {
		h.writeSSOControlError(c, err)
		return "", false
	}
	for _, binding := range bindings {
		if binding.ID == c.Param("binding") {
			return binding.CanonicalOrigin, true
		}
	}
	c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "SSO binding not found"})
	return "", false
}

func (h *Handlers) authorizeSSOControlMutation(c *gin.Context, identity authn.Identity) bool {
	origin, ok := h.ssoControlBindingOrigin(c, identity)
	if !ok {
		return false
	}
	if !ssoEffectiveOriginMatches(c.Request, origin) || !ssoMutationOriginMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return false
	}
	return true
}

func parseSSOControlAction(c *gin.Context, requireRevision bool) (ssoControlActionRequest, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
	var req ssoControlActionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" || (requireRevision && req.Revision <= 0) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO control request"})
		return ssoControlActionRequest{}, false
	}
	return req, true
}

func (h *Handlers) ssoControlLinkReadback(
	c *gin.Context, identity authn.Identity, bindingID, linkID string,
) (auth.SSOControlLink, bool) {
	links, err := h.svc.SSOControlLinks(c.Request.Context(), identity, bindingID)
	if err != nil {
		h.writeSSOControlError(c, err)
		return auth.SSOControlLink{}, false
	}
	for _, link := range links {
		if link.ID == linkID {
			return link, true
		}
	}
	c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "SSO link not found"})
	return auth.SSOControlLink{}, false
}

func (h *Handlers) revokeSSOLink(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	req, ok := parseSSOControlAction(c, false)
	if !ok {
		return
	}
	bindingID, linkID := c.Param("binding"), c.Param("link")
	if err := h.svc.RevokeSSOLink(c.Request.Context(), identity, req.Password, bindingID, linkID); err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	link, ok := h.ssoControlLinkReadback(c, identity, bindingID, linkID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"link": link})
}

func (h *Handlers) clearRevokedLinkGrants(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	req, ok := parseSSOControlAction(c, false)
	if !ok {
		return
	}
	bindingID, linkID := c.Param("binding"), c.Param("link")
	if err := h.svc.ClearRevokedLinkGrants(c.Request.Context(), identity, req.Password, bindingID, linkID); err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	link, ok := h.ssoControlLinkReadback(c, identity, bindingID, linkID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"link": link})
}

func (h *Handlers) retireSSOBinding(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	req, ok := parseSSOControlAction(c, true)
	if !ok {
		return
	}
	updated, err := h.svc.RetireSSOBinding(c.Request.Context(), identity, req.Password,
		c.Param("binding"), req.Revision)
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"binding": updated})
}

func (h *Handlers) recoverSSOBindingWrite(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	req, ok := parseSSOControlAction(c, true)
	if !ok {
		return
	}
	updated, err := h.svc.RecoverSSOBindingWrite(c.Request.Context(), identity, req.Password,
		c.Param("binding"), req.Revision)
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"binding": updated})
}

func (h *Handlers) reapproveSSOBinding(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	req, ok := parseSSOControlAction(c, true)
	if !ok {
		return
	}
	updated, err := h.svc.ReapproveSSOBindingConfirmed(c.Request.Context(), identity, req.Password,
		c.Param("binding"), req.Revision, auth.SSOCoverageConfirmation{
			CoverageSHA256: req.CoverageSHA256, CoverageConfirmed: req.CoverageConfirmed,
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
