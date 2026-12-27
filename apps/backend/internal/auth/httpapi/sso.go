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

const (
	ssoLoginPath       = "/login"
	ssoSecurityPath    = "/settings/account/security"
	ssoOutcomeInvalid  = "invalid"
	ssoOutcomeCanceled = "cancelled"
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
	var formSubmit bool
	contentType := strings.ToLower(c.GetHeader("Content-Type"))
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") ||
		strings.HasPrefix(contentType, "multipart/form-data") {
		formSubmit = true
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
		if err := c.Request.ParseForm(); err != nil || c.Request.PostForm.Get("password") == "" {
			h.redirectSSOOutcome(c, ssoSecurityPath, "denied")
			return
		}
		req.Password = c.Request.PostForm.Get("password")
	} else if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO request"})
		return
	}
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, ok := singleCookie(c.Request, browserCookieName)
	if !ok {
		if formSubmit {
			h.redirectSSOOutcome(c, ssoSecurityPath, ssoOutcomeInvalid)
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO request"})
		return
	}
	started, err := h.svc.StartSSOV2Connect(c.Request.Context(), c.Param("binding"), browserSecret, req.Password, identity)
	if err != nil {
		if formSubmit {
			h.redirectSSOOutcome(c, ssoSecurityPath, ssoConnectErrorOutcome(err))
			return
		}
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
	var current authn.Identity
	if identity, found := authn.FromGin(c); found {
		current = identity
	}
	navigation := ssoCallbackNavigation(c.Request, current)
	state, code, denial, ok := ssoCallbackQuery(c.Request)
	browserCookieName := h.svc.SSOBrowserCookieNameForRequest(c.Request)
	browserSecret, cookieOK := singleCookie(c.Request, browserCookieName)
	if !ok || !cookieOK || browserSecret == "" {
		if navigation {
			h.redirectSSOOutcome(c, ssoOutcomeDestination(current), ssoOutcomeInvalid)
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
		return
	}
	if denial != "" {
		h.finishSSOCallbackDenial(c, state, browserSecret, current, navigation)
		return
	}
	result, err := h.svc.FinishSSOV2(c.Request.Context(), c.Param("binding"), state, code,
		browserSecret, c.Request.UserAgent(), c.ClientIP(), current)
	if err != nil {
		if navigation {
			h.redirectSSOOutcome(c, ssoOutcomeDestination(current), ssoCallbackFailureOutcome(err))
			return
		}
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
		c.Redirect(http.StatusSeeOther, "/")
		return
	}
	c.Redirect(http.StatusSeeOther, "/settings/account/security?sso=connected")
}

func (h *Handlers) finishSSOCallbackDenial(
	c *gin.Context, state, browserSecret string, current authn.Identity, navigation bool,
) {
	intent, canceled, err := h.svc.CancelSSOV2ByProviderDenial(c.Request.Context(), c.Param("binding"),
		state, browserSecret, current)
	if err != nil && !ssoErrorIsDenied(err) && !errors.Is(err, auth.ErrSSOAttemptInvalid) {
		if navigation {
			h.redirectSSOOutcome(c, ssoOutcomeDestination(current), "unavailable")
			return
		}
		h.writeSSOError(c, err)
		return
	}
	destination := ssoOutcomeDestination(current)
	if intent == store.SSOAttemptConnect {
		destination = ssoSecurityPath
	}
	if navigation || current.SessionID != "" {
		h.redirectSSOOutcome(c, destination, cancelOutcome(canceled, err))
		return
	}
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid SSO attempt"})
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
	normalized, ok := ssoEffectiveRequestOrigin(r)
	if !ok {
		return false
	}
	return normalized == canonical
}

func ssoEffectiveRequestOrigin(r *http.Request) (string, bool) {
	effective, ok := authhttpmw.EffectiveRequestOrigin(r)
	if !ok {
		return "", false
	}
	normalized, err := httpmw.NormalizePreviewOrigin(effective)
	if err != nil {
		return "", false
	}
	return normalized, true
}

func ssoCallbackNavigation(r *http.Request, current authn.Identity) bool {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Mode"), "navigate") {
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
		return true
	}
	return current.SessionID != "" && r.Method == http.MethodGet
}

func ssoOutcomeDestination(current authn.Identity) string {
	if current.SessionID != "" {
		return ssoSecurityPath
	}
	return ssoLoginPath
}

func (h *Handlers) redirectSSOOutcome(c *gin.Context, destination, outcome string) {
	if destination != ssoLoginPath && destination != ssoSecurityPath {
		destination = ssoLoginPath
	}
	if outcome != "" {
		c.Redirect(http.StatusSeeOther, destination+"?sso="+outcome)
		return
	}
	c.Redirect(http.StatusSeeOther, destination)
}

func cancelOutcome(canceled bool, err error) string {
	if canceled {
		return ssoOutcomeCanceled
	}
	if err != nil {
		return ssoOutcomeInvalid
	}
	return ssoOutcomeInvalid
}

func ssoConnectErrorOutcome(err error) string {
	switch {
	case errors.Is(err, auth.ErrSSODenied), errors.Is(err, auth.ErrInvalidCredentials):
		return "denied"
	case errors.Is(err, auth.ErrSSOAttemptInvalid):
		return ssoOutcomeInvalid
	default:
		return "unavailable"
	}
}

func ssoCallbackFailureOutcome(err error) string {
	switch {
	case errors.Is(err, auth.ErrSSOAttemptInvalid), errors.Is(err, store.ErrSSOAttemptExpired),
		errors.Is(err, store.ErrSSOProviderBindingChanged):
		return ssoOutcomeInvalid
	case errors.Is(err, auth.ErrSSODenied), errors.Is(err, auth.ErrInvalidCredentials):
		return "denied"
	default:
		return "unavailable"
	}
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

func ssoCallbackQuery(r *http.Request) (state, code, denial string, ok bool) {
	query := r.URL.Query()
	state, ok = ssoCallbackState(query)
	if !ok {
		return "", "", "", false
	}
	if code, ok = ssoCallbackCode(query); ok {
		return state, code, "", true
	}
	if denial, ok = ssoCallbackDenial(query); ok {
		return state, "", denial, true
	}
	return "", "", "", false
}

func ssoCallbackState(query url.Values) (string, bool) {
	states, exists := query["state"]
	if !exists || len(states) != 1 || states[0] == "" || len(states[0]) > 256 {
		return "", false
	}
	return states[0], true
}

func ssoCallbackCode(query url.Values) (string, bool) {
	codes, exists := query["code"]
	if !exists {
		return "", false
	}
	if len(query) != 2 || len(codes) != 1 || codes[0] == "" || len(codes[0]) > 4096 || query["error"] != nil {
		return "", false
	}
	return codes[0], true
}

func ssoCallbackDenial(query url.Values) (string, bool) {
	if _, exists := query["code"]; exists {
		return "", false
	}
	for key := range query {
		switch key {
		case "state", "error", "error_description", "error_uri":
		default:
			return "", false
		}
	}
	errorsValues, exists := query["error"]
	if !exists || len(errorsValues) != 1 || errorsValues[0] == "" || len(errorsValues[0]) > 256 {
		return "", false
	}
	for _, optional := range []string{"error_description", "error_uri"} {
		if values, exists := query[optional]; exists && (len(values) != 1 || len(values[0]) > 4096) {
			return "", false
		}
	}
	if !validCallbackDenial(errorsValues[0]) {
		return "", false
	}
	return errorsValues[0], true
}

func validCallbackDenial(value string) bool {
	switch value {
	case "access_denied", "cancelled", "canceled", "consent_required", "interaction_required", "login_required":
		return true
	default:
		return false
	}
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
