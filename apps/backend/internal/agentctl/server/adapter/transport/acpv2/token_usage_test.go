package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func tokenReport(model string, counts map[string]any) map[string]any {
	report := map[string]any{"sessionUpdate": "token_usage", "usage": counts}
	if model != "" {
		report["model"] = model
	}
	return report
}

func fullCounts() map[string]any {
	return map[string]any{"totalTokens": 100, "inputTokens": 60, "outputTokens": 40}
}

func codexState(state, model string) map[string]any {
	update := map[string]any{
		"sessionUpdate": "state_update", "state": state,
		"_meta": map[string]any{"quota": map[string]any{"model_usage": []any{map[string]any{"model": model}}}},
	}
	if state == "idle" {
		update["stopReason"] = "end_turn"
	}
	return update
}

func (f *wireFixture) settlePrompt(updates ...map[string]any) streams.AgentEvent {
	f.t.Helper()
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	for _, update := range updates {
		f.update(fixtureSession, update)
	}
	f.state("idle", "end_turn")
	outcome := f.event(streams.EventTypeComplete)
	require.NoError(f.t, f.wait(done))
	return outcome
}

func TestTokenUsagePricesOnlyCompleteTurns(t *testing.T) {
	invalid := map[string]any{"totalTokens": 10, "inputTokens": 60, "outputTokens": 40}
	for name, tc := range map[string]struct {
		reports []map[string]any
		total   int64
		priced  bool
	}{
		"null counts are omitted counts": {
			reports: []map[string]any{tokenReport("m", map[string]any{
				"totalTokens": 100, "inputTokens": 60, "outputTokens": 40, "thoughtTokens": nil, "cachedReadTokens": nil,
			})},
			total: 100, priced: true,
		},
		"a total-only report leaves the turn unpriced": {
			reports: []map[string]any{tokenReport("m", fullCounts()), tokenReport("m", map[string]any{"totalTokens": 900})},
			total:   1000,
		},
		"a rejected report leaves the turn unpriced": {
			reports: []map[string]any{tokenReport("m", fullCounts()), tokenReport("m", invalid)},
			total:   100,
		},
		"two models leave the turn unpriced": {
			reports: []map[string]any{tokenReport("m", fullCounts()), tokenReport("n", fullCounts())},
			total:   200,
		},
	} {
		t.Run(name, func(t *testing.T) {
			outcome := newAccountingFixture(t, claudeShellAgentID, "0.120.1").settlePrompt(tc.reports...)
			require.NotNil(t, outcome.Usage)
			require.Equal(t, tc.total, outcome.Usage.TotalTokens)
			require.Equal(t, !tc.priced, outcome.Usage.PriceSuppressed)
			require.Equal(t, tc.priced, outcome.CurrentModelID == "m")
		})
	}
}

func TestTokenUsageSettlesAgentStartedTurn(t *testing.T) {
	f := newAccountingFixture(t, codexACPAgentID, "2.18.0")
	// An earlier cycle on another model must not affect this one.
	f.update(fixtureSession, codexState("idle", "gpt-old"))
	f.state("running", "")
	f.chunk(fixtureSession, "agent-1", "working")
	f.event(streams.EventTypeMessageChunk)
	f.update(fixtureSession, tokenReport("", fullCounts()))
	f.update(fixtureSession, codexState("idle", "gpt-qualified"))
	outcome := f.event(streams.EventTypeComplete)
	require.NotNil(t, outcome.Usage)
	require.Equal(t, int64(100), outcome.Usage.TotalTokens)
	require.False(t, outcome.Usage.PriceSuppressed)
	require.Equal(t, "gpt-qualified", outcome.CurrentModelID)

	require.Nil(t, f.settlePrompt().Usage, "settled tokens must not be counted again")
}

func TestTokenUsageAfterIdleJoinsNextTurn(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	require.Nil(t, f.settlePrompt().Usage)
	f.update(fixtureSession, tokenReport("m", fullCounts()))
	outcome := f.settlePrompt(tokenReport("m", fullCounts()))
	require.Equal(t, int64(200), outcome.Usage.TotalTokens)
	require.Equal(t, "m", outcome.CurrentModelID)
}

func TestTokenUsageAfterIdleCannotUseNextCodexModel(t *testing.T) {
	for name, afterPrompt := range map[string]bool{"while idle": false, "after the next prompt": true} {
		t.Run(name, func(t *testing.T) {
			f := newAccountingFixture(t, codexACPAgentID, "2.18.0")
			require.Nil(t, f.settlePrompt().Usage)
			if !afterPrompt {
				f.update(fixtureSession, tokenReport("", fullCounts()))
			}
			done, request := f.prompt()
			f.reply(request, map[string]any{"messageId": "user-1"})
			if afterPrompt {
				f.update(fixtureSession, tokenReport("", fullCounts()))
			}
			f.state("running", "")
			f.update(fixtureSession, codexState("idle", "gpt-next"))
			outcome := f.event(streams.EventTypeComplete)
			require.NoError(t, f.wait(done))
			require.Equal(t, int64(100), outcome.Usage.TotalTokens)
			require.True(t, outcome.Usage.PriceSuppressed)
		})
	}
}

func TestTokenUsageOperatorDenial(t *testing.T) {
	t.Setenv(tokenUsageDisableEnv+"_CLAUDE_ACP", "1")
	outcome := newAccountingFixture(t, claudeShellAgentID, "0.120.1").settlePrompt(tokenReport("m", fullCounts()))
	require.Nil(t, outcome.Usage)
}

func TestUnsupportedCostCurrencyMarksGap(t *testing.T) {
	outcome := newAccountingFixture(t, claudeShellAgentID, "0.120.1").settlePrompt(map[string]any{
		"sessionUpdate": "usage_update", "cost": map[string]any{"amount": 0.15, "currency": "EUR"},
	})
	require.NotNil(t, outcome.Usage)
	require.False(t, outcome.Usage.ProviderReportedCostPresent)
	require.Equal(t, "missing_counter_endpoint", outcome.Usage.CounterGapReason)
}
