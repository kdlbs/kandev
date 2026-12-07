package hostusage

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestAdapterResolveClaudeReturnsAccessAndPlan(t *testing.T) {
	home := t.TempDir()
	writeClaudeLogin(t, home, defaultClaudeOAuth(claudeFutureExpiry()))

	credential, err := New(home).ResolveClaude(t.Context())
	if err != nil {
		t.Fatalf("ResolveClaude: %v", err)
	}
	if credential.AccessToken != claudeAccessSentinel || credential.Plan != "max" {
		t.Fatalf("credential = %+v", credential)
	}
	assertNoRefreshSentinels(t, "credential", fmt.Sprintf("%+v", credential))
}

func TestAdapterRefreshesExpiredClaudeLogin(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request claudeRefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode refresh request: %v", err)
		}
		if request.GrantType != "refresh_token" || request.RefreshToken != claudeRefreshSentinel {
			t.Errorf("refresh request = %+v", request)
		}
		_, _ = w.Write([]byte(`{"access_token": "claude-new-access", "refresh_token": "claude-new-refresh", "expires_in": 3600}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1")
	logs := captureAdapterLogs(adapter)
	credential, err := adapter.ResolveClaude(t.Context())
	if err != nil {
		t.Fatalf("ResolveClaude: %v", err)
	}
	if credential.AccessToken != "claude-new-access" || credential.Plan != "max" {
		t.Fatalf("credential = %+v", credential)
	}
	assertNoRefreshSentinels(t, "credential", fmt.Sprintf("%+v", credential))
	assertNoSentinels(t, "logs", logs.String())
	if logs.String() != "" {
		t.Fatalf("refresh logged an error: %s", logs.String())
	}

	oauth := readJSONFile(t, path)["claudeAiOauth"].(map[string]any)
	if oauth["accessToken"] != "claude-new-access" || oauth["refreshToken"] != "claude-new-refresh" {
		t.Fatalf("refreshed tokens not written back: %+v", oauth)
	}
	if oauth["subscriptionType"] != "max" || oauth["rateLimitTier"] != "default_claude_max_20x" {
		t.Fatalf("unknown fields dropped on writeback: %+v", oauth)
	}
	if _, ok := oauth["scopes"]; !ok {
		t.Fatalf("scopes dropped on writeback: %+v", oauth)
	}
	if expiresAt, _ := oauth["expiresAt"].(float64); int64(expiresAt) <= time.Now().UnixMilli() {
		t.Fatalf("expiresAt not advanced: %v", oauth["expiresAt"])
	}
}

func TestAdapterPreservesNewerClaudeLoginDuringRefresh(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeClaudeLogin(t, home, map[string]any{
			"accessToken":      "claude-newer-access",
			"refreshToken":     "claude-newer-refresh",
			"expiresAt":        claudeFutureExpiry(),
			"subscriptionType": "pro",
		})
		_, _ = w.Write([]byte(`{"access_token": "claude-rotated-access", "refresh_token": "claude-rotated-refresh", "expires_in": 3600}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1")
	credential, err := adapter.ResolveClaude(t.Context())
	if err != nil {
		t.Fatalf("ResolveClaude: %v", err)
	}
	if credential.AccessToken != "claude-newer-access" || credential.Plan != "pro" {
		t.Fatalf("newer host login not preserved: %+v", credential)
	}
	oauth := readJSONFile(t, path)["claudeAiOauth"].(map[string]any)
	if oauth["accessToken"] != "claude-newer-access" || oauth["refreshToken"] != "claude-newer-refresh" {
		t.Fatalf("newer host login overwritten: %+v", oauth)
	}
}

func TestAdapterClaudeRefreshFailureIsSafe(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, "provider detail %s %s", claudeAccessSentinel, claudeRefreshSentinel)
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1")
	logs := captureAdapterLogs(adapter)
	_, err := adapter.ResolveClaude(t.Context())
	if err == nil {
		t.Fatal("ResolveClaude succeeded despite a refused refresh")
	}
	assertNoSentinels(t, "error", err.Error())
	assertNoSentinels(t, "logs", logs.String())
	if body := readJSONFile(t, path)["claudeAiOauth"].(map[string]any); body["accessToken"] != claudeAccessSentinel {
		t.Fatalf("failed refresh modified the login: %+v", body)
	}
}

func TestAdapterClaudeExpiredWithoutRefreshGrant(t *testing.T) {
	home := t.TempDir()
	oauth := defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli())
	oauth["refreshToken"] = ""
	writeClaudeLogin(t, home, oauth)

	_, err := New(home).ResolveClaude(t.Context())
	if !errors.Is(err, ErrNoRefreshGrant) {
		t.Fatalf("ResolveClaude error = %v, want ErrNoRefreshGrant", err)
	}
	assertNoSentinels(t, "error", err.Error())
}

