package acpv2

import (
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func v2FileDiffContent(t *testing.T, path, text string) map[string]any {
	t.Helper()
	return map[string]any{
		"type":    "diff",
		"changes": []any{map[string]any{"operation": "modify", "path": path}},
		"patch":   v2PatchValue(text),
	}
}

func TestV2RetargetInvalidatesRetainedContent(t *testing.T) {
	t.Run("retarget without content drops old diff", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		oldPatch := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,2 +1,2 @@\n-old-a\n+new-a\n context\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-diff",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/a.ts"},
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/a.ts"}},
				"patch":   v2PatchValue(oldPatch),
			}},
		})
		initial := fixture.event(streams.EventTypeToolCall)
		require.Contains(t, initial.NormalizedPayload.ModifyFile().Mutations[0].Diff, "new-a")

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-diff",
			"status": "in_progress", "rawInput": map[string]any{"file_path": "/workspace/b.ts"},
		})
		retargeted := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/b.ts", retargeted.FilePath)
		require.True(t, retargeted.Omitted)
		for _, mutation := range retargeted.Mutations {
			require.NotEqual(t, "/workspace/a.ts", mutation.FilePath)
			require.Empty(t, mutation.Diff)
			require.Empty(t, mutation.Content)
			require.Nil(t, mutation.LineCount)
			require.Nil(t, mutation.Additions)
		}
	})

	t.Run("retarget with new content keeps the new diff", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		oldPatch := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,1 +1,1 @@\n-old-a\n+new-a\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-content",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/a.ts"},
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/a.ts"}},
				"patch":   v2PatchValue(oldPatch),
			}},
		})
		fixture.event(streams.EventTypeToolCall)
		newPatch := "diff --git /workspace/c.ts /workspace/c.ts\n" +
			"--- /workspace/c.ts\n+++ /workspace/c.ts\n" +
			"@@ -1,1 +1,1 @@\n-old-c\n+new-c\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-content",
			"status": "in_progress", "rawInput": map[string]any{"file_path": "/workspace/c.ts"},
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/c.ts"}},
				"patch":   v2PatchValue(newPatch),
			}},
		})
		retargeted := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/c.ts", retargeted.FilePath)
		require.Len(t, retargeted.Mutations, 1)
		require.Contains(t, retargeted.Mutations[0].Diff, "new-c")
		require.NotContains(t, retargeted.Mutations[0].Diff, "new-a")
		require.NotNil(t, retargeted.Mutations[0].Additions)
	})
}

func TestV2ConflictingAliasesOmitFrameBody(t *testing.T) {
	t.Run("write body is not projected or reattached", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "alias-body",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{
				"file_path": "/workspace/a.ts", "path": "/workspace/b.ts", "content": "SECRET BODY\n",
			},
		})
		event := fixture.event(streams.EventTypeToolCall)
		mf := event.NormalizedPayload.ModifyFile()
		require.True(t, mf.Omitted)
		encoded, err := json.Marshal(event.NormalizedPayload)
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "SECRET BODY")
		for _, mutation := range mf.Mutations {
			require.Empty(t, mutation.Content)
			require.Empty(t, mutation.Diff)
			require.Nil(t, mutation.LineCount)
		}

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "alias-body", "status": "completed",
		})
		completed := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.True(t, completed.Omitted)
		completedJSON, err := json.Marshal(completed)
		require.NoError(t, err)
		require.NotContains(t, string(completedJSON), "SECRET BODY")
		for _, mutation := range completed.Mutations {
			require.Empty(t, mutation.Content)
			require.Nil(t, mutation.LineCount)
		}
	})

	t.Run("independent explicit diff still projects", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		patch := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,1 +1,1 @@\n-old\n+explicit-new\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "alias-diff",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{
				"file_path": "/workspace/a.ts", "path": "/workspace/b.ts", "content": "SECRET BODY\n",
			},
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/a.ts"}},
				"patch":   v2PatchValue(patch),
			}},
		})
		event := fixture.event(streams.EventTypeToolCall)
		mf := event.NormalizedPayload.ModifyFile()
		require.True(t, mf.Omitted)
		encoded, err := json.Marshal(event.NormalizedPayload)
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "SECRET BODY")
		require.Equal(t, "/workspace/a.ts", mf.FilePath)
		require.Len(t, mf.Mutations, 1)
		require.Contains(t, mf.Mutations[0].Diff, "explicit-new")
	})
}

