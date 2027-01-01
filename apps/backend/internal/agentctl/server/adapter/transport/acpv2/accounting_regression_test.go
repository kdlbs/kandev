package acpv2

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func newAccountingFixture(t *testing.T, agentID, version string) *wireFixture {
	t.Helper()
	adapter := NewAdapter(&shared.Config{
		AgentID: agentID, WorkDir: t.TempDir(),
		UsageAccountID: "acct-fixture", UsageCounterEpoch: "epoch-fixture",
	}, logger.Default())
	local, remote := net.Pipe()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(func() {
		cancel()
		_ = local.Close()
		_ = remote.Close()
		_ = adapter.Close()
	})
	deadline, _ := ctx.Deadline()
	require.NoError(t, remote.SetDeadline(deadline))
	require.NoError(t, adapter.Connect(local, local))
	f := &wireFixture{t: t, ctx: ctx, peer: remote, decoder: json.NewDecoder(remote), encoder: json.NewEncoder(remote), adapter: adapter}
	done := asyncCall(func() error { return adapter.Initialize(ctx) })
	request := f.read("initialize")
	f.reply(request, map[string]any{
		"protocolVersion": 2,
		"info":            map[string]any{"name": "fixture", "version": version},
		"capabilities":    map[string]any{"session": map[string]any{"mcp": map[string]any{"http": map[string]any{}}}},
	})
	require.NoError(t, f.wait(done))
	f.event(streams.EventTypeAgentCapabilities)
	f.newSession(fixtureSession)
	return f
}

func TestAccounting_UnsolicitedTurnCostIsSettled(t *testing.T) {
	f := newAccountingFixture(t, "claude-acp", "1")
	f.state("running", "")
	f.chunk(fixtureSession, "agent-1", "working")
	require.Equal(t, "working", f.event(streams.EventTypeMessageChunk).Text)
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "usage_update",
		"cost":          map[string]any{"amount": 0.15, "currency": "USD"},
	})
	// Cost-only update must not emit a context measurement.
	f.chunk(fixtureSession, "agent-1", " more")
	require.Equal(t, " more", f.event(streams.EventTypeMessageChunk).Text)
	f.state("idle", "end_turn")
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.True(t, outcome.Usage.ProviderReportedCostCumulativePresent)
	require.Equal(t, int64(1500), outcome.Usage.ProviderReportedCostCumulativeSubcents)
}

func TestAccounting_ChildTokenUsageIsSettled(t *testing.T) {
	f := newAccountingFixture(t, "claude-acp", "0.120.1")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update", "sessionId": "child-1", "title": "Child",
	})
	f.update("child-1", map[string]any{
		"sessionUpdate": "token_usage", "model": "claude-sonnet",
		"usage": map[string]any{"totalTokens": 100, "inputTokens": 60, "outputTokens": 40},
	})
	f.state("idle", "end_turn")
	var outcome streams.AgentEvent
	for {
		outcome = f.nextEvent()
		if outcome.Type == streams.EventTypeComplete || outcome.Type == streams.EventTypeError {
			break
		}
	}
	require.NotNil(t, outcome.Usage)
	require.Equal(t, int64(100), outcome.Usage.TotalTokens)
	require.Equal(t, int64(60), outcome.Usage.InputTokens)
	require.Equal(t, int64(40), outcome.Usage.OutputTokens)
	require.Equal(t, "claude-sonnet", outcome.CurrentModelID)
	require.NoError(t, f.wait(done))
}

func TestAccounting_PartialTokenTotalPreservedUnpriced(t *testing.T) {
	f := newAccountingFixture(t, "claude-acp", "0.120.1")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "token_usage", "model": "test",
		"usage": map[string]any{"totalTokens": 100},
	})
	f.state("idle", "end_turn")
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.Equal(t, int64(100), outcome.Usage.TotalTokens)
	require.True(t, outcome.Usage.PriceSuppressed)
	require.True(t, outcome.Usage.Estimated)
	require.NoError(t, f.wait(done))
}

func TestAccounting_MalformedCostCorrectedByValidSample(t *testing.T) {
	f := newAccountingFixture(t, "claude-acp", "1")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "usage_update",
		"cost":          map[string]any{"amount": "bad", "currency": "USD"},
	})
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "usage_update",
		"cost":          map[string]any{"amount": 0.15, "currency": "USD"},
	})
	f.state("idle", "end_turn")
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.True(t, outcome.Usage.ProviderReportedCostCumulativePresent)
	require.Equal(t, int64(1500), outcome.Usage.ProviderReportedCostCumulativeSubcents)
	require.Empty(t, outcome.Usage.CounterGapReason)
	require.NoError(t, f.wait(done))
}

