package acp

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// Golden-style cases distilled from acpdbg captures (claude/codex/opencode/cursor).
func TestAgentEnrichment_GoldenFixtures(t *testing.T) {
	t.Run("claude read update with file_path in rawInput", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read File",
		})
		n.EnrichFromToolCallUpdate(payload, strPtr("Read File"), nil, map[string]any{
			"file_path": "/workspace/README.md",
		}, nil)
		if got := payload.ReadFile().FilePath; got != "/workspace/README.md" {
			t.Fatalf("FilePath = %q, want /workspace/README.md", got)
		}
	})

	t.Run("claude read update with toolResponse filePath in meta", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("read", map[string]any{"kind": "read"})
		n.EnrichFromToolCallUpdate(payload, nil, map[string]any{
			"claudeCode": map[string]any{
				"toolResponse": map[string]any{
					"file": map[string]any{"filePath": "/workspace/src/index.ts"},
				},
			},
		}, nil, nil)
		if got := payload.ReadFile().FilePath; got != "/workspace/src/index.ts" {
			t.Fatalf("FilePath = %q, want /workspace/src/index.ts", got)
		}
	})

	t.Run("opencode read update with filePath", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("read", map[string]any{"kind": "read", "title": "read"})
		n.EnrichFromToolCallUpdate(payload, strPtr("read"), nil, map[string]any{
			"filePath": "/workspace/README.md",
		}, nil)
		if got := payload.ReadFile().FilePath; got != "/workspace/README.md" {
			t.Fatalf("FilePath = %q, want /workspace/README.md", got)
		}
	})

	t.Run("codex read from locations on initial frame", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read README.md",
			"locations": []any{
				map[string]any{"path": "/workspace/README.md"},
			},
		})
		if got := payload.ReadFile().FilePath; got != "/workspace/README.md" {
			t.Fatalf("FilePath = %q, want /workspace/README.md", got)
		}
	})

	t.Run("codex read from title when structured fields absent", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read apps/web/lib/utils.ts",
		})
		if got := payload.ReadFile().FilePath; got != "apps/web/lib/utils.ts" {
			t.Fatalf("FilePath = %q, want apps/web/lib/utils.ts", got)
		}
	})

	t.Run("codex search from title", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search tool_call in apps/backend",
		})
		cs := payload.CodeSearch()
		if cs.Query != "tool_call" || cs.Path != "apps/backend" {
			t.Fatalf("CodeSearch = (%q, %q), want (tool_call, apps/backend)", cs.Query, cs.Path)
		}
	})

	t.Run("codex search fills path from title when query in rawInput", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search tool_call in apps/backend",
			"raw_input": map[string]any{
				"query": "tool_call",
			},
		})
		cs := payload.CodeSearch()
		if cs.Query != "tool_call" || cs.Path != "apps/backend" {
			t.Fatalf("CodeSearch = (%q, %q), want (tool_call, apps/backend)", cs.Query, cs.Path)
		}
	})

	t.Run("codex edit from changes map", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{"kind": "edit"})
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"changes": map[string]any{
				"src/main.go": map[string]any{
					"unified_diff": "--- a/src/main.go\n+++ b/src/main.go\n",
				},
			},
		}, nil)
		mf := payload.ModifyFile()
		if mf.FilePath != "src/main.go" {
			t.Fatalf("FilePath = %q, want src/main.go", mf.FilePath)
		}
		if mf.Mutations[0].Diff == "" {
			t.Fatal("expected unified diff from codex changes map")
		}
	})

	t.Run("claude modify synthesises unified diff from old_string/new_string", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{"kind": "edit"})
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"file_path":  "/workspace/main.go",
			"old_string": "foo",
			"new_string": "bar",
		}, nil)
		mf := payload.ModifyFile()
		if mf.FilePath != "/workspace/main.go" {
			t.Fatalf("FilePath = %q, want /workspace/main.go", mf.FilePath)
		}
		if len(mf.Mutations) == 0 || mf.Mutations[0].Diff == "" {
			t.Fatal("expected non-empty diff from claude enricher")
		}
	})

	t.Run("opencode modify synthesises unified diff from oldString/newString", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("edit", map[string]any{"kind": "edit"})
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{
			"filePath":  "/workspace/main.go",
			"oldString": "foo",
			"newString": "bar",
		}, nil)
		mf := payload.ModifyFile()
		if mf.FilePath != "/workspace/main.go" {
			t.Fatalf("FilePath = %q, want /workspace/main.go", mf.FilePath)
		}
		if len(mf.Mutations) == 0 || mf.Mutations[0].Diff == "" {
			t.Fatal("expected non-empty diff from opencode enricher")
		}
	})

	t.Run("cursor read does not infer path from generic title", func(t *testing.T) {
		n := NewNormalizer("cursor-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read File",
		})
		n.EnrichFromToolCallUpdate(payload, strPtr("Read File"), nil, nil, nil)
		if got := payload.ReadFile().FilePath; got != "" {
			t.Fatalf("FilePath = %q, want empty", got)
		}
	})

	t.Run("common layer without agent does not parse codex titles", func(t *testing.T) {
		n := NewNormalizer("")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search tool_call in apps/backend",
		})
		cs := payload.CodeSearch()
		if cs.Query != "" || cs.Path != "" {
			t.Fatalf("CodeSearch = (%q, %q), want empty fields without enricher", cs.Query, cs.Path)
		}
	})

	runReadSearchFixtureCases(t)
}

