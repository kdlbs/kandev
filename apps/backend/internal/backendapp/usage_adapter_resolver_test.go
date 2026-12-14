package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
	agentregistry "github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	agentusage "github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
)

const (
	claudeResolverAccessSentinel  = "subscription-claude-access-sentinel"
	claudeResolverRefreshSentinel = "subscription-claude-refresh-sentinel"
	codexResolverAccessSentinel   = "subscription-codex-access-sentinel"
	codexResolverRefreshSentinel  = "subscription-codex-refresh-sentinel"
)

const claudeResolverUsageBody = `{
	"five_hour": {"utilization": 61.5, "resets_at": "2026-07-14T22:09:59+00:00"},
	"seven_day": {"utilization": 12.5, "resets_at": "2026-07-15T00:59:59+00:00"}
}`

const codexResolverUsageBody = `{
	"plan_type": "plus",
	"rate_limit": {
		"primary_window": {"used_percent": 42.5, "limit_window_seconds": 18000, "reset_at": 1786644793},
		"secondary_window": {"used_percent": 7, "limit_window_seconds": 604800, "reset_at": 1786944793}
	}
}`

type resolverUsageSettings struct {
	settingsstore.Repository
	profile *settingsmodels.AgentProfile
}

func (s *resolverUsageSettings) GetAgentProfile(
	context.Context,
	string,
) (*settingsmodels.AgentProfile, error) {
	return s.profile, nil
}

func withResolverUsageHost(host usageHostCredentials) usageAdapterOption {
	return func(adapter *usageProviderAdapter) {
		adapter.hostUsage = host
	}
}

func withResolverUsageEndpoints(claudeURL, codexURL string) usageAdapterOption {
	return func(adapter *usageProviderAdapter) {
		adapter.claudeUsageURL = claudeURL
		adapter.codexUsageURL = codexURL
	}
}

// resolverSubscriptionAgent keeps the production agent identity while pinning
// the billing gate to subscription, so the fixture does not depend on the test
// process home directory.
type resolverSubscriptionAgent struct {
	agents.Agent
}

func (resolverSubscriptionAgent) BillingType() agentusage.BillingType {
	return agentusage.BillingTypeSubscription
}

func newResolverUsageAdapter(
	t *testing.T,
	profile *settingsmodels.AgentProfile,
	host usageHostCredentials,
	claudeURL, codexURL string,
) *usageProviderAdapter {
	t.Helper()
	registry := agentregistry.NewRegistry(newTestLogger())
	for _, agent := range []agents.Agent{
		resolverSubscriptionAgent{agents.NewClaudeACP()},
		resolverSubscriptionAgent{agents.NewCodexACP()},
	} {
		if err := registry.Register(agent); err != nil {
			t.Fatalf("Register(%s): %v", agent.ID(), err)
		}
	}
	return newUsageProviderAdapter(
		&resolverUsageSettings{profile: profile},
		registry,
		withResolverUsageHost(host),
		withResolverUsageEndpoints(claudeURL, codexURL),
	)
}

