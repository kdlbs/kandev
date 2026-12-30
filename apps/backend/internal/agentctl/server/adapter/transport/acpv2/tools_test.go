package acpv2

import (
	"encoding/json"
	"testing"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func v2PatchValue(parts ...string) map[string]any {
	text := ""
	for _, part := range parts {
		text += part
	}
	return map[string]any{"format": "git_patch", "text": text}
}

func TestFileToolSequence(t *testing.T) {
	t.Run("staged write retains body through status-only completion", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "write-1",
			"name": "write", "kind": "edit", "title": "Write", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/result.txt", "content": "line\n"},
		})
		initial := fixture.event(streams.EventTypeToolCall)
		initialMf := initial.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", initialMf.FilePath)
		require.Equal(t, "replace", string(initialMf.Mutations[0].Type))
		require.Equal(t, "line\n", initialMf.Mutations[0].Content)
		require.NotNil(t, initialMf.Mutations[0].LineCount)
		require.Equal(t, 1, *initialMf.Mutations[0].LineCount)

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "write-1", "status": "completed",
		})
		completed := fixture.event(streams.EventTypeToolUpdate)
		require.Equal(t, "completed", completed.ToolStatus)
		mf := completed.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", mf.FilePath)
		require.Equal(t, "line\n", mf.Mutations[0].Content)
		require.NotNil(t, mf.Mutations[0].LineCount)
		require.Equal(t, 1, *mf.Mutations[0].LineCount)
	})

	t.Run("confirmed contextual diff supersedes generated preview", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "preview",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{
				"file_path": "/workspace/src/a.ts", "old_string": "old", "new_string": "new",
			},
			"locations": []any{map[string]any{"path": "/workspace/src/a.ts"}},
		})
		initial := fixture.event(streams.EventTypeToolCall)
		require.Equal(t, streams.DiffQualityGenerated, initial.NormalizedPayload.ModifyFile().Mutations[0].DiffQuality())

		patch := "diff --git /workspace/src/a.ts /workspace/src/a.ts\n" +
			"--- /workspace/src/a.ts\n+++ /workspace/src/a.ts\n" +
			"@@ -1,2 +1,2 @@\n-old\n+new\n context\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "preview",
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/src/a.ts"}},
				"patch":   v2PatchValue(patch),
			}},
		})
		updated := fixture.event(streams.EventTypeToolUpdate)
		mut := updated.NormalizedPayload.ModifyFile().Mutations[0]
		require.Equal(t, streams.DiffQualityConfirmed, mut.DiffQuality())
		require.Contains(t, mut.Diff, "context")
		require.NotNil(t, mut.Additions)
		require.NotNil(t, mut.Deletions)
		require.Equal(t, 1, *mut.Additions)
		require.Equal(t, 1, *mut.Deletions)
	})

	t.Run("multi-file v2 changes keep order operations and own bodies", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "multi",
			"name": "edit", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{},
		})
		fixture.event(streams.EventTypeToolCall)

		srcPatch := "diff --git /workspace/src/a.ts /workspace/src/a.ts\n" +
			"new file mode 100644\n--- /dev/null\n+++ /workspace/src/a.ts\n" +
			"@@ -0,0 +1,1 @@\n+src unique\n"
		testPatch := "diff --git /workspace/test/a.ts /workspace/test/a.ts\n" +
			"new file mode 100644\n--- /dev/null\n+++ /workspace/test/a.ts\n" +
			"@@ -0,0 +1,1 @@\n+test unique\n"
		movePatch := "diff --git /workspace/old.ts /workspace/new.ts\n" +
			"rename from /workspace/old.ts\nrename to /workspace/new.ts\n"
		deletePatch := "diff --git /workspace/removed.ts /workspace/removed.ts\n" +
			"deleted file mode 100644\n--- /workspace/removed.ts\n+++ /dev/null\n" +
			"@@ -1,1 +0,0 @@\n-removed line\n"
		changes := []any{
			map[string]any{"operation": "add", "path": "/workspace/src/a.ts"},
			map[string]any{"operation": "add", "path": "/workspace/test/a.ts"},
			map[string]any{"operation": "move", "oldPath": "/workspace/old.ts", "path": "/workspace/new.ts"},
			map[string]any{"operation": "delete", "path": "/workspace/removed.ts"},
		}
		content := []any{map[string]any{
			"type":    "diff",
			"changes": changes,
			"patch":   v2PatchValue(srcPatch, testPatch, movePatch, deletePatch),
		}}
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "multi", "content": content,
		})
		event := fixture.event(streams.EventTypeToolUpdate)
		mf := event.NormalizedPayload.ModifyFile()
		require.Len(t, mf.Mutations, 4)
		require.Equal(t, "/workspace/src/a.ts", mf.FilePath)
		require.Equal(t, "/workspace/src/a.ts", mf.Mutations[0].FilePath)
		require.Equal(t, "/workspace/test/a.ts", mf.Mutations[1].FilePath)
		require.Equal(t, streams.MutationCreate, mf.Mutations[0].Type)
		require.Equal(t, "src unique\n", mf.Mutations[0].Content)
		require.Equal(t, "test unique\n", mf.Mutations[1].Content)
		require.NotContains(t, mf.Mutations[0].Content, "test unique")
		require.NotContains(t, mf.Mutations[1].Content, "src unique")
		require.Equal(t, streams.MutationRename, mf.Mutations[2].Type)
		require.Equal(t, "/workspace/old.ts", mf.Mutations[2].FilePath)
		require.Equal(t, "/workspace/new.ts", mf.Mutations[2].NewPath)
		require.Equal(t, streams.MutationDelete, mf.Mutations[3].Type)
		require.Equal(t, "/workspace/removed.ts", mf.Mutations[3].FilePath)

		// Reversed repeated snapshot replaces entries in place without duplicates.
		reversed := []any{map[string]any{
			"type":    "diff",
			"changes": []any{changes[3], changes[2], changes[1], changes[0]},
			"patch":   v2PatchValue(deletePatch, movePatch, testPatch, srcPatch),
		}}
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "multi", "content": reversed,
		})
		repeated := fixture.event(streams.EventTypeToolUpdate)
		mf = repeated.NormalizedPayload.ModifyFile()
		require.Len(t, mf.Mutations, 4)
		require.Equal(t, "/workspace/src/a.ts", mf.Mutations[0].FilePath)
		require.Equal(t, "/workspace/test/a.ts", mf.Mutations[1].FilePath)
		require.Equal(t, "/workspace/old.ts", mf.Mutations[2].FilePath)
		require.Equal(t, "/workspace/removed.ts", mf.Mutations[3].FilePath)
		require.Equal(t, "src unique\n", mf.Mutations[0].Content)
		require.Equal(t, "test unique\n", mf.Mutations[1].Content)
	})

	t.Run("failed operation suppresses totals", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "fail",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/fail.ts", "content": "a\nb\n"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "fail", "status": "failed",
		})
		failed := fixture.event(streams.EventTypeToolUpdate)
		require.Equal(t, "error", failed.ToolStatus)
		mf := failed.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/fail.ts", mf.FilePath)
		require.Nil(t, mf.Mutations[0].LineCount)
	})

	t.Run("replayed tool state keeps facts for sparse live completion", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		done := asyncCall(func() error { return fixture.adapter.LoadSession(fixture.ctx, fixtureSession, nil) })
		request := fixture.read("session/resume")
		patch := "diff --git /workspace/r.ts /workspace/r.ts\n" +
			"--- /workspace/r.ts\n+++ /workspace/r.ts\n@@ -1,1 +1,1 @@\n-old-r\n+new-r\n"
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "replayed",
			"name": "edit", "kind": "edit", "title": "Edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/r.ts"},
			"content": []any{map[string]any{
				"type":    "diff",
				"changes": []any{map[string]any{"operation": "modify", "path": "/workspace/r.ts"}},
				"patch":   v2PatchValue(patch),
			}},
		})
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
		mf := completed.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/r.ts", mf.FilePath)
		require.Contains(t, mf.Mutations[0].Diff, "new-r")
		require.NotNil(t, mf.Mutations[0].Additions)
		require.Equal(t, 1, *mf.Mutations[0].Additions)
	})
}

