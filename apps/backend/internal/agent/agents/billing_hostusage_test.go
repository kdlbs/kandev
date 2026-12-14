package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
)

func writeBillingLogin(t *testing.T, home, relativePath string, value any) string {
	t.Helper()
	path := filepath.Join(home, relativePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestBillingTypeReadsHostSubscriptionLogins pins that detection flows through
// the host-usage adapter and never rotates the login it inspects.
func TestBillingTypeReadsHostSubscriptionLogins(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if got := NewClaudeACP().BillingType(); got != usage.BillingTypeAPIKey {
		t.Fatalf("billing type without a host login = %q", got)
	}

	claudePath := writeBillingLogin(t, home, filepath.Join(".claude", ".credentials.json"), map[string]any{
		"claudeAiOauth": map[string]any{
			"accessToken":      "claude-billing-access",
			"refreshToken":     "claude-billing-refresh",
			"expiresAt":        time.Now().Add(-time.Hour).UnixMilli(),
			"subscriptionType": "max",
		},
	})
	if got := NewClaudeACP().BillingType(); got != usage.BillingTypeSubscription {
		t.Fatalf("expired Claude login billing type = %q", got)
	}
	before, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	var claudeRoot map[string]any
	if err := json.Unmarshal(before, &claudeRoot); err != nil {
		t.Fatal(err)
	}
	if claudeRoot["claudeAiOauth"].(map[string]any)["accessToken"] != "claude-billing-access" {
		t.Fatal("billing detection refreshed the Claude login")
	}

	writeBillingLogin(t, home, filepath.Join(".codex", "auth.json"), map[string]any{
		"tokens": map[string]any{
			"access_token":  "codex-billing-access",
			"refresh_token": "codex-billing-refresh",
		},
	})
	if got := NewCodexACP().BillingType(); got != usage.BillingTypeSubscription {
		t.Fatalf("Codex login billing type = %q", got)
	}
}
