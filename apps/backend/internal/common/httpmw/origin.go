package httpmw

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// AllowedOrigin reports whether a browser Origin header value is trusted to
// reach this backend, given the Host of the incoming request. It is the single
// origin trust policy shared by the HTTP CORS middleware and the WebSocket
// upgraders so the two cannot silently diverge.
//
// Policy:
//   - Origin hostname equals the request hostname: allow. Ports are
//     deliberately not compared — the dev SPA connects cross-port over the
//     same hostname (apps/web/lib/config.ts), and content served from the
//     backend's own hostname implies a process on that host, which could
//     open a direct connection without an Origin header anyway.
//   - Origin and request host are both loopback: allow (dev servers and the
//     desktop shell talk to the backend across different loopback ports).
//   - Anything else: deny.
//
// Hostnames are compared exactly after parsing — a prefix check against
// "http://localhost" would also accept http://localhost.attacker.tld.
//
// The empty-Origin case is intentionally not handled here; callers decide
// (CORS answers with a wildcard, the WebSocket upgrader allows non-browser
// clients such as the CLI or curl).
func AllowedOrigin(origin, requestHost string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || !isWellFormedOrigin(parsed) {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	originHost := normalizeHost(parsed.Hostname())
	host := normalizeHost(requestHost)
	if originHost == "" || host == "" {
		return false
	}

	return originHost == host || (isLoopbackHost(originHost) && isLoopbackHost(host))
}

// OriginPolicy is the browser origin trust policy bound to a request. The zero
// value keeps the request-host policy in AllowedOrigin; a configured preview
// origin replaces it with one exact HTTPS origin.
type OriginPolicy struct {
	previewOrigin string
}

// ParseOriginPolicy validates an optional preview origin. An empty value keeps
// the request-host policy. A nonempty value must be one exact HTTPS origin.
func ParseOriginPolicy(raw string) (OriginPolicy, error) {
	origin, err := NormalizePreviewOrigin(raw)
	if err != nil {
		return OriginPolicy{}, err
	}
	return OriginPolicy{previewOrigin: origin}, nil
}

// NormalizePreviewOrigin validates raw as an exact HTTPS browser origin and
// returns its canonical scheme://host[:port] form. An empty value returns "".
func NormalizePreviewOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid preview origin %q: %w", raw, err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", fmt.Errorf("preview origin %q must use https", raw)
	}
	if parsed.Opaque != "" || parsed.User != nil || parsed.Fragment != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery ||
		(parsed.Path != "" && parsed.Path != "/") {
		return "", fmt.Errorf("preview origin %q must not contain a path, query, fragment, or userinfo", raw)
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return "", fmt.Errorf("preview origin %q has an empty port", raw)
	}
	authority, err := previewOriginAuthority(parsed, raw)
	if err != nil {
		return "", err
	}
	return "https://" + authority, nil
}

func previewOriginAuthority(parsed *url.URL, raw string) (string, error) {
	host := normalizeHost(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("preview origin %q has no hostname", raw)
	}
	port := parsed.Port()
	if port == "" {
		return previewOriginHost(host), nil
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", fmt.Errorf("preview origin %q has an invalid port", raw)
	}
	if value == 443 {
		return previewOriginHost(host), nil
	}
	return net.JoinHostPort(host, strconv.Itoa(value)), nil
}

func previewOriginHost(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// Allowed reports whether origin is trusted for a request with requestHost.
func (p OriginPolicy) Allowed(origin, requestHost string) bool {
	if p.previewOrigin == "" {
		return AllowedOrigin(origin, requestHost)
	}
	normalized, err := NormalizePreviewOrigin(origin)
	if err != nil {
		return false
	}
	return normalized == p.previewOrigin
}

type originPolicyContextKey struct{}

// WithOriginPolicy binds a policy to a request context.
func WithOriginPolicy(ctx context.Context, policy OriginPolicy) context.Context {
	return context.WithValue(ctx, originPolicyContextKey{}, policy)
}

// AllowedRequestOrigin applies the policy bound to r, falling back to the
// request-host policy when no preview origin is configured.
func AllowedRequestOrigin(origin string, r *http.Request) bool {
	policy, _ := r.Context().Value(originPolicyContextKey{}).(OriginPolicy)
	return policy.Allowed(origin, r.Host)
}

// isWellFormedOrigin rejects URL components that never appear in a
// browser-sent Origin header (userinfo, path, query, fragment, opaque data);
// url.Parse accepts them, but the strict policy treats them as malformed.
func isWellFormedOrigin(u *url.URL) bool {
	return u.Scheme != "" && u.Host != "" &&
		u.User == nil && u.Opaque == "" && u.Path == "" &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}

func normalizeHost(host string) string {
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
