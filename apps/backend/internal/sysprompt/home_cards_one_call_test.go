package sysprompt

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHomeCardGuidanceUsesOneStepAndAnswersQuestionsInChat(t *testing.T) {
	got := FormatKandevContextWithOptions("task", "session", KandevContextOptions{IncludeHomeCardGuidance: true})
	for _, want := range []string{
		"Make a Home card with one create_home_card_kandev call",
		"Change a card with one check_home_card_kandev call and its complete source",
		"Questions like \"show me\", \"which\", and \"how many\" get an answer in chat",
		"Only something to keep and use becomes a card",
		"say \"done\" only when state is live",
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
