package acp

import (
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func runReadSearchFixtureCases(t *testing.T) {
	t.Helper()
	t.Run("claude read split offset and limit without path", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("read", map[string]any{"kind": "read"})
		n.UpdatePayloadInput(payload, map[string]any{"file_path": "/workspace/utils.ts"}, nil)
		n.UpdatePayloadInput(payload, map[string]any{"offset": float64(2)}, nil)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{"limit": float64(2)}, nil)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{"file_path": "/workspace/utils.ts"}, nil)
		rf := payload.ReadFile()
		require.Equal(t, "/workspace/utils.ts", rf.FilePath)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)
	})

	t.Run("claude read rejects invalid and overflowing bounds", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		for name, raw := range map[string]map[string]any{
			"zero":        {"offset": float64(0), "limit": float64(0)},
			"negative":    {"offset": float64(-2), "limit": float64(-1)},
			"fractional":  {"offset": 1.5, "limit": 2.5},
			"string":      {"offset": "2", "limit": "2"},
			"overflow":    {"offset": float64(1 << 54), "limit": float64(1 << 54)},
			"max-limit":   {"offset": maxIntValue(), "limit": 2},
			"huge-end":    {"offset": float64(2), "limit": float64(1 << 53)},
			"bad-type":    {"offset": []any{2}, "limit": map[string]any{}},
			"non-finite":  {"offset": positiveIntegralFloatForTest(t), "limit": 1},
			"float-limit": {"offset": float64(2), "limit": 2.0001},
		} {
			t.Run(name, func(t *testing.T) {
				payload := n.NormalizeToolCall("read", map[string]any{
					"kind":      "read",
					"raw_input": map[string]any{"file_path": "/workspace/utils.ts"},
				})
				n.UpdatePayloadInput(payload, raw, nil)
				rf := payload.ReadFile()
				if name == "max-limit" || name == "huge-end" {
					require.True(t, rf.Offset > 0 && rf.Limit == 0 || rf.Offset == 0 && rf.Limit == 0,
						"overflowing pair must not keep both bounds: %+v", rf)
				} else {
					require.Zero(t, rf.Offset)
					require.Zero(t, rf.Limit)
				}
			})
		}
	})

	t.Run("opencode read preserves range across updates and isolates multi-file selectors", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":      "read",
			"raw_input": map[string]any{"filePath": "/workspace/src/a.ts", "offset": float64(2), "limit": float64(2)},
		})
		require.Equal(t, 2, payload.ReadFile().Offset)
		require.Equal(t, 2, payload.ReadFile().Limit)
		n.UpdatePayloadInput(payload, map[string]any{"filePath": "/workspace/src/a.ts"}, nil)
		require.Equal(t, 2, payload.ReadFile().Offset)
		require.Equal(t, 2, payload.ReadFile().Limit)
		n.UpdatePayloadInput(payload, map[string]any{"path": "a.go:1-10,b.go:1-10", "offset": float64(5)}, nil)
		require.Equal(t, "a.go:1-10,b.go:1-10", payload.ReadFile().FilePath)
		require.Zero(t, payload.ReadFile().Offset)
		require.Zero(t, payload.ReadFile().Limit)
	})

	t.Run("antigravity read splits inclusive bounds and rejects reversed ranges", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		payload := n.NormalizeToolCall("read_file", map[string]any{
			"kind":      "read",
			"raw_input": map[string]any{"Path": "/workspace/utils.ts", "StartLine": float64(2)},
		})
		rf := payload.ReadFile()
		require.Equal(t, "/workspace/utils.ts", rf.FilePath)
		require.Zero(t, rf.Limit)
		n.EnrichFromToolCallUpdate(payload, strPtr("read_file"), nil, map[string]any{"EndLine": float64(3)}, nil)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{"StartLine": float64(5), "EndLine": float64(4)}, nil)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)

		reversed := n.NormalizeToolCall("read_file", map[string]any{
			"kind":      "read",
			"raw_input": map[string]any{"Path": "/workspace/utils.ts", "StartLine": float64(5), "EndLine": float64(4)},
		})
		require.Zero(t, reversed.ReadFile().Offset)
		require.Zero(t, reversed.ReadFile().Limit)
		overflow := n.NormalizeToolCall("read_file", map[string]any{
			"kind":      "read",
			"raw_input": map[string]any{"Path": "/workspace/utils.ts", "StartLine": float64(1 << 54), "EndLine": float64(3)},
		})
		require.Zero(t, overflow.ReadFile().Offset)
		require.Zero(t, overflow.ReadFile().Limit)
	})

	t.Run("conflicting read bounds keep the established target range", func(t *testing.T) {
		for _, tc := range []struct {
			agent  string
			key    string
			bounds map[string]any
		}{
			{agent: "claude-acp", key: "file_path", bounds: map[string]any{"offset": float64(20), "limit": float64(3)}},
			{agent: "opencode-acp", key: "filePath", bounds: map[string]any{"offset": float64(20), "limit": float64(3)}},
		} {
			t.Run(tc.agent, func(t *testing.T) {
				n := NewNormalizer(tc.agent)
				payload := n.NormalizeToolCall("read", map[string]any{
					"kind": "read",
					"raw_input": map[string]any{
						tc.key: "/workspace/a.ts", "offset": float64(2), "limit": float64(2),
					},
				})
				conflicting := map[string]any{tc.key: "/workspace/b.ts"}
				for key, value := range tc.bounds {
					conflicting[key] = value
				}
				n.UpdatePayloadInput(payload, conflicting, nil)
				rf := payload.ReadFile()
				require.Equal(t, "/workspace/a.ts", rf.FilePath)
				require.Equal(t, 2, rf.Offset)
				require.Equal(t, 2, rf.Limit)

				n.EnrichFromToolCallUpdate(payload, nil, nil, conflicting, nil)
				require.Equal(t, 2, rf.Offset)
				require.Equal(t, 2, rf.Limit)

				n.UpdatePayloadInput(payload, map[string]any{"offset": float64(4)}, nil)
				require.Equal(t, 4, rf.Offset)
				require.Equal(t, 2, rf.Limit)

				n.UpdatePayloadInput(payload, map[string]any{
					"offset": float64(9), "limit": float64(9),
				}, map[string]any{"locations": []map[string]any{{"path": "/workspace/b.ts"}}})
				require.Equal(t, 4, rf.Offset)
				require.Equal(t, 2, rf.Limit)
			})
		}
	})

	t.Run("antigravity conflicting pending bounds stay ignored", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		payload := n.NormalizeToolCall("read_file", map[string]any{
			"kind":      "read",
			"raw_input": map[string]any{"Path": "/workspace/a.ts", "StartLine": float64(2)},
		})
		rf := payload.ReadFile()
		require.Zero(t, rf.Offset)
		require.Zero(t, rf.Limit)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"Path": "/workspace/b.ts", "EndLine": float64(6),
		}, nil)
		require.Equal(t, "/workspace/a.ts", rf.FilePath)
		require.Zero(t, rf.Offset)
		require.Zero(t, rf.Limit)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{"EndLine": float64(3)}, nil)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)

		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"Path": "/workspace/b.ts", "StartLine": float64(5), "EndLine": float64(6),
		}, nil)
		require.Equal(t, "/workspace/a.ts", rf.FilePath)
		require.Equal(t, 2, rf.Offset)
		require.Equal(t, 2, rf.Limit)
	})

	t.Run("codex read keeps path only without inventing a range", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read src/utils.ts:2-3",
			"locations": []any{
				map[string]any{"path": "/workspace/src/utils.ts", "line": float64(2)},
			},
		})
		require.Equal(t, "/workspace/src/utils.ts", payload.ReadFile().FilePath)
		require.Zero(t, payload.ReadFile().Offset)
		require.Zero(t, payload.ReadFile().Limit)
	})

	t.Run("opencode grep separates query directory and include filter", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("grep", map[string]any{
			"kind": "search",
			"raw_input": map[string]any{
				"pattern": "needle_old",
				"path":    ".",
				"include": "*.txt",
			},
		})
		cs := payload.CodeSearch()
		require.Equal(t, "needle_old", cs.Query)
		require.Equal(t, ".", cs.Path)
		require.Equal(t, "*.txt", cs.Glob)
		require.Equal(t, "needle_old", cs.Pattern)

		n.UpdatePayloadInput(payload, map[string]any{"include": "*.go", "path": "src"}, nil)
		require.Equal(t, ".", cs.Path)
		require.Equal(t, "*.txt", cs.Glob)
	})

	t.Run("opencode glob identity survives late pattern update", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("glob", map[string]any{
			"kind":      "search",
			"raw_input": map[string]any{"path": "."},
		})
		n.UpdatePayloadInput(payload, map[string]any{"pattern": "**/*.test.ts"}, nil)
		cs := payload.CodeSearch()
		require.Empty(t, cs.Query)
		require.Equal(t, "**/*.test.ts", cs.Glob)
		require.Equal(t, ".", cs.Path)
	})

	t.Run("opencode glob alone remains discovery without query", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("glob", map[string]any{
			"kind":      "search",
			"raw_input": map[string]any{"pattern": "**/*.test.ts", "path": "."},
		})
		cs := payload.CodeSearch()
		require.Empty(t, cs.Query)
		require.Equal(t, "**/*.test.ts", cs.Glob)
		require.Equal(t, ".", cs.Path)
	})

	t.Run("codex structured parsed command overrides early title hint", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search early_hint in old/path",
		})
		require.Equal(t, "early_hint", payload.CodeSearch().Query)
		require.Equal(t, "old/path", payload.CodeSearch().Path)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"parsed_cmd": []any{
				map[string]any{
					"type": "grep", "query": "needle_old", "path": ".", "include": "*.txt",
				},
			},
		}, nil)
		cs := payload.CodeSearch()
		require.Equal(t, "needle_old", cs.Query)
		require.Equal(t, ".", cs.Path)
		require.Equal(t, "*.txt", cs.Glob)
	})

	t.Run("codex structured raw query survives later title hint", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search hint_query in hint/path",
			"raw_input": map[string]any{
				"query": "structured_query", "path": "src",
			},
		})
		n.EnrichFromToolCallUpdate(payload, strPtr("Search for 'needle_old' in ."), nil, nil, nil)
		cs := payload.CodeSearch()
		require.Equal(t, "structured_query", cs.Query)
		require.Equal(t, "src", cs.Path)
	})

	t.Run("codex title quoted search preserves literal spaces and embedded in", func(t *testing.T) {
		query, path := codexSearchTitleHints("Search for 'needle_old  in  hay' in src/pkg")
		require.Equal(t, "needle_old  in  hay", query)
		require.Equal(t, "src/pkg", path)
	})

	t.Run("codex title rejects malformed or conflicting quotes", func(t *testing.T) {
		for _, title := range []string{
			"Search for 'needle_old in .",
			"Search for \"needle_old' in .",
			"Search for 'needle_old' in 'src'",
			"Search for needle_old in .",
			"Search 'needle_old in .",
		} {
			query, path := codexSearchTitleHints(title)
			require.Empty(t, query, title)
			require.Empty(t, path, title)
		}
	})
}

