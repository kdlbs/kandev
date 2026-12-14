package llmproxy

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func testProxy(t *testing.T, upstream *httptest.Server, limits Limits) (*Server, string, llmproxy.Owner) {
	t.Helper()
	proxy := New(Config{
		Limits:    limits,
		TLSConfig: &tls.Config{InsecureSkipVerify: true},
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatalf("begin process: %v", err)
	}
	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "execution-1", HarnessGeneration: 3}
	binding := llmproxy.Binding{
		Mode:       llmproxy.ModeA1Static,
		Owner:      owner,
		Generation: 7,
		Routes: []llmproxy.Route{{
			ID:                      "/openai",
			Provider:                llmproxy.ProviderOpenAI,
			AuthKind:                llmproxy.AuthBearer,
			UpstreamURL:             upstream.URL,
			AllowPrivateDestination: true,
		}},
		Credentials: []llmproxy.RouteCredential{{
			Route: llmproxy.Route{
				ID:                      "/openai",
				Provider:                llmproxy.ProviderOpenAI,
				AuthKind:                llmproxy.AuthBearer,
				UpstreamURL:             upstream.URL,
				AllowPrivateDestination: true,
			},
			Credential: llmproxy.Credential{Value: "upstream-secret"},
		}},
	}
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 0, Binding: binding}); err != nil {
		t.Fatalf("install binding: %v", err)
	}
	return proxy, env[EnvToken], owner
}

func TestLLMProxyProcessNonce(t *testing.T) {
	var upstreamHits atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})

	for name, headers := range map[string]map[string]string{
		"missing": {},
		"wrong":   {"Authorization": "Bearer wrong"},
		"ambiguous": {
			"Authorization": "Bearer " + nonce,
			"X-Api-Key":     nonce,
		},
	} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/v1/models", nil)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range headers {
				req.Header.Set(key, value)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", resp.StatusCode)
			}
			body, _ := io.ReadAll(resp.Body)
			if string(body) != llmproxy.AuthRequiredBody {
				t.Fatalf("body = %q", body)
			}
		})
	}
	if got := upstreamHits.Load(); got != 0 {
		t.Fatalf("upstream hits = %d, want 0", got)
	}

	// A second process generation fences the previous nonce.
	if _, err := proxy.BeginProcess(); err != nil {
		t.Fatalf("begin replacement process: %v", err)
	}
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request after replacement: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stale nonce status = %d, want 401", resp.StatusCode)
	}
}

func TestLLMProxyHeaderContainment(t *testing.T) {
	var seen http.Header
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})

	req, _ := http.NewRequest(http.MethodPost, proxy.Endpoint()+"/openai/v1/chat/completions?api-version=1", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+nonce)
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	req.Header.Set("Forwarded", "for=203.0.113.9")
	req.Header.Set("X-Real-Ip", "203.0.113.9")
	req.Header.Set("Via", "1.1 proxy")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
	if got := seen.Get("Authorization"); got != "Bearer upstream-secret" {
		t.Fatalf("upstream authorization = %q", got)
	}
	if strings.Contains(seen.Get("Authorization"), nonce) {
		t.Fatalf("local nonce leaked upstream")
	}
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "Via"} {
		if got := seen.Get(header); got != "" {
			t.Fatalf("%s leaked upstream: %q", header, got)
		}
	}
}

func TestLLMProxyRouteContainment(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})

	for _, path := range []string{
		"/unknown/v1/models",
		"/openai/../anthropic/v1/messages",
		"/openai/%2e%2e/secret",
	} {
		t.Run(path, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+path, nil)
			req.Header.Set("Authorization", "Bearer "+nonce)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", resp.StatusCode)
			}
		})
	}
}

func TestLLMProxyRAMBinding(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, _, owner := testProxy(t, upstream, Limits{})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})

	status := proxy.Probe(owner)
	if !status.Installed || status.Generation != 7 || len(status.Routes) != 1 {
		t.Fatalf("probe = %+v", status)
	}
	if strings.Contains(fmt.Sprint(status), "upstream-secret") || strings.Contains(fmt.Sprint(status), upstream.URL) {
		t.Fatal("status leaked credential material or an upstream URL")
	}
	binding := llmproxy.Binding{
		Mode:       llmproxy.ModeA1Static,
		Owner:      owner,
		Generation: 8,
		Routes: []llmproxy.Route{{
			ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer, UpstreamURL: upstream.URL,
		}},
		Credentials: []llmproxy.RouteCredential{{
			Route: llmproxy.Route{
				ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer, UpstreamURL: upstream.URL,
			},
			Credential: llmproxy.Credential{Value: "next"},
		}},
	}
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 1, Binding: binding}); err == nil {
		t.Fatal("stale expected generation was accepted")
	}
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 7, Binding: binding}); err != nil {
		t.Fatalf("install next generation: %v", err)
	}
	if got := proxy.Probe(owner).Generation; got != 8 {
		t.Fatalf("generation = %d, want 8", got)
	}
}

func TestLLMProxyUnixSocketPermissions(t *testing.T) {
	proxy := New(Config{UnixSocketRoot: t.TempDir()})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	if _, err := proxy.BeginProcess(); err != nil {
		t.Fatalf("begin process: %v", err)
	}
	path := proxy.UnixSocketPath()
	if path == "" {
		if runtime.GOOS == "windows" {
			t.Skip("unix sockets are not supported on this platform")
		}
		t.Fatal("unix socket was required but not created")
	}
	if len(path) >= 100 {
		t.Fatalf("unix socket path length = %d, want < 100", len(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %o, want 600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat socket dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("socket dir mode = %o, want 700", dirInfo.Mode().Perm())
	}
}

func TestLLMProxyUnixSocketFallback(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	proxy := New(Config{UnixSocketRoot: blocked})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	if _, err := proxy.BeginProcess(); err != nil {
		t.Fatalf("begin process: %v", err)
	}
	if path := proxy.UnixSocketPath(); path == "" {
		if runtime.GOOS == "windows" {
			t.Skip("unix sockets are not supported on this platform")
		}
		t.Fatal("fallback unix socket was not created")
	}
	info, err := os.Stat(proxy.UnixSocketPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("fallback socket = %v err=%v", info, err)
	}
}
