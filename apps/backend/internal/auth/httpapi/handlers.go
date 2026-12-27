// Package httpapi exposes the authentication HTTP surface:
//
//	POST   /api/v1/auth/setup            public (setup mode only)
//	POST   /api/v1/auth/login            public, rate-limited
//	POST   /api/v1/auth/logout           session
//	GET    /api/v1/auth/me               any
//	PATCH  /api/v1/auth/password         session
//	GET    /api/v1/auth/sessions         session
//	DELETE /api/v1/auth/sessions/:id     session
//	GET    /api/v1/auth/tokens           session
//	POST   /api/v1/auth/tokens           session (returns raw PAT once)
//	POST   /api/v1/auth/external-agent-tokens session (returns raw external token once)
//	DELETE /api/v1/auth/tokens/:id       session
//	GET    /api/v1/auth/invites          admin
//	POST   /api/v1/auth/invites          admin (returns invite URL once)
//	DELETE /api/v1/auth/invites/:id      admin
//	GET    /api/v1/auth/invites/preview  public (token inspection for the accept page)
//	POST   /api/v1/auth/invites/accept   public
//	GET    /api/v1/users                 admin
//	POST   /api/v1/users                 admin
//	PATCH  /api/v1/users/:id             admin
//
// Authentication is enabled/disabled through the `features.auth` runtime flag
// (Settings > System > Feature Toggles), not an endpoint here.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/hostnames"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
)

// Handlers carries the auth HTTP handler dependencies.
type Handlers struct {
	svc      *auth.Service
	resolver *hostnames.Resolver
	log      *logger.Logger
}

// RegisterRoutes mounts the auth API on the main router.
func RegisterRoutes(router *gin.Engine, svc *auth.Service, resolver *hostnames.Resolver, log *logger.Logger) {
	h := &Handlers{svc: svc, resolver: resolver, log: log}
	group := router.Group("/api/v1/auth")
	// Public bootstrap + credential-issuing endpoints (allowlisted in httpmw).
	group.POST("/setup", h.setup)
	group.POST("/login", h.login)
	group.POST("/logout", h.logout)
	group.GET("/me", h.me)
	group.GET("/invites/preview", h.previewInvite)
	group.POST("/invites/accept", h.acceptInvite)

	// Credential/session management requires a real (non-synthetic) session:
	// while auth is disabled the synthetic admin must not mint PATs or manage
	// sessions — those credentials would outlive enablement.
	managed := group.Group("", authn.RequireRealIdentity())
	managed.PATCH("/password", h.changePassword)
	managed.GET("/sessions", h.listSessions)
	managed.DELETE("/sessions/:id", h.revokeSession)
	managed.GET("/tokens", h.listTokens)
	managed.POST("/tokens", h.mintToken)
	managed.POST("/external-agent-tokens", h.mintExternalAgentToken)
	managed.DELETE("/tokens/:id", h.revokeToken)

	// RequireAdmin allows the synthetic admin, so RequireRealIdentity must
	// precede it to keep these locked while auth is disabled.
	admin := group.Group("", authn.RequireRealIdentity(), authz.RequireOrgScope(authz.ScopeOrgMembersManage))
	admin.GET("/invites", h.listInvites)
	admin.POST("/invites", h.createInvite)
	admin.DELETE("/invites/:id", h.deleteInvite)

	users := router.Group("/api/v1/users", authn.RequireRealIdentity(), authz.RequireOrgScope(authz.ScopeOrgMembersManage))
	users.GET("", h.listUsers)
	users.POST("", h.createUser)
	users.PATCH("/:id", h.updateUser)

	router.GET("/api/v1/sso/account", authn.RequireRealIdentity(), h.ssoAccount)
	router.GET("/api/v1/sso/:binding/start", h.ssoStart)
	router.POST("/api/v1/sso/:binding/connect", h.ssoConnect)
	router.POST("/api/v1/sso/:binding/cancel", authn.RequireRealIdentity(), h.ssoCancel)
	router.POST("/api/v1/sso/:binding/connect/cancel", authn.RequireRealIdentity(), h.ssoCancel)
	router.GET("/api/v1/sso/:binding/callback", h.ssoCallback)
	router.POST("/api/v1/sso/admin/bindings", authn.RequireRealIdentity(), h.createSSODraft)
	router.GET("/api/v1/sso/admin/bindings", authn.RequireRealIdentity(), h.ssoControlBindings)
	router.POST("/api/v1/sso/admin/bindings/:binding/recovery-check", authn.RequireRealIdentity(), h.checkSSORecovery)
	router.POST("/api/v1/sso/admin/bindings/:binding/check-recovery", authn.RequireRealIdentity(), h.checkSSORecovery)
	router.PUT("/api/v1/sso/admin/bindings/:binding/policy", authn.RequireRealIdentity(), h.updateSSOPolicy)
	router.GET("/api/v1/sso/admin/bindings/:binding/links", authn.RequireRealIdentity(), h.ssoControlLinks)
	router.POST("/api/v1/sso/admin/bindings/:binding/links/:link/revoke", authn.RequireRealIdentity(), h.revokeSSOLink)
	router.POST("/api/v1/sso/admin/bindings/:binding/links/:link/clear-grants", authn.RequireRealIdentity(), h.clearRevokedLinkGrants)
	router.POST("/api/v1/sso/admin/bindings/:binding/retire", authn.RequireRealIdentity(), h.retireSSOBinding)
	router.POST("/api/v1/sso/admin/bindings/:binding/disable", authn.RequireRealIdentity(), h.retireSSOBinding)
	router.POST("/api/v1/sso/admin/bindings/:binding/recover-write", authn.RequireRealIdentity(), h.recoverSSOBindingWrite)
	router.POST("/api/v1/sso/admin/bindings/:binding/reapprove", authn.RequireRealIdentity(), h.reapproveSSOBinding)
}

type credentialsRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (h *Handlers) setup(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	user, token, err := h.svc.Setup(c.Request.Context(), req.Email, req.Password, req.DisplayName, c.Request.UserAgent(), c.ClientIP())
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	setSessionCookie(c, h.svc.CookieNameForRequest(c.Request), token, h.svc.SessionTTL())
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *Handlers) login(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, _ := c.Cookie(browserCookieName)
	user, token, browserSecret, generation, err := h.svc.LoginWithBrowser(c.Request.Context(), req.Email, req.Password, c.Request.UserAgent(), c.ClientIP(), browserSecret)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	baseName := h.svc.CookieNameForRequest(c.Request)
	cookieName := baseName
	if h.svc.SSOMode() == store.SSOModeActive {
		cookieName = h.svc.SessionCookieNameForGeneration(c.Request, generation)
		if baseToken, err := c.Cookie(baseName); err == nil && baseToken != "" {
			_ = h.svc.RevokeLegacySessionToken(c.Request.Context(), baseToken)
			clearSessionCookie(c, baseName)
		}
		clearSupersededGenerationCookies(c, baseName, generation)
		setSSOBrowserCookie(c, browserCookieName, browserSecret, h.svc.SessionTTL())
	}
	setSessionCookie(c, cookieName, token, h.svc.SessionTTL())
	c.JSON(http.StatusOK, gin.H{"user": user})
}

// logout terminates the current session (if any) and clears its port-scoped
// session cookie. The unprefixed base name is deliberately left untouched —
// on a host serving a default-port instance it is that instance's live
// session cookie (see spec: no proactive legacy scrubbing).
func (h *Handlers) logout(c *gin.Context) {
	identity, ok := authn.FromGin(c)
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, _ := c.Cookie(browserCookieName)
	baseName := h.svc.CookieNameForRequest(c.Request)
	cookieName := baseName
	active := h.svc.SSOMode() == store.SSOModeActive
	if active && browserSecret != "" {
		if generationName, err := h.svc.SessionCookieNameForBrowser(c.Request.Context(), c.Request, browserSecret); err == nil {
			cookieName = generationName
		}
	}
	if (ok && identity.SessionID != "") || (active && browserSecret != "") {
		if err := h.svc.LogoutWithBrowser(c.Request.Context(), identity.SessionID, identity.UserID, browserSecret); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "logout failed"})
			return
		}
	}
	if active && cookieName != baseName {
		if baseToken, err := c.Cookie(baseName); err == nil && baseToken != "" {
			if err := h.svc.RevokeLegacySessionToken(c.Request.Context(), baseToken); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "logout failed"})
				return
			}
		}
	}
	// Clear only this instance's effective (port-scoped) cookies. The unprefixed
	// base name on a non-default port belongs to another instance and is never
	// touched (see docs/specs/auth/requirements/fix-multi-instance-cookie-isolation.md).
	clearSessionCookie(c, cookieName)
	if active {
		if cookieName != baseName {
			clearSessionCookie(c, baseName)
		}
		clearRequestGenerationCookies(c, baseName, cookieName)
		clearSSOBrowserCookie(c, browserCookieName)
	}
	c.Status(http.StatusNoContent)
}

