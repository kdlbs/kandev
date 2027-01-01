package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func (f *wireFixture) costOnlyModel(message string, amount float64) string {
	f.t.Helper()
	return f.settleAgentStarted(message, costReport(amount), idleState()).CurrentModelID
}

func TestChildModelDoesNotBlockRootStateMetadata(t *testing.T) {
	f := newAccountingFixture(t, codexACPAgentID, "2.18.0")
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.state("running", "")
	f.update(fixtureSession, childLaunch())
	f.event(streams.EventTypeToolCall)
	f.update("child-1", tokenReport("child-model", fullCounts()))
	f.update(fixtureSession, tokenReport("", fullCounts()))
	f.update(fixtureSession, codexState("idle", "root-model"))
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))

	require.Equal(t, "root-model", f.costOnlyModel("cost", 0.15))
}

func TestStateMetadataDoesNotReplaceAReportedModel(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.settleAgentStarted("named", tokenReport(reportedModel, fullCounts()), idleState())
	f.settleAgentStarted("unnamed", tokenReport("", fullCounts()), codexState("idle", reportedModel+"[1m]"))

	require.Equal(t, reportedModel, f.costOnlyModel("cost", 0.15))
}

func TestNewerStateMetadataReplacesOlderStateMetadata(t *testing.T) {
	f := newAccountingFixture(t, "other-acp", "1.0.0")
	first := f.settleAgentStarted("first", costReport(0.15), codexState("idle", "model-a"))
	require.Equal(t, "model-a", first.CurrentModelID)
	second := f.settleAgentStarted("second", costReport(0.21), codexState("idle", "model-b"))
	require.Equal(t, "model-b", second.CurrentModelID)
}

func TestSettlementAfterAModelChangeKeepsTheOldModelForgotten(t *testing.T) {
	f := newAccountingFixture(t, codexACPAgentID, "2.18.0")
	f.update(fixtureSession, modelSettings("opus"))
	f.event(streams.EventTypeSessionModels)
	done, request := f.prompt()
	f.state("running", "")
	f.update(fixtureSession, tokenReport("", fullCounts()))
	f.update(fixtureSession, codexState("idle", "old-model"))
	f.update(fixtureSession, modelSettings("sonnet"))
	f.event(streams.EventTypeSessionModels)
	f.reply(request, map[string]any{"messageId": "user-1"})
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))

	require.Empty(t, f.costOnlyModel("cost", 0.15))
}

func TestSameSessionResumeKeepsTheModelWhileTheSelectionHolds(t *testing.T) {
	for name, tc := range map[string]struct{ selected, want string }{
		"same selection":    {selected: "model-a", want: reportedModel},
		"changed selection": {selected: "model-b"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
			updateFixtureModel(f, "model-a")
			f.settleAgentStarted("named", tokenReport(reportedModel, fullCounts()), idleState())

			done := asyncCall(func() error { return f.adapter.ResumeSession(f.ctx, fixtureSession, nil) })
			request := f.read("session/resume")
			f.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
			f.reply(request, map[string]any{"configOptions": modelCatalogOptions(tc.selected, false)})
			require.NoError(t, f.wait(done))
			f.event(streams.EventTypeSessionStatus)
			f.event(streams.EventTypeSessionModels)

			outcome := f.settleAgentStarted("cost", costReport(0.15), idleState())
			// A restored session without a replayed amount only knows the endpoint.
			require.False(t, outcome.Usage.ProviderReportedCostPresent)
			require.True(t, outcome.Usage.ProviderReportedCostCumulativePresent)
			require.Equal(t, tc.want, outcome.CurrentModelID)
		})
	}
}

func TestReportedModelOfAnUnqualifiedAgentIsRemembered(t *testing.T) {
	f := newAccountingFixture(t, "other-acp", "1.0.0")
	named := f.settleAgentStarted("named", tokenReport("named-model", fullCounts()), idleState())
	require.Nil(t, named.Usage, "counts stay gated")

	require.Equal(t, "named-model", f.costOnlyModel("cost", 0.15))
}

func TestOperatorDenialIgnoresReportedModels(t *testing.T) {
	t.Setenv(tokenUsageDisableEnv+"_CLAUDE_ACP", "1")
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.settleAgentStarted("named", tokenReport(reportedModel, fullCounts()), idleState())

	require.Empty(t, f.costOnlyModel("cost", 0.15))
}

func TestCounterGapWithoutACostIsNotLabelled(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.settleAgentStarted("named", tokenReport(reportedModel, fullCounts()), idleState())
	outcome := f.settleAgentStarted("gap", map[string]any{
		"sessionUpdate": "usage_update", "cost": map[string]any{"amount": 0.15, "currency": "EUR"},
	}, idleState())

	require.NotEmpty(t, outcome.Usage.CounterGapReason)
	require.Empty(t, outcome.CurrentModelID)
}

func TestConflictingStateMetadataNamesNoModel(t *testing.T) {
	f := newAccountingFixture(t, "other-acp", "1.0.0")
	f.state("running", "")
	f.chunk(fixtureSession, "conflict", "working")
	f.event(streams.EventTypeMessageChunk)
	f.update(fixtureSession, codexState("running", "model-a"))
	f.update(fixtureSession, costReport(0.15))
	f.update(fixtureSession, codexState("idle", "model-b"))

	require.Empty(t, f.event(streams.EventTypeComplete).CurrentModelID)
}

func TestNewSessionForgetsTheModel(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.settleAgentStarted("named", tokenReport(reportedModel, fullCounts()), idleState())
	f.newSession(fixtureSession)

	require.Empty(t, f.costOnlyModel("cost", 0.15))
}
