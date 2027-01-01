package cleanup

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func githubResultOutput(secret string, extra map[string]any) map[string]any {
	output := map[string]any{
		"total_count": 1,
		"items": []any{map[string]any{
			"number":     12,
			"title":      "Fix the build",
			"created_at": "2026-01-02T03:04:05Z",
			"body":       strings.Repeat(secret, 40),
		}},
	}
	for key, value := range extra {
		output[key] = value
	}
	return output
}

func githubResultMetadata(name string, output map[string]any) map[string]any {
	return map[string]any{
		"tool_call_id": "tool-call-github",
		"status":       "complete",
		"title":        "GitHub " + name,
		"normalized": map[string]any{
			"kind": "generic",
			"generic": map[string]any{
				"name":   name,
				"input":  map[string]any{"repository": "owner/repo", "query": strings.Repeat("query", 40)},
				"output": output,
			},
		},
		"result": strings.Repeat("display output ", 40),
	}
}

func messageMetadataObject(t *testing.T, raw string) map[string]any {
	t.Helper()
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &decoded))
	return decoded
}

func requireGitHubToolIdentity(t *testing.T, raw, name string) {
	t.Helper()
	metadata := messageMetadataObject(t, raw)
	require.Equal(t, "complete", metadata["status"])
	require.Equal(t, "GitHub "+name, metadata["title"])
	normalized, ok := metadata["normalized"].(map[string]any)
	require.True(t, ok)
	generic, ok := normalized["generic"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, name, generic["name"])
}
