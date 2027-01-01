package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// @covers AC-SYSTEM-PAGE-TOOL-PAYLOAD-RETENTION-002.3
func TestReduceToolPayloadFieldMatrix(t *testing.T) {
	for _, tc := range []struct{ kind, typ, body string }{
		{"shell_exec", "tool_execute", `"command":"ls","output":{"stdout":"PAYLOAD","stderr":"PAYLOAD","exit_code":0}`},
		{"read_file", "tool_read", `"file_path":"a","output":{"content":"PAYLOAD","line_count":1}`},
		{"modify_file", "tool_edit", `"file_path":"a","mutations":[{"type":"edit","content":"PAYLOAD","old_content":"PAYLOAD","new_content":"PAYLOAD","diff":"PAYLOAD"}]`},
		{"code_search", "tool_search", `"query":"a","output":{"files":["PAYLOAD"],"file_count":1}`},
		{"http_request", "tool_call", `"url":"https://example.com","response":"PAYLOAD"`},
		{"generic", "tool_call", `"name":"ordinary_tool","input":{"arg":"PAYLOAD"},"output":"PAYLOAD"`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			raw := []byte(`{"tool_call_id":"id","title":"title","future":9007199254740993,"normalized":{"kind":"` + tc.kind + `","` + tc.kind + `":{` + strings.ReplaceAll(tc.body, "PAYLOAD", strings.Repeat("secret", 200)) + `,"future":9007199254740993}},"result":"` + strings.Repeat("secret", 200) + `"}`)
			got, err := ReduceToolPayload(tc.typ, raw, time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC), ToolPayloadRuleSetV1)
			require.NoError(t, err)
			require.Empty(t, got.Reason)
			require.NotContains(t, string(got.Metadata), "secret")
			require.Contains(t, string(got.Metadata), "9007199254740993")
			require.Equal(t, int64(len(raw)-len(got.Metadata)), got.RemovedBytes)
			var m map[string]any
			require.NoError(t, json.Unmarshal(got.Metadata, &m))
			require.True(t, ToolPayloadRemoved(m))
			again, err := ReduceToolPayload(tc.typ, got.Metadata, time.Now(), ToolPayloadRuleSetV1)
			require.NoError(t, err)
			require.Equal(t, "already_removed", again.Reason)
			require.Equal(t, got.Metadata, again.Metadata)
		})
	}
}

func TestReduceToolPayloadSkipsUnsafeRecords(t *testing.T) {
	for _, tc := range []struct{ name, typ, raw, reason string }{
		{"invalid", "tool_call", "{", "malformed"},
		{"permission", "permission_request", `{"normalized":{"kind":"generic","generic":{"name":"ordinary","input":"large"}}}`, "unsupported"},
		{"mismatched kind", "tool_read", `{"normalized":{"kind":"shell_exec","shell_exec":{}}}`, "unsupported"},
		{"background", "tool_execute", `{"normalized":{"kind":"shell_exec","shell_exec":{},"background_work":{}}}`, "unsupported"},
		{"control", "tool_call", `{"normalized":{"kind":"generic","generic":{"name":"create_task_kandev","input":"large"}}}`, "unsupported"},
		{"structured envelope", "tool_call", `{"normalized":{"kind":"generic","generic":{"name":"ordinary","output":{"content":[{"type":"resource","resource":{}}]}}}}`, "unsupported"},
		{"string envelope", "tool_call", `{"normalized":{"kind":"generic","generic":{"name":"ordinary","output":"{\"task\":{}}"}}}`, "unsupported"},
		{"unexpected output envelope", "tool_execute", `{"normalized":{"kind":"shell_exec","shell_exec":{"output":{"stdout":{"resource":"must survive"}}}}}`, "malformed"},
		{"invalid output", "tool_execute", `{"normalized":{"kind":"shell_exec","shell_exec":{"output":[]}}}`, "malformed"},
		{"no net savings", "tool_execute", `{"normalized":{"kind":"shell_exec","shell_exec":{"output":{"stdout":"x"}}}}`, "no_payload"},
		{"empty", "tool_execute", `{"normalized":{"kind":"shell_exec","shell_exec":{}}}`, "no_payload"},
		{"oversize", "tool_execute", strings.Repeat("x", ToolPayloadMaxBytes+1), "oversize"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReduceToolPayload(tc.typ, []byte(tc.raw), time.Now(), ToolPayloadRuleSetV1)
			require.NoError(t, err)
			require.Equal(t, tc.reason, got.Reason)
			require.Equal(t, []byte(tc.raw), got.Metadata)
			require.Zero(t, got.RemovedBytes)
		})
	}
}

