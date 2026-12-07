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
)

func TestAdapterResolveCodexReturnsAccessAndAccount(t *testing.T) {
	home := t.TempDir()
	writeCodexLogin(t, home, defaultCodexAuth())

	credential, err := New(home).ResolveCodex(t.Context())
	if err != nil {
		t.Fatalf("ResolveCodex: %v", err)
	}
	if credential.AccessToken != codexAccessSentinel || credential.AccountID != "acct-123" {
		t.Fatalf("credential = %+v", credential)
	}
	assertNoRefreshSentinels(t, "credential", fmt.Sprintf("%+v", credential))
}

func TestAdapterRefreshCodexWritesBackRotatedTokens(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, defaultCodexAuth())
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request codexRefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode refresh request: %v", err)
		}
		if request.ClientID != codexOAuthClientID || request.GrantType != "refresh_token" ||
			request.RefreshToken != codexRefreshSentinel {
			t.Errorf("refresh request = %+v", request)
		}
		_, _ = w.Write([]byte(`{"id_token": "new-id", "access_token": "codex-new-access", "refresh_token": "codex-new-refresh"}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL)
	logs := captureAdapterLogs(adapter)
	credential, err := adapter.RefreshCodex(t.Context(), codexAccessSentinel)
	if err != nil {
		t.Fatalf("RefreshCodex: %v", err)
	}
	if credential.AccessToken != "codex-new-access" || credential.AccountID != "acct-123" {
		t.Fatalf("credential = %+v", credential)
	}
	assertNoRefreshSentinels(t, "credential", fmt.Sprintf("%+v", credential))
	assertNoSentinels(t, "logs", logs.String())
	if logs.String() != "" {
		t.Fatalf("refresh logged an error: %s", logs.String())
	}

	root := readJSONFile(t, path)
	if _, ok := root["OPENAI_API_KEY"]; !ok {
		t.Fatalf("OPENAI_API_KEY dropped on writeback: %+v", root)
	}
	tokens := root["tokens"].(map[string]any)
	if tokens["access_token"] != "codex-new-access" || tokens["refresh_token"] != "codex-new-refresh" ||
		tokens["id_token"] != "new-id" || tokens["account_id"] != "acct-123" {
		t.Fatalf("tokens not written back: %+v", tokens)
	}
	if lastRefresh, _ := root["last_refresh"].(string); lastRefresh == "2026-07-01T00:00:00Z" {
		t.Fatalf("last_refresh not updated: %v", root["last_refresh"])
	}
}

func TestAdapterRefreshCodexPreservesNewerLogin(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, defaultCodexAuth())
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeCodexLogin(t, home, map[string]any{
			"OPENAI_API_KEY": nil,
			"tokens": map[string]any{
				"id_token":      "newer-id",
				"access_token":  "codex-newer-access",
				"refresh_token": "codex-newer-refresh",
				"account_id":    "acct-999",
			},
		})
		_, _ = w.Write([]byte(`{"id_token": "rotated-id", "access_token": "codex-rotated-access", "refresh_token": "codex-rotated-refresh"}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL)
	credential, err := adapter.RefreshCodex(t.Context(), codexAccessSentinel)
	if err != nil {
		t.Fatalf("RefreshCodex: %v", err)
	}
	if credential.AccessToken != "codex-newer-access" || credential.AccountID != "acct-999" {
		t.Fatalf("newer host login not preserved: %+v", credential)
	}
	tokens := readJSONFile(t, path)["tokens"].(map[string]any)
	if tokens["access_token"] != "codex-newer-access" || tokens["refresh_token"] != "codex-newer-refresh" {
		t.Fatalf("newer host login overwritten: %+v", tokens)
	}
}

// A host CLI login that already replaced the rejected token is returned
// without consuming its refresh grant.
func TestAdapterRefreshCodexUsesReplacingLoginWithoutExchange(t *testing.T) {
	home := t.TempDir()
	writeCodexLogin(t, home, map[string]any{
		"tokens": map[string]any{
			"access_token":  "codex-newer-access",
			"refresh_token": "codex-newer-refresh",
			"account_id":    "acct-999",
		},
	})
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("replaced login was refreshed")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer refreshSrv.Close()

	credential, err := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL).
		RefreshCodex(t.Context(), "rejected-access")
	if err != nil {
		t.Fatalf("RefreshCodex: %v", err)
	}
	if credential.AccessToken != "codex-newer-access" || credential.AccountID != "acct-999" {
		t.Fatalf("credential = %+v", credential)
	}
}

func TestAdapterRefreshCodexRejectsEmptyAccessToken(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, defaultCodexAuth())
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id_token": "new-id", "access_token": "", "refresh_token": "new-refresh"}`))
	}))
	defer refreshSrv.Close()

	_, err := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL).
		RefreshCodex(t.Context(), codexAccessSentinel)
	if err == nil {
		t.Fatal("RefreshCodex accepted an empty access token")
	}
	tokens := readJSONFile(t, path)["tokens"].(map[string]any)
	if tokens["access_token"] != codexAccessSentinel || tokens["refresh_token"] != codexRefreshSentinel {
		t.Fatalf("credentials were modified: %+v", tokens)
	}
}

