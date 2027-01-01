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
		"Use create_home_card_kandev (starter or source)",
		"edit with check_home_card_kandev (full source)",
		"Answer show/which/how many questions in chat",
		"make a Home card",
		"only say done when live",
		"Use workspace_id workspace-1 for task, workflow and repository tools",
		"\"undo that\" means this chat's latest data change",
		"Cards cannot send email or schedule emails, reminders or automations yet",
	} {
		require.Contains(t, got, want)
	}
	for _, omitted := range []string{
		"apply_home_card_kandev reports it",
		"edit the draft by submitting its full source",
	} {
		require.NotContains(t, got, omitted)
	}
	require.LessOrEqual(t, len([]rune(homeCardGuidanceSection)), 1200)
}
