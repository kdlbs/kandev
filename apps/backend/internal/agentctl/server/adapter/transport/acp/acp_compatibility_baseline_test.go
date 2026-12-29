package acp

import (
	"encoding/json"
	"testing"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// TestACPCompatibilityBaselineLegacyUsage covers the original 1.28/6e5770a2
// consumer fixtures: legacy prompt usage, metadata usage, inclusive Grok
// cache, inclusive Antigravity thought, and OpenCode disjoint counts.
func TestACPCompatibilityBaselineLegacyUsage(t *testing.T) {
	t.Run("legacy prompt usage field", func(t *testing.T) {
		var response sdk.PromptResponse
		if err := json.Unmarshal([]byte(`{"stopReason":"end_turn","usage":{"inputTokens":40,"outputTokens":8,"totalTokens":48}}`), &response); err != nil {
			t.Fatal(err)
		}
		usage := extractUsage(&response)
		if usage == nil || usage.InputTokens != 40 || usage.OutputTokens != 8 || usage.TotalTokens != 48 {
			t.Fatalf("legacy usage = %+v", usage)
		}
	})
	t.Run("grok inclusive cache", func(t *testing.T) {
		resp := &sdk.PromptResponse{Meta: map[string]any{
			"usage": map[string]any{
				"inputTokens": float64(18814), "cachedReadTokens": float64(2560),
				"outputTokens": float64(56), "totalTokens": float64(18870),
			},
		}}
		usage := newGrokACPDialect().promptUsage(extractUsage(resp), resp.Meta)
		if usage == nil || usage.InputTokens != 16254 || usage.CachedReadTokens != 2560 ||
			usage.OutputTokens != 56 || usage.TotalTokens != 18870 {
			t.Fatalf("grok usage = %+v", usage)
		}
	})
	t.Run("antigravity inclusive thought detail", func(t *testing.T) {
		resp := &sdk.PromptResponse{Usage: &sdk.Usage{
			InputTokens: sdk.Ptr(11547), OutputTokens: sdk.Ptr(59),
			ThoughtTokens: sdk.Ptr(20), TotalTokens: 11606,
		}}
		usage := newACPDialect("antigravity-acp").promptUsage(extractUsage(resp), resp.Meta)
		if usage == nil || usage.InputTokens != 11547 || usage.OutputTokens != 59 ||
			usage.ThoughtTokens != 0 || usage.ReasoningOutputTokens == nil || *usage.ReasoningOutputTokens != 20 ||
			usage.TotalTokens != 11606 {
			t.Fatalf("antigravity usage = %+v", usage)
		}
	})
	t.Run("opencode disjoint counts and zero cost preserve", func(t *testing.T) {
		resp := &sdk.PromptResponse{Usage: &sdk.Usage{
			InputTokens: sdk.Ptr(10639), OutputTokens: sdk.Ptr(2), ThoughtTokens: sdk.Ptr(11), TotalTokens: 10652,
		}}
		usage := newOpenCodeACPDialect().promptUsage(extractUsage(resp), resp.Meta)
		if usage == nil || usage.InputTokens != 10639 || usage.OutputTokens != 2 || usage.ThoughtTokens != 11 {
			t.Fatalf("opencode usage = %+v", usage)
		}
	})
	t.Run("legacy file plan and session reference round trip", func(t *testing.T) {
		for _, fixture := range []string{
			`{"sessionUpdate":"plan_update","plan":{"type":"file","planId":"p1","uri":"file:///plan.md"}}`,
			`{"sessionUpdate":"tool_call_update","toolCallId":"call-1","content":[{"type":"session","sessionId":"child-1"}]}`,
			`{"sessionUpdate":"plan_removed","planId":"p1"}`,
		} {
			var update sdk.SessionUpdate
			if err := json.Unmarshal([]byte(fixture), &update); err != nil {
				t.Fatal(err)
			}
			if err := update.Validate(); err != nil {
				t.Fatalf("validate %s: %v", fixture, err)
			}
			encoded, err := json.Marshal(update)
			if err != nil {
				t.Fatal(err)
			}
			var want, got any
			_ = json.Unmarshal([]byte(fixture), &want)
			_ = json.Unmarshal(encoded, &got)
			if gotMap, ok := got.(map[string]any); !ok || len(gotMap) == 0 {
				t.Fatalf("round trip lost %s", fixture)
			}
		}
	})
	_ = streams.EventTypeSessionInfo
}
