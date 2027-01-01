package utility

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"go.uber.org/zap"
)

// serveLegacyGrok answers as a legacy Grok CLI: a flat model list and a
// session/set_model that returns nothing.
func serveLegacyGrok(t *testing.T) (io.Writer, io.Reader) {
	t.Helper()
	requestReader, requestWriter := io.Pipe()
	responseReader, responseWriter := io.Pipe()
	t.Cleanup(func() {
		_ = requestWriter.Close()
		_ = responseReader.Close()
	})
	model := func(id string, efforts ...string) map[string]any {
		return map[string]any{"modelId": id, "name": id, "_meta": map[string]any{
			"supportsReasoningEffort": true, "reasoningEfforts": efforts,
		}}
	}
	results := map[string]any{
		"initialize": map[string]any{"protocolVersion": 1},
		"session/new": map[string]any{"sessionId": "legacy-grok", "models": map[string]any{
			"currentModelId":  "default-model",
			"availableModels": []any{model("default-model", "low"), model("other-model", "high", "xhigh")},
		}},
		"session/set_model": map[string]any{},
	}
	go func() {
		defer func() { _ = responseWriter.Close() }()
		decoder, encoder := json.NewDecoder(requestReader), json.NewEncoder(responseWriter)
		for {
			var request struct {
				ID     json.RawMessage
				Method string
			}
			if decoder.Decode(&request) != nil {
				return
			}
			if result, ok := results[request.Method]; ok {
				_ = encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
			}
		}
	}()
	return requestWriter, responseReader
}

// @covers AC-AGENTS-GROK-002.1
func TestProbeLegacyModelSwitchReportsSelectedModelEfforts(t *testing.T) {
	stdin, stdout := serveLegacyGrok(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	response, err := NewACPInferenceExecutor(zap.NewNop()).probeACPSessionWithContext(
		ctx, stdin, stdout, t.TempDir(), "grok-acp", "other-model", "", nil, nil,
	)
	if err != nil {
		t.Fatalf("probeACPSessionWithContext(): %v", err)
	}
	if response.CurrentModelID != "other-model" {
		t.Fatalf("current model = %q, want the selected model", response.CurrentModelID)
	}
	for _, option := range response.ConfigOptions {
		if option.ID != "reasoning_effort" {
			continue
		}
		if len(option.Options) != 2 || option.Options[0].Value != "high" || option.Options[1].Value != "xhigh" {
			t.Fatalf("reasoning efforts = %+v, want the selected model's", option.Options)
		}
		return
	}
	t.Fatalf("no reasoning effort option in %+v", response.ConfigOptions)
}