func TestTerminalExecutionIdentity(t *testing.T) {
	for _, order := range []string{"tool-first", "terminal-first"} {
		t.Run(order, func(t *testing.T) {
			fixture := newWireFixture(t)
			fixture.initialize()
			fixture.newSession(fixtureSession)

			var toolEvent, terminalEvent streams.AgentEvent
			projectTool := func() {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "tool_call_update", "toolCallId": "exec-7",
					"name": "shell", "kind": "execute", "title": "Run tests", "status": "completed",
					"rawInput": map[string]any{"command": "go test ./..."},
					"content":  []any{map[string]any{"type": "terminal", "terminalId": "exec-7"}},
				})
				toolEvent = fixture.event(streams.EventTypeToolCall)
			}
			projectTerminal := func() {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "terminal_update", "terminalId": "exec-7",
					"command": "go test ./...", "cwd": "/workspace",
					"output":     map[string]any{"data": encodeTerminalOutput("tests passed")},
					"exitStatus": map[string]any{"exitCode": 7},
				})
				// A call that already claims the terminal carries its frames.
				kind := streams.EventTypeToolCall
				if order == "tool-first" {
					kind = streams.EventTypeToolUpdate
				}
				terminalEvent = fixture.event(kind)
			}

			if order == "tool-first" {
				projectTool()
				projectTerminal()
			} else {
				projectTerminal()
				projectTool()
			}
			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "tool_call_update", "toolCallId": "exec-7", "status": "completed",
			})
			partial := fixture.event(streams.EventTypeToolUpdate)

			require.Equal(t, entityID(fixtureSession, "exec-7"), toolEvent.ToolCallID)
			require.Equal(t, toolEvent.ToolCallID, partial.ToolCallID)
			terminalEntry := entityID(fixtureSession, "terminal:exec-7")
			if order == "tool-first" {
				terminalEntry = toolEvent.ToolCallID
			}
			require.Equal(t, terminalEntry, terminalEvent.ToolCallID)
			require.Equal(t, "go test ./...", toolEvent.NormalizedPayload.ShellExec().Command)
			shell := terminalEvent.NormalizedPayload.ShellExec()
			require.Equal(t, "go test ./...", shell.Command)
			require.Equal(t, "tests passed", shell.Output.Stdout)
			require.Equal(t, 7, *shell.Output.ExitCode)
		})
	}
}