func TestRemovalMarkerReportsExactNetBytesAtDecimalBoundaries(t *testing.T) {
	for size := 1100; size < 1500; size++ {
		raw := []byte(`{"normalized":{"kind":"shell_exec","shell_exec":{"output":{"stdout":"` + strings.Repeat("x", size) + `"}}}}`)
		got, err := ReduceToolPayload("tool_execute", raw, time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC), ToolPayloadRuleSetV1)
		require.NoError(t, err)
		require.Empty(t, got.Reason)
		var decoded struct {
			Marker struct {
				Bytes float64 `json:"removed_bytes"`
			} `json:"payload_retention"`
		}
		require.NoError(t, json.Unmarshal(got.Metadata, &decoded))
		require.Equal(t, float64(got.RemovedBytes), decoded.Marker.Bytes, "input size %d", size)
	}
}

func TestToolPayloadRemovedFailsClosedForUnknownMarker(t *testing.T) {
	require.False(t, ToolPayloadRemoved(nil))
	require.True(t, ToolPayloadRemoved(map[string]any{"payload_retention": nil}))
}

func TestReduceToolPayloadRepairsEarlierPartialRemoval(t *testing.T) {
	raw := []byte(`{"tool_call_id":"partial","normalized":{"kind":"modify_file","modify_file":{"file_path":"src/a.ts","mutations":[{"type":"patch","file_path":"src/a.ts","content":"gone","additions":7,"deletions":2,"line_count":9}]}},"payload_retention":{"version":1,"removed_at":"2026-12-18T00:00:00Z","removed_fields":["normalized.modify_file.mutations.*.content"],"removed_bytes":1.00000000e+02}}`)
	repaired, err := ReduceToolPayload("tool_edit", raw, time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC), ToolPayloadRuleSetV1)
	require.NoError(t, err)
	require.Empty(t, repaired.Reason)
	require.NotContains(t, string(repaired.Metadata), `"additions"`)
	require.NotContains(t, string(repaired.Metadata), `"deletions"`)
	require.NotContains(t, string(repaired.Metadata), `"line_count"`)
	var decoded struct {
		Marker struct {
			RemovedFields []string `json:"removed_fields"`
			RemovedAt     string   `json:"removed_at"`
		} `json:"payload_retention"`
	}
	require.NoError(t, json.Unmarshal(repaired.Metadata, &decoded))
	require.Equal(t, "2026-12-18T00:00:00Z", decoded.Marker.RemovedAt)
	for _, path := range []string{
		"normalized.modify_file.mutations.*.line_count",
		"normalized.modify_file.mutations.*.additions",
		"normalized.modify_file.mutations.*.deletions",
	} {
		require.Contains(t, decoded.Marker.RemovedFields, path)
	}
	again, err := ReduceToolPayload("tool_edit", repaired.Metadata, time.Now(), ToolPayloadRuleSetV1)
	require.NoError(t, err)
	require.Equal(t, "already_removed", again.Reason)
	require.Equal(t, repaired.Metadata, again.Metadata)
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3
func TestReduceToolPayloadGitHubReads(t *testing.T) {
	removedAt := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	output := func(extra map[string]any) map[string]any {
		value := map[string]any{
			"items": []any{map[string]any{
				"number":     7,
				"created_at": "2026-12-01T00:00:00Z",
				"body":       strings.Repeat("github result ", 80),
			}},
		}
		for key, item := range extra {
			value[key] = item
		}
		return value
	}
	payloadWithResult := func(name string, outputValue, resultValue any) []byte {
		encoded, err := json.Marshal(map[string]any{
			"tool_call_id": "call-1",
			"status":       "complete",
			"title":        "GitHub " + name,
			"normalized": map[string]any{
				"kind": "generic",
				"generic": map[string]any{
					"name":   name,
					"input":  map[string]any{"repository": "owner/repo", "query": strings.Repeat("q", 120)},
					"output": outputValue,
				},
			},
			"result": resultValue,
		})
		require.NoError(t, err)
		return encoded
	}
	payload := func(name string, outputValue any) []byte {
		return payloadWithResult(name, outputValue, strings.Repeat("display result ", 80))
	}
	for _, name := range []string{
		"codex_apps/github.fetch",
		"codex_apps/github.fetch_issue",
		"codex_apps/github.get_pull_request",
		"codex_apps/github.list_issues",
		"codex_apps/github.search_code",
	} {
		t.Run("removes "+name, func(t *testing.T) {
			raw := payload(name, output(nil))
			got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
			require.NoError(t, err)
			require.Empty(t, got.Reason)
			require.Greater(t, got.RemovedBytes, int64(0))
			require.NotContains(t, string(got.Metadata), "github result")
			require.NotContains(t, string(got.Metadata), "display result")
			require.Contains(t, string(got.Metadata), `"name":"`+name+`"`)
			require.Contains(t, string(got.Metadata), `"status":"complete"`)
			require.Contains(t, string(got.Metadata), `"title":"GitHub `+name+`"`)
			legacy, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV1)
			require.NoError(t, err)
			require.Equal(t, "unsupported", legacy.Reason)
			require.Equal(t, raw, legacy.Metadata)
		})
	}
	t.Run("removes string-wrapped structured output", func(t *testing.T) {
		wrapped, err := json.Marshal(output(nil))
		require.NoError(t, err)
		raw := payload("codex_apps/github.get_issue", string(wrapped))
		got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
		require.NoError(t, err)
		require.Empty(t, got.Reason)
		require.NotContains(t, string(got.Metadata), "github result")
	})
	t.Run("keeps JSON text usage evidence", func(t *testing.T) {
		jsonText := `{"token_usage":{"total_tokens":9},"x":"` + strings.Repeat("payload", 80) + `"}`
		envelope := map[string]any{"content": []any{map[string]any{
			"type": "text", "text": jsonText,
		}}}
		for _, tc := range []struct {
			name   string
			output any
			result any
		}{
			{name: "output string", output: jsonText, result: nil},
			{name: "output envelope", output: envelope, result: nil},
			{name: "result string", output: strings.Repeat("plain output ", 40), result: jsonText},
		} {
			t.Run(tc.name, func(t *testing.T) {
				raw := payloadWithResult("codex_apps/github.get_issue", tc.output, tc.result)
				got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
				require.NoError(t, err)
				require.Equal(t, PayloadReasonProtectedUsage, got.Reason)
				require.Equal(t, raw, got.Metadata)
			})
		}
	})
	t.Run("removes created_at-only JSON text envelope", func(t *testing.T) {
		jsonText := `{"created_at":"2026-12-01T00:00:00Z","x":"` + strings.Repeat("payload", 80) + `"}`
		envelope := map[string]any{"content": []any{map[string]any{
			"type": "text", "text": jsonText,
		}}}
		raw := payload("codex_apps/github.get_issue", envelope)
		got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
		require.NoError(t, err)
		require.Empty(t, got.Reason)
		require.NotContains(t, string(got.Metadata), strings.Repeat("payload", 80))
	})
	t.Run("removes prose mentioning protected keys", func(t *testing.T) {
		raw := payload("codex_apps/github.get_issue", "documentation about token_usage and cost is not JSON")
		got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
		require.NoError(t, err)
		require.Empty(t, got.Reason)
		require.NotContains(t, string(got.Metadata), "documentation about token_usage")
	})
	for _, name := range []string{
		"codex_apps/github.create_issue",
		"codex_apps/github.update_pull_request",
		"codex_apps/github.prefetch_issue",
		"codex_apps/github.fetching_issue",
		"codex_apps/github.some_get_issue",
		"codex_apps/github.get",
		"codex_apps/github.get_kandev_issue",
		"kandev/get_issue",
		"codex_apps/other.list_issues",
		"ordinary_tool",
		"codex_apps/github",
	} {
		t.Run("keeps "+name, func(t *testing.T) {
			raw := payload(name, output(nil))
			got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
			require.NoError(t, err)
			require.Equal(t, "unsupported", got.Reason)
			require.Equal(t, raw, got.Metadata)
		})
	}
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"usage", map[string]any{"input_tokens": 5}},
		{"token_usage", map[string]any{"total_tokens": 9}},
		{"cost_subcents", 4},
		{"model", "gpt-5"},
		{"provider", "openai"},
	} {
		t.Run("keeps usage evidence "+tc.key, func(t *testing.T) {
			raw := payload("codex_apps/github.get_pull_request", output(map[string]any{tc.key: tc.value}))
			got, err := ReduceToolPayload("tool_call", raw, removedAt, ToolPayloadRuleSetV2)
			require.NoError(t, err)
			require.Equal(t, PayloadReasonProtectedUsage, got.Reason)
			require.Equal(t, raw, got.Metadata)
		})
	}
}

