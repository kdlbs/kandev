package sysprompt

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHomeCardGuidanceUsesOneStepAndAnswersQuestionsInChat(t *testing.T) {
	got := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeHomeCardGuidance: true, WorkspaceID: "workspace-1",
	})
	for _, want := range []string{
		"Make a Home card with one create_home_card_kandev call",
		"Change a card with one check_home_card_kandev call and its complete source",
		"Questions like \"show me\", \"which\", and \"how many\" get an answer in chat",
		"\"Show ... as bars/a chart\" means a Home card, not chat.",
		"means a Home card, also in an empty workspace",
		"say \"done\" only when state is live",
		"For 'every morning' or 'every N minutes', call set_home_card_refresh_kandev. Cards can't send email; say so.",
		"Never stop at an empty starter for a custom tool.",
		"Use workspace_id workspace-1 for task, workflow and repository tools",
		"\"undo that\" means your latest change in this chat, also after a question",
	} {
		require.Contains(t, got, want)
	}
	for _, omitted := range []string{
		"apply_home_card_kandev reports it",
		"edit the draft by submitting its full source",
	} {
		require.NotContains(t, got, omitted)
	}
	require.LessOrEqual(t, len([]rune(homeCardGuidanceSection)), 1400)
}