func TestV2PatchSectionsMatchesExactPaths(t *testing.T) {
	spaced := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a.ts b/a.ts\n" +
		"--- a/a.ts\n+++ b/a.ts\n@@ -1,1 +1,1 @@\n-A\n+NEW_A\n" +
		"diff --git a/my a.ts b/my a.ts\n" +
		"--- a/my a.ts\n+++ b/my a.ts\n@@ -1,1 +1,1 @@\n-B\n+NEW_B\n"}
	sections := v2PatchSections(spaced)
	require.Contains(t, sections["a.ts"], "NEW_A")
	require.NotContains(t, sections["a.ts"], "NEW_B")
	require.Contains(t, sections["my a.ts"], "NEW_B")
	require.NotContains(t, sections["my a.ts"], "NEW_A")

	quoted := &v2DiffPatch{Format: "git_patch", Text: "diff --git \"a/my a.ts\" \"b/my a.ts\"\n" +
		"--- \"a/my a.ts\"\n+++ \"b/my a.ts\"\n@@ -1,1 +1,1 @@\n-B\n+NEW_B\n"}
	sections = v2PatchSections(quoted)
	require.Contains(t, sections["my a.ts"], "NEW_B")
	require.NotContains(t, sections, "a.ts")

	ambiguous := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/safe.ts b/safe.ts\n" +
		"--- a/safe.ts\n+++ b/safe.ts\n@@ -1,1 +1,1 @@\n-S\n+SAFE\n" +
		"diff --git a/a.ts b/a.ts b/other b/a.ts\n" +
		"--- a/a.ts\n+++ b/a.ts\n@@ -1,1 +1,1 @@\n-A\n+WRONG\n"}
	sections = v2PatchSections(ambiguous)
	require.Contains(t, sections["safe.ts"], "SAFE")
	require.NotContains(t, sections, "a.ts")
	mutation, _, _, omitted := v2ChangeMutation(
		v2DiffChange{Path: "a.ts", Operation: "modify"}, ambiguous, sections,
	)
	require.True(t, omitted)
	require.Empty(t, mutation.Diff)
	require.Nil(t, mutation.Additions)
}