func TestAdapterHasClaudeSubscription(t *testing.T) {
	missing := New(t.TempDir())
	if missing.HasClaudeSubscription() {
		t.Fatal("expected false for a missing login file")
	}

	apiKeyOnlyHome := t.TempDir()
	writeClaudeLogin(t, apiKeyOnlyHome, map[string]any{})
	if New(apiKeyOnlyHome).HasClaudeSubscription() {
		t.Fatal("expected false without claudeAiOauth")
	}

	withLogin := t.TempDir()
	writeClaudeLogin(t, withLogin, defaultClaudeOAuth(claudeFutureExpiry()))
	if !New(withLogin).HasClaudeSubscription() {
		t.Fatal("expected true with OAuth credentials")
	}
}

func TestAdapterClaudeRefreshCommitFailureIsVisible(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	var refreshes atomic.Int32
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Errorf("corrupt login: %v", err)
		}
		_, _ = w.Write([]byte(`{"access_token": "claude-new-access", "refresh_token": "claude-new-refresh", "expires_in": 3600}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1")
	logs := captureAdapterLogs(adapter)
	_, err := adapter.ResolveClaude(t.Context())
	if err == nil {
		t.Fatal("ResolveClaude reported success after the rotated login could not be persisted")
	}
	assertNoSentinels(t, "error", err.Error())
	assertNoSentinels(t, "logs", logs.String())

	writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	credential, err := adapter.ResolveClaude(t.Context())
	if err != nil || credential.AccessToken != "claude-new-access" {
		t.Fatalf("retried commit = %+v, %v", credential, err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("refresh exchanges = %d, want the retained pair committed without another exchange", got)
	}
	if oauth := readJSONFile(t, path)["claudeAiOauth"].(map[string]any); oauth["accessToken"] != "claude-new-access" {
		t.Fatalf("retained pair not written back: %+v", oauth)
	}
}

func TestAdapterClaudeReexchangesExpiredRetainedPair(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	var calls atomic.Int32
	var secondRefreshToken string
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request claudeRefreshRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		if calls.Add(1) == 1 {
			if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
				t.Errorf("corrupt login: %v", err)
			}
			_, _ = w.Write([]byte(`{"access_token": "claude-expired-access", "refresh_token": "claude-expired-refresh", "expires_in": -1}`))
			return
		}
		secondRefreshToken = request.RefreshToken
		_, _ = w.Write([]byte(`{"access_token": "claude-second-access", "refresh_token": "claude-second-refresh", "expires_in": 3600}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, refreshSrv.URL, "http://127.0.0.1:1")
	if _, err := adapter.ResolveClaude(t.Context()); err == nil {
		t.Fatal("initial commit failure was hidden")
	}
	writeClaudeLogin(t, home, defaultClaudeOAuth(time.Now().Add(-time.Hour).UnixMilli()))
	credential, err := adapter.ResolveClaude(t.Context())
	if err != nil || credential.AccessToken != "claude-second-access" {
		t.Fatalf("reexchanged pair = %+v, %v", credential, err)
	}
	if secondRefreshToken != "claude-expired-refresh" {
		t.Fatalf("reexchange used refresh token %q, want the retained successor", secondRefreshToken)
	}
	if calls.Load() != 2 {
		t.Fatalf("refresh exchanges = %d, want two", calls.Load())
	}
}

func TestAdapterClaudeDiscardsExpiredPairWhenHostLoginChanged(t *testing.T) {
	home := t.TempDir()
	path := writeClaudeLogin(t, home, map[string]any{
		"accessToken": "claude-newer-access", "refreshToken": "claude-newer-refresh",
		"expiresAt": claudeFutureExpiry(), "subscriptionType": "pro",
	})
	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", "http://127.0.0.1:1")
	adapter.rememberPendingClaude(path, &claudeOAuthToken{
		AccessToken: "claude-old-access", RefreshToken: "claude-old-refresh",
	}, &claudeOAuthToken{
		AccessToken: "claude-retained-access", RefreshToken: "claude-retained-refresh",
		ExpiresAt: time.Now().Add(-time.Minute).UnixMilli(),
	})

	credential, err := adapter.ResolveClaude(t.Context())
	if err != nil || credential.AccessToken != "claude-newer-access" {
		t.Fatalf("newer host login = %+v, %v", credential, err)
	}
	adapter.pendingMu.Lock()
	_, retained := adapter.pendingClaude[path]
	adapter.pendingMu.Unlock()
	if retained {
		t.Fatal("expired retained pair blocked the newer host login")
	}
}
