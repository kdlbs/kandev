package codexappserver

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestNormalizeRawResponseUsagePreservesDisjointLedgerComponents(t *testing.T) {
	usage, observation, ok := normalizeRawResponseUsage(protocol.TokenUsageBreakdown{
		InputTokens:           1_000,
		CachedInputTokens:     600,
		CacheWriteInputTokens: 0,
		OutputTokens:          200,
		ReasoningOutputTokens: 80,
		TotalTokens:           1_200,
	}, "thread-1", "turn-1", "response-1", false, "gpt-5", "acct-test", "epoch-test")
	if !ok {
		t.Fatal("normalizeRawResponseUsage rejected valid response usage")
	}
	if usage.InputTokens != 400 || usage.CachedReadTokens != 600 || usage.OutputTokens != 200 || usage.TotalTokens != 1_200 {
		t.Fatalf("normalized usage = %#v, want 400 uncached + 600 cached + 200 output = 1200", usage)
	}
	if usage.ThoughtTokens != 0 {
		t.Fatalf("ThoughtTokens = %d, native reasoning is an output subset", usage.ThoughtTokens)
	}
	if observation.ReasoningOutputTokens == nil || *observation.ReasoningOutputTokens != 80 {
		t.Fatalf("reasoning detail = %#v, want 80", observation.ReasoningOutputTokens)
	}
	if observation.PriceSuppressed {
		t.Fatal("zero native cache-write count should not suppress pricing")
	}
	if observation.ProviderAccountID != "acct-test" || observation.ProviderEpoch != "epoch-test" {
		t.Fatalf("native scope = %q/%q, want acct-test/epoch-test", observation.ProviderAccountID, observation.ProviderEpoch)
	}
}

func TestNormalizeRawResponseUsageSuppressesUnknownCacheWritePricing(t *testing.T) {
	usage, observation, ok := normalizeRawResponseUsage(protocol.TokenUsageBreakdown{
		InputTokens:           100,
		CachedInputTokens:     25,
		CacheWriteInputTokens: 10,
		OutputTokens:          20,
		ReasoningOutputTokens: 5,
		TotalTokens:           120,
	}, "thread-1", "turn-1", "response-1", false, "gpt-5", "acct-test", "epoch-test")
	if !ok || usage == nil {
		t.Fatal("normalizeRawResponseUsage rejected valid cache-write usage")
	}
	if !observation.PriceSuppressed || observation.ReportedCacheWriteTokens == nil || *observation.ReportedCacheWriteTokens != 10 {
		t.Fatalf("cache-write detail = %#v, pricing suppression = %t", observation.ReportedCacheWriteTokens, observation.PriceSuppressed)
	}
}

func TestNormalizeRawResponseUsageRejectsImpossibleSubsetAndNegativeCounts(t *testing.T) {
	cases := []protocol.TokenUsageBreakdown{
		{InputTokens: 10, CachedInputTokens: 11, OutputTokens: 2},
		{InputTokens: 10, CachedInputTokens: 2, OutputTokens: 2, ReasoningOutputTokens: 3},
		{InputTokens: -1, OutputTokens: 2},
	}
	for _, raw := range cases {
		if _, _, ok := normalizeRawResponseUsage(raw, "t", "u", "r", false, "m", "acct-test", "epoch-test"); ok {
			t.Errorf("normalizeRawResponseUsage accepted invalid usage %#v", raw)
		}
	}
}

func TestRawResponsesRemainDistinctAndFallbackDoesNotDoubleCount(t *testing.T) {
	a := NewAdapter(nil, nil)
	a.threadID = "thread-1"
	a.modelID = "gpt-5"
	a.activeGeneration = 7
	params := func(responseID string) map[string]any {
		return map[string]any{
			"threadId": "thread-1", "turnId": "native-turn", "responseId": responseID,
			"usage": map[string]any{
				"totalTokens": 12, "inputTokens": 10, "cachedInputTokens": 4,
				"outputTokens": 2, "reasoningOutputTokens": 1,
			},
		}
	}
	a.handleRawResponseCompleted(params("response-a"))
	a.handleRawResponseCompleted(params("response-b"))
	a.finalizeProviderTurn("thread-1", "native-turn")
	var responseIDs []string
	for len(responseIDs) < 2 {
		event := <-a.Updates()
		if event.Type != streams.EventTypeUsageObservation {
			continue
		}
		responseIDs = append(responseIDs, event.UsageObservation.ProviderResponseID)
	}
	if responseIDs[0] == responseIDs[1] {
		t.Fatalf("response observations share an ID: %v", responseIDs)
	}
	select {
	case event := <-a.Updates():
		if event.Type == streams.EventTypeUsageObservation {
			t.Fatalf("turn finalization added fallback after exact response events: %s", event.UsageObservation.Source)
		}
	default:
	}
	_ = a.Close()
}