func TestV2HunkValidationSuppressesIncompleteContentAndTotals(t *testing.T) {
	truncated := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a b/a\n--- /dev/null\n+++ b/a\n@@ -0,0 +1,42 @@\n+one\n"}
	sections := v2PatchSections(truncated)
	mutation, _, _, _ := v2ChangeMutation(v2DiffChange{Path: "a", Operation: "add"}, truncated, sections)
	require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
	require.Empty(t, mutation.Content)
	require.Nil(t, mutation.LineCount)
	require.Nil(t, mutation.Additions)
	require.Nil(t, mutation.Deletions)

	complete := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a b/a\n--- /dev/null\n+++ b/a\n@@ -0,0 +1,2 @@\n+one\n+two\n"}
	sections = v2PatchSections(complete)
	mutation, _, _, omitted := v2ChangeMutation(v2DiffChange{Path: "a", Operation: "add"}, complete, sections)
	require.False(t, omitted)
	require.Equal(t, streams.DiffQualityConfirmed, mutation.DiffQuality())
	require.Equal(t, "one\ntwo\n", mutation.Content)
	require.NotNil(t, mutation.LineCount)
	require.Equal(t, 2, *mutation.LineCount)
	require.NotNil(t, mutation.Additions)
	require.Equal(t, 2, *mutation.Additions)
	require.NotNil(t, mutation.Deletions)
	require.Zero(t, *mutation.Deletions)

	truncatedModify := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,2 +1,2 @@\n-old\n+new\n"}
	sections = v2PatchSections(truncatedModify)
	mutation, _, _, _ = v2ChangeMutation(v2DiffChange{Path: "a", Operation: "modify"}, truncatedModify, sections)
	require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
	require.Nil(t, mutation.Additions)
	require.Nil(t, mutation.Deletions)
}

func v2ModifyDiffContent(t *testing.T, path, text string) wire.ToolCallContent {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"changes": []any{map[string]any{"operation": "modify", "path": path}},
		"patch":   &v2DiffPatch{Format: "git_patch", Text: text},
	})
	require.NoError(t, err)
	return wire.ToolCallContent{Type: "diff", Raw: raw}
}

func TestV2SnapshotPreservesRicherContext(t *testing.T) {
	contextless := "diff --git /workspace/c.ts /workspace/c.ts\n--- /workspace/c.ts\n+++ /workspace/c.ts\n@@ -1,1 +1,1 @@\n-old-c\n+new-c\n"
	contextual := "diff --git /workspace/c.ts /workspace/c.ts\n--- /workspace/c.ts\n+++ /workspace/c.ts\n@@ -1,2 +1,2 @@\n-old-c\n+new-c\n context\n"
	payload := streams.NewModifyFile("/workspace/c.ts", []streams.FileMutation{{Type: streams.MutationPatch}})
	for index, patch := range []string{contextless, contextual, contextless} {
		applyV2ToolContents(payload, []wire.ToolCallContent{
			v2ModifyDiffContent(t, "/workspace/c.ts", patch),
		}, nil, "")
		mutation := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.DiffQualityConfirmed, mutation.DiffQuality())
		if index == 0 {
			require.NotContains(t, mutation.Diff, " context")
		} else {
			require.Contains(t, mutation.Diff, " context")
		}
		require.NotNil(t, mutation.Additions)
		require.Equal(t, 1, *mutation.Additions)
		require.NotNil(t, mutation.Deletions)
		require.Equal(t, 1, *mutation.Deletions)
	}
}

