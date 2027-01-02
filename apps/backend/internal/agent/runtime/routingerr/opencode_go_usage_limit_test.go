package routingerr

import (
	"net/http"
	"testing"
	"time"
)

// @covers AC-AGENTS-OPENCODE-CREDIT-001.8
func TestClassify_OpenCodeGoUsageLimitExceededIsHighConfidenceQuota(t *testing.T) {
	resetInjection()
	for _, tc := range []struct {
		name   string
		notice string
	}{
		{name: "API call error", notice: "AI_APICallError: Go usage limit exceeded"},
		{name: "unprefixed", notice: "Go usage limit exceeded"},
		{name: "case insensitive", notice: "Error: GO USAGE LIMIT EXCEEDED"},
		{
			name: "empty balance diagnostic",
			notice: "Internal error: invalid_request_error: Your OpenCode Go limit is used up. " +
				"Use balance is on, but your balance is empty.",
		},
		{
			name: "empty balance diagnostic with trailing instructions",
			notice: "Internal error: invalid_request_error: Your OpenCode Go limit is used up. " +
				"Use balance is on, but your balance is empty. Add balance at to keep going, " +
				"or wait until the limit resets.",
		},
		{
			name: "empty balance diagnostic before payment wording",
			notice: "Internal error: invalid_request_error: Your OpenCode Go limit is used up. " +
				"Use balance is on, but your balance is empty. Payment required.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := Classify(Input{Phase: PhaseStreaming, ProviderID: "opencode-acp", Stderr: tc.notice})
			if e.Code != CodeQuotaLimited || e.Confidence != ConfHigh || e.Class != ClassHard {
				t.Fatalf("classification = %+v, want high-confidence hard quota_limited", e)
			}
			if e.ClassifierRule != ruleOpenCodeGoUsageLimit {
				t.Fatalf("classifier rule = %s, want %s", e.ClassifierRule, ruleOpenCodeGoUsageLimit)
			}
			if !e.FallbackAllowed || !e.AutoRetryable || e.UserAction {
				t.Fatalf("Go usage limit recovery flags violated: %+v", e)
			}
			if e.ResetHint != nil {
				t.Fatalf("ResetHint = %v, want none for a notice without a reset time", e.ResetHint)
			}
		})
	}
}

// @covers AC-AGENTS-OPENCODE-CREDIT-001.10
func TestClassify_OpenCodeGoUsageLimitWeeklyPrompt(t *testing.T) {
	resetInjection()
	const weekly = "Internal error: OpenCode Go weekly usage limit reached."
	for _, notice := range []string{
		weekly,
		weekly + " Switch to a free model, or turn on Extra Usage on the Go page in OpenCode Console to keep going",
	} {
		e := Classify(Input{Phase: PhaseStreaming, ProviderID: "opencode-acp", ACPCode: -32603, Stderr: notice})
		if e.Code != CodeQuotaLimited || e.ClassifierRule != ruleOpenCodeUsageLimit ||
			e.Confidence != ConfHigh || e.Class != ClassHard || !e.FallbackAllowed || e.ResetHint != nil {
			t.Errorf("%q: got %+v, want hard period quota with fallback and no reset hint", notice, e)
		}
	}
}

// A correlated period notice carries the reset time, so its own rule wins and
// keeps the reset hint.
func TestClassify_OpenCodeGoUsageLimitKeepsPeriodNoticeResetHint(t *testing.T) {
	resetInjection()
	resetAt := time.Date(2026, 10, 3, 15, 19, 0, 0, time.UTC)
	e := Classify(Input{
		Phase:      PhaseStreaming,
		ProviderID: "opencode-acp",
		ResetHint:  &resetAt,
		Stderr:     "AI_APICallError: Go usage limit exceeded\nAI_APICallError: 5-hour usage limit reached. Resets in 4hr 19min.",
	})
	if e.Code != CodeQuotaLimited || e.ClassifierRule != "opencode.stderr.usage_limit.v1" {
		t.Fatalf("classification = %+v, want the period usage-limit rule", e)
	}
	if e.ResetHint == nil || !e.ResetHint.Equal(resetAt) {
		t.Fatalf("ResetHint = %v, want %v", e.ResetHint, resetAt)
	}
}