func TestCodexParsedCmdSearch(t *testing.T) {
	query, path := codexParsedCmdSearch(map[string]any{
		"parsed_cmd": []any{
			map[string]any{"type": "grep", "query": "first", "path": "a/"},
			map[string]any{"type": "grep", "query": "second", "path": "b/"},
		},
	})
	if query != "first" || path != "a/" {
		t.Fatalf("codexParsedCmdSearch() = (%q, %q), want (first, a/)", query, path)
	}
	query, path, glob := codexParsedCmdSearchDetails(map[string]any{
		"parsed_cmd": []any{
			map[string]any{"type": "grep", "query": "needle_old", "path": ".", "include": "*.txt"},
		},
	})
	if query != "needle_old" || path != "." || glob != "*.txt" {
		t.Fatalf("codexParsedCmdSearchDetails() = (%q, %q, %q), want (needle_old, ., *.txt)", query, path, glob)
	}
}

func TestCodexCanonicalChange(t *testing.T) {
	path, diff := codexCanonicalChange(map[string]any{
		"z.go": map[string]any{"unified_diff": "diff-z"},
		"a.go": map[string]any{"unified_diff": "diff-a"},
	})
	if path != "a.go" || diff != "diff-a" {
		t.Fatalf("codexCanonicalChange() = (%q, %q), want (a.go, diff-a)", path, diff)
	}
}

func TestCodexTitleHints(t *testing.T) {
	tests := []struct {
		name        string
		readTitle   string
		wantRead    string
		searchTitle string
		wantQuery   string
		wantPath    string
	}{
		{
			name:      "read rejects generic label",
			readTitle: "Read File",
			wantRead:  "",
		},
		{
			name:      "read accepts path",
			readTitle: "Read README.md",
			wantRead:  "README.md",
		},
		{
			name:        "search query only",
			searchTitle: "Search tool_call",
			wantQuery:   "tool_call",
		},
		{
			name:        "search query and path",
			searchTitle: "Search tool_call in apps/backend",
			wantQuery:   "tool_call",
			wantPath:    "apps/backend",
		},
		{
			name:        "list directory",
			searchTitle: "List /workspace",
			wantPath:    "/workspace",
		},
		{
			name:        "quoted search form with spaces and embedded in",
			searchTitle: "Search for 'needle  in hay' in src/app",
			wantQuery:   "needle  in hay",
			wantPath:    "src/app",
		},
		{
			name:        "quoted search form rejects unterminated quote",
			searchTitle: "Search for 'needle_old in .",
		},
		{
			name:        "quoted search form rejects conflicting quotes",
			searchTitle: "Search for \"needle' in .",
		},
		{
			name:        "quoted search form rejects quoted path",
			searchTitle: "Search for 'needle_old' in 'src'",
		},
		{
			name:        "quoted search for",
			searchTitle: "Search for 'needle_old' in .",
			wantQuery:   "needle_old",
			wantPath:    ".",
		},
		{
			name:        "quoted search preserves spaces and embedded in",
			searchTitle: "Search for 'needle_old  in  hay' in src/pkg",
			wantQuery:   "needle_old  in  hay",
			wantPath:    "src/pkg",
		},
		{
			name:        "malformed quoted search rejected",
			searchTitle: "Search for 'needle_old in .",
		},
		{
			name:        "conflicting quotes rejected",
			searchTitle: "Search for \"needle_old' in .",
		},
		{
			name:        "quoted path rejected",
			searchTitle: "Search for 'needle_old' in 'src'",
		},
		{
			name:        "unquoted quoted prefix rejected",
			searchTitle: "Search 'needle_old in .",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.readTitle != "" {
				if got := codexReadTitleHint(tt.readTitle); got != tt.wantRead {
					t.Errorf("codexReadTitleHint(%q) = %q, want %q", tt.readTitle, got, tt.wantRead)
				}
			}
			if tt.searchTitle != "" {
				query, path := codexSearchTitleHints(tt.searchTitle)
				if query != tt.wantQuery || path != tt.wantPath {
					t.Errorf("codexSearchTitleHints(%q) = (%q, %q), want (%q, %q)",
						tt.searchTitle, query, path, tt.wantQuery, tt.wantPath)
				}
			}
		})
	}
}

