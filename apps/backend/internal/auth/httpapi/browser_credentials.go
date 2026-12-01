package httpapi

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const (
	authCodeKey       = "code"
	credentialUserKey = "user"
)

// BrowserCredentials couples all browser issuers to the host's canonical
// origin classifier. A nil transport keeps password-only deployments usable.
type BrowserCredentials struct {
	Delivery      *auth.BrowserDelivery
	Flow          *auth.SSOFlow
	AllowMutation func(*http.Request) bool
	LinkOffers    func(context.Context, string) []auth.SSOProvider
	AdapterActive auth.SSOAdapterAvailability
}

func (h *Handlers) authorizeBrowserMutation(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	if h.browser == nil || !h.browser.AllowMutation(c.Request) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{authCodeKey: "canonical_origin_required"})
		return false
	}
	if c.Request.URL.Path != "/api/v1/auth/logout" {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			c.AbortWithStatus(http.StatusUnsupportedMediaType)
			return false
		}
	}
	return true
}

func (h *Handlers) writeBoundCredential(c *gin.Context, user *usermodels.User, cookie *http.Cookie, err error) {
	if err != nil {
		h.writeBrowserCredentialError(c, err)
		return
	}
	http.SetCookie(c.Writer, cookie)
	c.JSON(http.StatusOK, gin.H{credentialUserKey: user})
}

func (h *Handlers) writeBrowserCredentialError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrBrowserLeaseRequired):
		c.JSON(http.StatusPreconditionRequired, gin.H{authCodeKey: "browser_bootstrap_required"})
	case errors.Is(err, store.ErrBrowserPredecessorChanged):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "session_lost"})
	case errors.Is(err, auth.ErrBrowserBindingProof):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "browser_binding_conflict"})
	case errors.Is(err, auth.ErrBrowserCredentialMissing):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "browser_credential_missing"})
	case errors.Is(err, store.ErrBrowserSlotLimit):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "isolated_recovery"})
	case errors.Is(err, auth.ErrPasswordAlreadySet):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "password_already_set"})
	default:
		h.writeAuthError(c, err)
	}
}

func (h *Handlers) logoutBrowser(c *gin.Context) {
	if !h.authorizeBrowserMutation(c) {
		return
	}
	admission, err := h.browser.Delivery.AdmitNavigation(c.Request)
	if err != nil {
		if errors.Is(err, store.ErrBrowserLeaseRequired) || errors.Is(err, auth.ErrBrowserCredentialMissing) {
			c.Status(http.StatusNoContent)
			return
		}
		h.writeBrowserCredentialError(c, err)
		return
	}
	identity := admission.Identity
	if identity.SessionID != "" {
		if err := h.svc.Logout(c.Request.Context(), identity.SessionID, identity.UserID); err != nil {
			h.writeBrowserCredentialError(c, err)
			return
		}
	}
	// Cleanup retires only observed cookie slots. Logout never clears a name
	// that could be installed by a concurrent successor response.
	c.Status(http.StatusNoContent)
}

func (h *Handlers) startLink(c *gin.Context) {
	if !h.authorizeBrowserMutation(c) {
		return
	}
	if h.browser.Flow == nil {
		c.JSON(http.StatusForbidden, gin.H{authCodeKey: auth.SSONotAllowed})
		return
	}
	var req struct {
		PluginID   string `json:"pluginId"`
		ProviderID string `json:"providerId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PluginID == "" || req.ProviderID == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	response := h.browser.Flow.StartLink(c.Request, req.PluginID, req.ProviderID, c.ClientIP())
	if response.PersistenceUnavailable {
		h.writeAuthError(c, auth.ErrCredentialLookupUnavailable)
		return
	}
	if response.Outcome != "" {
		c.JSON(http.StatusForbidden, gin.H{authCodeKey: response.Outcome})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": response.Location})
}

func (h *Handlers) setInitialPassword(c *gin.Context) {
	if !h.authorizeBrowserMutation(c) {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if err := h.browser.Delivery.SetInitialPassword(c.Request, req.Password); err != nil {
		h.writeBrowserCredentialError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handlers) listSignInMethods(c *gin.Context) {
	identity, ok := requireIdentity(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	methods, err := h.svc.ListSignInMethods(ctx, identity.UserID)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	if h.browser != nil && h.browser.LinkOffers != nil && identity.SessionID != "" {
		methods.Offers = h.browser.LinkOffers(ctx, identity.OrgID)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, methods)
}

func (h *Handlers) disconnectSSOIdentity(c *gin.Context) {
	identity, ok := requireIdentity(c)
	if !ok {
		return
	}
	if h.browser == nil || identity.SessionID == "" || !h.browser.AllowMutation(c.Request) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "no-store")
	err := h.browser.Delivery.DisconnectIdentity(c.Request, c.Param("id"), h.browser.AdapterActive)
	switch {
	case errors.Is(err, store.ErrNotFound):
		c.AbortWithStatus(http.StatusNotFound)
	case errors.Is(err, auth.ErrLastSignInMethod):
		c.JSON(http.StatusConflict, gin.H{authCodeKey: "last_sign_in_method"})
	case err != nil:
		h.writeBrowserCredentialError(c, err)
	default:
		c.Status(http.StatusNoContent)
	}
}