// @covers AC-AGENTS-OPENCODE-CREDIT-001.8
func TestClassify_OpenCodeGoUsageLimitRejectsUnrelatedText(t *testing.T) {
	resetInjection()
	for _, tc := range []struct {
		name     string
		provider string
		stderr   string
	}{
		{name: "product only", provider: "opencode-acp", stderr: "Internal error: OpenCode Go"},
		{name: "fenced branded weekly limit", provider: "opencode-acp", stderr: "```text\nInternal error: OpenCode Go weekly usage limit reached.\n```"},
		{name: "quoted Go usage limit", provider: "opencode-acp", stderr: "The agent explained: Go usage limit exceeded on the free plan"},
		{name: "incomplete Go usage limit", provider: "opencode-acp", stderr: "Go usage limit"},
		{
			name:     "generic internal error",
			provider: "opencode-acp",
			stderr:   "Internal error: invalid_request_error:",
		},
		{
			name:     "Go limit without empty balance",
			provider: "opencode-acp",
			stderr:   "Internal error: invalid_request_error: Your OpenCode Go limit is used up.",
		},
		{
			name:     "balance mention without Go exhaustion",
			provider: "opencode-acp",
			stderr:   "Internal error: invalid_request_error: Your balance is empty.",
		},
		{
			name:     "quoted empty balance diagnostic",
			provider: "opencode-acp",
			stderr:   "> Internal error: invalid_request_error: Your OpenCode Go limit is used up. Use balance is on, but your balance is empty.",
		},
		{
			name:     "fenced empty balance example",
			provider: "opencode-acp",
			stderr:   "```text\nInternal error: invalid_request_error: Your OpenCode Go limit is used up. Use balance is on, but your balance is empty.\n```",
		},
		{
			name:     "same diagnostic from another provider",
			provider: "codex-acp",
			stderr:   "Internal error: invalid_request_error: Your OpenCode Go limit is used up. Use balance is on, but your balance is empty.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if e := Classify(Input{Phase: PhaseStreaming, ProviderID: tc.provider, ACPCode: -32603, Stderr: tc.stderr}); e.Code == CodeQuotaLimited {
				t.Fatalf("%q was classified as quota exhaustion: %+v", tc.stderr, e)
			}
		})
	}
}

// @covers AC-AGENTS-OPENCODE-CREDIT-001.8
func TestClassify_OpenCodeGoEmptyBalanceStructuredStatusPrecedence(t *testing.T) {
	resetInjection()
	const notice = "Internal error: invalid_request_error: Your OpenCode Go limit is used up. " +
		"Use balance is on, but your balance is empty."
	for _, tc := range []struct {
		name     string
		status   int
		wantCode Code
		wantRule string
	}{
		{name: "text signature", wantCode: CodeQuotaLimited, wantRule: ruleOpenCodeGoUsageLimit},
		{name: "structured rate status", status: http.StatusTooManyRequests, wantCode: CodeQuotaLimited, wantRule: ruleOpenCodeGoUsageLimit},
		{name: "structured auth status", status: http.StatusUnauthorized, wantCode: CodeAuthRequired, wantRule: "http.401"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(Input{
				Phase: PhasePromptSend, ProviderID: "opencode-acp", HTTPStatus: tc.status, Stderr: notice,
			})
			if got.Code != tc.wantCode || got.ClassifierRule != tc.wantRule {
				t.Fatalf("classification = %s/%s, want %s/%s", got.Code, got.ClassifierRule, tc.wantCode, tc.wantRule)
			}
		})
	}
}