func TestAccounting_CostOnlyUpdateKeepsContextGauge(t *testing.T) {
	f := newAccountingFixture(t, "claude-acp", "1")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "usage_update", "used": 20, "size": 100,
	})
	gauge := f.event(streams.EventTypeContextWindow)
	require.Equal(t, streams.ContextWindowStateKnown, gauge.ContextWindowState)
	require.Equal(t, int64(20), gauge.ContextWindowUsed)
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "usage_update",
		"cost":          map[string]any{"amount": 0.15, "currency": "USD"},
	})
	f.chunk(fixtureSession, "agent-1", "after cost")
	require.Equal(t, "after cost", f.event(streams.EventTypeMessageChunk).Text)
	f.state("idle", "end_turn")
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.NoError(t, f.wait(done))
}

func TestAccounting_DraftIntakeRequiresQualifiedVersion(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{"0.113.0", false},
		{"0.120.1", true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			f := newAccountingFixture(t, "claude-acp", tc.version)
			done, request := f.prompt()
			f.reply(request, map[string]any{"messageId": "user-1"})
			f.state("running", "")
			f.update(fixtureSession, map[string]any{
				"sessionUpdate": "token_usage", "model": "test",
				"usage": map[string]any{"totalTokens": 100, "inputTokens": 60, "outputTokens": 40},
			})
			f.state("idle", "end_turn")
			outcome := f.event(streams.EventTypeComplete)
			if tc.want {
				require.NotNil(t, outcome.Usage)
				require.Equal(t, int64(100), outcome.Usage.TotalTokens)
			} else {
				require.Nil(t, outcome.Usage)
			}
			require.NoError(t, f.wait(done))
		})
	}
}

func TestAccounting_CodexModelLessMatchingIdleModelPriced(t *testing.T) {
	f := newAccountingFixture(t, "codex-acp", "2.18.0")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "token_usage",
		"usage":         map[string]any{"totalTokens": 100, "inputTokens": 60, "outputTokens": 40},
	})
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn",
		"_meta": map[string]any{"quota": map[string]any{"model_usage": []any{
			map[string]any{"model": "gpt-qualified", "token_count": map[string]any{"input_tokens": 999}},
		}}},
	})
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.False(t, outcome.Usage.PriceSuppressed)
	require.Equal(t, "gpt-qualified", outcome.CurrentModelID)
	require.Equal(t, int64(100), outcome.Usage.TotalTokens)
	require.NoError(t, f.wait(done))
}

func TestAccounting_CodexModelLessMidTurnSwitchUnpriced(t *testing.T) {
	f := newAccountingFixture(t, "codex-acp", "2.18.0")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "state_update", "state": "running",
		"_meta": map[string]any{"quota": map[string]any{"model_usage": []any{
			map[string]any{"model": "gpt-first"},
		}}},
	})
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "token_usage",
		"usage":         map[string]any{"totalTokens": 100, "inputTokens": 60, "outputTokens": 40},
	})
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn",
		"_meta": map[string]any{"quota": map[string]any{"model_usage": []any{
			map[string]any{"model": "gpt-second"},
		}}},
	})
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.True(t, outcome.Usage.PriceSuppressed)
	require.Equal(t, int64(100), outcome.Usage.TotalTokens)
	require.NoError(t, f.wait(done))
}

func TestACPCompatibilityV2InitializeFallsBackWithTypedError(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	local, remote := net.Pipe()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(func() {
		cancel()
		_ = local.Close()
		_ = remote.Close()
		_ = adapter.Close()
	})
	deadline, _ := ctx.Deadline()
	require.NoError(t, remote.SetDeadline(deadline))
	require.NoError(t, adapter.Connect(local, local))
	f := &wireFixture{t: t, ctx: ctx, peer: remote, decoder: json.NewDecoder(remote), encoder: json.NewEncoder(remote), adapter: adapter}
	done := asyncCall(func() error { return adapter.Initialize(ctx) })
	request := f.read("initialize")
	f.reply(request, map[string]any{
		"protocolVersion":   1,
		"agentInfo":         map[string]any{"name": "legacy", "version": "1"},
		"agentCapabilities": map[string]any{},
	})
	err := f.wait(done)
	var legacy *wire.LegacyPeerError
	require.True(t, errors.As(err, &legacy), "expected typed v1 fallback error, got %v", err)
}
