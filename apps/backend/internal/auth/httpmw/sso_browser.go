package httpmw

import (
	"html/template"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/httpcookie"
	commonhttpmw "github.com/kandev/kandev/internal/common/httpmw"
	"github.com/kandev/kandev/internal/i18n"
)

var ssoBrowserPath = regexp.MustCompile(`^/api/v1/auth/sso/(start|callback)/[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)

// SSOBrowserRoutes classifies browser entry points from one configured origin
// and trusted immediate peers. A provider need not be currently installed.
type SSOBrowserRoutes struct {
	origin string
	proxy  *trustedProxyMatcher
}

func NewSSOBrowserRoutes(origin string, trusted []string) SSOBrowserRoutes {
	normalized, _ := commonhttpmw.HTTPSOrigin(origin)
	return SSOBrowserRoutes{origin: normalized, proxy: newTrustedProxyMatcher(trusted)}
}

// RegisterRoutes reserves the host paths even when the applied policy layer
// has not installed a dispatcher. Only matched browser requests can enter it.
func (s SSOBrowserRoutes) RegisterRoutes(router *gin.Engine, flow *auth.SSOFlow) {
	router.GET("/api/v1/auth/sso/start/:pluginId/:providerId", s.browserRoute(flow, false))
	router.GET("/api/v1/auth/sso/callback/:pluginId/:providerId", s.browserRoute(flow, true))
}

func (s SSOBrowserRoutes) browserRoute(flow *auth.SSOFlow, callback bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.Match(c.Request) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		response := auth.SSOResponse{Outcome: auth.SSONotAllowed}
		if callback {
			response.Outcome = auth.SSOExpired
		}
		if flow != nil {
			plugin, provider := c.Param("pluginId"), c.Param("providerId")
			if callback {
				response = flow.Callback(c.Request, plugin, provider)
			} else {
				response = flow.Start(c.Request, plugin, provider, c.ClientIP())
			}
		}
		writeSSOResponse(c, response)
	}
}

func writeSSOOutcome(c *gin.Context, outcome string) {
	writeSSOResponse(c, auth.SSOResponse{Outcome: auth.SSOOutcome(outcome)})
}

func writeSSOResponse(c *gin.Context, response auth.SSOResponse) {
	if response.PersistenceUnavailable {
		c.Abort()
		WriteSSOBrowserUnavailable(c.Writer, c.Request)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	if response.Outcome == auth.SSOSessionLost {
		c.Header("Location", "/login/sso-outcome?sso_error=expired&intent=link")
		c.AbortWithStatus(http.StatusSeeOther)
		return
	}
	if response.Outcome != "" {
		target := response.Location
		if target == "" {
			target = "/login/sso-outcome"
		}
		c.Header("Location", target+"?sso_error="+string(response.Outcome))
		c.AbortWithStatus(http.StatusSeeOther)
		return
	}
	if response.Cookie != nil {
		http.SetCookie(c.Writer, response.Cookie)
	}
	c.Header("Location", response.Location)
	c.AbortWithStatus(http.StatusSeeOther)
}

// AuthenticateRequests keeps ordinary authentication intact except for exact
// canonical browser SSO requests, which use read-only cookies and no bearer.
func (s SSOBrowserRoutes) AuthenticateRequests(svc *auth.Service, delivery ...*auth.BrowserDelivery) gin.HandlerFunc {
	ordinary := Middleware(svc)
	if s.origin == "" {
		return ordinary
	}
	if len(delivery) != 0 && delivery[0] != nil {
		return s.authenticateBoundRequests(svc, delivery[0])
	}
	cookieName := svc.CanonicalLegacyCookieName(strings.TrimPrefix(s.origin, "https://"))
	return func(c *gin.Context) {
		if IsBrowserTransportPath(c.Request.URL.Path) && s.IsCanonicalBrowserPOST(c.Request) {
			c.Next()
			return
		}
		if !s.Match(c.Request) || svc.Mode() == auth.ModeDisabled {
			ordinary(c)
			return
		}
		token, err := httpcookie.ExactCookieValue(c.Request, cookieName)
		if err != nil {
			writeSSOOutcome(c, "expired")
			return
		}
		if token != "" {
			identity, ok, err := svc.ReadSessionToken(c.Request.Context(), token)
			if err != nil {
				c.Abort()
				WriteSSOBrowserUnavailable(c.Writer, c.Request)
				return
			}
			if ok {
				authn.SetOnGin(c, identity)
			}
		}
		c.Next()
	}
}

func (s SSOBrowserRoutes) Match(r *http.Request) bool {
	if s.origin == "" || r.Method != http.MethodGet || r.URL.RawPath != "" || !ssoBrowserPath.MatchString(r.URL.Path) {
		return false
	}
	return s.MatchesCanonicalOrigin(r)
}

func (s SSOBrowserRoutes) MatchesCanonicalOrigin(r *http.Request) bool {
	if s.origin == "" {
		return false
	}
	secure, host := r.TLS != nil, r.Host
	if s.proxy.contains(remoteAddrHost(r.RemoteAddr)) {
		scheme, schemeSet, ok := singleForwardedValue(r.Header, "X-Forwarded-Proto")
		if !ok {
			return false
		}
		forwardedHost, hostSet, ok := singleForwardedValue(r.Header, "X-Forwarded-Host")
		if !ok {
			return false
		}
		if schemeSet {
			secure = strings.EqualFold(scheme, "https")
		}
		if hostSet {
			host = forwardedHost
		}
	}
	if !secure {
		return false
	}
	origin, err := commonhttpmw.HTTPSOrigin("https://" + host)
	return err == nil && origin == s.origin
}

func singleForwardedValue(h http.Header, name string) (value string, present, valid bool) {
	values := h.Values(name)
	if len(values) == 0 {
		return "", false, true
	}
	value = strings.TrimSpace(values[0])
	return value, true, len(values) == 1 && value != "" && !strings.Contains(value, ",")
}

var ssoUnavailablePage = template.Must(template.New("sso-unavailable").Parse(`<!doctype html>
<html lang="{{.Locale}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title></head><body><main><h1>{{.Title}}</h1><p>{{.Message}}</p><a href="/">{{.Back}}</a></main></body></html>`))

// WriteSSOBrowserUnavailable reports storage failure without rendering the
// application or redirecting a request with an unusable credential lookup.
func WriteSSOBrowserUnavailable(w http.ResponseWriter, r *http.Request) {
	locale := i18n.FromRequest(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = ssoUnavailablePage.Execute(w, struct{ Locale, Title, Message, Back string }{
		locale, i18n.T(locale, "sso.unavailable.title"), i18n.T(locale, "sso.unavailable.message"), i18n.T(locale, "sso.unavailable.back"),
	})
}