func TestV2MovePatchRequiresBothEndpoints(t *testing.T) {
	modifyPatch := &v2DiffPatch{Format: "git_patch", Text: "diff --git b.ts b.ts\n" +
		"--- b.ts\n+++ b.ts\n@@ -1,1 +1,1 @@\n-old-b\n+new-b\n"}
	sections := v2PatchSections(modifyPatch)
	mutation, source, skip, omitted := v2ChangeMutation(
		v2DiffChange{Operation: v2OperationMove, OldPath: "a.ts", Path: "b.ts"},
		modifyPatch, sections,
	)
	require.False(t, skip)
	require.True(t, omitted)
	require.Equal(t, "a.ts", source)
	require.Equal(t, streams.MutationRename, mutation.Type)
	require.Equal(t, "a.ts", mutation.FilePath)
	require.Equal(t, "b.ts", mutation.NewPath)
	require.Empty(t, mutation.Diff)
	require.Nil(t, mutation.Additions)
	require.Nil(t, mutation.Deletions)

	movePatch := &v2DiffPatch{Format: "git_patch", Text: "diff --git a.ts b.ts\n" +
		"rename from a.ts\nrename to b.ts\n--- a.ts\n+++ b.ts\n@@ -1,1 +1,1 @@\n-old-a\n+new-a\n"}
	sections = v2PatchSections(movePatch)
	mutation, _, _, omitted = v2ChangeMutation(
		v2DiffChange{Operation: v2OperationMove, OldPath: "a.ts", Path: "b.ts"},
		movePatch, sections,
	)
	require.False(t, omitted)
	require.Equal(t, streams.MutationRename, mutation.Type)
	require.Contains(t, mutation.Diff, "new-a")
	require.NotNil(t, mutation.Additions)
}

func TestV2FailedFileOperationRetainsError(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "failed-write",
		"name": "write", "kind": "edit", "status": "in_progress",
		"rawInput": map[string]any{"file_path": "/workspace/result.txt", "content": "line\n"},
	})
	fixture.event(streams.EventTypeToolCall)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "failed-write",
		"status": "failed", "rawOutput": "permission denied",
	})
	failed := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
	require.Equal(t, "permission denied", failed.Error)
	require.Equal(t, "/workspace/result.txt", failed.FilePath)
	require.Nil(t, failed.Mutations[0].LineCount)
}

func runV2ReplayProbe(t *testing.T, frames []map[string]any) *streams.ModifyFilePayload {
	t.Helper()
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done := asyncCall(func() error { return fixture.adapter.LoadSession(fixture.ctx, fixtureSession, nil) })
	request := fixture.read("session/resume")
	for _, frame := range frames {
		fixture.update(fixtureSession, frame)
	}
	fixture.reply(request, map[string]any{})
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	require.NoError(t, fixture.wait(done))
	for {
		event := fixture.nextEvent()
		if event.Type == streams.EventTypeSessionModels {
			break
		}
	}
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "replayed", "status": "completed",
	})
	var completed streams.AgentEvent
	for completed.Type != streams.EventTypeToolUpdate {
		completed = fixture.nextEvent()
	}
	return completed.NormalizedPayload.ModifyFile()
}

func TestV2ReplayRetainsSelectedFileEvidence(t *testing.T) {
	patch := "diff --git /workspace/r.ts /workspace/r.ts\n" +
		"--- /workspace/r.ts\n+++ /workspace/r.ts\n@@ -1,1 +1,1 @@\n-old-r\n+new-r\n"
	t.Run("bodyless replay change retains full patch", func(t *testing.T) {
		mf := runV2ReplayProbe(t, []map[string]any{
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
				"name": "edit", "kind": "edit", "title": "Edit", "status": "in_progress",
				"rawInput": map[string]any{"file_path": "/workspace/r.ts"},
				"content":  []any{v2FileDiffContent(t, "/workspace/r.ts", patch)},
			},
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
				"content": []any{map[string]any{
					"type":    "diff",
					"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/r.ts"}},
				}},
			},
		})
		require.Equal(t, "/workspace/r.ts", mf.FilePath)
		require.NotEmpty(t, mf.Mutations)
		require.Contains(t, mf.Mutations[0].Diff, "new-r")
		require.NotNil(t, mf.Mutations[0].Additions)
		require.Equal(t, 1, *mf.Mutations[0].Additions)
		require.NotNil(t, mf.Mutations[0].Deletions)
		require.Equal(t, 1, *mf.Mutations[0].Deletions)
	})

	t.Run("explicit content clear invalidates replay evidence", func(t *testing.T) {
		mf := runV2ReplayProbe(t, []map[string]any{
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
				"name": "edit", "kind": "edit", "title": "Edit", "status": "in_progress",
				"rawInput": map[string]any{"file_path": "/workspace/r.ts"},
				"content":  []any{v2FileDiffContent(t, "/workspace/r.ts", patch)},
			},
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed", "content": nil,
			},
		})
		require.Equal(t, "/workspace/r.ts", mf.FilePath)
		for _, mutation := range mf.Mutations {
			require.Empty(t, mutation.Diff)
			require.Nil(t, mutation.Additions)
			require.Nil(t, mutation.Deletions)
		}
	})

	t.Run("retarget replay invalidates old target evidence", func(t *testing.T) {
		mf := runV2ReplayProbe(t, []map[string]any{
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
				"name": "edit", "kind": "edit", "title": "Edit", "status": "in_progress",
				"rawInput": map[string]any{"file_path": "/workspace/r.ts"},
				"content":  []any{v2FileDiffContent(t, "/workspace/r.ts", patch)},
			},
			{
				"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
				"status": "in_progress", "rawInput": map[string]any{"file_path": "/workspace/new.ts"},
			},
		})
		require.Equal(t, "/workspace/new.ts", mf.FilePath)
		require.True(t, mf.Omitted)
		for _, mutation := range mf.Mutations {
			require.NotEqual(t, "/workspace/r.ts", mutation.FilePath)
			require.Empty(t, mutation.Diff)
			require.Nil(t, mutation.Additions)
			require.Nil(t, mutation.Deletions)
		}
	})
}

