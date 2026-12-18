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
			got, err := ReduceToolPayload(tc.typ, raw, time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.Empty(t, got.Reason)
			require.NotContains(t, string(got.Metadata), "secret")
			require.Contains(t, string(got.Metadata), "9007199254740993")
			require.Equal(t, int64(len(raw)-len(got.Metadata)), got.RemovedBytes)
			var m map[string]any
			require.NoError(t, json.Unmarshal(got.Metadata, &m))
			require.True(t, ToolPayloadRemoved(m))
			again, err := ReduceToolPayload(tc.typ, got.Metadata, time.Now())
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
			got, err := ReduceToolPayload(tc.typ, []byte(tc.raw), time.Now())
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
		got, err := ReduceToolPayload("tool_execute", raw, time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC))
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
	repaired, err := ReduceToolPayload("tool_edit", raw, time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC))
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
	again, err := ReduceToolPayload("tool_edit", repaired.Metadata, time.Now())
	require.NoError(t, err)
	require.Equal(t, "already_removed", again.Reason)
	require.Equal(t, repaired.Metadata, again.Metadata)
}

func TestReduceToolPayloadMultiFileStripsAllBodiesAndCounts(t *testing.T) {
	secret := strings.Repeat("SUPERSECRET ", 200)
	raw := []byte(`{"tool_call_id":"multi","status":"complete","normalized":{"kind":"modify_file","modify_file":{"file_path":"src/a.ts","omitted":true,"error":"permission denied","mutations":[` +
		`{"type":"patch","file_path":"src/a.ts","diff":"` + secret + `diff","old_content":"` + secret + `old","new_content":"` + secret + `new","additions":2,"deletions":1},` +
		`{"type":"rename","file_path":"src/old.ts","new_path":"src/new.ts","content":"` + secret + `rename","line_count":3},` +
		`{"type":"replace","file_path":"src/b.ts","content":"` + secret + `b"}]}}}`)
	original := append([]byte(nil), raw...)
	reduced, err := ReduceToolPayload("tool_edit", raw, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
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
