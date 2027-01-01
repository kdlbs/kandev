package httpmw

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type trustedProxyOriginKey struct{}

const (
	httpScheme  = "http"
	httpsScheme = "https"
)

// BindTrustedProxies makes the same trusted-proxy boundary used for client IP
// and forwarded host available to host-owned SSO routes.
func BindTrustedProxies(trusted []string) gin.HandlerFunc {
	matcher := newTrustedProxyMatcher(trusted)
	return func(c *gin.Context) {
		ctx := context.WithValue(c.Request.Context(), trustedProxyOriginKey{}, matcher)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// EffectiveRequestOrigin returns the browser-visible request origin using
// forwarded scheme and host only when the immediate peer is trusted.
func EffectiveRequestOrigin(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	matcher, _ := r.Context().Value(trustedProxyOriginKey{}).(*trustedProxyMatcher)
	trusted := matcher != nil && matcher.contains(remoteAddrHost(r.RemoteAddr))
	scheme, ok := effectiveRequestScheme(r, trusted)
	if !ok {
		return "", false
	}
	host, ok := effectiveRequestHost(r, trusted)
	if !ok {
		return "", false
	}
	return canonicalRequestOrigin(scheme, host)
}

func effectiveRequestScheme(r *http.Request, trusted bool) (string, bool) {
	scheme := httpScheme
	if r.TLS != nil {
		scheme = httpsScheme
	}
	values := r.Header.Values("X-Forwarded-Proto")
	if len(values) == 0 || !trusted {
		return scheme, true
	}
	value, ok := oneForwardedValue(values)
	if !ok || (value != httpScheme && value != httpsScheme) || (r.TLS != nil && value != httpsScheme) {
		return "", false
	}
	return value, true
}

func effectiveRequestHost(r *http.Request, trusted bool) (string, bool) {
	host := r.Host
	values := r.Header.Values("X-Forwarded-Host")
	if len(values) == 0 {
		return host, true
	}
	if !trusted {
		return "", false
	}
	value, ok := oneForwardedValue(values)
	if !ok {
		return "", false
	}
	return value, true
}

func canonicalRequestOrigin(scheme, host string) (string, bool) {
	parsed, ok := parseRequestOriginHost(scheme, host)
	if !ok {
		return "", false
	}
	hostname := strings.ToLower(strings.Trim(parsed.Hostname(), "[]"))
	if hostname == "" {
		return "", false
	}
	port, ok := canonicalRequestOriginPort(scheme, host, parsed.Port())
	if !ok {
		return "", false
	}
	if strings.Contains(hostname, ":") {
		hostname = "[" + hostname + "]"
	}
	if port != "" {
		hostname = net.JoinHostPort(strings.Trim(hostname, "[]"), port)
	}
	return scheme + "://" + hostname, true
}

func parseRequestOriginHost(scheme, host string) (*url.URL, bool) {
	if host == "" || strings.ContainsAny(host, " \t\r\n/@?#") {
		return nil, false
	}
	parsed, err := url.Parse(scheme + "://" + host)
	if err != nil || parsed.Host != host || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" {
		return nil, false
	}
	return parsed, true
}

func canonicalRequestOriginPort(scheme, host, port string) (string, bool) {
	if strings.HasSuffix(host, ":") {
		return "", false
	}
	if port != "" {
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return "", false
		}
		if (scheme == httpsScheme && portNumber == 443) || (scheme == httpScheme && portNumber == 80) {
			port = ""
		}
	}
	return port, true
}

func oneForwardedValue(values []string) (string, bool) {
	if len(values) != 1 || strings.Contains(values[0], ",") {
		return "", false
	}
	value := strings.TrimSpace(values[0])
	return value, value != ""
}