func TestAdapterRefreshCodexWithoutGrant(t *testing.T) {
	home := t.TempDir()
	writeCodexLogin(t, home, map[string]any{
		"tokens": map[string]any{"access_token": codexAccessSentinel},
	})

	_, err := New(home).RefreshCodex(t.Context(), codexAccessSentinel)
	if !errors.Is(err, ErrNoRefreshGrant) {
		t.Fatalf("RefreshCodex error = %v, want ErrNoRefreshGrant", err)
	}
	assertNoSentinels(t, "error", err.Error())
}

func TestAdapterHasCodexSubscription(t *testing.T) {
	missing := New(t.TempDir())
	if missing.HasCodexSubscription() {
		t.Fatal("expected false for a missing auth file")
	}

	apiKeyOnlyHome := t.TempDir()
	writeCodexLogin(t, apiKeyOnlyHome, map[string]any{"OPENAI_API_KEY": "sk-test"})
	if New(apiKeyOnlyHome).HasCodexSubscription() {
		t.Fatal("expected false for an API-key-only auth.json")
	}

	withLogin := t.TempDir()
	writeCodexLogin(t, withLogin, defaultCodexAuth())
	if !New(withLogin).HasCodexSubscription() {
		t.Fatal("expected true with OAuth tokens")
	}
}

func TestAdapterCodexRefreshCommitFailureIsVisible(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, defaultCodexAuth())
	var refreshes atomic.Int32
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Errorf("corrupt login: %v", err)
		}
		_, _ = w.Write([]byte(`{"id_token": "new-id", "access_token": "codex-new-access", "refresh_token": "codex-new-refresh"}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL)
	logs := captureAdapterLogs(adapter)
	_, err := adapter.RefreshCodex(t.Context(), codexAccessSentinel)
	if err == nil {
		t.Fatal("RefreshCodex reported success after the rotated login could not be persisted")
	}
	assertNoSentinels(t, "error", err.Error())
	assertNoSentinels(t, "logs", logs.String())

	writeCodexLogin(t, home, defaultCodexAuth())
	credential, err := adapter.ResolveCodex(t.Context())
	if err != nil || credential.AccessToken != "codex-new-access" {
		t.Fatalf("retried commit = %+v, %v", credential, err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("refresh exchanges = %d, want the retained pair committed without another exchange", got)
	}
	if tokens := readJSONFile(t, path)["tokens"].(map[string]any); tokens["access_token"] != "codex-new-access" {
		t.Fatalf("retained pair not written back: %+v", tokens)
	}
}

func TestAdapterCodexReexchangesRejectedRetainedPair(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, defaultCodexAuth())
	var calls atomic.Int32
	var secondRefreshToken string
	refreshSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request codexRefreshRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		if calls.Add(1) == 1 {
			if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
				t.Errorf("corrupt login: %v", err)
			}
			_, _ = w.Write([]byte(`{"id_token": "new-id", "access_token": "codex-new-access", "refresh_token": "codex-new-refresh"}`))
			return
		}
		secondRefreshToken = request.RefreshToken
		_, _ = w.Write([]byte(`{"id_token": "second-id", "access_token": "codex-second-access", "refresh_token": "codex-second-refresh"}`))
	}))
	defer refreshSrv.Close()

	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", refreshSrv.URL)
	if _, err := adapter.RefreshCodex(t.Context(), codexAccessSentinel); err == nil {
		t.Fatal("initial commit failure was hidden")
	}
	writeCodexLogin(t, home, defaultCodexAuth())
	credential, err := adapter.RefreshCodex(t.Context(), "codex-new-access")
	if err != nil || credential.AccessToken != "codex-second-access" {
		t.Fatalf("reexchanged pair = %+v, %v", credential, err)
	}
	if secondRefreshToken != "codex-new-refresh" {
		t.Fatalf("reexchange used refresh token %q, want the retained successor", secondRefreshToken)
	}
	if calls.Load() != 2 {
		t.Fatalf("refresh exchanges = %d, want two", calls.Load())
	}
}

func TestAdapterCodexDiscardsRejectedPairWhenHostLoginChanged(t *testing.T) {
	home := t.TempDir()
	path := writeCodexLogin(t, home, map[string]any{
		"OPENAI_API_KEY": nil,
		"last_refresh":   "2026-07-01T00:00:00Z",
		"tokens": map[string]any{
			"id_token": "newer-id", "access_token": "codex-newer-access",
			"refresh_token": "codex-newer-refresh", "account_id": "acct-123",
		},
	})
	adapter := NewWithRefreshEndpoints(home, "http://127.0.0.1:1", "http://127.0.0.1:1")
	adapter.rememberPendingCodex(path, &codexAuthTokens{
		AccessToken: codexAccessSentinel, RefreshToken: codexRefreshSentinel,
	}, &codexAuthTokens{
		AccessToken: "codex-retained-access", RefreshToken: "codex-retained-refresh",
	})

	credential, err := adapter.RefreshCodex(t.Context(), "codex-retained-access")
	if err != nil || credential.AccessToken != "codex-newer-access" {
		t.Fatalf("newer host login = %+v, %v", credential, err)
	}
	adapter.pendingMu.Lock()
	_, retained := adapter.pendingCodex[path]
	adapter.pendingMu.Unlock()
	if retained {
		t.Fatal("rejected retained pair blocked the newer host login")
	}
}
