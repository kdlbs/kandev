package shared

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestGenerateUnifiedDiffExactCounts(t *testing.T) {
	middle := strings.Repeat("unchanged\n", 2000)
	diff, exact := GenerateUnifiedDiffExact("before\n"+middle+"end", "after\n"+middle+"final", "a", 1)
	require.True(t, exact)
	require.Equal(t, streams.DiffQualityConfirmed, streams.ProviderDiffQuality(diff))
	additions, deletions, ok := streams.CountDiffLines(diff)
	require.True(t, ok)
	require.Equal(t, 2, additions)
	require.Equal(t, 2, deletions)
}

func TestGenerateUnifiedDiffExactBoundsLargeReplacement(t *testing.T) {
	var oldText, newText strings.Builder
	for index := 0; index < 600; index++ {
		fmt.Fprintf(&oldText, "old-%d\n", index)
		fmt.Fprintf(&newText, "new-%d\n", index)
	}
	diff, exact := GenerateUnifiedDiffExact(oldText.String(), newText.String(), "a", 1)
	require.False(t, exact)
	require.Contains(t, diff, "-old-0")
	require.Contains(t, diff, "+new-0")
}
