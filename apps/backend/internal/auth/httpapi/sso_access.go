package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
)

type createSSODraftRequest struct {
	Password              string              `json:"password"`
	PluginID              string              `json:"plugin_id"`
	ProviderID            string              `json:"provider_id"`
	Issuer                string              `json:"issuer"`
	AuthorizationEndpoint string              `json:"authorization_endpoint"`
	ClientID              string              `json:"client_id"`
	GroupClaim            string              `json:"group_claim"`
	ClientSecretRef       string              `json:"client_secret_ref"`
	ScopeKind             string              `json:"scope_kind"`
	OrgID                 string              `json:"org_id"`
	AdmissionDomains      []string            `json:"admission_domains"`
	AdmissionGroups       []string            `json:"admission_groups"`
	RoleRules             []store.SSORoleRule `json:"role_rules"`
}

func (h *Handlers) createSSODraft(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	origin, ok := canonicalSSORequestOrigin(c.Request)
	if !ok || !ssoMutationOriginMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return
	}
	req, ok := parseCreateSSODraftRequest(c)
	if !ok {
		return
	}
	created, err := h.svc.CreateSSODraft(c.Request.Context(), identity, req.Password, auth.SSODraftInput{
		PluginID: req.PluginID, ProviderID: req.ProviderID, Issuer: req.Issuer,
		AuthorizationEndpoint: req.AuthorizationEndpoint, CanonicalOrigin: origin,
		ClientID: req.ClientID, GroupClaim: req.GroupClaim, ClientSecretRef: req.ClientSecretRef,
		ScopeKind: req.ScopeKind, OrgID: req.OrgID, AdmissionDomains: req.AdmissionDomains,
		AdmissionGroups: req.AdmissionGroups, RoleRules: req.RoleRules,
	})
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"binding": created})
}

func parseCreateSSODraftRequest(c *gin.Context) (createSSODraftRequest, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
	var req createSSODraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO policy"})
		return createSSODraftRequest{}, false
	}
	required := []string{
		req.Password, req.PluginID, req.ProviderID, req.Issuer, req.AuthorizationEndpoint,
		req.ClientID, req.GroupClaim, req.ClientSecretRef, req.ScopeKind,
	}
	for _, value := range required {
		if value == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO policy"})
			return createSSODraftRequest{}, false
		}
	}
	if req.AdmissionDomains == nil {
		req.AdmissionDomains = []string{}
	}
	if req.AdmissionGroups == nil {
		req.AdmissionGroups = []string{}
	}
	if req.RoleRules == nil {
		req.RoleRules = []store.SSORoleRule{}
	}
	return req, true
}

type ssoRecoveryCheckRequest struct {
	Password string `json:"password"`
}

func (h *Handlers) checkSSORecovery(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !h.authorizeSSOControlMutation(c, identity) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var req ssoRecoveryCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO control request"})
		return
	}
	status, err := h.svc.CheckSSORecovery(c.Request.Context(), identity, req.Password, c.Param("binding"))
	if err != nil {
		h.writeSSOControlError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *Handlers) ssoAccount(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	browserSecret := ""
	if cookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request); cookieName != "" {
		if cookie, err := c.Cookie(cookieName); err == nil {
			browserSecret = cookie
		}
	}
	status, err := h.svc.SSOAccountStatusFor(c.Request.Context(), identity, browserSecret)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "SSO temporarily unavailable"})
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *Handlers) ssoCancel(c *gin.Context) {
	h.ssoHeaders(c)
	identity, ok := authn.FromGin(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	origin, err := h.svc.SSOBindingOrigin(c.Request.Context(), c.Param("binding"))
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	if !ssoEffectiveOriginMatches(c.Request, origin) || !ssoMutationOriginMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return
	}
	browserSecret, ok := h.ssoBrowserCookie(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	var request struct {
		AttemptID string `json:"attempt_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	intent, canceled, err := h.svc.CancelSSOV2(c.Request.Context(), c.Param("binding"), browserSecret, request.AttemptID, identity)
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cancelled": canceled, "intent": string(intent)})
}

func (h *Handlers) ssoBrowserCookie(c *gin.Context) (string, bool) {
	name := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	if name == "" {
		return "", false
	}
	value, err := c.Cookie(name)
	if err != nil || value == "" {
		return "", false
	}
	return value, true
}

func canonicalSSORequestOrigin(r *http.Request) (string, bool) {
	effective, ok := ssoEffectiveRequestOrigin(r)
	if !ok {
		return "", false
	}
	if !strings.HasPrefix(effective, "https://") {
		return "", false
	}
	return effective, true
}

func ssoErrorIsDenied(err error) bool {
	return errors.Is(err, auth.ErrSSODenied) || errors.Is(err, auth.ErrInvalidCredentials)
}