func positiveIntegralFloatForTest(t *testing.T) float64 {
	t.Helper()
	// JSON maps cannot carry NaN through encoding, but a direct map can.
	value := 0.0
	return value / value
}

func TestAgentEnrichment_FileChanges(t *testing.T) {
	t.Run("claude recognized write keeps explicit empty content distinct", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("Write", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"file_path": "/workspace/empty.txt", "content": ""},
		})
		mf := payload.ModifyFile()
		require.Equal(t, "replace", string(mf.Mutations[0].Type))
		require.NotNil(t, mf.Mutations[0].LineCount)
		require.Equal(t, 0, *mf.Mutations[0].LineCount)
		require.Equal(t, "/workspace/empty.txt", mf.FilePath)
	})

	t.Run("claude content missing leaves line count absent", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("Write", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"file_path": "/workspace/missing.txt"},
		})
		mf := payload.ModifyFile()
		require.Nil(t, mf.Mutations[0].LineCount)
		require.Empty(t, mf.Mutations[0].Content)
	})

	t.Run("claude unrecognized edit ignores content field", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("Edit", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"file_path": "/workspace/a.ts", "content": "not a write"},
		})
		mf := payload.ModifyFile()
		require.Empty(t, mf.Mutations[0].Content)
		require.Nil(t, mf.Mutations[0].LineCount)
	})

	t.Run("opencode write counts terminated lines", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("write", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"filePath": "/workspace/result.txt", "content": "line\n"},
		})
		mut := payload.ModifyFile().Mutations[0]
		require.Equal(t, "replace", string(mut.Type))
		require.Equal(t, "line\n", mut.Content)
		require.NotNil(t, mut.LineCount)
		require.Equal(t, 1, *mut.LineCount)
	})

	t.Run("antigravity edit binds target replacement to path", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		payload := n.NormalizeToolCall("edit_file", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"Path": "/workspace/a.ts", "Target": "const a = 1;", "Replacement": "const a = 2;",
			},
		})
		mf := payload.ModifyFile()
		require.Equal(t, "/workspace/a.ts", mf.FilePath)
		require.Contains(t, mf.Mutations[0].Diff, "-const a = 1;")
		require.Contains(t, mf.Mutations[0].Diff, "+const a = 2;")
	})

	t.Run("antigravity write binds Content to path", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		payload := n.NormalizeToolCall("write_file", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"Path": "/workspace/result.txt", "Content": "line1\nline2"},
		})
		mf := payload.ModifyFile()
		require.Equal(t, "/workspace/result.txt", mf.FilePath)
		require.Equal(t, "replace", string(mf.Mutations[0].Type))
		require.Equal(t, "line1\nline2", mf.Mutations[0].Content)
		require.NotNil(t, mf.Mutations[0].LineCount)
		require.Equal(t, 2, *mf.Mutations[0].LineCount)
	})

	t.Run("confirmed provider diff supersedes generated replacement", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"filePath": "/workspace/a.ts", "oldString": "old", "newString": "new",
			},
		})
		generated := payload.ModifyFile().Mutations[0]
		require.NotEmpty(t, generated.Diff)
		require.Equal(t, streams.DiffQualityGenerated, generated.DiffQuality())

		oldText := "old\ncontext"
		payload = attachFileContent(payload, []acp.ToolCallContent{{
			Diff: &acp.ToolCallContentDiff{Path: "/workspace/a.ts", OldText: &oldText, NewText: "new\ncontext"},
		}})
		mutations := payload.ModifyFile().Mutations
		require.Len(t, mutations, 1)
		require.Equal(t, streams.DiffQualityConfirmed, mutations[0].DiffQuality())
		require.Contains(t, mutations[0].Diff, "-old")
		require.Contains(t, mutations[0].Diff, "+new")
		require.NotNil(t, mutations[0].Additions)
		require.NotNil(t, mutations[0].Deletions)
		require.Equal(t, 1, *mutations[0].Additions)
		require.Equal(t, 1, *mutations[0].Deletions)

		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"filePath": "/workspace/a.ts", "oldString": "old", "newString": "new",
		}, nil)
		merged := payload.ModifyFile().Mutations[0]
		require.Equal(t, streams.DiffQualityConfirmed, merged.DiffQuality())
		require.Contains(t, merged.Diff, "context")
	})

	t.Run("multi-file snapshot keeps stable order and own bodies", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"changes": map[string]any{
					"test/a.ts": map[string]any{
						"unified_diff": "diff --git a/test/a.ts b/test/a.ts\n--- a/test/a.ts\n+++ b/test/a.ts\n@@ -1,1 +1,1 @@\n-test-old\n+test-new\n",
					},
					"src/a.ts": map[string]any{
						"unified_diff": "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-src-old\n+src-new\n",
					},
				},
			},
		})
		mf := payload.ModifyFile()
		require.Equal(t, "src/a.ts", mf.FilePath)
		require.Len(t, mf.Mutations, 2)
		require.Equal(t, "src/a.ts", mf.Mutations[0].FilePath)
		require.Equal(t, "test/a.ts", mf.Mutations[1].FilePath)
		require.Contains(t, mf.Mutations[0].Diff, "src-new")
		require.NotContains(t, mf.Mutations[0].Diff, "test-new")
		require.Contains(t, mf.Mutations[1].Diff, "test-new")
		require.NotContains(t, mf.Mutations[1].Diff, "src-new")
	})

	t.Run("rename and delete require explicit evidence", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"changes": map[string]any{
					"src/old.ts": map[string]any{
						"type":         "rename",
						"new_path":     "src/new.ts",
						"unified_diff": "diff --git a/src/old.ts b/src/new.ts\nrename from src/old.ts\nrename to src/new.ts\n",
					},
					"src/deleted.ts": map[string]any{
						"type":         "delete",
						"unified_diff": "diff --git a/src/deleted.ts b/src/deleted.ts\ndeleted file mode 100644\n--- a/src/deleted.ts\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-gone\n",
					},
				},
			},
		})
		mf := payload.ModifyFile()
		require.Len(t, mf.Mutations, 2)
		byPath := map[string]streams.FileMutation{}
		for _, mutation := range mf.Mutations {
			byPath[mutation.FilePath] = mutation
		}
		require.Equal(t, streams.MutationRename, byPath["src/old.ts"].Type)
		require.Equal(t, "src/new.ts", byPath["src/old.ts"].NewPath)
		require.Equal(t, streams.MutationDelete, byPath["src/deleted.ts"].Type)
	})

	t.Run("empty new text does not prove deletion", func(t *testing.T) {
		oldText := "old content"
		mf := &streams.ModifyFilePayload{
			FilePath:  "src/a.ts",
			Mutations: []streams.FileMutation{{Type: streams.MutationPatch}},
		}
		enrichModifyFileFromContents(mf, []acp.ToolCallContent{{
			Diff: &acp.ToolCallContentDiff{Path: "src/a.ts", OldText: &oldText, NewText: ""},
		}})
		require.Equal(t, streams.MutationPatch, mf.Mutations[0].Type)
	})

	t.Run("split replacement fields retain their counterpart and explicit empties", func(t *testing.T) {
		cases := []struct {
			agent    string
			toolName string
			pathKey  string
			oldKey   string
			newKey   string
		}{
			{agent: "claude-acp", toolName: "Edit", pathKey: "file_path", oldKey: "old_string", newKey: "new_string"},
			{agent: "opencode-acp", toolName: "edit", pathKey: "filePath", oldKey: "oldString", newKey: "newString"},
			{agent: "antigravity-acp", toolName: "edit_file", pathKey: "Path", oldKey: "Target", newKey: "Replacement"},
		}
		for _, tc := range cases {
			t.Run(tc.agent+" split old then new", func(t *testing.T) {
				n := NewNormalizer(tc.agent)
				payload := n.NormalizeToolCall(tc.toolName, map[string]any{
					"kind":      "edit",
					"raw_input": map[string]any{tc.pathKey: "/workspace/a.ts", tc.oldKey: "old"},
				})
				require.Contains(t, payload.ModifyFile().Mutations[0].Diff, "-old")
				require.NotContains(t, payload.ModifyFile().Mutations[0].Diff, "+new")
				n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{tc.newKey: "new"}, nil)
				merged := payload.ModifyFile().Mutations[0].Diff
				require.Contains(t, merged, "-old")
				require.Contains(t, merged, "+new")

				n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{tc.oldKey: "old"}, nil)
				require.Contains(t, payload.ModifyFile().Mutations[0].Diff, "+new")
				n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{tc.newKey: ""}, nil)
				require.Contains(t, payload.ModifyFile().Mutations[0].Diff, "-old")
				require.NotContains(t, payload.ModifyFile().Mutations[0].Diff, "+new")
			})
		}
	})

	t.Run("replacements stay isolated per target", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("Edit", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"file_path": "/workspace/a.ts", "old_string": "a-old"},
		})
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"file_path": "/workspace/b.ts", "old_string": "b-old",
		}, nil)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"file_path": "/workspace/a.ts", "new_string": "a-new",
		}, nil)
		byPath := map[string]streams.FileMutation{}
		for _, mutation := range payload.ModifyFile().Mutations {
			target := mutation.FilePath
			if target == "" {
				target = payload.ModifyFile().FilePath
			}
			byPath[target] = mutation
		}
		require.Contains(t, byPath["/workspace/a.ts"].Diff, "+a-new")
		require.NotContains(t, byPath["/workspace/a.ts"].Diff, "b-old")
		require.NotContains(t, byPath["/workspace/b.ts"].Diff, "a-new")
	})

	t.Run("numeric helpers share bounds and numeric types", func(t *testing.T) {
		_, ok := positiveInteger(float32(2))
		require.True(t, ok)
		number, ok := nonNegativeIntField(map[string]any{"count": uint16(3)}, "count")
		require.True(t, ok)
		require.Equal(t, 3, number)
		number, ok = nonNegativeIntField(map[string]any{"count": float32(2)}, "count")
		require.True(t, ok)
		require.Equal(t, 2, number)
		_, ok = nonNegativeIntField(map[string]any{"count": float64(1 << 53)}, "count")
		require.False(t, ok)
	})

	t.Run("failed operation retains scope and error without totals", func(t *testing.T) {
		adapter := newTestAdapter()
		t.Cleanup(func() { _ = adapter.Close() })
		adapter.convertToolCallUpdate("session-1", &acp.SessionUpdateToolCall{
			ToolCallId: "edit-fail",
			Title:      "Edit",
			Kind:       acp.ToolKind("edit"),
			Status:     acp.ToolCallStatus("pending"),
			Name:       strPtr("write"),
			RawInput:   map[string]any{"filePath": "/workspace/a.ts", "content": "body"},
		})
		failed := acp.ToolCallStatus("failed")
		event := adapter.convertToolCallResultUpdate("session-1", &acp.SessionToolCallUpdate{
			ToolCallId: "edit-fail",
			Status:     &failed,
			RawOutput:  "permission denied",
		})
		require.NotNil(t, event)
		mf := event.NormalizedPayload.ModifyFile()
		require.Equal(t, "/workspace/a.ts", mf.FilePath)
		require.Equal(t, "permission denied", mf.Error)
		require.Nil(t, mf.Mutations[0].LineCount)
	})
}

func attachFileContent(payload *streams.NormalizedPayload, contents []acp.ToolCallContent) *streams.NormalizedPayload {
	if payload != nil && payload.ModifyFile() != nil {
		mergeModifyFileContents(payload.ModifyFile(), contents)
	}
	return payload
}
