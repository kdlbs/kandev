package httpmw

import (
	"net/http"
	"testing"
)

func TestAllowedOrigin(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		// Loopback origin ↔ loopback host (dev servers, desktop shell)
		{"localhost", "http://localhost", "localhost", true},
		{"localhost different ports", "http://localhost:3000", "localhost:8080", true},
		{"https localhost", "https://localhost", "localhost", true},
		{"127.0.0.1", "http://127.0.0.1", "127.0.0.1", true},
		{"127.0.0.1 different ports", "http://127.0.0.1:3000", "127.0.0.1:8080", true},
		{"localhost origin to 127.0.0.1 host", "http://localhost:3000", "127.0.0.1:8080", true},
		{"ipv6 loopback origin to ipv4 loopback host", "http://[::1]:3000", "127.0.0.1:8080", true},
		{"ipv6 loopback host", "http://localhost:3000", "[::1]:8080", true},

		// Same hostname (ports ignored — see AllowedOrigin doc)
		{"same origin", "https://example.com", "example.com", true},
		{"same origin with port", "https://example.com:443", "example.com:8080", true},
		{"same origin case insensitive", "https://Example.COM", "example.com", true},
		{"uppercase scheme", "HTTPS://example.com", "example.com", true},

		// Cross-origin — reject
		{"cross origin", "https://evil.com", "example.com", false},
		{"cross origin similar", "https://notexample.com", "example.com", false},
		{"ipv6 loopback origin to public host", "http://[::1]:3000", "example.com:8080", false},
		{"loopback origin to public host", "http://localhost:3000", "example.com", false},

		// Loopback prefix-match bypass attempts — hostname must match exactly
		{"localhost subdomain bypass", "http://localhost.attacker.tld", "localhost:8080", false},
		{"127.0.0.1 subdomain bypass", "http://127.0.0.1.attacker.tld:80", "127.0.0.1:8080", false},

		// Malformed / non-http origins
		{"empty origin", "", "example.com", false},
		{"malformed origin", "not-a-url", "example.com", false},
		{"null origin", "null", "localhost:8080", false},
		{"file scheme", "file:///etc/passwd", "localhost:8080", false},
		{"ws scheme", "ws://example.com", "example.com", false},

		// Components that never appear in a browser Origin header — reject
		{"userinfo", "https://user@example.com", "example.com", false},
		{"userinfo with password", "https://user:pass@example.com", "example.com", false},
		{"path", "https://example.com/path", "example.com", false},
		{"trailing slash", "https://example.com/", "example.com", false},
		{"query", "https://example.com?x=1", "example.com", false},
		{"empty query", "https://example.com?", "example.com", false},
		{"fragment", "https://example.com#frag", "example.com", false},
		{"opaque", "https:example.com", "example.com", false},

		// Empty host — no match possible
		{"empty request host", "https://example.com", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AllowedOrigin(tt.origin, tt.host); got != tt.want {
				t.Errorf("AllowedOrigin(%q, %q) = %v, want %v", tt.origin, tt.host, got, tt.want)
			}
		})
	}
}

func TestNormalizePreviewOrigin(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"empty", "", "", false},
		{"origin", "https://preview.example", "https://preview.example", false},
		{"trailing slash", "https://preview.example/", "https://preview.example", false},
		{"explicit default port", "https://preview.example:443", "https://preview.example", false},
		{"zero-padded default port", "https://preview.example:0443", "https://preview.example", false},
		{"nondefault port", "https://preview.example:8443", "https://preview.example:8443", false},
		{"zero-padded nondefault port", "https://preview.example:08443", "https://preview.example:8443", false},
		{"uppercase host", "https://Preview.Example", "https://preview.example", false},
		{"ipv6 host", "https://[::1]:8443", "https://[::1]:8443", false},
		{"http scheme", "http://preview.example", "", true},
		{"path", "https://preview.example/path", "", true},
		{"query", "https://preview.example?x=1", "", true},
		{"empty query", "https://preview.example?", "", true},
		{"fragment", "https://preview.example#frag", "", true},
		{"userinfo", "https://user@preview.example", "", true},
		{"empty port", "https://preview.example:", "", true},
		{"out of range port", "https://preview.example:99999", "", true},
		{"no host", "https://", "", true},
		{"malformed", "not-a-url", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizePreviewOrigin(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("NormalizePreviewOrigin(%q) = %q, want error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizePreviewOrigin(%q) error = %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("NormalizePreviewOrigin(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestOriginPolicyAllowed(t *testing.T) {
	policy, err := ParseOriginPolicy("https://preview.example")
	if err != nil {
		t.Fatalf("ParseOriginPolicy: %v", err)
	}

	tests := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		{"configured origin", "https://preview.example", "internal.example:8080", true},
		{"configured origin with default port", "https://preview.example:443", "internal.example:8080", true},
		{"internal loopback origin", "http://localhost:8080", "localhost:8080", false},
		{"internal host origin", "https://internal.example:8080", "internal.example:8080", false},
		{"other preview", "https://preview.example:8443", "internal.example:8080", false},
		{"http scheme", "http://preview.example", "internal.example:8080", false},
		{"foreign origin", "https://attacker.example", "internal.example:8080", false},
		{"malformed origin", "not-a-url", "internal.example:8080", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policy.Allowed(tt.origin, tt.host); got != tt.want {
				t.Fatalf("policy.Allowed(%q, %q) = %v, want %v", tt.origin, tt.host, got, tt.want)
			}
		})
	}
}

func TestAllowedRequestOriginUsesBoundPolicy(t *testing.T) {
	policy, err := ParseOriginPolicy("https://preview.example")
	if err != nil {
		t.Fatalf("ParseOriginPolicy: %v", err)
	}
	req, err := http.NewRequest(http.MethodGet, "https://internal.example", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Host = "internal.example"
	req = req.WithContext(WithOriginPolicy(req.Context(), policy))

	if !AllowedRequestOrigin("https://preview.example", req) {
		t.Fatal("configured preview origin was rejected")
	}
	if AllowedRequestOrigin("https://internal.example", req) {
		t.Fatal("internal origin was accepted under a configured preview policy")
	}

	unbound, err := http.NewRequest(http.MethodGet, "https://internal.example", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	unbound.Host = "internal.example"
	if !AllowedRequestOrigin("https://internal.example", unbound) {
		t.Fatal("request-host policy was not applied without a configured preview origin")
	}
}
