package sqlite

import (
	"encoding/json"
	"testing"
)

func TestAccountingEnvelopeRejectsUncoveredEvidence(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			"type":       "message_chunk",
			"text":       "usage",
			"session_id": "session-1",
			"turn_id":    "turn-1",
			"model":      "model-1",
			"usage": map[string]any{
				"input_tokens": 10, "output_tokens": 2, "output_tokens_present": true,
				"total_tokens": 12,
			},
		}
	}
	valid, err := json.Marshal(base())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := parseAccountingEnvelope(valid, "session-1"); !ok {
		t.Fatal("valid accounting envelope rejected")
	}
	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{name: "nested delivery evidence", mutate: func(root map[string]any) {
			root["data"] = map[string]any{"usage": map[string]any{"input_tokens": 5}}
		}},
		{name: "extra usage field", mutate: func(root map[string]any) {
			root["usage"].(map[string]any)["api_tokens"] = 3
		}},
		{name: "extra root field", mutate: func(root map[string]any) {
			root["cost_subcents"] = 9
		}},
		{name: "unknown root accounting object", mutate: func(root map[string]any) {
			root["metadata"] = map[string]any{"usage_record": map[string]any{"tokens_in": 1}}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := base()
			tc.mutate(root)
			encoded, err := json.Marshal(root)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := parseAccountingEnvelope(encoded, "session-1"); ok {
				t.Fatalf("accounting envelope accepted uncovered evidence: %s", encoded)
			}
		})
	}
}