func TestNormalizeToolCall_CodexShapes(t *testing.T) {
	normalizer := NewNormalizer("codex-acp")

	t.Run("read from file_path raw_input", func(t *testing.T) {
		payload := normalizer.NormalizeToolCall("read", map[string]any{
			"kind":      "read",
			"title":     "Read",
			"raw_input": map[string]any{"file_path": "/tmp/test.go"},
		})
		if got := payload.ReadFile().FilePath; got != "/tmp/test.go" {
			t.Fatalf("FilePath = %q, want /tmp/test.go", got)
		}
	})

	t.Run("read from locations", func(t *testing.T) {
		payload := normalizer.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read README.md",
			"locations": []any{
				map[string]any{"path": "/workspace/README.md"},
			},
		})
		if got := payload.ReadFile().FilePath; got != "/workspace/README.md" {
			t.Fatalf("FilePath = %q, want /workspace/README.md", got)
		}
	})

	t.Run("read from codex title when path fields absent", func(t *testing.T) {
		payload := normalizer.NormalizeToolCall("read", map[string]any{
			"kind":  "read",
			"title": "Read apps/web/lib/utils.ts",
		})
		if got := payload.ReadFile().FilePath; got != "apps/web/lib/utils.ts" {
			t.Fatalf("FilePath = %q, want apps/web/lib/utils.ts", got)
		}
	})

	t.Run("search from codex title", func(t *testing.T) {
		payload := normalizer.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search tool_call in apps/backend",
		})
		cs := payload.CodeSearch()
		if cs.Query != "tool_call" || cs.Path != "apps/backend" {
			t.Fatalf("CodeSearch = (%q, %q), want (tool_call, apps/backend)", cs.Query, cs.Path)
		}
	})

	t.Run("search fills missing path from title when query present in raw_input", func(t *testing.T) {
		payload := normalizer.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search tool_call in apps/backend",
			"raw_input": map[string]any{
				"query": "tool_call",
			},
		})
		cs := payload.CodeSearch()
		if cs.Query != "tool_call" || cs.Path != "apps/backend" {
			t.Fatalf("CodeSearch = (%q, %q), want (tool_call, apps/backend)", cs.Query, cs.Path)
		}
	})
}

func TestNormalizeToolCall_CursorGenericTitle(t *testing.T) {
	normalizer := NewNormalizer("cursor-acp")
	payload := normalizer.NormalizeToolCall("read", map[string]any{
		"kind":  "read",
		"title": "Read File",
	})
	if got := payload.ReadFile().FilePath; got != "" {
		t.Fatalf("FilePath = %q, want empty", got)
	}
	if payload.Kind() != streams.ToolKindReadFile {
		t.Fatalf("Kind = %q, want read_file", payload.Kind())
	}
}

func strPtr(s string) *string {
	return &s
}

