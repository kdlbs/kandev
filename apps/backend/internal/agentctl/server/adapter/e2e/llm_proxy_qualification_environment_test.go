//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

var qualificationProxyEnvKeys = []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"}

func qualificationProxyHasEmbeddedCredentials(value string) bool {
	scheme := strings.Index(value, "://")
	if scheme <= 0 {
		return false
	}
	rest := value[scheme+3:]
	end := strings.IndexAny(rest, "/?#")
	if end == -1 {
		end = len(rest)
	}
	return strings.Contains(rest[:end], "@")
}

func TestQualificationProxyHasEmbeddedCredentials(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"http://proxy.example:8080", false},
		{"https://user@proxy.example:8443", true},
		{"http://user:secret@proxy.example:8080", true},
		{"socks5://[::1]:1080", false},
		{"http://proxy.example:8080/path@segment", false},
	} {
		if got := qualificationProxyHasEmbeddedCredentials(tc.value); got != tc.want {
			t.Errorf("qualificationProxyHasEmbeddedCredentials(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestQualificationBaseEnvironmentRejectsCredentialProxies(t *testing.T) {
	for _, key := range qualificationProxyEnvKeys {
		t.Setenv(key, "")
	}
	t.Setenv("HTTPS_PROXY", "http://user:secret@proxy.example:8080")
	if _, err := qualificationBaseEnvironment(); err == nil {
		t.Fatal("credential-bearing HTTPS_PROXY was accepted")
	}
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "http://user@proxy.example:8080")
	if _, err := qualificationBaseEnvironment(); err == nil {
		t.Fatal("credential-bearing http_proxy was accepted")
	}
}

func TestQualificationBaseEnvironmentAcceptsCredentialFreeProxy(t *testing.T) {
	for _, key := range qualificationProxyEnvKeys {
		t.Setenv(key, "")
	}
	t.Setenv("HTTPS_PROXY", "http://proxy.example:8080")
	allow, err := qualificationBaseEnvironment()
	if err != nil {
		t.Fatalf("credential-free HTTPS_PROXY was rejected: %v", err)
	}
	if allow["HTTPS_PROXY"] != "http://proxy.example:8080" {
		t.Fatalf("HTTPS_PROXY = %q", allow["HTTPS_PROXY"])
	}
}

func qualificationBaseEnvironment() (map[string]string, error) {
	allow := map[string]string{}
	for _, key := range []string{
		"PATH", "SYSTEMROOT", "ComSpec", "PATHEXT",
		"NO_PROXY", "no_proxy", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
	} {
		if value := os.Getenv(key); value != "" {
			allow[key] = value
		}
	}
	for _, key := range qualificationProxyEnvKeys {
		value := os.Getenv(key)
		if value == "" {
			continue
		}
		if qualificationProxyHasEmbeddedCredentials(value) {
			return nil, fmt.Errorf("%s must not contain embedded credentials", key)
		}
		allow[key] = value
	}
	allow["NO_PROXY"] = appendLoopbackNoProxy(allow["NO_PROXY"])
	allow["no_proxy"] = allow["NO_PROXY"]
	return allow, nil
}