func TestReduceToolPayloadMultiFileStripsAllBodiesAndCounts(t *testing.T) {
	secret := strings.Repeat("SUPERSECRET ", 200)
	raw := []byte(`{"tool_call_id":"multi","status":"complete","normalized":{"kind":"modify_file","modify_file":{"file_path":"src/a.ts","omitted":true,"error":"permission denied","mutations":[` +
		`{"type":"patch","file_path":"src/a.ts","diff":"` + secret + `diff","old_content":"` + secret + `old","new_content":"` + secret + `new","additions":2,"deletions":1},` +
		`{"type":"rename","file_path":"src/old.ts","new_path":"src/new.ts","content":"` + secret + `rename","line_count":3},` +
		`{"type":"replace","file_path":"src/b.ts","content":"` + secret + `b"}]}}}`)
	original := append([]byte(nil), raw...)
	reduced, err := ReduceToolPayload("tool_edit", raw, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), ToolPayloadRuleSetV1)
	require.NoError(t, err)
	require.Empty(t, reduced.Reason)
	require.Equal(t, original, raw, "source metadata mutated")
	require.NotContains(t, string(reduced.Metadata), "SUPERSECRET")
	require.NotContains(t, string(reduced.Metadata), `"line_count"`)
	require.NotContains(t, string(reduced.Metadata), `"additions"`)
	require.NotContains(t, string(reduced.Metadata), `"deletions"`)
	var decoded struct {
		Normalized struct {
			ModifyFile struct {
				FilePath  string `json:"file_path"`
				Omitted   bool   `json:"omitted"`
				Error     string `json:"error"`
				Mutations []struct {
					Type     string `json:"type"`
					FilePath string `json:"file_path"`
					NewPath  string `json:"new_path"`
					Content  any    `json:"content"`
					Diff     any    `json:"diff"`
				} `json:"mutations"`
			} `json:"modify_file"`
		} `json:"normalized"`
	}
	require.NoError(t, json.Unmarshal(reduced.Metadata, &decoded))
	mf := decoded.Normalized.ModifyFile
	require.Equal(t, "src/a.ts", mf.FilePath)
	require.True(t, mf.Omitted)
	require.Equal(t, "permission denied", mf.Error)
	require.Len(t, mf.Mutations, 3)
	require.Equal(t, "src/a.ts", mf.Mutations[0].FilePath)
	require.Equal(t, "src/old.ts", mf.Mutations[1].FilePath)
	require.Equal(t, "src/new.ts", mf.Mutations[1].NewPath)
	require.Equal(t, "src/b.ts", mf.Mutations[2].FilePath)
	require.Nil(t, mf.Mutations[0].Diff)
	require.Nil(t, mf.Mutations[2].Content)
}
