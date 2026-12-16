package streams

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeSessionNoticeStartupModelEvidence(t *testing.T) {
	notice := SessionNotice{
		AgentType: "codex-acp", Severity: SessionNoticeWarning,
		Title: "This session was recorded with model `a` but is resuming with `b`.",
		StartupModel: &SessionNoticeStartupModel{
			RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
		},
	}
	normalized, ok := NormalizeSessionNotice(notice)
	require.True(t, ok)
	require.NotNil(t, normalized.StartupModel)

	for name, evidence := range map[string]SessionNoticeStartupModel{
		"empty":        {RecordedModel: "", StartingModel: "gpt-6.1-sol"},
		"equal":        {RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.2-sol"},
		"whitespace":   {RecordedModel: "gpt 6.2", StartingModel: "gpt-6.1-sol"},
		"backtick":     {RecordedModel: "gpt`6.2", StartingModel: "gpt-6.1-sol"},
		"control char": {RecordedModel: "gpt\x006.2", StartingModel: "gpt-6.1-sol"},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := notice
			evidence := evidence
			candidate.StartupModel = &evidence
			normalized, ok := NormalizeSessionNotice(candidate)
			require.True(t, ok, "invalid evidence keeps the advisory")
			require.Nil(t, normalized.StartupModel)
		})
	}

	candidate := notice
	candidate.Severity = SessionNoticeError
	normalized, ok = NormalizeSessionNotice(candidate)
	require.True(t, ok)
	require.Nil(t, normalized.StartupModel, "only warnings can carry startup model evidence")

	condition := SessionNotice{
		AgentType: SessionNoticeCopilotAgent, Condition: SessionNoticeSkillBudget,
		Severity: SessionNoticeWarning, Description: "budget exceeded",
		StartupModel: &SessionNoticeStartupModel{
			RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
		},
	}
	normalized, ok = NormalizeSessionNotice(condition)
	require.True(t, ok)
	require.Nil(t, normalized.StartupModel, "condition notices never carry startup evidence")
}