func TestTokenUsageReplayBaselineDoesNotEmitHistoricalDelta(t *testing.T) {
	a := NewAdapter(nil, nil)
	a.threadID = "thread-1"
	a.handleTokenUsageNotification(tokenParams("thread-1", "prior-turn", 100, 20, 30, 0))
	a.beginProviderTurn("thread-1", "new-turn")
	a.handleTokenUsageNotification(tokenParams("thread-1", "new-turn", 150, 30, 45, 0))
	a.finalizeProviderTurn("thread-1", "new-turn")
	event := <-a.Updates()
	if event.Type != streams.EventTypeUsageObservation || event.UsageObservation.Source != nativeUsageSourceTurnFallback {
		t.Fatalf("fallback event = %#v", event)
	}
	if event.Usage.InputTokens != 40 || event.Usage.CachedReadTokens != 10 || event.Usage.OutputTokens != 15 {
		t.Fatalf("baseline delta = %#v, want uncached 40 / cached 10 / output 15", event.Usage)
	}
	_ = a.Close()
}

func TestDelayedUsageRetainsTurnModelAndGeneration(t *testing.T) {
	a := NewAdapter(nil, nil)
	defer func() { _ = a.Close() }()
	a.threadID = "thread-1"
	a.modelID = "model-before-switch"
	a.activeGeneration = 11
	a.beginProviderTurn("thread-1", "turn-1")
	if err := a.SetModel(context.Background(), "model-after-switch"); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.activeGeneration = 12
	a.mu.Unlock()
	// A duplicate start notification must not replace the original attribution.
	a.beginProviderTurn("thread-1", "turn-1")

	a.handleRawResponseCompleted(map[string]any{
		"threadId": "thread-1", "turnId": "turn-1", "responseId": "response-1",
		"usage": map[string]any{
			"totalTokens": 12, "inputTokens": 10, "cachedInputTokens": 4,
			"cacheWriteInputTokens": 0, "outputTokens": 2, "reasoningOutputTokens": 1,
		},
	})
	event := <-a.Updates()
	if event.Type != streams.EventTypeUsageObservation {
		t.Fatalf("event type = %q, want usage observation", event.Type)
	}
	if event.UsageObservation.Model != "model-before-switch" || event.PromptGeneration != 11 {
		t.Fatalf("delayed usage attribution = model %q generation %d, want original turn model and generation", event.UsageObservation.Model, event.PromptGeneration)
	}
}

func TestFallbackUsageRetainsTurnModelAfterSwitch(t *testing.T) {
	a := NewAdapter(nil, nil)
	defer func() { _ = a.Close() }()
	a.threadID = "thread-1"
	a.modelID = "model-before-switch"
	a.activeGeneration = 21
	usageUpdate := func(turnID string, input, output, total int64) map[string]any {
		return map[string]any{
			"threadId": "thread-1", "turnId": turnID,
			"tokenUsage": map[string]any{
				"total": map[string]any{
					"inputTokens": input, "cachedInputTokens": 0, "cacheWriteInputTokens": 0,
					"outputTokens": output, "reasoningOutputTokens": 0, "totalTokens": total,
				},
			},
		}
	}
	a.handleTokenUsageNotification(usageUpdate("prior-turn", 100, 20, 120))
	a.beginProviderTurn("thread-1", "turn-1")
	if err := a.SetModel(context.Background(), "model-after-switch"); err != nil {
		t.Fatal(err)
	}
	a.handleTokenUsageNotification(usageUpdate("turn-1", 140, 30, 170))
	a.finalizeProviderTurn("thread-1", "turn-1")

	event := <-a.Updates()
	if event.Type != streams.EventTypeUsageObservation || event.UsageObservation.Source != nativeUsageSourceTurnFallback {
		t.Fatalf("event = %#v, want turn fallback observation", event)
	}
	if event.UsageObservation.Model != "model-before-switch" || event.PromptGeneration != 21 {
		t.Fatalf("fallback attribution = model %q generation %d, want original turn model and generation", event.UsageObservation.Model, event.PromptGeneration)
	}
}

