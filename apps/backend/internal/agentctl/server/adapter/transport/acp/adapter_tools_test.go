package acp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestLocationsArgsFromACP(t *testing.T) {
	args := locationsArgsFromACP([]acp.ToolCallLocation{
		{Path: "/workspace/src/index.ts"},
	})
	if args == nil {
		t.Fatal("expected args map")
	}
	if got, _ := args[keyPath].(string); got != "/workspace/src/index.ts" {
		t.Fatalf("path = %q, want /workspace/src/index.ts", got)
	}
}

func TestToolCallUpdateSupplemental(t *testing.T) {
	tcu := &acp.SessionToolCallUpdate{
		Locations: []acp.ToolCallLocation{
			{Path: "/workspace/src/index.ts"},
		},
	}

	supplemental := toolCallUpdateSupplemental(tcu)
	if supplemental == nil {
		t.Fatal("expected supplemental map")
	}
	if got, _ := supplemental["path"].(string); got != "/workspace/src/index.ts" {
		t.Fatalf("path = %q, want /workspace/src/index.ts", got)
	}

	n := NewNormalizer("")
	payload := n.NormalizeToolCall("read", map[string]any{
		"kind":      "read",
		"raw_input": map[string]any{},
	})
	n.UpdatePayloadInput(payload, nil, supplemental)
	if got := payload.ReadFile().FilePath; got != "/workspace/src/index.ts" {
		t.Fatalf("ReadFile.FilePath = %q, want /workspace/src/index.ts", got)
	}

	searchPayload := n.NormalizeToolCall("search", map[string]any{
		"kind":      "search",
		"raw_input": map[string]any{},
	})
	n.UpdatePayloadInput(searchPayload, nil, supplemental)
	if got := searchPayload.CodeSearch().Path; got != "/workspace/src/index.ts" {
		t.Fatalf("CodeSearch.Path = %q, want /workspace/src/index.ts", got)
	}
}

// @covers AC-AGENTS-AGENT-PLAN-STREAM-COALESCING-001.1
func TestConvertToolCallResultUpdateAgentPlanCarriesToolCallID(t *testing.T) {
	adapter := newTestAdapter()
	t.Cleanup(func() { _ = adapter.Close() })

	adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
		ToolCallId: "plan-call-1",
		RawInput:   map[string]any{"plan": "# Plan\n\n1. Read"},
	})

	event := <-adapter.updatesCh
	if event.Type != streams.EventTypeAgentPlan {
		t.Fatalf("event type = %q, want %q", event.Type, streams.EventTypeAgentPlan)
	}
	if event.ToolCallID != "plan-call-1" {
		t.Fatalf("tool call id = %q, want plan-call-1", event.ToolCallID)
	}
}