func TestNormalizeToolCall_ReadRanges(t *testing.T) {
	t.Run("claude retains offset and limit across split updates", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("read", map[string]any{"kind": "read", "raw_input": map[string]any{}})
		n.UpdatePayloadInput(payload, map[string]any{"offset": float64(2)}, nil)
		n.EnrichFromToolCallUpdate(payload, nil, nil, map[string]any{"offset": float64(2)}, nil)
		n.UpdatePayloadInput(payload, map[string]any{"limit": float64(2)}, nil)
		n.UpdatePayloadInput(payload, map[string]any{"file_path": "/workspace/src/a.go"}, nil)
		n.EnrichFromToolCallUpdate(payload, nil, nil, nil, nil)
		rf := payload.ReadFile()
		if rf.FilePath != "/workspace/src/a.go" || rf.Offset != 2 || rf.Limit != 2 {
			t.Fatalf("ReadFile = %+v, want path /workspace/src/a.go offset 2 limit 2", rf)
		}
	})

	t.Run("opencode initial read retains explicit range", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind": "read",
			"raw_input": map[string]any{
				"filePath": "/workspace/README.md", "offset": float64(2), "limit": float64(2),
			},
		})
		rf := payload.ReadFile()
		if rf.FilePath != "/workspace/README.md" || rf.Offset != 2 || rf.Limit != 2 {
			t.Fatalf("ReadFile = %+v, want offset 2 limit 2", rf)
		}
	})

	t.Run("invalid bounds stay absent", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			agent   string
			raw     map[string]any
			wantOff int
			wantLim int
		}{
			{name: "claude negative offset", agent: "claude-acp", raw: map[string]any{"file_path": "a.go", "offset": -1, "limit": 2}},
			{name: "claude fractional limit", agent: "claude-acp", raw: map[string]any{"file_path": "a.go", "offset": 2, "limit": 2.5}},
			{name: "opencode string offset", agent: "opencode-acp", raw: map[string]any{"filePath": "a.go", "offset": "2", "limit": 2}},
			{name: "zero bounds", agent: "claude-acp", raw: map[string]any{"file_path": "a.go", "offset": 0, "limit": 0}},
			{name: "overflow", agent: "opencode-acp", raw: map[string]any{"filePath": "a.go", "offset": float64(1 << 60), "limit": 1}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				n := NewNormalizer(tc.agent)
				payload := n.NormalizeToolCall("read", map[string]any{"kind": "read", "raw_input": tc.raw})
				rf := payload.ReadFile()
				if rf.Offset != tc.wantOff || rf.Limit != tc.wantLim {
					t.Fatalf("ReadFile = %+v, want offset %d limit %d", rf, tc.wantOff, tc.wantLim)
				}
			})
		}
	})

	t.Run("multi-file selector never carries a single range", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("read", map[string]any{"kind": "read"})
		n.UpdatePayloadInput(payload, map[string]any{"file_path": "a.go:1-10", "offset": 2, "limit": 2}, nil)
		if rf := payload.ReadFile(); rf.Offset != 2 || rf.Limit != 2 {
			t.Fatalf("single file setup = %+v", rf)
		}
		n.UpdatePayloadInput(payload, map[string]any{"file_path": "a.go:1-10,b.go:1-10", "offset": 2, "limit": 2}, nil)
		rf := payload.ReadFile()
		if rf.Offset != 0 || rf.Limit != 0 || rf.FilePath != "a.go:1-10,b.go:1-10" {
			t.Fatalf("multi-file ReadFile = %+v, want raw path and no range", rf)
		}
	})

	t.Run("antigravity uses inclusive bounds and split fields", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		payload := n.NormalizeToolCall("read_file", map[string]any{
			"kind": "read",
			"raw_input": map[string]any{
				"Path": "/workspace/src/a.go", "StartLine": float64(2), "EndLine": float64(3),
			},
		})
		rf := payload.ReadFile()
		if rf.FilePath != "/workspace/src/a.go" || rf.Offset != 2 || rf.Limit != 2 {
			t.Fatalf("ReadFile = %+v, want offset 2 limit 2", rf)
		}

		split := n.NormalizeToolCall("read_file", map[string]any{"kind": "read", "raw_input": map[string]any{}})
		n.UpdatePayloadInput(split, map[string]any{"Path": "/workspace/src/b.go"}, nil)
		n.EnrichFromToolCallUpdate(split, nil, nil, map[string]any{"Path": "/workspace/src/b.go", "StartLine": float64(2)}, nil)
		if got := split.ReadFile(); got.Offset != 0 || got.Limit != 0 {
			t.Fatalf("split start before end = %+v, want absent range", got)
		}
		n.EnrichFromToolCallUpdate(split, nil, nil, map[string]any{"EndLine": float64(3)}, nil)
		if got := split.ReadFile(); got.Offset != 2 || got.Limit != 2 {
			t.Fatalf("split finished range = %+v, want offset 2 limit 2", got)
		}
		n.EnrichFromToolCallUpdate(split, nil, nil, nil, nil)
		if got := split.ReadFile(); got.Offset != 2 || got.Limit != 2 {
			t.Fatalf("status-only frame lost range = %+v", got)
		}
	})

	t.Run("antigravity rejects invalid ranges", func(t *testing.T) {
		for name, raw := range map[string]map[string]any{
			"reversed":   {"Path": "/w/a.go", "StartLine": float64(4), "EndLine": float64(2)},
			"overflow":   {"Path": "/w/a.go", "StartLine": float64(1), "EndLine": float64(1 << 60)},
			"negative":   {"Path": "/w/a.go", "StartLine": float64(-1), "EndLine": float64(3)},
			"fractional": {"Path": "/w/a.go", "StartLine": 2.5, "EndLine": 3.0},
		} {
			t.Run(name, func(t *testing.T) {
				n := NewNormalizer("antigravity-acp")
				payload := n.NormalizeToolCall("read_file", map[string]any{"kind": "read", "raw_input": raw})
				rf := payload.ReadFile()
				if rf.Offset != 0 || rf.Limit != 0 {
					t.Fatalf("invalid range kept offset=%d limit=%d", rf.Offset, rf.Limit)
				}
			})
		}
	})

	t.Run("codex path only keeps range unknown", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("read", map[string]any{
			"kind":      "read",
			"locations": []any{map[string]any{"path": "/workspace/a.go"}},
		})
		rf := payload.ReadFile()
		if rf.FilePath != "/workspace/a.go" || rf.Offset != 0 || rf.Limit != 0 {
			t.Fatalf("ReadFile = %+v, want path only", rf)
		}
	})
}

