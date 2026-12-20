package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/httpmw"
)

type ssoConnectRequest struct {
	Password string `json:"password"`
}

func (h *Handlers) ssoStart(c *gin.Context) {
	h.ssoHeaders(c)
	origin, err := h.svc.SSOBindingOrigin(c.Request.Context(), c.Param("binding"))
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	if !ssoEffectiveOriginMatches(c.Request, origin) || !ssoStartNavigationMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return
	}
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, ok := singleCookie(c.Request, browserCookieName)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO request"})
		return
	}
	var predecessor authn.Identity
	if identity, found := authn.FromGin(c); found {
		predecessor = identity
	}
	started, err := h.svc.StartSSOV2(c.Request.Context(), c.Param("binding"), browserSecret, predecessor)
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	setSSOBrowserCookie(c, browserCookieName, started.BrowserSecret, h.svc.SessionTTL())
	c.Redirect(http.StatusFound, started.AuthorizationURL)
}

func (h *Handlers) ssoConnect(c *gin.Context) {
	h.ssoHeaders(c)
	origin, err := h.svc.SSOBindingOrigin(c.Request.Context(), c.Param("binding"))
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	if !ssoEffectiveOriginMatches(c.Request, origin) || !ssoMutationOriginMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
		return
	}
	identity, found := authn.FromGin(c)
	if !found || identity.SessionID == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req ssoConnectRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO request"})
		return
	}
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, ok := singleCookie(c.Request, browserCookieName)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO request"})
		return
	}
	started, err := h.svc.StartSSOV2Connect(c.Request.Context(), c.Param("binding"), browserSecret, req.Password, identity)
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	setSSOBrowserCookie(c, browserCookieName, started.BrowserSecret, h.svc.SessionTTL())
	c.Redirect(http.StatusFound, started.AuthorizationURL)
}

func (h *Handlers) ssoCallback(c *gin.Context) {
	h.ssoHeaders(c)
	origin, err := h.svc.SSOBindingOrigin(c.Request.Context(), c.Param("binding"))
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	if !ssoEffectiveOriginMatches(c.Request, origin) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	state, code, ok := ssoCallbackQuery(c.Request)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, ok := singleCookie(c.Request, browserCookieName)
	if !ok || browserSecret == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	var current authn.Identity
	if identity, found := authn.FromGin(c); found {
		current = identity
	}
	result, err := h.svc.FinishSSOV2(c.Request.Context(), c.Param("binding"), state, code,
		browserSecret, c.Request.UserAgent(), c.ClientIP(), current)
	if err != nil {
		h.writeSSOError(c, err)
		return
	}
	if !result.Connected {
		baseName := h.svc.CookieNameForRequest(c.Request)
		if baseToken, err := c.Cookie(baseName); err == nil && baseToken != "" {
			_ = h.svc.RevokeLegacySessionToken(c.Request.Context(), baseToken)
			clearSessionCookie(c, baseName)
		}
		clearSupersededGenerationCookies(c, baseName, result.SessionGeneration)
		name := h.svc.SessionCookieNameForGeneration(c.Request, result.SessionGeneration)
		setSessionCookie(c, name, result.SessionToken, h.svc.SessionTTL())
	}
	c.Redirect(http.StatusSeeOther, "/")
}

func (h *Handlers) ssoHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
}

func (h *Handlers) writeSSOError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrSSOAttemptInvalid), errors.Is(err, store.ErrSSOAttemptExpired),
		errors.Is(err, store.ErrSSOProviderBindingChanged):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
	case errors.Is(err, auth.ErrSSODenied), errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, store.ErrNotFound):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "SSO request denied"})
	default:
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "SSO temporarily unavailable"})
	}
}

func ssoEffectiveOriginMatches(r *http.Request, canonical string) bool {
	effective, ok := authhttpmw.EffectiveRequestOrigin(r)
	if !ok {
		return false
	}
	normalized, err := httpmw.NormalizePreviewOrigin(effective)
	if err != nil {
		return false
	}
	return normalized == canonical
}

func ssoStartNavigationMatches(r *http.Request, canonical string) bool {
	if !strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "same-origin") ||
		!strings.EqualFold(r.Header.Get("Sec-Fetch-Mode"), "navigate") ||
		!strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "document") {
		return false
	}
	if origins := r.Header.Values("Origin"); len(origins) > 1 {
		return false
	} else if len(origins) == 1 && !requestOriginMatches(origins[0], canonical) {
		return false
	}
	referers := r.Header.Values("Referer")
	if len(referers) != 1 {
		return false
	}
	referer, err := url.Parse(referers[0])
	if err != nil || referer.User != nil || referer.Opaque != "" || referer.Fragment != "" {
		return false
	}
	return requestOriginMatches(referer.Scheme+"://"+referer.Host, canonical)
}

func ssoMutationOriginMatches(r *http.Request, canonical string) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 1 && requestOriginMatches(origins[0], canonical) &&
		strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "same-origin")
}

func requestOriginMatches(origin, canonical string) bool {
	if strings.TrimSpace(origin) == "" || strings.TrimSpace(canonical) == "" {
		return false
	}
	normalized, err := httpmw.NormalizePreviewOrigin(origin)
	return err == nil && normalized == canonical
}

func ssoCallbackQuery(r *http.Request) (state, code string, ok bool) {
	query := r.URL.Query()
	if len(query) != 2 {
		return "", "", false
	}
	for key := range query {
		if key != "state" && key != "code" {
			return "", "", false
		}
	}
	states, codes := query["state"], query["code"]
	if len(states) != 1 || len(codes) != 1 || states[0] == "" || codes[0] == "" || len(states[0]) > 256 || len(codes[0]) > 4096 {
		return "", "", false
	}
	return states[0], codes[0], true
}

func singleCookie(r *http.Request, name string) (string, bool) {
	var value string
	count := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name == name {
			count++
			value = cookie.Value
		}
	}
	return value, count <= 1
}