func TestPathFromLocationSlice(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name: "[]any shape from initial tool_call",
			input: []any{
				map[string]any{"path": "/a.go"},
			},
			want: "/a.go",
		},
		{
			name: "[]map[string]any shape from tool_call_update supplemental",
			input: []map[string]any{
				{"path": "/b.go"},
			},
			want: "/b.go",
		},
		{name: "empty slice", input: []any{}, want: ""},
		{name: "nil", input: nil, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathFromLocationSlice(tt.input); got != tt.want {
				t.Fatalf("pathFromLocationSlice() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFileToolSequence(t *testing.T) {
	t.Run("interleaved calls keep own snapshots and diff precedence", func(t *testing.T) {
		adapter := newTestAdapterForAgent("opencode-acp")
		t.Cleanup(func() { _ = adapter.Close() })
		adapter.convertToolCallUpdate("session-1", &acp.SessionUpdateToolCall{
			ToolCallId: "edit-a",
			Title:      "Edit",
			Kind:       acp.ToolKind("edit"),
			Status:     acp.ToolCallStatus("pending"),
			RawInput: map[string]any{
				"filePath": "/workspace/src/a.ts", "oldString": "old", "newString": "new",
			},
		})
		writeEvent := adapter.convertToolCallUpdate("session-1", &acp.SessionUpdateToolCall{
			ToolCallId: "write-b",
			Title:      "Write",
			Kind:       acp.ToolKind("edit"),
			Status:     acp.ToolCallStatus("pending"),
			Name:       strPtr("write"),
			RawInput: map[string]any{
				"filePath": "/workspace/result.txt", "content": "",
			},
		})
		require.NotNil(t, writeEvent)
		require.Equal(t, "write-b", writeEvent.ToolCallID)
		wb := writeEvent.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", wb.FilePath)
		require.NotNil(t, wb.Mutations[0].LineCount)
		require.Equal(t, 0, *wb.Mutations[0].LineCount)

		oldText := "old\ncontext"
		event := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "edit-a",
			Content: []acp.ToolCallContent{{
				Diff: &acp.ToolCallContentDiff{Path: "/workspace/src/a.ts", OldText: &oldText, NewText: "new\ncontext"},
			}},
		})
		require.NotNil(t, event)
		ma := event.NormalizedPayload.ModifyFile().Mutations[0]
		require.Equal(t, streams.DiffQualityConfirmed, ma.DiffQuality())
		require.Contains(t, ma.Diff, "+new")
		require.NotNil(t, ma.Additions)
		require.Equal(t, 1, *ma.Additions)

		// A repeated generated preview does not downgrade the confirmed diff.
		repeated := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "edit-a",
			RawInput: map[string]any{
				"filePath": "/workspace/src/a.ts", "oldString": "old", "newString": "new",
			},
		})
		require.Equal(t, streams.DiffQualityConfirmed, repeated.NormalizedPayload.ModifyFile().Mutations[0].DiffQuality())
		require.Contains(t, repeated.NormalizedPayload.ModifyFile().Mutations[0].Diff, "context")

		// A status-only completion preserves the confirmed snapshot.
		completed := acp.ToolCallStatus("completed")
		done := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "edit-a", Status: &completed,
		})
		kept := done.NormalizedPayload.ModifyFile().Mutations[0]
		require.Equal(t, ma.Diff, kept.Diff)
		require.Equal(t, ma.Additions, kept.Additions)

		// The interleaved write kept its own scope and empty body.
		writeDone := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "write-b", Status: &completed,
		})
		bf := writeDone.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", bf.FilePath)
		require.NotNil(t, bf.Mutations[0].LineCount)
		require.Equal(t, 0, *bf.Mutations[0].LineCount)
		require.Equal(t, "replace", string(bf.Mutations[0].Type))
	})

	t.Run("failed update keeps scope and error and suppresses totals", func(t *testing.T) {
		adapter := newTestAdapterForAgent("claude-acp")
		t.Cleanup(func() { _ = adapter.Close() })
		adapter.convertToolCallUpdate("session-1", &acp.SessionUpdateToolCall{
			ToolCallId: "edit-fail",
			Title:      "Edit",
			Kind:       acp.ToolKind("edit"),
			Status:     acp.ToolCallStatus("pending"),
			Meta:       map[string]any{"claudeCode": map[string]any{"toolName": "Write"}},
			RawInput:   map[string]any{"file_path": "/workspace/src/failed.ts", "content": "a\nb\n"},
		})
		failed := acp.ToolCallStatus("failed")
		event := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "edit-fail",
			Status:     &failed,
			RawOutput:  "permission denied",
		})
		mf := event.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/src/failed.ts", mf.FilePath)
		require.Equal(t, "permission denied", mf.Error)
		require.Nil(t, mf.Mutations[0].LineCount)
		require.Equal(t, "a\nb\n", mf.Mutations[0].Content)
	})

	t.Run("multi-file snapshot replaces entries in stable order with own bodies", func(t *testing.T) {
		adapter := newTestAdapterForAgent("codex-acp")
		t.Cleanup(func() { _ = adapter.Close() })
		adapter.convertToolCallUpdate("session-1", &acp.SessionUpdateToolCall{
			ToolCallId: "multi",
			Title:      "Edit",
			Kind:       acp.ToolKind("edit"),
			Status:     acp.ToolCallStatus("pending"),
			RawInput:   map[string]any{"changes": map[string]any{}},
		})
		first := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "multi",
			RawInput: map[string]any{
				"changes": map[string]any{
					"test/a.ts": map[string]any{
						"unified_diff": "diff --git a/test/a.ts b/test/a.ts\n--- a/test/a.ts\n+++ b/test/a.ts\n@@ -1,1 +1,1 @@\n-test-old-1\n+test-new-1\n",
					},
					"src/a.ts": map[string]any{
						"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-src-old-1\n+src-new-1\n",
					},
				},
			},
		})
		mutations := first.NormalizedPayload.ModifyFile().Mutations
		require.Len(t, mutations, 2)
		require.Equal(t, "src/a.ts", mutations[0].FilePath)
		require.Equal(t, "test/a.ts", mutations[1].FilePath)
		require.Contains(t, mutations[0].Diff, "src-new-1")
		require.NotContains(t, mutations[0].Diff, "test-new-1")
		require.Contains(t, mutations[1].Diff, "test-new-1")
		require.NotContains(t, mutations[1].Diff, "src-new-1")

		// Repeated snapshot with reversed map order and changed bodies replaces
		// existing targets in place instead of appending duplicates.
		second := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "multi",
			RawInput: map[string]any{
				"changes": map[string]any{
					"src/a.ts": map[string]any{
						"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-src-old-2\n+src-new-2\n",
					},
					"test/a.ts": map[string]any{
						"unified_diff": "diff --git a/test/a.ts b/test/a.ts\n--- a/test/a.ts\n+++ b/test/a.ts\n@@ -1,1 +1,1 @@\n-test-old-2\n+test-new-2\n",
					},
					"src/new-name.ts": map[string]any{
						"type":     "rename",
						"new_path": "src/final.ts",
						"unified_diff": "diff --git a/src/new-name.ts b/src/final.ts\n" +
							"rename from src/new-name.ts\nrename to src/final.ts\n",
					},
				},
			},
		})
		mutations = second.NormalizedPayload.ModifyFile().Mutations
		require.Len(t, mutations, 3)
		require.Equal(t, "src/a.ts", mutations[0].FilePath)
		require.Equal(t, "test/a.ts", mutations[1].FilePath)
		require.Equal(t, "src/new-name.ts", mutations[2].FilePath)
		require.Equal(t, "src/final.ts", mutations[2].NewPath)
		require.Equal(t, streams.MutationRename, mutations[2].Type)
		require.Contains(t, mutations[0].Diff, "src-new-2")
		require.NotContains(t, mutations[0].Diff, "src-new-1")
		require.Contains(t, mutations[1].Diff, "test-new-2")
	})
}