func TestDelayedChildUsageRetainsItsParentTurnDuringUnrelatedTurn(t *testing.T) {
	a := NewAdapter(nil, nil)
	defer func() { _ = a.Close() }()
	a.threadID = "root-thread"
	a.modelID = "root-model"
	a.activeGeneration = 42
	a.children["child-thread"] = childBinding{
		toolCallID: "spawn-1", parentThreadID: "root-thread", generation: 7, model: "child-model",
	}
	a.beginProviderTurn("child-thread", "child-turn")
	a.mu.Lock()
	a.activeGeneration = 43
	a.modelID = "unrelated-root-model"
	a.mu.Unlock()

	a.handleRawResponseCompleted(map[string]any{
		"threadId": "child-thread", "turnId": "child-turn", "responseId": "child-response",
		"usage": map[string]any{
			"totalTokens": 9, "inputTokens": 7, "cachedInputTokens": 2,
			"cacheWriteInputTokens": 0, "outputTokens": 2, "reasoningOutputTokens": 1,
		},
	})
	event := <-a.Updates()
	if event.SessionID != "root-thread" || event.ParentToolCallID != "spawn-1" || event.PromptGeneration != 7 {
		t.Fatalf("child usage correlation = session %q parent %q generation %d", event.SessionID, event.ParentToolCallID, event.PromptGeneration)
	}
	if event.UsageObservation.Model != "child-model" || event.UsageObservation.Scope != "child" {
		t.Fatalf("child usage attribution = model %q scope %q", event.UsageObservation.Model, event.UsageObservation.Scope)
	}
}

func TestCounterResetDoesNotCreateSpend(t *testing.T) {
	a := NewAdapter(nil, nil)
	defer func() { _ = a.Close() }()
	a.threadID = "thread-1"
	a.modelID = "model-1"
	a.handleTokenUsageNotification(tokenParams("thread-1", "prior-turn", 100, 0, 20, 0))
	a.beginProviderTurn("thread-1", "turn-after-reset")
	a.handleTokenUsageNotification(tokenParams("thread-1", "turn-after-reset", 5, 0, 1, 0))
	a.finalizeProviderTurn("thread-1", "turn-after-reset")
	select {
	case event := <-a.Updates():
		if event.Type == streams.EventTypeUsageObservation {
			t.Fatalf("counter reset produced a spend observation: %#v", event.UsageObservation)
		}
	default:
	}
}

func TestRawResponseUsageNotificationDecodesOptionalUsage(t *testing.T) {
	var got protocol.RawResponseCompleted
	raw := json.RawMessage(`{"threadId":"thread","turnId":"turn","responseId":"response","usage":null,"usageMetadata":null}`)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ResponseID != "response" || got.Usage != nil {
		t.Fatalf("decoded raw response = %#v", got)
	}
}

func tokenParams(threadID, turnID string, input, cached, output, reasoning int64) map[string]any {
	total := input + output
	return map[string]any{
		"threadId": threadID, "turnId": turnID,
		"tokenUsage": map[string]any{
			"total": map[string]any{
				"inputTokens": input, "cachedInputTokens": cached,
				"cacheWriteInputTokens": 0, "outputTokens": output,
				"reasoningOutputTokens": reasoning, "totalTokens": total,
			},
		},
	}
}

func tokenParamsWithLast(threadID, turnID string, total, last int64) map[string]any {
	params := tokenParams(threadID, turnID, total, 0, 0, 0)
	lastParams := tokenParams(threadID, turnID, last, 0, 0, 0)
	params["tokenUsage"].(map[string]any)["last"] = lastParams["tokenUsage"].(map[string]any)["total"]
	return params
}

func rawResponseParams(threadID, turnID, responseID string, input, cached, output, reasoning int64) map[string]any {
	total := input + output
	return map[string]any{
		"threadId": threadID, "turnId": turnID, "responseId": responseID,
		"usage": map[string]any{
			"inputTokens": input, "cachedInputTokens": cached,
			"cacheWriteInputTokens": 0, "outputTokens": output,
			"reasoningOutputTokens": reasoning, "totalTokens": total,
		},
	}
}

func readOneObservation(t *testing.T, a *Adapter) streams.AgentEvent {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-a.Updates():
			if event.Type == streams.EventTypeUsageObservation {
				return event
			}
		case <-deadline:
			t.Fatal("timed out waiting for usage observation")
		}
	}
}

