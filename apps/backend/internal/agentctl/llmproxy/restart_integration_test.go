package llmproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestLLMProxyOfflineRestart(t *testing.T) {
	var mu sync.Mutex
	seenAuth := make([]string, 0, 2)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()

	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	proxy := New(Config{
		TLSConfig: &tls.Config{InsecureSkipVerify: true},
		Now:       func() time.Time { return clock },
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatal(err)
	}
	nonce := env[EnvToken]
	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1}

	install := func(generation uint64, secret string, expiresAt *time.Time) {
		t.Helper()
		route := llmproxy.Route{
			ID:                      "/openai",
			Provider:                llmproxy.ProviderOpenAI,
			AuthKind:                llmproxy.AuthBearer,
			UpstreamURL:             upstream.URL,
			AllowPrivateDestination: true,
		}
		_, err := proxy.Install(llmproxy.InstallRequest{
			ExpectedGeneration: generation - 1,
			Binding: llmproxy.Binding{
				Mode:       llmproxy.ModeA1Static,
				Owner:      owner,
				Generation: generation,
				Routes:     []llmproxy.Route{route},
				Credentials: []llmproxy.RouteCredential{{
					Route:      route,
					Credential: llmproxy.Credential{Value: secret, ExpiresAt: expiresAt},
				}},
			},
		})
		if err != nil {
			t.Fatalf("install generation %d: %v", generation, err)
		}
	}
	request := func() int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/v1/models", nil)
		req.Header.Set("Authorization", "Bearer "+nonce)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	install(1, "first-key", nil)
	if status := request(); status != http.StatusOK {
		t.Fatalf("initial status = %d", status)
	}
	// The backend is unreachable here: no control call is needed for a direct
	// request, and Hop 1 keeps returning the same nonce.
	if status := request(); status != http.StatusOK {
		t.Fatalf("offline status = %d", status)
	}
	// Reconnect rotates the RAM credential without replacing the process.
	install(2, "second-key", nil)
	if status := request(); status != http.StatusOK {
		t.Fatalf("rotated status = %d", status)
	}
	mu.Lock()
	gotAuth := append([]string(nil), seenAuth...)
	mu.Unlock()
	if len(gotAuth) != 3 || !strings.Contains(gotAuth[0], "first-key") ||
		!strings.Contains(gotAuth[1], "first-key") || !strings.Contains(gotAuth[2], "second-key") {
		t.Fatalf("upstream auth sequence = %v", gotAuth)
	}

	// Real token expiry clears the snapshot and produces bounded 401.
	expiry := clock.Add(time.Minute)
	install(3, "short-lived", &expiry)
	clock = clock.Add(2 * time.Minute)
	if status := request(); status != http.StatusUnauthorized {
		t.Fatalf("expired status = %d, want 401", status)
	}
	// Revocation cannot be undone by a delayed replay of the revoked revision.
	if _, err := proxy.Revoke(llmproxy.RevokeRequest{Owner: owner, Generation: 4}); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := proxy.Install(llmproxy.InstallRequest{
		ExpectedGeneration: 0,
		Binding: llmproxy.Binding{
			Mode:       llmproxy.ModeA1Static,
			Owner:      owner,
			Generation: 3,
			Routes: []llmproxy.Route{{
				ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer, UpstreamURL: upstream.URL,
			}},
			Credentials: []llmproxy.RouteCredential{{
				Route: llmproxy.Route{
					ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer, UpstreamURL: upstream.URL,
				},
				Credential: llmproxy.Credential{Value: "replayed"},
			}},
		},
	}); !errors.Is(err, ErrBindingConflict) {
		t.Fatalf("revoked revision reinstall error = %v, want binding conflict", err)
	}
	if status := request(); status != http.StatusUnauthorized {
		t.Fatalf("revoked status = %d, want 401", status)
	}
}