func TestNormalizeToolCall_SearchScope(t *testing.T) {
	t.Run("opencode grep keeps query directory and include distinct", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		payload := n.NormalizeToolCall("grep", map[string]any{
			"kind": "search",
			"raw_input": map[string]any{
				"pattern": "needle_old", "path": ".", "include": "*.txt",
			},
		})
		cs := payload.CodeSearch()
		if cs.Query != "needle_old" || cs.Path != "." || cs.Glob != "*.txt" || cs.Pattern != "needle_old" {
			t.Fatalf("CodeSearch = %+v, want distinct query/path/glob", cs)
		}
	})

	t.Run("opencode late pattern updates preserve tool identity", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		grep := n.NormalizeToolCall("grep", map[string]any{"kind": "search", "raw_input": map[string]any{}})
		n.UpdatePayloadInput(grep, map[string]any{"pattern": "needle_old"}, nil)
		n.UpdatePayloadInput(grep, map[string]any{"include": "*.txt"}, nil)
		n.UpdatePayloadInput(grep, map[string]any{"path": "."}, nil)
		if cs := grep.CodeSearch(); cs.Query != "needle_old" || cs.Path != "." || cs.Glob != "*.txt" {
			t.Fatalf("grep CodeSearch = %+v", cs)
		}

		glob := n.NormalizeToolCall("glob", map[string]any{"kind": "search", "raw_input": map[string]any{}})
		n.UpdatePayloadInput(glob, map[string]any{"pattern": "**/*.test.ts"}, nil)
		n.UpdatePayloadInput(glob, map[string]any{"path": "."}, nil)
		cs := glob.CodeSearch()
		if cs.Query != "" || cs.Glob != "**/*.test.ts" || cs.Path != "." {
			t.Fatalf("glob CodeSearch = %+v, want glob without invented query", cs)
		}
	})

	t.Run("codex quoted title supplies missing details", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind": "search", "title": "Search for 'needle_old' in .",
		})
		cs := payload.CodeSearch()
		if cs.Query != "needle_old" || cs.Path != "." || cs.Glob != "" {
			t.Fatalf("CodeSearch = %+v, want query needle_old path .", cs)
		}
	})

	t.Run("structured input overrides earlier title hint", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind": "search", "title": "Search for 'needle_old' in .",
		})
		update := map[string]any{
			"parsed_cmd": []any{map[string]any{"type": "grep", "query": "real_query", "path": "src", "include": "*.go"}},
		}
		n.UpdatePayloadInput(payload, update, nil)
		n.EnrichFromToolCallUpdate(payload, strPtr("Search for 'needle_old' in ."), nil, update, nil)
		cs := payload.CodeSearch()
		if cs.Query != "real_query" || cs.Path != "src" || cs.Glob != "*.go" {
			t.Fatalf("CodeSearch = %+v, want structured query/path/glob", cs)
		}
	})

	t.Run("later title hint never replaces structured input", func(t *testing.T) {
		n := NewNormalizer("codex-acp")
		payload := n.NormalizeToolCall("search", map[string]any{
			"kind":  "search",
			"title": "Search for 'hint' in .",
			"raw_input": map[string]any{
				"parsed_cmd": []any{map[string]any{"type": "grep", "query": "structured", "path": "src"}},
			},
		})
		n.EnrichFromToolCallUpdate(payload, strPtr("Search for 'needle_old' in ."), nil, nil, nil)
		cs := payload.CodeSearch()
		if cs.Query != "structured" || cs.Path != "src" {
			t.Fatalf("CodeSearch = %+v, want structured values", cs)
		}
	})
}

