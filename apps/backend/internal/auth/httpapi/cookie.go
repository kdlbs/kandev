package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// setSessionCookie writes the kandev session cookie: HttpOnly (no JS access),
// SameSite=Lax (sent on same-site navigations and the same-origin WS upgrade,
// blocked on cross-site POSTs), Secure when the request arrived over TLS
// (directly or via a reverse proxy that sets X-Forwarded-Proto).
func setSessionCookie(c *gin.Context, name, token string, ttl time.Duration) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, token, int(ttl.Seconds()), "/", "", requestIsTLS(c), true)
}

// SetSessionCookie writes the kandev session cookie with the same flags as the
// login/setup handlers. Exported for callers outside this package that mint a
// session and must set the cookie themselves — the plugin SSO login bridge
// (internal/backendapp) after an auth-capable plugin validates an external
// identity. Keeping this the single cookie-writing path means TLS/SameSite/
// HttpOnly flags never drift between the local and SSO login flows.
func SetSessionCookie(c *gin.Context, name, token string, ttl time.Duration) {
	setSessionCookie(c, name, token, ttl)
}

func clearSessionCookie(c *gin.Context, name string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, "/", "", requestIsTLS(c), true)
}

func setSSOBrowserCookie(c *gin.Context, name, token string, ttl time.Duration) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, token, int(ttl.Seconds()), "/", "", requestIsTLS(c), true)
}

func clearSSOBrowserCookie(c *gin.Context, name string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, "/", "", requestIsTLS(c), true)
}

// clearSupersededGenerationCookies expires older generation cookies
// (<baseName>_g<M> with 0 <= M < keepGeneration) present on the request without
// touching newer generations or other instances' cookie names.
func clearSupersededGenerationCookies(c *gin.Context, baseName string, keepGeneration int64) {
	prefix := baseName + "_g"
	seen := make(map[string]struct{})
	for _, cookie := range c.Request.Cookies() {
		if !strings.HasPrefix(cookie.Name, prefix) {
			continue
		}
		if _, done := seen[cookie.Name]; done {
			continue
		}
		gen, err := strconv.ParseInt(strings.TrimPrefix(cookie.Name, prefix), 10, 64)
		if err != nil || gen < 0 || gen >= keepGeneration {
			continue
		}
		seen[cookie.Name] = struct{}{}
		clearSessionCookie(c, cookie.Name)
	}
}

// clearRequestGenerationCookies expires every generation cookie (<baseName>_g<M>)
// carried on the request (skipping excludeName when already cleared).
func clearRequestGenerationCookies(c *gin.Context, baseName, excludeName string) {
	prefix := baseName + "_g"
	seen := make(map[string]struct{})
	if excludeName != "" {
		seen[excludeName] = struct{}{}
	}
	for _, cookie := range c.Request.Cookies() {
		if !strings.HasPrefix(cookie.Name, prefix) {
			continue
		}
		if _, done := seen[cookie.Name]; done {
			continue
		}
		gen, err := strconv.ParseInt(strings.TrimPrefix(cookie.Name, prefix), 10, 64)
		if err != nil || gen < 0 {
			continue
		}
		seen[cookie.Name] = struct{}{}
		clearSessionCookie(c, cookie.Name)
	}
}

func requestIsTLS(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	return strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
