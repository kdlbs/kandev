package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
)

// @covers AC-AGENTS-OPENCODE-CREDIT-001.8
// @covers AC-AGENTS-OPENCODE-CREDIT-001.9
func TestClassifyKanbanFailure_OpenCodeGoEmptyBalance(t *testing.T) {
	const message = "Internal error: invalid_request_error: Your OpenCode Go limit is used up. " +
		"Use balance is on, but your balance is empty. Add balance at to keep going, or wait until the limit resets"
	occurredAt := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)
	classified := classifyKanbanFailure(watcher.AgentEventData{
		AgentID:      "opencode-acp",
		ErrorMessage: message,
		ProviderError: &streams.ProviderError{
			Source:     streams.ProviderErrorSourceACPPrompt,
			ProviderID: "opencode-go",
			ModelID:    "deepseek-v4.1-flash",
			RPCCode:    -32603,
			Message:    message,
			OccurredAt: occurredAt,
		},
	})
	if classified.Code != routingerr.CodeQuotaLimited || classified.Confidence != routingerr.ConfHigh || classified.Class != routingerr.ClassHard {
		t.Fatalf("classification = %+v, want high-confidence hard quota_limited", classified)
	}
	if classified.ClassifierRule != "opencode.acp.go_usage_limit.v1" {
		t.Fatalf("classifier rule = %s, want opencode.acp.go_usage_limit.v1", classified.ClassifierRule)
	}
	if !classified.FallbackAllowed || !classified.AutoRetryable || classified.UserAction {
		t.Fatalf("quota recovery flags violated: %+v", classified)
	}
	if classified.ResetHint != nil {
		t.Fatalf("ResetHint = %v, want none without timed evidence", classified.ResetHint)
	}
	if got := routingerr.Decide(routingerr.ContextKanban, classified, occurredAt); got != routingerr.DecisionManual {
		t.Fatalf("fixed-profile recovery decision = %q, want manual", got)
	}

	wrapperOnly := classifyKanbanFailure(watcher.AgentEventData{
		AgentID:      "opencode-acp",
		ErrorMessage: "Internal error: invalid_request_error:",
		ProviderError: &streams.ProviderError{
			Source:     streams.ProviderErrorSourceACPPrompt,
			ProviderID: "opencode-go",
			ModelID:    "deepseek-v4.1-flash",
			RPCCode:    -32603,
			Message:    "Internal error: invalid_request_error:",
			OccurredAt: occurredAt,
		},
	})
	if wrapperOnly.Code == routingerr.CodeQuotaLimited {
		t.Fatalf("generic internal wrapper with RPC -32603 classified as quota: %+v", wrapperOnly)
	}
}

// OpenCode stderr diagnostics carry the model-provider ID ("opencode-go"),
// not the agent ID the provider rules are keyed by. The Kanban classifier
// must keep the agent ID so a usage-limit error is still quota_limited and
// dynamic routing can advance past the exhausted candidate.
func TestClassifyKanbanFailure_OpenCodeModelProviderIDKeepsAgentRules(t *testing.T) {
	classified := classifyKanbanFailure(watcher.AgentEventData{
		AgentID:      "opencode-acp",
		ErrorMessage: "AI_APICallError: Weekly usage limit reached. Resets in 3 days.",
		ProviderError: &streams.ProviderError{
			Source:     streams.ProviderErrorSourceOpenCodeStderr,
			ProviderID: "opencode-go",
			ModelID:    "deepseek-v4-flash",
			Message:    "AI_APICallError: Weekly usage limit reached. Resets in 3 days.",
		},
	})
	if classified.Code != routingerr.CodeQuotaLimited || classified.Confidence != routingerr.ConfHigh {
		t.Fatalf("classification = %+v, want high-confidence quota_limited", classified)
	}
	if !classified.FallbackAllowed {
		t.Fatalf("quota_limited must allow dynamic fallback: %+v", classified)
	}
}

func TestClassifyKanbanFailure_OpenCodeModelProviderCollisionKeepsAgentRules(t *testing.T) {
	classified := classifyKanbanFailure(watcher.AgentEventData{
		AgentID:      "opencode-acp",
		ErrorMessage: "AI_APICallError: Weekly usage limit reached. Resets in 3 days.",
		ProviderError: &streams.ProviderError{
			Source:     streams.ProviderErrorSourceOpenCodeStderr,
			ProviderID: "claude-acp",
			Message:    "AI_APICallError: Weekly usage limit reached. Resets in 3 days.",
		},
	})
	if classified == nil {
		t.Fatal("classification = nil, want high-confidence quota_limited")
	}
	if classified.Code != routingerr.CodeQuotaLimited || classified.Confidence != routingerr.ConfHigh {
		t.Fatalf("classification = %+v, want high-confidence quota_limited", classified)
	}
	if !classified.FallbackAllowed {
		t.Fatalf("quota_limited must allow dynamic fallback: %+v", classified)
	}
}