func (h *Handlers) me(c *gin.Context) {
	var identityPtr *authn.Identity
	if identity, ok := authn.FromGin(c); ok {
		identityPtr = &identity
	}
	c.JSON(http.StatusOK, h.svc.StateFor(c.Request.Context(), identityPtr))
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *Handlers) changePassword(c *gin.Context) {
	identity, ok := requireIdentity(c)
	if !ok {
		return
	}
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), identity.UserID, identity.SessionID, req.CurrentPassword, req.NewPassword); err != nil {
		h.writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handlers) listSessions(c *gin.Context) {
	identity, ok := requireIdentity(c)
	if !ok {
		return
	}
	sessions, err := h.svc.ListSessions(c.Request.Context(), identity.UserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list sessions"})
		return
	}
	items := make([]gin.H, 0, len(sessions))
	ips := make([]string, 0, len(sessions))
	for _, session := range sessions {
		ips = append(ips, session.IP)
	}
	resolved := map[string]hostnames.CacheEntry{}
	if h.resolver != nil {
		resolved = h.resolver.HostnamesForSessionIPs(c.Request.Context(), identity.UserID, ips)
	}
	for _, session := range sessions {
		entry := resolved[session.IP]
		var resolvedAt any
		if entry.ResolvedAt != nil {
			resolvedAt = hostnames.FormatTimestamp(*entry.ResolvedAt)
		}
		items = append(items, gin.H{
			"id":                   session.ID,
			"created_at":           session.CreatedAt,
			"last_seen_at":         session.LastSeenAt,
			"user_agent":           session.UserAgent,
			"ip":                   session.IP,
			"hostname":             entry.Hostname,
			"hostname_resolved_at": resolvedAt,
			"current":              session.ID == identity.SessionID,
		})
	}
	c.JSON(http.StatusOK, gin.H{"sessions": items})
}

func (h *Handlers) revokeSession(c *gin.Context) {
	identity, ok := requireIdentity(c)
	if !ok {
		return
	}
	if err := h.svc.RevokeSession(c.Request.Context(), c.Param("id"), identity.UserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke session"})
		return
	}
	c.Status(http.StatusNoContent)
}

// requireIdentity is a belt-and-braces guard: the global middleware already
// rejects unauthenticated /api requests, but handlers still verify before
// acting on the caller's user ID.
func requireIdentity(c *gin.Context) (authn.Identity, bool) {
	identity, ok := authn.FromGin(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return authn.Identity{}, false
	}
	return identity, true
}

func (h *Handlers) writeAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	// 403, not 401: the credential was accepted, so the browser must not
	// treat this as a session challenge and loop back to the sign-in form.
	case errors.Is(err, auth.ErrOrgUnavailable):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error(), "code": "org_suspended"})
	case errors.Is(err, auth.ErrSetupNotAvailable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrInviteInvalid):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrEmailTaken):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrLastAdmin):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrInviteNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, auth.ErrOrganizationScopeRequired):
		c.JSON(http.StatusForbidden, gin.H{
			"error":      err.Error(),
			"error_code": "organization_scope_required",
		})
	case errors.Is(err, auth.ErrValidation):
		c.JSON(http.StatusBadRequest, gin.H{"error": "email must be valid and password at least 8 characters"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
