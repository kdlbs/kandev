package usage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestResolveExecutionUsageSourceKeepsUnprovedSelectionsUnknown(t *testing.T) {
	home := t.TempDir()
	codexHome := filepath.Join(home, "codex")
	cases := []struct {
		name   string
		input  ExecutionUsageInput
		reason string
	}{
		{name: "missing execution", input: ExecutionUsageInput{AgentID: executionAgentCodex, ExecutorType: "local", Environment: map[string]string{}}, reason: "execution_unknown"},
		{name: "remote executor", input: ExecutionUsageInput{ExecutionID: "e", AgentID: executionAgentCodex, ExecutorType: "docker", Environment: map[string]string{}}, reason: "unsupported_executor"},
		{name: "codex api key", input: ExecutionUsageInput{ExecutionID: "e", AgentID: executionAgentCodex, ExecutorType: "local", Environment: map[string]string{"OPENAI_API_KEY": "k", "CODEX_HOME": codexHome}}, reason: executionSelectionUnknown},
		{name: "claude api key", input: ExecutionUsageInput{ExecutionID: "e", AgentID: executionAgentClaude, ExecutorType: "local", Environment: map[string]string{"ANTHROPIC_API_KEY": "k"}}, reason: executionSelectionUnknown},
		{name: "claude gateway", input: ExecutionUsageInput{ExecutionID: "e", AgentID: executionAgentClaude, ExecutorType: "local", Environment: map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:9"}}, reason: executionSelectionUnknown},
		{name: "other agent", input: ExecutionUsageInput{ExecutionID: "e", AgentID: "opencode-acp", ExecutorType: "local", Environment: map[string]string{}}, reason: "unsupported_agent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, reason := resolveExecutionUsageSource(tc.input); reason != tc.reason {
				t.Fatalf("reason = %q, want %q", reason, tc.reason)
			}
		})
	}
	source, reason := resolveExecutionUsageSource(ExecutionUsageInput{ExecutionID: "e", AgentID: executionAgentCodex, ExecutorType: "local", Environment: map[string]string{"CODEX_HOME": codexHome}})
	if reason != "" || source.path != filepath.Join(codexHome, "auth.json") {
		t.Fatalf("codex source = %+v reason %q", source, reason)
	}
}

func TestExecutionUsageLimitRequiresAnObservedExhaustedWindow(t *testing.T) {
	now := time.Now()
	reset := now.Add(time.Hour)
	observed := &WindowObservation{UtilizationObserved: true, ResetAtObserved: true}
	sample := func(windows ...UtilizationWindow) *ProviderUsage {
		return &ProviderUsage{Provider: "openai", AccountRef: "acct", FetchedAt: now, Windows: windows}
	}
	if limit := executionUsageLimit(sample(UtilizationWindow{Label: "5h", UtilizationPct: 99, ResetAt: reset, Observation: observed}), "", now); limit != nil {
		t.Fatalf("99%% window must not limit: %+v", limit)
	}
	if limit := executionUsageLimit(sample(UtilizationWindow{Label: "5h", UtilizationPct: 100, ResetAt: reset}), "", now); limit != nil {
		t.Fatalf("a window without provenance must not limit: %+v", limit)
	}
	limit := executionUsageLimit(sample(UtilizationWindow{Label: "5h", UtilizationPct: 100, ResetAt: reset, Observation: observed}), "", now)
	if limit == nil || limit.Window != "5h" || limit.ResetAt == nil || !limit.ResetAt.Equal(reset) {
		t.Fatalf("exhausted window limit = %+v", limit)
	}
	opus := UtilizationWindow{Label: "7d", Model: "Opus", UtilizationPct: 100, ResetAt: reset, Observation: observed}
	if limit := executionUsageLimit(sample(opus), "claude-sonnet-4-5", now); limit != nil {
		t.Fatalf("an Opus-only window must not limit a Sonnet prompt: %+v", limit)
	}
	if limit := executionUsageLimit(sample(opus), "claude-opus-4-1", now); limit == nil {
		t.Fatal("an Opus window must limit an Opus prompt")
	}
}

func TestCodexExecutionUsageReportsMeasuredLimitForTheExecutionAccount(t *testing.T) {
	codexHome := t.TempDir()
	authPath := filepath.Join(codexHome, "auth.json")
	if err := os.WriteFile(authPath, []byte(`{"tokens":{"access_token":"a","account_id":"acct-1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	resetAt := time.Now().Add(2 * time.Hour).Unix()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("chatgpt-account-id") != "acct-1" {
			t.Errorf("usage read used account %q", r.Header.Get("chatgpt-account-id"))
		}
		_, _ = w.Write([]byte(`{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":100,"limit_window_seconds":18000,"reset_at":` + strconv.FormatInt(resetAt, 10) + `}}}`))
	}))
	defer server.Close()

	service := NewUsageService()
	base := NewCodexUsageClientWithPath(authPath)
	base.usageURL = server.URL
	service.clients["execution_usage:profile-1"] = registration{client: &codexExecutionUsageClient{base: base}}

	input := ExecutionUsageInput{ExecutionID: "exec-1", ProfileID: "profile-1", AgentID: executionAgentCodex, ExecutorType: "local", Environment: map[string]string{"CODEX_HOME": codexHome}}
	bound, reason, err := service.BindExecutionUsage(context.Background(), input)
	if err != nil || reason != "ok" || bound.ExpectedAccountRef != "acct-1" {
		t.Fatalf("bind = %+v reason %q err %v", bound, reason, err)
	}
	_, err = service.CheckExecutionUsage(context.Background(), bound)
	var limit *ExecutionUsageLimitError
	if !errors.As(err, &limit) || limit.ResetAt == nil || limit.ResetAt.Unix() != resetAt {
		t.Fatalf("check err = %v", err)
	}
	report := ReadExecutionUsageReport(context.Background(), service, bound)
	if !report.Limited || !report.SourceKnown || report.Current == nil || report.Current.AccountRef != "acct-1" {
		t.Fatalf("report = %+v", report)
	}

	// A different login after the process started is a changed binding,
	// never a reading of the new account attributed to the old process.
	if err := os.WriteFile(authPath, []byte(`{"tokens":{"access_token":"b","account_id":"acct-2"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	report = ReadExecutionUsageReport(context.Background(), service, bound)
	if !report.BindingChanged || report.Limited {
		t.Fatalf("rebound report = %+v", report)
	}
}
