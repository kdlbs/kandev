package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

const reportedModel = "claude-opus-5-6"

func modelSettings(current string) map[string]any {
	return map[string]any{"sessionUpdate": "config_option_update", "configOptions": []any{map[string]any{
		"configId": "model", "category": "model", "name": "Model", "type": "select", "currentValue": current,
		"options": []any{map[string]any{"value": "opus", "name": "Opus"}, map[string]any{"value": "sonnet", "name": "Sonnet"}},
	}}}
}

func TestClaudeCostOnlyTurnKeepsTheLastRootModel(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.settlePrompt(tokenReport(reportedModel, fullCounts()), costReport(0.15))

	// An idle compaction is agent-started and reports cost without tokens.
	f.state("running", "")
	f.chunk(fixtureSession, "agent-1", "compacting")
	f.event(streams.EventTypeMessageChunk)
	f.update(fixtureSession, costReport(0.27))
	f.state("idle", "end_turn")
	idle := f.event(streams.EventTypeComplete)
	require.EqualValues(t, 1200, idle.Usage.ProviderReportedCostSubcents)
	require.Equal(t, reportedModel, idle.CurrentModelID)

	// A /compact the user sends settles through the prompt path.
	manual := f.settlePrompt(costReport(0.30))
	require.Equal(t, reportedModel, manual.CurrentModelID)
}

func TestClaudeCostOnlyTurnIgnoresChildModels(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, childLaunch())
	f.event(streams.EventTypeToolCall)
	f.update("child-1", tokenReport("claude-haiku-5-5", fullCounts()))
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))

	require.Empty(t, f.settlePrompt(costReport(0.15)).CurrentModelID)
}

func TestModelChangeForgetsTheLastRootModel(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.update(fixtureSession, modelSettings("opus"))
	f.event(streams.EventTypeSessionModels)
	f.settlePrompt(tokenReport(reportedModel, fullCounts()))
	f.update(fixtureSession, modelSettings("sonnet"))
	f.event(streams.EventTypeSessionModels)

	require.Empty(t, f.settlePrompt(costReport(0.15)).CurrentModelID)
}

// settleAgentStarted runs an agent-started turn that ends with the idle update.
func (f *wireFixture) settleAgentStarted(message string, report, idle map[string]any) streams.AgentEvent {
	f.t.Helper()
	f.state("running", "")
	f.chunk(fixtureSession, message, "working")
	f.event(streams.EventTypeMessageChunk)
	f.update(fixtureSession, report)
	f.update(fixtureSession, idle)
	return f.event(streams.EventTypeComplete)
}

func idleState() map[string]any {
	return map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn"}
}

func TestCostOnlyTurnModelIsProviderNeutral(t *testing.T) {
	for name, tc := range map[string]struct {
		agentID, version string
		earlier          map[string]any
		earlierIdle      map[string]any
		idle             map[string]any
		want             string
	}{
		"token report": {
			agentID: codexACPAgentID, version: "2.18.0",
			earlier: tokenReport("gpt-reported", fullCounts()), earlierIdle: idleState(),
			idle: idleState(), want: "gpt-reported",
		},
		"state metadata of a model-less report": {
			agentID: codexACPAgentID, version: "2.18.0",
			earlier: tokenReport("", fullCounts()), earlierIdle: codexState("idle", "gpt-quota"),
			idle: idleState(), want: "gpt-quota",
		},
		"state metadata of an agent without token reports": {
			agentID: "other-acp", version: "1.0.0",
			idle: codexState("idle", "other-model"), want: "other-model",
		},
		"a token report outranks later state metadata": {
			agentID: claudeShellAgentID, version: "0.120.1",
			earlier: tokenReport(reportedModel, fullCounts()), earlierIdle: idleState(),
			idle: codexState("idle", reportedModel+"[1m]"), want: reportedModel,
		},
		"no evidence": {agentID: "other-acp", version: "1.0.0", idle: idleState()},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAccountingFixture(t, tc.agentID, tc.version)
			if tc.earlier != nil {
				f.settleAgentStarted("earlier", tc.earlier, tc.earlierIdle)
			}
			outcome := f.settleAgentStarted("cost-only", costReport(0.15), tc.idle)
			require.NotNil(t, outcome.Usage)
			require.Equal(t, tc.want, outcome.CurrentModelID)
		})
	}
}