func expectNoObservation(t *testing.T, a *Adapter) {
	t.Helper()
	deadline := time.After(100 * time.Millisecond)
	for {
		select {
		case event := <-a.Updates():
			if event.Type == streams.EventTypeUsageObservation {
				t.Fatalf("unexpected usage observation: %#v", event.UsageObservation)
			}
		case <-deadline:
			return
		}
	}
}

func TestNativeUsageRecovery(t *testing.T) {
	t.Run("control verified final yields estimated forty once", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID, a.modelID, a.activeGeneration = "thread-1", "gpt-5", 3
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.UsageObservation.Source != nativeUsageSourceTurnFallback || !event.Usage.Estimated || event.Usage.InputTokens != 40 {
			t.Fatalf("fallback = %#v usage=%#v, want estimated 40 input", event.UsageObservation, event.Usage)
		}
		expectNoObservation(t, a)
	})

	t.Run("omitting prior snapshot leaves gap not fabricated delta", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		expectNoObservation(t, a)
	})

	t.Run("finalize before new snapshot waits for late final", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.finalizeProviderTurn("thread-1", "new")
		expectNoObservation(t, a)
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 40 || event.UsageObservation.Source != nativeUsageSourceTurnFallback {
			t.Fatalf("late fallback = %#v, want 40 input", event.Usage)
		}
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		expectNoObservation(t, a)
	})

	t.Run("stale old turn notification cannot replace new high water", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 110, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 40 {
			t.Fatalf("fallback after stale old frame = %d, want 40", event.Usage.InputTokens)
		}
	})

	t.Run("negative raw input before new turn does not suppress fallback", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", -5, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 40 {
			t.Fatalf("fallback after rejected negative = %d, want 40", event.Usage.InputTokens)
		}
	})

	t.Run("invalid raw response never latches fallback mode", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.handleRawResponseCompleted(map[string]any{
			"threadId": "thread-1", "turnId": "new", "responseId": "bad",
			"usage": map[string]any{"inputTokens": -1, "outputTokens": 2, "totalTokens": 1},
		})
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.UsageObservation.Source != nativeUsageSourceTurnFallback || event.Usage.InputTokens != 40 {
			t.Fatalf("fallback after invalid response = %#v", event.UsageObservation)
		}
	})

	t.Run("valid response is exclusive and suppresses fallback", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.beginProviderTurn("thread-1", "new")
		a.handleRawResponseCompleted(rawResponseParams("thread-1", "new", "resp-1", 1000, 600, 200, 80))
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 1400, 600, 200, 80))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.UsageObservation.Source != "response" || event.Usage.InputTokens != 400 ||
			event.Usage.CachedReadTokens != 600 || event.Usage.OutputTokens != 200 {
			t.Fatalf("response usage = %#v", event.Usage)
		}
		expectNoObservation(t, a)
	})

	t.Run("genuinely measured zero emits one estimated fallback", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 20, 10, 2))
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 100, 20, 10, 2))
		a.finalizeProviderTurn("thread-1", "new")
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 0 || event.Usage.OutputTokens != 0 || !event.Usage.Estimated ||
			event.UsageObservation.Source != nativeUsageSourceTurnFallback {
			t.Fatalf("zero fallback = %#v usage=%#v", event.UsageObservation, event.Usage)
		}
	})

	t.Run("late response after selected fallback is ignored", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		t.Cleanup(func() { _ = a.Close() })
		a.threadID = "thread-1"
		a.handleTokenUsageNotification(tokenParams("thread-1", "old", 100, 0, 0, 0))
		a.beginProviderTurn("thread-1", "new")
		a.handleTokenUsageNotification(tokenParams("thread-1", "new", 140, 0, 0, 0))
		a.finalizeProviderTurn("thread-1", "new")
		_ = readOneObservation(t, a)
		a.handleRawResponseCompleted(rawResponseParams("thread-1", "new", "resp-late", 140, 0, 0, 0))
		expectNoObservation(t, a)
	})

	t.Run("large native counts normalize disjoint components", func(t *testing.T) {
		usage, observation, ok := normalizeRawResponseUsage(protocol.TokenUsageBreakdown{
			InputTokens: 21856508, CachedInputTokens: 21622839, OutputTokens: 31950,
			ReasoningOutputTokens: 1102, TotalTokens: 21888458,
		}, "thread-1", "turn-1", "response-1", false, "gpt-5", "acct-test", "epoch-test")
		if !ok || usage.InputTokens != 233669 || usage.CachedReadTokens != 21622839 ||
			usage.OutputTokens != 31950 || usage.TotalTokens != 21888458 ||
			observation.ReasoningOutputTokens == nil || *observation.ReasoningOutputTokens != 1102 {
			t.Fatalf("normalized large usage = %#v obs=%#v ok=%v", usage, observation, ok)
		}
	})
}

