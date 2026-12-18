package acp

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func codexChanges(change map[string]any) map[string]any {
	return map[string]any{"changes": map[string]any{"src/a.ts": change}}
}

func TestCodexDiffHunkValidation(t *testing.T) {
	t.Run("truncated added file claims no content or totals", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": codexChanges(map[string]any{
				"unified_diff": "diff --git a/src/a.ts b/src/a.ts\nnew file mode 100644\n--- /dev/null\n+++ b/src/a.ts\n@@ -0,0 +1,42 @@\n+one\n",
			}),
		})
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.MutationCreate, mutation.Type)
		require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
		require.Empty(t, mutation.Content)
		require.Nil(t, mutation.LineCount)
		require.Nil(t, mutation.Additions)
		require.Nil(t, mutation.Deletions)
	})

	t.Run("complete added file keeps verified body and totals", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": codexChanges(map[string]any{
				"unified_diff": "diff --git a/src/a.ts b/src/a.ts\nnew file mode 100644\n--- /dev/null\n+++ b/src/a.ts\n@@ -0,0 +1,2 @@\n+one\n+two\n",
			}),
		})
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.MutationCreate, mutation.Type)
		require.Equal(t, streams.DiffQualityConfirmed, mutation.DiffQuality())
		require.Equal(t, "one\ntwo\n", mutation.Content)
		require.NotNil(t, mutation.LineCount)
		require.Equal(t, 2, *mutation.LineCount)
		require.NotNil(t, mutation.Additions)
		require.Equal(t, 2, *mutation.Additions)
		require.NotNil(t, mutation.Deletions)
		require.Zero(t, *mutation.Deletions)
	})

	t.Run("zero-context leading insertion is not a complete write", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": codexChanges(map[string]any{
				"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -0,0 +1,2 @@\n+one\n+two\n",
			}),
		})
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.MutationPatch, mutation.Type)
		require.Empty(t, mutation.Content)
		require.Nil(t, mutation.LineCount)
	})

	t.Run("zero-context first-line deletion is not a file delete", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": codexChanges(map[string]any{
				"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1 +0,0 @@\n-gone\n",
			}),
		})
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.MutationPatch, mutation.Type)
	})

	t.Run("truncated modification suppresses inferred totals", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": codexChanges(map[string]any{
				"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,2 +1,2 @@\n-old\n+new\n",
			}),
		})
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
		require.Nil(t, mutation.Additions)
		require.Nil(t, mutation.Deletions)
	})
}

func TestCodexSnapshotPreservesRicherContext(t *testing.T) {
	n := NewNormalizer("codex-acp")
	payload := n.NormalizeToolCall("edit", map[string]any{"kind": "edit"})
	contextless := "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-old\n+new\n"
	contextual := "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,2 +1,2 @@\n-old\n+new\n context\n"
	for _, diff := range []string{contextless, contextual, contextless} {
		n.EnrichFromToolCallUpdate(payload, nil, nil, codexChanges(map[string]any{
			"type": "modify", "unified_diff": diff,
		}), nil)
	}
	mutation := payload.ModifyFile().Mutations[0]
	require.Equal(t, streams.DiffQualityConfirmed, mutation.DiffQuality())
	require.Contains(t, mutation.Diff, " context")
	require.NotNil(t, mutation.Additions)
	require.Equal(t, 1, *mutation.Additions)
	require.NotNil(t, mutation.Deletions)
	require.Equal(t, 1, *mutation.Deletions)
}

func TestCodexSharedSourcePathSuppressesTotals(t *testing.T) {
	n := NewNormalizer("codex-acp")
	diff := "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-old\n+new\n"
	payload := n.NormalizeToolCall("edit", map[string]any{
		"kind": "edit",
		"raw_input": map[string]any{"changes": map[string]any{
			"src/a.ts": map[string]any{"type": "modify", "old_path": "src/shared.ts", "unified_diff": diff},
			"src/b.ts": map[string]any{"type": "modify", "old_path": "src/shared.ts", "unified_diff": diff},
		}},
	})
	mf := payload.ModifyFile()
	require.Equal(t, "src/shared.ts", mf.FilePath)
	require.Len(t, mf.Mutations, 2)
	for _, mutation := range mf.Mutations {
		require.Nil(t, mutation.Additions)
		require.Nil(t, mutation.Deletions)
	}
}
