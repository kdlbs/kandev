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

func TestProviderDiffQualityRejectsRepeatedFileSectionHunks(t *testing.T) {
	header := "diff --git a/a b/a\n--- a/a\n+++ b/a\n"
	hunk := "@@ -1,1 +1,1 @@\n-old\n+new\n"
	require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(header+hunk+header+hunk))
	require.Equal(t, DiffQualityConfirmed,
		ProviderDiffQuality(header+hunk+"diff --git a/b b/b\n--- a/b\n+++ b/b\n"+hunk))
}

func TestProviderDiffQualityRejectsInvalidZeroStartHunk(t *testing.T) {
	diff := "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -0 +1 @@\n-old\n+new\n"
	require.Equal(t, DiffQualitySnippet, ProviderDiffQuality(diff))
	_, _, ok := CountDiffLines(diff)
	require.False(t, ok)
}

func TestCompleteAddedFileContentRejectsInsertionOrigin(t *testing.T) {
	diff := "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n@@ -10,0 +11 @@\n+one\n"
	content, ok := CompleteAddedFileContent(diff)
	require.False(t, ok)
	require.Empty(t, content)
}

func TestMergeMutationDiffReplacesSameTextAtDifferentPosition(t *testing.T) {
	first := FileMutation{Type: MutationPatch}
	first.SetDiff("diff --git a/a b/a\n--- a/a\n+++ b/a\n"+
		"@@ -1,3 +1,3 @@\n context\n-old\n+new\n context2\n", DiffQualityConfirmed)
	first.SetCounts(1, 1)
	second := FileMutation{Type: MutationPatch}
	second.SetDiff("diff --git a/a b/a\n--- a/a\n+++ b/a\n"+
		"@@ -20,1 +20,1 @@\n-old\n+new\n", DiffQualityConfirmed)
	mergeFileMutation(&first, second)
	require.Contains(t, first.Diff, "@@ -20,1 +20,1 @@")
	require.Nil(t, first.Additions)
	require.Nil(t, first.Deletions)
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

func TestApplyModifyFileSnapshotDoesNotBindPathlessBodyToFirstTarget(t *testing.T) {
	for _, order := range [][2]string{{"a.ts", "b.ts"}, {"b.ts", "a.ts"}} {
		payload := NewModifyFile("", []FileMutation{{
			Type:      MutationReplace,
			Content:   "UNSCOPED BODY\n",
			LineCount: testIntPtr(1),
		}})
		groups := make([]FileMutationGroup, 0, 2)
		for _, path := range order {
			groups = append(groups, FileMutationGroup{
				Path: path,
				Mutations: []FileMutation{{
					Type: MutationPatch,
					Diff: "diff --git a/" + path + " b/" + path + "\n--- a/" + path + " +++ b/" + path + "\n@@ -1,1 +1,1 @@\n-old\n+new\n",
				}},
			})
		}
		ApplyModifyFileSnapshot(payload.ModifyFile(), groups)
		mf := payload.ModifyFile()
		require.True(t, mf.Omitted)
		require.Equal(t, order[0], mf.FilePath)
		require.Len(t, mf.Mutations, 2)
		for _, mutation := range mf.Mutations {
			require.NotContains(t, mutation.Content, "UNSCOPED BODY")
			require.Nil(t, mutation.LineCount)
			require.NotEmpty(t, mutation.FilePath)
		}
	}

	payload := NewModifyFile("", []FileMutation{{
		Type:      MutationReplace,
		Content:   "BODY\n",
		LineCount: testIntPtr(1),
	}})
	ApplyModifyFileSnapshot(payload.ModifyFile(), []FileMutationGroup{{
		Path:      "a.ts",
		Mutations: []FileMutation{{Type: MutationPatch}},
	}})
	require.Equal(t, "a.ts", payload.ModifyFile().FilePath)
	require.False(t, payload.ModifyFile().Omitted)
	require.Equal(t, "BODY\n", payload.ModifyFile().Mutations[0].Content)
}

func TestApplyModifyFileSnapshotWithholdsTotalsAcrossGroups(t *testing.T) {
	confirmed := "diff --git a/a.ts b/a.ts\n--- a/a.ts\n+++ b/a.ts\n@@ -1,2 +1,2 @@\n-old\n+new\n context\n"
	payload := NewModifyFile("a.ts", []FileMutation{{
		Type:      MutationPatch,
		FilePath:  "a.ts",
		Diff:      confirmed,
		Additions: testIntPtr(1),
		Deletions: testIntPtr(1),
	}})
	payload.ModifyFile().Mutations[0].SetDiff(confirmed, DiffQualityConfirmed)
	snippet := FileMutation{Type: MutationPatch}
	snippet.SetDiff("@@ -1,2 +1,2 @@\n-old\n+new\n", DiffQualitySnippet)
	ApplyModifyFileSnapshot(payload.ModifyFile(), []FileMutationGroup{{
		Path:      "a.ts",
		Mutations: []FileMutation{snippet, snippet},
	}})
	mutations := payload.ModifyFile().Mutations
	require.Len(t, mutations, 2)
	require.Contains(t, mutations[0].Diff, " context")
	for _, mutation := range mutations {
		require.Nil(t, mutation.Additions)
		require.Nil(t, mutation.Deletions)
		require.Nil(t, mutation.LineCount)
	}
}

func TestCompleteAddedFileContentRejectsDuplicateHunks(t *testing.T) {
	hunk := "@@ -0,0 +1,1 @@\n+one\n"
	diff := "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n" + hunk + hunk
	content, ok := CompleteAddedFileContent(diff)
	require.False(t, ok)
	require.Empty(t, content)
}