func TestV2RetainsSelectedFileEvidenceAcrossEvents(t *testing.T) {
	t.Run("sparse replacement and completion keep contextual diff and totals", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		contextual := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,3 +1,3 @@\n context0\n-old\n+new\n context1\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retain-diff",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/a.ts"},
			"content":  []any{v2FileDiffContent(t, "/workspace/a.ts", contextual)},
		})
		first := fixture.event(streams.EventTypeToolCall).NormalizedPayload.ModifyFile()
		require.Contains(t, first.Mutations[0].Diff, " context1")
		require.NotNil(t, first.Mutations[0].Additions)
		require.Equal(t, 1, *first.Mutations[0].Additions)
		require.NotNil(t, first.Mutations[0].Deletions)
		require.Equal(t, 1, *first.Mutations[0].Deletions)

		snippet := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,2 +1,2 @@\n-old\n+new\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retain-diff",
			"content": []any{v2FileDiffContent(t, "/workspace/a.ts", snippet)},
		})
		sparse := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Contains(t, sparse.Mutations[0].Diff, " context1")
		require.NotNil(t, sparse.Mutations[0].Additions)
		require.Equal(t, 1, *sparse.Mutations[0].Additions)

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retain-diff", "status": "completed",
		})
		completed := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Contains(t, completed.Mutations[0].Diff, " context1")
		require.NotNil(t, completed.Mutations[0].Additions)
		require.Equal(t, 1, *completed.Mutations[0].Additions)
		require.NotNil(t, completed.Mutations[0].Deletions)
		require.Equal(t, 1, *completed.Mutations[0].Deletions)
	})

	t.Run("change without body keeps earlier selected diff", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		contextual := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,3 +1,3 @@\n context0\n-old\n+new\n context1\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retain-bodyless",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/a.ts"},
			"content":  []any{v2FileDiffContent(t, "/workspace/a.ts", contextual)},
		})
		fixture.event(streams.EventTypeToolCall)
		otherPatch := "diff --git /workspace/other.ts /workspace/other.ts\n" +
			"--- /workspace/other.ts\n+++ /workspace/other.ts\n" +
			"@@ -1,1 +1,1 @@\n-old-other\n+new-other\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retain-bodyless",
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/a.ts"}},
				"patch":   v2PatchValue(otherPatch),
			}},
		})
		bodyless := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.True(t, bodyless.Omitted)
		require.Contains(t, bodyless.Mutations[0].Diff, " context1")
		require.NotNil(t, bodyless.Mutations[0].Additions)
	})

	t.Run("multiple current snippets withhold earlier totals", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		contextual := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,3 +1,3 @@\n context0\n-old\n+new\n context1\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "withhold-totals",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/a.ts"},
			"content":  []any{v2FileDiffContent(t, "/workspace/a.ts", contextual)},
		})
		first := fixture.event(streams.EventTypeToolCall).NormalizedPayload.ModifyFile()
		require.NotNil(t, first.Mutations[0].Additions)

		firstSnippet := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -1,2 +1,2 @@\n-old1\n+new1\n"
		secondSnippet := "diff --git /workspace/a.ts /workspace/a.ts\n" +
			"--- /workspace/a.ts\n+++ /workspace/a.ts\n" +
			"@@ -10,2 +10,2 @@\n-old2\n+new2\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "withhold-totals",
			"content": []any{
				v2FileDiffContent(t, "/workspace/a.ts", firstSnippet),
				v2FileDiffContent(t, "/workspace/a.ts", secondSnippet),
			},
		})
		withheld := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Len(t, withheld.Mutations, 2)
		require.Contains(t, withheld.Mutations[0].Diff, " context1")
		for _, mutation := range withheld.Mutations {
			require.Nil(t, mutation.Additions)
			require.Nil(t, mutation.Deletions)
			require.Nil(t, mutation.LineCount)
		}
	})
}