func TestMergeModifyFileContentsRejectsAmbiguousPathlessBody(t *testing.T) {
	explicit := acp.ToolCallContent{Diff: &acp.ToolCallContentDiff{Path: "b", NewText: "B"}}
	pathless := acp.ToolCallContent{Diff: &acp.ToolCallContentDiff{NewText: "UNKNOWN"}}
	for name, contents := range map[string][]acp.ToolCallContent{
		"explicit first": {explicit, pathless},
		"pathless first": {pathless, explicit},
	} {
		t.Run(name, func(t *testing.T) {
			mf := &streams.ModifyFilePayload{
				FilePath:  "a",
				Mutations: []streams.FileMutation{{Type: streams.MutationPatch}},
			}
			mergeModifyFileContents(mf, contents)
			require.True(t, mf.Omitted)
			require.Equal(t, "a", mf.FilePath)
			require.Len(t, mf.Mutations, 2)
			byTarget := make(map[string]streams.FileMutation, len(mf.Mutations))
			for _, mutation := range mf.Mutations {
				target := mutation.FilePath
				if target == "" {
					target = mf.FilePath
				}
				byTarget[target] = mutation
				require.NotContains(t, mutation.Content, "UNKNOWN")
				require.NotContains(t, mutation.Diff, "UNKNOWN")
			}
			require.Equal(t, streams.MutationPatch, byTarget["a"].Type)
			require.Equal(t, streams.MutationCreate, byTarget["b"].Type)
			require.Equal(t, "B", byTarget["b"].Content)
		})
	}
}

func TestACPDiffMutationBoundsAndSnippetQuality(t *testing.T) {
	mid := strings.Repeat("unchanged\n", 2000)
	oldText := "before\n" + mid + "end"
	newText := "after\n" + mid + "final"
	mutation := acpDiffMutation("a", &acp.ToolCallContentDiff{Path: "a", OldText: &oldText, NewText: newText})
	require.Equal(t, streams.DiffQualityConfirmed, mutation.DiffQuality())
	require.NotNil(t, mutation.Additions)
	require.NotNil(t, mutation.Deletions)
	require.Equal(t, 2, *mutation.Additions)
	require.Equal(t, 2, *mutation.Deletions)

	oldShort, newShort := "old", "new"
	snippet := acpDiffMutation("a", &acp.ToolCallContentDiff{Path: "a", OldText: &oldShort, NewText: newShort})
	require.Equal(t, streams.DiffQualitySnippet, snippet.DiffQuality())
	require.Nil(t, snippet.Additions)
	require.Nil(t, snippet.Deletions)

	var oldLarge, newLarge strings.Builder
	for index := 0; index < 600; index++ {
		fmt.Fprintf(&oldLarge, "old-%d\n", index)
		fmt.Fprintf(&newLarge, "new-%d\n", index)
	}
	fallbackOld, fallbackNew := oldLarge.String(), newLarge.String()
	fallback := acpDiffMutation("a", &acp.ToolCallContentDiff{Path: "a", OldText: &fallbackOld, NewText: fallbackNew})
	require.NotEmpty(t, fallback.Diff)
	require.Equal(t, streams.DiffQualityGenerated, fallback.DiffQuality())
	require.Nil(t, fallback.Additions)
	require.Nil(t, fallback.Deletions)
}

func TestMergeModifyFileContentsPreservesRicherContext(t *testing.T) {
	mf := &streams.ModifyFilePayload{}
	for _, context := range []string{"line1\n", ""} {
		oldText := context + "old"
		newText := context + "new"
		mergeModifyFileContents(mf, []acp.ToolCallContent{{
			Diff: &acp.ToolCallContentDiff{Path: "a", OldText: &oldText, NewText: newText},
		}})
	}
	require.Len(t, mf.Mutations, 1)
	require.Contains(t, mf.Mutations[0].Diff, "line1")
	require.Equal(t, streams.DiffQualityConfirmed, mf.Mutations[0].DiffQuality())
	require.NotNil(t, mf.Mutations[0].Additions)
	require.Equal(t, 1, *mf.Mutations[0].Additions)
}
