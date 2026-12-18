package streams

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProviderDiffQualityRejectsIncompleteHunks(t *testing.T) {
	t.Run("truncated added hunk is not confirmed and yields no content or totals", func(t *testing.T) {
		diff := "diff --git a/a b/a\n--- /dev/null\n+++ b/a\n@@ -0,0 +1,42 @@\n+one\n"
		require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(diff))
		additions, deletions, ok := CountDiffLines(diff)
		require.False(t, ok)
		require.Zero(t, additions)
		require.Zero(t, deletions)
		content, ok := CompleteAddedFileContent(diff)
		require.False(t, ok)
		require.Empty(t, content)
	})

	t.Run("truncated modified hunk suppresses counts", func(t *testing.T) {
		diff := "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,2 +1,2 @@\n-old\n+new\n"
		require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(diff))
		_, _, ok := CountDiffLines(diff)
		require.False(t, ok)
	})

	t.Run("hunk without file headers remains a snippet", func(t *testing.T) {
		diff := "@@ -1,1 +1,1 @@\n-old\n+new\n"
		require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(diff))
	})

	t.Run("malformed hunk header is not confirmed", func(t *testing.T) {
		diff := "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -x +1 @@\n-old\n+new\n"
		require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(diff))
		_, _, ok := CountDiffLines(diff)
		require.False(t, ok)
	})
}

func TestProviderDiffQualityCountsCompleteHunks(t *testing.T) {
	diff := "diff --git a/a b/a\n--- a/a\n+++ b/a\n" +
		"@@ -1,2 +1,2 @@\n-old\n+new\n context\n" +
		"@@ -10,2 +10,2 @@\n-old2\n+new2\n context2\n"
	require.Equal(t, DiffQualityConfirmed, ProviderDiffQuality(diff))
	additions, deletions, ok := CountDiffLines(diff)
	require.True(t, ok)
	require.Equal(t, 2, additions)
	require.Equal(t, 2, deletions)
}

func TestCompleteAddedFileContentRequiresCompleteSingleHunk(t *testing.T) {
	complete := "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n@@ -0,0 +1,2 @@\n+one\n+two\n"
	content, ok := CompleteAddedFileContent(complete)
	require.True(t, ok)
	require.Equal(t, "one\ntwo\n", content)
	require.Equal(t, 2, CountContentLines(content))

	noNewline := "diff --git a/b b/b\nnew file mode 100644\n--- /dev/null\n+++ b/b\n@@ -0,0 +1,1 @@\n+only\n\\ No newline at end of file\n"
	content, ok = CompleteAddedFileContent(noNewline)
	require.True(t, ok)
	require.Equal(t, "only", content)

	withContext := "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,2 +1,2 @@\n-old\n+new\n context\n"
	content, ok = CompleteAddedFileContent(withContext)
	require.False(t, ok)
	require.Empty(t, content)

	onlyOneOfTwo := "diff --git a/a b/a\n--- /dev/null\n+++ b/a\n@@ -0,0 +1,2 @@\n+one\n"
	content, ok = CompleteAddedFileContent(onlyOneOfTwo)
	require.False(t, ok)
	require.Empty(t, content)
	require.True(t, strings.Contains(complete, "+two"))
}

func TestProviderDiffQualityRejectsOverlappingHunks(t *testing.T) {
	header := "diff --git a/a b/a\n--- a/a\n+++ b/a\n"
	hunk := "@@ -1,2 +1,2 @@\n-old\n+new\n context\n"

	duplicated := header + hunk + hunk
	require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(duplicated))
	_, _, ok := CountDiffLines(duplicated)
	require.False(t, ok)

	partial := header + hunk + "@@ -2,2 +2,2 @@\n-old2\n+new2\n context2\n"
	require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(partial))
	_, _, ok = CountDiffLines(partial)
	require.False(t, ok)

	adjacent := header + hunk + "@@ -4,1 +4,1 @@\n-old2\n+new2\n"
	require.Equal(t, DiffQualityConfirmed, ProviderDiffQuality(adjacent))
	additions, deletions, ok := CountDiffLines(adjacent)
	require.True(t, ok)
	require.Equal(t, 2, additions)
	require.Equal(t, 2, deletions)

	multiFile := header + hunk + "diff --git a/b b/b\n--- a/b\n+++ b/b\n" + hunk
	require.Equal(t, DiffQualityConfirmed, ProviderDiffQuality(multiFile))
	additions, deletions, ok = CountDiffLines(multiFile)
	require.True(t, ok)
	require.Equal(t, 2, additions)
	require.Equal(t, 2, deletions)
}

func TestCompleteAddedFileContentRejectsDuplicateHunks(t *testing.T) {
	hunk := "@@ -0,0 +1,1 @@\n+one\n"
	diff := "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n" + hunk + hunk
	content, ok := CompleteAddedFileContent(diff)
	require.False(t, ok)
	require.Empty(t, content)
}