func TestV2OverlappingHunksSuppressTotalsAndContent(t *testing.T) {
	hunk := "@@ -1,2 +1,2 @@\n-old\n+new\n context\n"
	duplicated := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a b/a\n--- a/a\n+++ b/a\n" + hunk + hunk}
	sections := v2PatchSections(duplicated)
	mutation, _, _, _ := v2ChangeMutation(v2DiffChange{Path: "a", Operation: "modify"}, duplicated, sections)
	require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
	require.Nil(t, mutation.Additions)
	require.Nil(t, mutation.Deletions)

	addedHunk := "@@ -0,0 +1,1 @@\n+one\n"
	addedDuplicate := &v2DiffPatch{Format: "git_patch", Text: "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n" + addedHunk + addedHunk}
	sections = v2PatchSections(addedDuplicate)
	mutation, _, _, _ = v2ChangeMutation(v2DiffChange{Path: "a", Operation: "add"}, addedDuplicate, sections)
	require.Equal(t, streams.DiffQualitySnippet, mutation.DiffQuality())
	require.Empty(t, mutation.Content)
	require.Nil(t, mutation.LineCount)
	require.Nil(t, mutation.Additions)
	require.Nil(t, mutation.Deletions)
}

func TestWirePartialRawInputRetainsFileFacts(t *testing.T) {
	t.Run("write path survives completed content-only raw input", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "write-partial",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/result.txt"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "write-partial",
			"status": "completed", "rawInput": map[string]any{"content": "ok\n"},
		})
		mf := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", mf.FilePath)
		require.Equal(t, "ok\n", mf.Mutations[0].Content)
		require.NotNil(t, mf.Mutations[0].LineCount)
		require.Equal(t, 1, *mf.Mutations[0].LineCount)
	})

	t.Run("split read bounds retain path and previous range", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "read-partial",
			"name": "read", "kind": "read", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/utils.ts"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "read-partial",
			"rawInput": map[string]any{"offset": float64(2)},
		})
		offsetOnly := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ReadFile()
		require.Equal(t, "/workspace/utils.ts", offsetOnly.FilePath)
		require.Equal(t, 2, offsetOnly.Offset)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "read-partial",
			"rawInput": map[string]any{"limit": float64(2)},
		})
		rf := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ReadFile()
		require.Equal(t, "/workspace/utils.ts", rf.FilePath)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)
	})

	t.Run("replayed path survives partial live completion", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		done := asyncCall(func() error { return fixture.adapter.LoadSession(fixture.ctx, fixtureSession, nil) })
		request := fixture.read("session/resume")
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "replayed-partial",
			"name": "write", "kind": "edit", "title": "Write", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/replayed.txt"},
		})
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
			"sessionUpdate": "tool_call_update", "toolCallId": "replayed-partial",
			"status": "completed", "rawInput": map[string]any{"content": "replayed\n"},
		})
		var completed streams.AgentEvent
		for completed.Type != streams.EventTypeToolUpdate {
			completed = fixture.nextEvent()
		}
		mf := completed.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/replayed.txt", mf.FilePath)
		require.Equal(t, "replayed\n", mf.Mutations[0].Content)
	})

	t.Run("interleaved partial inputs stay isolated per call", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		for callID, path := range map[string]string{
			"write-a": "/workspace/a.txt", "write-b": "/workspace/b.txt",
		} {
			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "tool_call_update", "toolCallId": callID,
				"name": "write", "kind": "edit", "status": "in_progress",
				"rawInput": map[string]any{"file_path": path},
			})
			fixture.event(streams.EventTypeToolCall)
		}
		for callID, content := range map[string]string{"write-a": "A\n", "write-b": "B\n"} {
			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "tool_call_update", "toolCallId": callID,
				"status": "completed", "rawInput": map[string]any{"content": content},
			})
			mf := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
			if callID == "write-a" {
				require.Equal(t, "/workspace/a.txt", mf.FilePath)
			} else {
				require.Equal(t, "/workspace/b.txt", mf.FilePath)
			}
			require.Equal(t, content, mf.Mutations[0].Content)
		}
	})
}

