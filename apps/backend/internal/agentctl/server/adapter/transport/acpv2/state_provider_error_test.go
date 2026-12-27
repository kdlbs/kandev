package acpv2

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

const claudeLimitMessage = "You've hit your 5-hour limit · resets 3:50am (UTC)"
const claudeObservedLimitMessage = "You've hit your 5-hour limit · resets 8pm (Europe/Prague) · out of usage credits"

func claudeLimitIdle() map[string]any {
	return map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "error",
		"error": map[string]any{
			"code": -32003, "message": claudeLimitMessage,
			"data": map[string]any{
				"errorKind": "rate_limit_error", "poolId": "private-pool",
				"meterId": "five_hour",
			},
		},
	}
}

func claudeObservedLimitIdle() map[string]any {
	return map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "error",
		"error": map[string]any{
			"code": -32003, "message": claudeObservedLimitMessage,
			"data": map[string]any{
				"poolId": "plan", "meterId": "five_hour",
				"resetsAt":  "2026-12-24T19:00:00.000Z",
				"errorKind": "rate_limit",
			},
		},
	}
}

func updateFixtureModel(f *wireFixture, model string) {
	f.t.Helper()
	f.update(fixtureSession, map[string]any{
		"sessionUpdate": "config_option_update", "configOptions": modelCatalogOptions(model, false),
	})
	require.Equal(f.t, model, f.event(streams.EventTypeSessionModels).CurrentModelID)
}

// @covers AC-AGENTS-ACP-V2-002.3
func TestClaudeLimitInAcceptedTurnReachesRouting(t *testing.T) {
	for _, order := range []string{"ack first", "idle first", "competing idle before ack"} {
		t.Run(order, func(t *testing.T) {
			f := newWireFixture(t)
			f.initialize()
			f.newSession(fixtureSession)
			updateFixtureModel(f, "model-a")
			done, request := f.prompt()
			ack := func() { f.reply(request, map[string]any{"messageId": "accepted"}) }
			if order == "ack first" {
				f.adapter.mu.Lock()
				started := f.adapter.turn.started
				f.adapter.mu.Unlock()
				ack()
				select {
				case <-started:
				case <-f.ctx.Done():
					t.Fatal("missing acknowledgement")
				}
			}
			f.state("running", "")
			f.update(fixtureSession, claudeLimitIdle())
			if order == "competing idle before ack" {
				f.state("idle", "error")
			}
			if order != "ack first" {
				// The settings event fences earlier idle frames and changes the live model before acknowledgement.
				updateFixtureModel(f, "model-b")
				ack()
			}
			failure := f.event(streams.EventTypeError)
			require.Equal(t, streams.ACPForegroundFailureMessage, failure.Error)
			require.Equal(t, "accepted", failure.OperationID)
			require.EqualValues(t, 27, failure.PromptGeneration)
			require.Equal(t, streams.PromptFailureDispositionRetainRuntime, failure.PromptFailureDisposition)
			err := f.wait(done)
			require.ErrorAs(t, err, new(*streams.ReportedPromptFailure))
			require.EqualError(t, err, streams.ACPForegroundFailureMessage)
			p := failure.ProviderError
			require.NotNil(t, p)
			require.Equal(t, claudeLimitMessage, p.Message)
			require.Equal(t, "claude-acp", p.ProviderID)
			require.Equal(t, "model-a", p.ModelID)
			require.Equal(t, -32003, p.RPCCode)
			require.Equal(t, "rate_limit_error", p.ErrorKind)
			encoded, err := json.Marshal(failure)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "private-pool")
			c := routingerr.Classify(p.RoutingInput(routingerr.PhasePromptSend, p.ProviderID, failure.Error))
			require.Equal(t, routingerr.CodeQuotaLimited, c.Code)
			require.Equal(t, routingerr.ClassHard, c.Class)
			require.True(t, c.FallbackAllowed)
			require.NotNil(t, c.ResetHint)
			require.Equal(t, "03:50", c.ResetHint.UTC().Format("15:04"))
			require.Equal(t, "claude.stderr.five_hour_limit.v1", c.ClassifierRule)
		})
	}
}

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12
func TestObservedClaudeFiveHourLimitInAcceptedTurnReachesQuotaRecovery(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)
	updateFixtureModel(f, "model-a")
	done, request := f.prompt()
	f.state("running", "")
	f.update(fixtureSession, claudeObservedLimitIdle())
	f.reply(request, map[string]any{"messageId": "accepted"})

	failure := f.event(streams.EventTypeError)
	require.Equal(t, streams.ACPForegroundFailureMessage, failure.Error)
	require.EqualValues(t, 27, failure.PromptGeneration)
	require.Equal(t, streams.PromptFailureDispositionRetainRuntime, failure.PromptFailureDisposition)
	require.ErrorAs(t, f.wait(done), new(*streams.ReportedPromptFailure))

	p := failure.ProviderError
	require.NotNil(t, p)
	require.Equal(t, streams.ProviderErrorSourceACPPrompt, p.Source)
	require.Equal(t, claudeObservedLimitMessage, p.Message)
	require.Equal(t, "claude-acp", p.ProviderID)
	require.Equal(t, "model-a", p.ModelID)
	require.Equal(t, -32003, p.RPCCode)
	require.Equal(t, "rate_limit", p.ErrorKind)

	classified := routingerr.Classify(p.RoutingInput(routingerr.PhasePromptSend, p.ProviderID, failure.Error))
	require.Equal(t, routingerr.CodeQuotaLimited, classified.Code)
	require.Equal(t, routingerr.ConfHigh, classified.Confidence)
	require.Equal(t, routingerr.ClassHard, classified.Class)
	require.True(t, classified.FallbackAllowed)
	require.Equal(t, "claude.stderr.five_hour_limit.v1", classified.ClassifierRule)
	require.NotNil(t, classified.ResetHint)

	prague, err := time.LoadLocation("Europe/Prague")
	require.NoError(t, err)
	observed := p.OccurredAt.In(prague)
	expectedReset := time.Date(observed.Year(), observed.Month(), observed.Day(), 20, 0, 0, 0, prague)
	if !expectedReset.After(p.OccurredAt) {
		expectedReset = expectedReset.AddDate(0, 0, 1)
	}
	require.True(t, expectedReset.Equal(*classified.ResetHint),
		"reset hint = %s, want %s", classified.ResetHint, expectedReset)
}

// @covers AC-AGENTS-ACP-V2-002.3
func TestWireProviderErrorIsolation(t *testing.T) {
	for _, mismatch := range []bool{false, true} {
		want := "ACP v2 agent reported a foreground error"
		if mismatch {
			want = "ACP v2 acknowledged a different user message"
		}
		t.Run(want, func(t *testing.T) {
			f := newWireFixture(t)
			f.initialize()
			f.newSession(fixtureSession)
			done, r := f.prompt()
			f.state("running", "")
			if mismatch {
				f.update(fixtureSession, map[string]any{
					"sessionUpdate": "user_message_chunk", "messageId": "other",
					"content": map[string]any{"type": "text", "text": "other"},
				})
				f.update(fixtureSession, claudeLimitIdle())
			} else {
				f.update(fixtureSession, map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "error"})
			}
			updateFixtureModel(f, "model-b")
			f.reply(r, map[string]any{"messageId": "accepted"})
			failure := f.event(streams.EventTypeError)
			require.Equal(t, want, failure.Error)
			require.Nil(t, failure.ProviderError)
			require.EqualError(t, f.wait(done), want)
		})
	}
}