func TestNativeUsageLatePredecessorSeedsSuccessorBoundary(t *testing.T) {
	a := NewAdapter(nil, nil)
	a.threadID = "s"
	defer func() { _ = a.Close() }()
	send := func(turn string, input int) {
		a.handleTokenUsageNotification(tokenParams("s", turn, int64(input), 0, 0, 0))
	}
	send("old", 100)
	a.beginProviderTurn("s", "A")
	a.finalizeProviderTurn("s", "A")
	a.beginProviderTurn("s", "B")
	send("A", 140)
	a.handleTokenUsageNotification(tokenParamsWithLast("s", "B", 150, 10))
	a.finalizeProviderTurn("s", "B")
	got := map[string]int64{}
	for len(a.Updates()) > 0 {
		event := <-a.Updates()
		if event.Type == streams.EventTypeUsageObservation {
			got[event.OperationID] += event.Usage.InputTokens
		}
	}
	if got["A"] != 40 || got["B"] != 10 {
		t.Fatalf("late predecessor observations = %v, want A=40 B=10", got)
	}
}

func TestNativeUsageLatePredecessorThreeTurnsUsesImmediateBoundary(t *testing.T) {
	a := NewAdapter(nil, nil)
	a.threadID = "s"
	defer func() { _ = a.Close() }()
	send := func(turn string, input int) {
		a.handleTokenUsageNotification(tokenParams("s", turn, int64(input), 0, 0, 0))
	}
	send("old", 100)
	a.beginProviderTurn("s", "A")
	a.finalizeProviderTurn("s", "A")
	a.beginProviderTurn("s", "B")
	a.handleTokenUsageNotification(tokenParamsWithLast("s", "B", 150, 10))
	a.finalizeProviderTurn("s", "B")
	a.beginProviderTurn("s", "C")
	send("A", 140)
	a.handleTokenUsageNotification(tokenParamsWithLast("s", "C", 160, 10))
	a.finalizeProviderTurn("s", "C")
	got := map[string]int64{}
	for len(a.Updates()) > 0 {
		event := <-a.Updates()
		if event.Type == streams.EventTypeUsageObservation {
			got[event.OperationID] += event.Usage.InputTokens
		}
	}
	if got["A"] != 40 || got["B"] != 10 || got["C"] != 10 {
		t.Fatalf("three-turn late observations = %v, want A=40 B=10 C=10", got)
	}
}

func TestNativeUsageRecoveryWithholdsUnverifiedSuccessor(t *testing.T) {
	for _, lateBeforeCompletion := range []bool{true, false} {
		t.Run(fmt.Sprintf("predecessor update before successor completion=%t", lateBeforeCompletion), func(t *testing.T) {
			core, records := observer.New(zap.WarnLevel)
			log, err := logger.NewFromZap(zap.New(core))
			if err != nil {
				t.Fatal(err)
			}
			a := NewAdapter(nil, log)
			a.threadID = "s"
			t.Cleanup(func() { _ = a.Close() })
			send := func(turn string, total, last int64) {
				a.handleTokenUsageNotification(tokenParamsWithLast("s", turn, total, last))
			}
			send("old", 100, 100)
			a.beginProviderTurn("s", "A")
			send("A", 110, 10)
			a.finalizeProviderTurn("s", "A")
			_ = readOneObservation(t, a)
			a.beginProviderTurn("s", "B")
			send("B", 150, 10)
			if lateBeforeCompletion {
				send("A", 140, 30)
			}
			a.finalizeProviderTurn("s", "B")
			if !lateBeforeCompletion {
				send("A", 140, 30)
			}
			expectNoObservation(t, a)
			gaps := records.FilterField(zap.String("reason", "late_counter_increase")).All()
			if len(gaps) != 1 || gaps[0].ContextMap()["stage"] != "adapter" {
				t.Fatalf("usage diagnostic = %v, want one adapter gap", gaps)
			}
		})
	}
}

