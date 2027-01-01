package sysprompt

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestHomeCardGuidanceRoutesChartRequestsToCard(t *testing.T) {
	got := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeHomeCardGuidance: true,
	})
	require.Contains(t, got, `"Show ... as bars/a chart" means a Home card, not chat.`)
	require.Contains(t, got, `Questions like "show me", "which", and "how many" get an answer in chat`)
	require.LessOrEqual(t, utf8.RuneCountInString(homeCardGuidanceSection), 1400)
}