func TestWireRetargetDoesNotInheritFacts(t *testing.T) {
	t.Run("write target change drops prior body and shows omission", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-write",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/src/a.ts", "content": "SRC_ONLY\n"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-write",
			"status": "completed", "rawInput": map[string]any{"file_path": "/workspace/test/a.ts"},
		})
		mf := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/test/a.ts", mf.FilePath)
		require.True(t, mf.Omitted)
		for _, mutation := range mf.Mutations {
			require.Empty(t, mutation.Content)
			require.Empty(t, mutation.Diff)
			require.Nil(t, mutation.LineCount)
		}
	})

	t.Run("read target change suppresses inherited range", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-read",
			"name": "read", "kind": "read", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/src/a.ts", "offset": 12, "limit": 5},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "retarget-read",
			"status": "completed", "rawInput": map[string]any{"file_path": "/workspace/test/a.ts"},
		})
		rf := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ReadFile()
		require.Equal(t, "/workspace/test/a.ts", rf.FilePath)
		require.Zero(t, rf.Offset)
		require.Zero(t, rf.Limit)
	})

	t.Run("path aliases are compatible when same target and conflict when different", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "aliases",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/src/a.ts", "content": "A\n"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "aliases",
			"rawInput": map[string]any{"filePath": "/workspace/src/a.ts"},
		})
		same := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/src/a.ts", same.FilePath)
		require.Equal(t, "A\n", same.Mutations[0].Content)
		require.False(t, same.Omitted)

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "aliases",
			"status": "completed", "rawInput": map[string]any{"path": "/workspace/test/a.ts"},
		})
		changed := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/test/a.ts", changed.FilePath)
		require.True(t, changed.Omitted)
		for _, mutation := range changed.Mutations {
			require.Empty(t, mutation.Content)
		}
	})

	t.Run("location retarget drops raw input facts and keeps new location", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "loc-retarget",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/src/a.ts", "content": "A\n"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "loc-retarget",
			"locations": []any{map[string]any{"path": "/workspace/test/a.ts"}},
		})
		retargeted := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/test/a.ts", retargeted.FilePath)
		require.True(t, retargeted.Omitted)
		for _, mutation := range retargeted.Mutations {
			require.Empty(t, mutation.Content)
		}

		require.Equal(t, "/workspace/test/a.ts", retargeted.FilePath)
	})

	t.Run("null raw input clears prior facts", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "null-clear",
			"name": "write", "kind": "edit", "status": "in_progress",
			"rawInput": map[string]any{"file_path": "/workspace/src/a.ts", "content": "A\n"},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "null-clear",
			"status": "completed", "rawInput": nil,
		})
		cleared := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.ModifyFile()
		require.Empty(t, cleared.FilePath)
		for _, mutation := range cleared.Mutations {
			require.Empty(t, mutation.Content)
			require.Nil(t, mutation.LineCount)
		}
	})
}

func TestProjectSubagentChildSessionID(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update",
		"sessionId":     "child-session-1",
		"title":         "Inspect files",
		"description":   "Find the entry point",
		"state":         map[string]any{"state": "running"},
	})
	running := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, "child-session-1", running.NormalizedPayload.SubagentTask().ChildSessionID)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update",
		"sessionId":     "child-session-1",
		"state":         map[string]any{"state": "idle"},
	})
	idle := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "child-session-1", idle.NormalizedPayload.SubagentTask().ChildSessionID)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update",
		"sessionId":     "child-session-1",
		"state":         map[string]any{"state": "running"},
	})
	again := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "child-session-1", again.NormalizedPayload.SubagentTask().ChildSessionID)
}
