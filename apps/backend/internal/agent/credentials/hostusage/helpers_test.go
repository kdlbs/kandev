package hostusage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	claudeAccessSentinel  = "sentinel-claude-access"
	claudeRefreshSentinel = "sentinel-claude-refresh"
	codexAccessSentinel   = "sentinel-codex-access"
	codexRefreshSentinel  = "sentinel-codex-refresh"
)

func claudeFutureExpiry() int64 {
	return time.Now().Add(time.Hour).UnixMilli()
}

func writeClaudeLogin(t *testing.T, home string, oauth map[string]any) string {
	t.Helper()
	path := filepath.Join(home, claudeDirName, claudeFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, path, map[string]any{"claudeAiOauth": oauth})
	return path
}

func defaultClaudeOAuth(expiresAt int64) map[string]any {
	return map[string]any{
		"accessToken":      claudeAccessSentinel,
		"refreshToken":     claudeRefreshSentinel,
		"expiresAt":        expiresAt,
		"subscriptionType": "max",
		"scopes":           []string{"user:inference", "user:profile"},
		"rateLimitTier":    "default_claude_max_20x",
	}
}

func writeCodexLogin(t *testing.T, home string, root map[string]any) string {
	t.Helper()
	path := filepath.Join(home, codexDirName, codexFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, path, root)
	return path
}

func defaultCodexAuth() map[string]any {
	return map[string]any{
		"OPENAI_API_KEY": nil,
		"last_refresh":   "2026-07-01T00:00:00Z",
		"tokens": map[string]any{
			"id_token":      "id-token",
			"access_token":  codexAccessSentinel,
			"refresh_token": codexRefreshSentinel,
			"account_id":    "acct-123",
		},
	}
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readJSONFile(t *testing.T, path string) map[string]any {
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

func captureAdapterLogs(adapter *Adapter) *strings.Builder {
	logs := &strings.Builder{}
	adapter.logf = func(format string, args ...any) {
		_, _ = fmt.Fprintf(logs, format, args...)
	}
	return logs
}

func assertNoSentinels(t *testing.T, label, value string) {
	t.Helper()
	for _, sentinel := range []string{
		claudeAccessSentinel, claudeRefreshSentinel, codexAccessSentinel, codexRefreshSentinel,
	} {
		if strings.Contains(value, sentinel) {
			t.Fatalf("%s leaked credential sentinel %q: %s", label, sentinel, value)
		}
	}
}

func assertNoRefreshSentinels(t *testing.T, label, value string) {
	t.Helper()
	for _, sentinel := range []string{claudeRefreshSentinel, codexRefreshSentinel} {
		if strings.Contains(value, sentinel) {
			t.Fatalf("%s leaked a refresh grant sentinel %q: %s", label, sentinel, value)
		}
	}
}
