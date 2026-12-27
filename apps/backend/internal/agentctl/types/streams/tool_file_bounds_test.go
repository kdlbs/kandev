package streams

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func testIntPtr(value int) *int { return &value }

func TestFileToolBounds(t *testing.T) {
	large := strings.Repeat("secret-body\n", 150000)
	payload := NewModifyFile("src/a.ts", []FileMutation{
		{
			Type: MutationPatch, FilePath: "src/a.ts",
			Diff:      "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-old-a\n+new-a\n",
			Additions: testIntPtr(1), Deletions: testIntPtr(1),
		},
		{
			Type: MutationReplace, FilePath: "src/large.ts",
			Content: large, LineCount: testIntPtr(1),
		},
		{
			Type: MutationDelete, FilePath: "src/c.ts",
			Diff: "diff --git a/src/c.ts b/src/c.ts\ndeleted file mode 100644\n--- a/src/c.ts\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-old-c\n",
		},
	})
	CanonicalizeModifyFileTargets(payload.ModifyFile())
	sourceBefore, err := json.Marshal(payload)
	require.NoError(t, err)

	event := AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "complete", NormalizedPayload: payload}
	prepared := PrepareToolEventWithLimit(event, allToolTestLimit)
	mf := prepared.NormalizedPayload.ModifyFile()
	require.Equal(t, "src/a.ts", mf.FilePath)
	require.True(t, mf.Omitted)
	require.Len(t, mf.Mutations, 2)
	require.Equal(t, "src/a.ts", mf.Mutations[0].FilePath)
	require.Equal(t, "src/c.ts", mf.Mutations[1].FilePath)
	require.NotContains(t, mf.Mutations[0].Diff, "secret-body")
	require.NotContains(t, mf.Mutations[1].Diff, "secret-body")
	require.True(t, allToolHasTruncationMarker(prepared))
	require.Equal(t, prepared, PrepareToolEventWithLimit(prepared, allToolTestLimit), "preparation must be idempotent")

	sourceAfter, err := json.Marshal(payload)
	require.NoError(t, err)
	require.Equal(t, string(sourceBefore), string(sourceAfter), "source payload mutated")

	encoded, err := json.Marshal(prepared.NormalizedPayload)
	require.NoError(t, err)
	var restored NormalizedPayload
	require.NoError(t, json.Unmarshal(encoded, &restored))
	require.True(t, restored.ModifyFile().Omitted)
	require.Len(t, restored.ModifyFile().Mutations, 2)
	require.Equal(t, "src/a.ts", restored.ModifyFile().Mutations[0].FilePath)
	require.Equal(t, "src/c.ts", restored.ModifyFile().Mutations[1].FilePath)
	require.NotNil(t, restored.ModifyFile().Mutations[0].Additions)
	require.Equal(t, 1, *restored.ModifyFile().Mutations[0].Additions)
}

func TestFileToolBoundsOverMutationLimit(t *testing.T) {
	mutations := make([]FileMutation, 0, toolDisplayMutations+2)
	for index := 0; index < toolDisplayMutations+2; index++ {
		mutations = append(mutations, FileMutation{
			Type:     MutationPatch,
			FilePath: "src/" + string(rune('a'+index%26)) + ".ts",
			Diff:     "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,1 +1,1 @@\n-old\n+new\n",
		})
	}
	payload := NewModifyFile("src/a.ts", mutations)
	prepared := PrepareToolEvent(AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "complete", NormalizedPayload: payload})
	mf := prepared.NormalizedPayload.ModifyFile()
	require.True(t, mf.Omitted)
	require.Len(t, mf.Mutations, toolDisplayMutations)
	notice := false
	for _, item := range prepared.ToolCallContents {
		if item.Content != nil && item.Content.Text == toolOmissionNotice {
			notice = true
		}
	}
	require.True(t, notice)
}

func TestFileToolBoundsOmitTruncatedActionablePaths(t *testing.T) {
	longPath := "src/" + strings.Repeat("segment/", 1000) + "file.ts"
	payload := NewModifyFile("src/a.ts", []FileMutation{{
		Type: MutationReplace, Content: "body", LineCount: testIntPtr(1),
	}})
	prepared := PrepareToolEvent(AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "complete", NormalizedPayload: payload})
	require.Equal(t, "src/a.ts", prepared.NormalizedPayload.ModifyFile().FilePath)

	explicit := NewModifyFile("src/a.ts", []FileMutation{{
		Type: MutationPatch, FilePath: longPath,
		Diff: "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,1 +1,1 @@\n-old\n+new\n",
	}})
	// Parent remains usable when a sibling path is bounded.
	prepared = PrepareToolEvent(AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "complete", NormalizedPayload: explicit})
	require.Equal(t, "src/a.ts", prepared.NormalizedPayload.ModifyFile().FilePath)
	require.True(t, prepared.NormalizedPayload.ModifyFile().Omitted)

	parentLong := NewModifyFile(longPath, []FileMutation{{Type: MutationPatch}})
	prepared = PrepareToolEvent(AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "complete", NormalizedPayload: parentLong})
	require.Empty(t, prepared.NormalizedPayload.ModifyFile().FilePath)
	require.True(t, prepared.NormalizedPayload.ModifyFile().Omitted)
}

func TestFileToolBoundsSuppressFailedTotals(t *testing.T) {
	payload := NewModifyFile("src/a.ts", []FileMutation{{
		Type:      MutationPatch,
		Diff:      "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-old\n+new\n",
		Additions: testIntPtr(1), Deletions: testIntPtr(1), LineCount: testIntPtr(2),
	}})
	prepared := PrepareToolEvent(AgentEvent{Type: EventTypeToolUpdate, ToolStatus: "error", NormalizedPayload: payload})
	got := prepared.NormalizedPayload.ModifyFile().Mutations[0]
	require.Nil(t, got.Additions)
	require.Nil(t, got.Deletions)
	require.Nil(t, got.LineCount)
}