func writeResolverClaudeLogin(t *testing.T, home, access, refresh, plan string, expiresAt int64) string {
	t.Helper()
	path := filepath.Join(home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	root := map[string]any{"claudeAiOauth": map[string]any{
		"accessToken":      access,
		"refreshToken":     refresh,
		"expiresAt":        expiresAt,
		"subscriptionType": plan,
		"rateLimitTier":    "default_claude_max_20x",
	}}
	data, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeResolverCodexLogin(t *testing.T, home, access, refresh string) string {
	t.Helper()
	path := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	root := map[string]any{
		"OPENAI_API_KEY": nil,
		"last_refresh":   "2026-07-01T00:00:00Z",
		"tokens": map[string]any{
			"id_token":      "id-token",
			"access_token":  access,
			"refresh_token": refresh,
			"account_id":    "acct-123",
		},
	}
	data, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readResolverLogin(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertResolverNoSentinels(t *testing.T, label, value string) {
	t.Helper()
	for _, sentinel := range []string{
		claudeResolverAccessSentinel, claudeResolverRefreshSentinel,
		codexResolverAccessSentinel, codexResolverRefreshSentinel,
	} {
		if strings.Contains(value, sentinel) {
			t.Fatalf("%s leaked credential sentinel %q: %s", label, sentinel, value)
		}
	}
}

// TestSubscriptionUsageUsesBackendCredentialResolver pins the provider
// boundary: quota clients receive only the host adapter's access value, the
// cache keeps the credential-path identity, host logins rotate safely, and
// TeamClaude never touches the resolver.
func TestSubscriptionUsageUsesBackendCredentialResolver(t *testing.T) {
	t.Run("claude reads the host login through the resolver", func(t *testing.T) {
		home := t.TempDir()
		path := writeResolverClaudeLogin(t, home, claudeResolverAccessSentinel, claudeResolverRefreshSentinel, "max", time.Now().Add(time.Hour).UnixMilli())
		// A distinct fixture for another credential source must never be read by
		// the backend quota probe.
		sandboxHome := t.TempDir()
		writeResolverClaudeLogin(t, sandboxHome, "sandbox-only-access", "sandbox-only-refresh", "max", time.Now().Add(time.Hour).UnixMilli())

		var calls atomic.Int32
		var sawSandbox atomic.Bool
		usageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			authorization := r.Header.Get("Authorization")
			if authorization == "Bearer sandbox-only-access" {
				sawSandbox.Store(true)
			}
			if authorization != "Bearer "+claudeResolverAccessSentinel {
				t.Errorf("Authorization = %q", authorization)
			}
			_, _ = w.Write([]byte(claudeResolverUsageBody))
		}))
		defer usageSrv.Close()

		const profileID = "claude-resolver-profile"
		adapter := newResolverUsageAdapter(t,
			&settingsmodels.AgentProfile{ID: profileID, AgentID: claudeACPAgentID},
			hostusage.New(home), usageSrv.URL, "http://127.0.0.1:1")

		usage, err := adapter.GetUsage(t.Context(), profileID)
		if err != nil {
			t.Fatalf("GetUsage: %v", err)
		}
		if usage == nil || usage.Provider != "anthropic" || usage.Plan != "max" {
			t.Fatalf("usage = %+v", usage)
		}
		if len(usage.Windows) != 2 || usage.Windows[0].UtilizationPct != 61.5 {
			t.Fatalf("windows = %+v", usage.Windows)
		}
		payload, err := json.Marshal(usage)
		if err != nil {
			t.Fatal(err)
		}
		assertResolverNoSentinels(t, "reading", string(payload))
		assertResolverNoSentinels(t, "formatted reading", fmt.Sprintf("%+v", usage))
		if sawSandbox.Load() {
			t.Fatal("quota probe reached the distinct sandbox credential fixture")
		}

		key := agentusage.CacheKey("anthropic", filepath.Join(home, ".claude", ".credentials.json"))
		assertResolverNoSentinels(t, "cache key", key)

		// A second read for the same profile reuses the five-minute cache entry
		// and the same credential-source identity.
		if _, err := adapter.GetUsage(t.Context(), profileID); err != nil {
			t.Fatalf("cached GetUsage: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("cache identity changed: %d provider calls", calls.Load())
		}
		if root := readResolverLogin(t, path); root["claudeAiOauth"].(map[string]any)["accessToken"] != claudeResolverAccessSentinel {
			t.Fatalf("valid host login rewritten: %+v", root)
		}
	})

	t.Run("codex rotates a rejected host login and writes it back", func(t *testing.T) {
		home := t.TempDir()
		path := writeResolverCodexLogin(t, home, codexResolverAccessSentinel, codexResolverRefreshSentinel)

		var usageCalls atomic.Int32
		usageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if usageCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if got := r.Header.Get("Authorization"); got != "Bearer codex-rotated-access" {
				t.Errorf("Authorization after rotation = %q", got)
			}
			if got := r.Header.Get("chatgpt-account-id"); got != "acct-123" {
				t.Errorf("chatgpt-account-id = %q", got)
			}
			_, _ = w.Write([]byte(codexResolverUsageBody))
		}))
		defer usageSrv.Close()
		refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"id_token": "rotated-id", "access_token": "codex-rotated-access", "refresh_token": "codex-rotated-refresh"}`))
		}))
		defer refreshSrv.Close()

		const profileID = "codex-resolver-profile"
		adapter := newResolverUsageAdapter(t,
			&settingsmodels.AgentProfile{ID: profileID, AgentID: "codex-acp"},
			hostusage.NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL),
			"http://127.0.0.1:1", usageSrv.URL)

		usage, err := adapter.GetUsage(t.Context(), profileID)
		if err != nil {
			t.Fatalf("GetUsage: %v", err)
		}
		if usage == nil || usage.Provider != "openai" || usage.Plan != "plus" {
			t.Fatalf("usage = %+v", usage)
		}
		if usageCalls.Load() != 2 {
			t.Fatalf("401 retry calls = %d, want 2", usageCalls.Load())
		}
		payload, err := json.Marshal(usage)
		if err != nil {
			t.Fatal(err)
		}
		assertResolverNoSentinels(t, "reading", string(payload))
		assertResolverNoSentinels(t, "cache key",
			agentusage.CacheKey("openai", filepath.Join(home, ".codex", "auth.json")))

		tokens := readResolverLogin(t, path)["tokens"].(map[string]any)
		if tokens["access_token"] != "codex-rotated-access" || tokens["refresh_token"] != "codex-rotated-refresh" {
			t.Fatalf("rotated login not written back: %+v", tokens)
		}
		if tokens["account_id"] != "acct-123" {
			t.Fatalf("account metadata dropped: %+v", tokens)
		}
	})

	t.Run("a newer host claude login is preserved", func(t *testing.T) {
		home := t.TempDir()
		path := writeResolverClaudeLogin(t, home, claudeResolverAccessSentinel, claudeResolverRefreshSentinel, "max", time.Now().Add(-time.Hour).UnixMilli())

		refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeResolverClaudeLogin(t, home, "claude-newer-access", "claude-newer-refresh", "pro", time.Now().Add(time.Hour).UnixMilli())
			_, _ = w.Write([]byte(`{"access_token": "claude-rotated-access", "refresh_token": "claude-rotated-refresh", "expires_in": 3600}`))
		}))
		defer refreshSrv.Close()
		usageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != "Bearer claude-newer-access" {
				t.Errorf("Authorization = %q, want the newer host login", got)
			}
			_, _ = w.Write([]byte(claudeResolverUsageBody))
		}))
		defer usageSrv.Close()

		const profileID = "claude-newer-login-profile"
		adapter := newResolverUsageAdapter(t,
			&settingsmodels.AgentProfile{ID: profileID, AgentID: claudeACPAgentID},
			hostusage.NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1"),
			usageSrv.URL, "http://127.0.0.1:1")

		usage, err := adapter.GetUsage(t.Context(), profileID)
		if err != nil {
			t.Fatalf("GetUsage: %v", err)
		}
		if usage == nil || usage.Plan != "pro" {
			t.Fatalf("usage = %+v, want the newer plan", usage)
		}
		oauth := readResolverLogin(t, path)["claudeAiOauth"].(map[string]any)
		if oauth["accessToken"] != "claude-newer-access" || oauth["refreshToken"] != "claude-newer-refresh" {
			t.Fatalf("newer host login overwritten: %+v", oauth)
		}
	})

	t.Run("provider failure bodies and credentials stay out of errors", func(t *testing.T) {
		home := t.TempDir()
		writeResolverClaudeLogin(t, home, claudeResolverAccessSentinel, claudeResolverRefreshSentinel, "max", time.Now().Add(time.Hour).UnixMilli())

		var calls atomic.Int32
		usageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprintf(w, "provider detail %s %s", claudeResolverAccessSentinel, claudeResolverRefreshSentinel)
		}))
		defer usageSrv.Close()

		const profileID = "claude-error-profile"
		adapter := newResolverUsageAdapter(t,
			&settingsmodels.AgentProfile{ID: profileID, AgentID: claudeACPAgentID},
			hostusage.New(home), usageSrv.URL, "http://127.0.0.1:1")

		usage, err := adapter.GetUsage(t.Context(), profileID)
		if err == nil || usage != nil {
			t.Fatalf("GetUsage = %+v, %v; want an error", usage, err)
		}
		assertResolverNoSentinels(t, "error", err.Error())
		if strings.Contains(err.Error(), "provider detail") {
			t.Fatalf("error exposed the provider body: %v", err)
		}
		if _, err := adapter.GetUsage(t.Context(), profileID); err == nil || calls.Load() != 1 {
			t.Fatalf("negative cache did not retain the safe failure: %v calls=%d", err, calls.Load())
		}
	})

	t.Run("teamclaude never invokes the credential resolver", func(t *testing.T) {
		host := &countingResolverHost{}
		statusSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/teamclaude/status" {
				t.Errorf("path = %q", r.URL.Path)
			}
			if got := r.Header.Get("Authorization"); got != "" {
				t.Errorf("TeamClaude status carried Authorization %q", got)
			}
			_, _ = w.Write([]byte(`{"accounts":[{"status":"active","quota":{"unified5h":0.25,"unified7d":0.5}}]}`))
		}))
		defer statusSrv.Close()

		const profileID = "teamclaude-resolver-profile"
		adapter := newResolverUsageAdapter(t,
			&settingsmodels.AgentProfile{
				ID:      profileID,
				AgentID: claudeACPAgentID,
				EnvVars: []settingsmodels.ProfileEnvVar{
					{Key: teamClaudeBaseURLEnv, Value: statusSrv.URL},
					{Key: usageProxyVendorEnv, Value: "teamclaude"},
				},
			},
			host, "http://127.0.0.1:1", "http://127.0.0.1:1")

		usage, err := adapter.GetUsage(t.Context(), profileID)
		if err != nil {
			t.Fatalf("GetUsage: %v", err)
		}
		if usage == nil || usage.Provider != "teamclaude" || usage.Plan != "pool (1 available of 1)" {
			t.Fatalf("usage = %+v", usage)
		}
		if host.totalCalls() != 0 {
			t.Fatalf("TeamClaude invoked the host credential resolver %d times", host.totalCalls())
		}
	})
}

// countingResolverHost fails the test's intent if any access-only resolver
// method is called. TeamClaude has no provider credential to resolve.
type countingResolverHost struct {
	resolveClaude atomic.Int32
	resolveCodex  atomic.Int32
	refreshCodex  atomic.Int32
}

func (h *countingResolverHost) ResolveClaude(context.Context) (hostusage.ClaudeCredential, error) {
	h.resolveClaude.Add(1)
	return hostusage.ClaudeCredential{}, errors.New("credential resolver must not run")
}

func (h *countingResolverHost) ResolveCodex(context.Context) (hostusage.CodexCredential, error) {
	h.resolveCodex.Add(1)
	return hostusage.CodexCredential{}, errors.New("credential resolver must not run")
}

func (h *countingResolverHost) RefreshCodex(
	context.Context, string,
) (hostusage.CodexCredential, error) {
	h.refreshCodex.Add(1)
	return hostusage.CodexCredential{}, errors.New("credential resolver must not run")
}

func (h *countingResolverHost) ClaudeCredentialsPath() string {
	return "/must-not-read/.credentials.json"
}

func (h *countingResolverHost) CodexAuthPath() string { return "/must-not-read/auth.json" }

func (h *countingResolverHost) totalCalls() int32 {
	return h.resolveClaude.Load() + h.resolveCodex.Load() + h.refreshCodex.Load()
}