func TestNativeUsageRecoveryDoesNotAdvancePromptState(t *testing.T) {
	a := NewAdapter(nil, nil)
	t.Cleanup(func() { _ = a.Close() })
	a.threadID, a.turnID, a.promptPending = "thread-1", "active", true
	for _, frame := range []struct {
		method string
		params map[string]any
	}{
		{protocol.NotificationTokenUsage, tokenParams("thread-1", "old", 100, 0, 0, 0)},
		{protocol.NotificationRawResponse, rawResponseParams("thread-1", "old", "response-1", 10, 0, 0, 0)},
	} {
		body, err := json.Marshal(frame.params)
		if err != nil {
			t.Fatal(err)
		}
		a.handleNotification(context.Background(), frame.method, body)
		if a.turnID != "active" || !a.promptPending {
			t.Errorf("%s changed prompt state to turn=%q pending=%t", frame.method, a.turnID, a.promptPending)
		}
	}
}

func TestNativeUsageRecoveryWireKeepsIntegerPrecision(t *testing.T) {
	a := NewAdapter(nil, nil)
	t.Cleanup(func() { _ = a.Close() })
	a.threadID = "thread-1"
	a.beginProviderTurn("thread-1", "active")
	const input = int64(9_007_199_254_740_993)
	body, err := json.Marshal(rawResponseParams("thread-1", "active", "response-1", input, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	a.handleNotification(context.Background(), protocol.NotificationRawResponse, body)
	event := readOneObservation(t, a)
	if event.Usage.InputTokens != input {
		t.Fatalf("wire input tokens = %d, want %d", event.Usage.InputTokens, input)
	}
}

func TestNativeUsageRecoveryUnboundResponseKeepsOnlyNativeIdentity(t *testing.T) {
	a := NewAdapter(nil, nil)
	t.Cleanup(func() { _ = a.Close() })
	a.threadID, a.modelID, a.activeGeneration = "thread-1", "current-model", 7
	a.beginProviderTurn("thread-1", "active")

	a.handleRawResponseCompleted(rawResponseParams("thread-1", "earlier", "response-1", 10, 0, 0, 0))
	event := readOneObservation(t, a)
	if event.OperationID != "earlier" || event.PromptGeneration != 0 || event.UsageObservation.Model != "" {
		t.Fatalf("unbound response identity = turn %q, generation %d, model %q",
			event.OperationID, event.PromptGeneration, event.UsageObservation.Model)
	}
}

func TestNativeUsageReversedSnapshotRejectedAndDelayedFinalSettles(t *testing.T) {
	t.Run("reversed update keeps monotonic snapshot", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		defer func() { _ = a.Close() }()
		a.threadID = "s"
		send := func(turn string, input int) {
			a.handleTokenUsageNotification(tokenParams("s", turn, int64(input), 0, 0, 0))
		}
		send("old", 100)
		a.beginProviderTurn("s", "A")
		send("A", 150)
		send("A", 140)
		a.finalizeProviderTurn("s", "A")
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 50 {
			t.Fatalf("reversed update emitted %d, want monotonic 50", event.Usage.InputTokens)
		}
	})
	t.Run("partial raw responses never select fallback", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		defer func() { _ = a.Close() }()
		a.threadID = "s"
		a.handleTokenUsageNotification(tokenParams("s", "old", 100, 0, 0, 0))
		a.beginProviderTurn("s", "A")
		a.handleRawResponseCompleted(rawResponseParams("s", "A", "r1", 10, 0, 1, 0))
		a.handleRawResponseCompleted(rawResponseParams("s", "A", "r2", 10, 0, 1, 0))
		a.handleTokenUsageNotification(tokenParams("s", "A", 140, 0, 0, 0))
		a.finalizeProviderTurn("s", "A")
		var count int
		for len(a.Updates()) > 0 {
			event := <-a.Updates()
			if event.Type == streams.EventTypeUsageObservation {
				count++
				if event.UsageObservation.Source != "response" {
					t.Fatalf("partial response turn emitted fallback: %#v", event.UsageObservation)
				}
			}
		}
		if count != 2 {
			t.Fatalf("partial response count = %d, want 2", count)
		}
	})
	t.Run("delayed final after completion", func(t *testing.T) {
		a := NewAdapter(nil, nil)
		defer func() { _ = a.Close() }()
		a.threadID = "s"
		a.handleTokenUsageNotification(tokenParams("s", "old", 100, 0, 0, 0))
		a.beginProviderTurn("s", "A")
		a.finalizeProviderTurn("s", "A")
		expectNoObservation(t, a)
		a.handleTokenUsageNotification(tokenParams("s", "A", 140, 0, 0, 0))
		event := readOneObservation(t, a)
		if event.Usage.InputTokens != 40 || event.UsageObservation.Source != nativeUsageSourceTurnFallback {
			t.Fatalf("delayed final = %#v", event.UsageObservation)
		}
	})
}