func TestNormalizeToolCall_FileChanges(t *testing.T) {
	t.Run("claude write content is recognized and keeps empty content distinct", func(t *testing.T) {
		n := NewNormalizer("claude-acp")
		payload := n.NormalizeToolCall("Write", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"file_path": "/workspace/result.txt", "content": "",
			},
		})
		mf := payload.ModifyFile()
		if mf.FilePath != "/workspace/result.txt" || len(mf.Mutations) != 1 {
			t.Fatalf("ModifyFile = %+v", mf)
		}
		mut := mf.Mutations[0]
		if mut.Type != streams.MutationReplace || mut.LineCount == nil || *mut.LineCount != 0 {
			t.Fatalf("empty write mutation = %+v, want replace with line_count 0", mut)
		}

		unrecognized := n.NormalizeToolCall("Edit", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"file_path": "/workspace/result.txt", "content": "not a write",
			},
		})
		if got := unrecognized.ModifyFile().Mutations[0]; got.Content != "" || got.LineCount != nil {
			t.Fatalf("unrecognized edit accepted content: %+v", got)
		}

		missing := n.NormalizeToolCall("Write", map[string]any{
			"kind": "edit", "raw_input": map[string]any{"file_path": "/workspace/missing.txt"},
		})
		if got := missing.ModifyFile().Mutations[0]; got.LineCount != nil {
			t.Fatalf("missing write content got line_count: %+v", got)
		}
	})

	t.Run("opencode write and edit bind path and operation", func(t *testing.T) {
		n := NewNormalizer("opencode-acp")
		write := n.NormalizeToolCall("write", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"filePath": "/workspace/out.txt", "content": "a\nb\n"},
		})
		mut := write.ModifyFile().Mutations[0]
		if mut.Type != streams.MutationReplace || mut.Content != "a\nb\n" || mut.LineCount == nil || *mut.LineCount != 2 {
			t.Fatalf("write mutation = %+v", mut)
		}
		edit := n.NormalizeToolCall("edit", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"filePath": "/workspace/out.txt", "oldString": "a", "newString": "b"},
		})
		em := edit.ModifyFile().Mutations[0]
		if em.Type != streams.MutationPatch || em.Diff == "" || em.DiffQuality() != streams.DiffQualityGenerated {
			t.Fatalf("edit mutation = %+v", em)
		}
	})

	t.Run("antigravity binds Target Replacement and write Content to Path", func(t *testing.T) {
		n := NewNormalizer("antigravity-acp")
		edit := n.NormalizeToolCall("edit_file", map[string]any{
			"kind": "edit",
			"raw_input": map[string]any{
				"Path": "/workspace/src/a.ts", "Target": "before", "Replacement": "after",
			},
		})
		mf := edit.ModifyFile()
		if mf.FilePath != "/workspace/src/a.ts" || len(mf.Mutations) != 1 {
			t.Fatalf("edit payload = %+v", mf)
		}
		if mf.Mutations[0].Type != streams.MutationPatch || mf.Mutations[0].Diff == "" ||
			mf.Mutations[0].DiffQuality() != streams.DiffQualityGenerated {
			t.Fatalf("edit mutation = %+v", mf.Mutations[0])
		}
		write := n.NormalizeToolCall("write_file", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"Path": "/workspace/src/new.ts", "Content": "only\n"},
		})
		wm := write.ModifyFile().Mutations[0]
		if wm.Type != streams.MutationReplace || wm.Content != "only\n" || wm.LineCount == nil || *wm.LineCount != 1 {
			t.Fatalf("write mutation = %+v", wm)
		}
		ignored := n.NormalizeToolCall("edit_file", map[string]any{
			"kind":      "edit",
			"raw_input": map[string]any{"Path": "/workspace/src/a.ts", "Content": "ignored"},
		})
		if got := ignored.ModifyFile().Mutations[0]; got.Content != "" || got.LineCount != nil {
			t.Fatalf("edit accepted write content: %+v", got)
		}
	})
}
