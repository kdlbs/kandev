package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func intPtrForFileToolTest(value int) *int { return &value }

func TestFileToolHistory(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-file-tools", "session-file-tools", "turn-file-tools")

	t.Run("older single-file records remain readable", func(t *testing.T) {
		legacy := &models.Message{
			ID:            "legacy-file-tool",
			TaskID:        "task-file-tools",
			TaskSessionID: "session-file-tools",
			TurnID:        "turn-file-tools",
			AuthorType:    models.MessageAuthorAgent,
			Type:          models.MessageTypeToolEdit,
			Content:       "Edit utils.ts",
			Metadata: map[string]any{
				"tool_call_id": "legacy-call",
				"status":       "complete",
				"normalized": map[string]any{
					"kind": "modify_file",
					"modify_file": map[string]any{
						"file_path": "apps/web/lib/utils.ts",
						"mutations": []any{
							map[string]any{"type": "create", "content": "legacy body", "start_line": 1},
						},
					},
				},
			},
		}
		require.NoError(t, repo.CreateMessage(ctx, legacy))
		got, err := repo.GetMessage(ctx, legacy.ID)
		require.NoError(t, err)
		normalized := got.Metadata["normalized"].(map[string]any)
		modify := normalized["modify_file"].(map[string]any)
		require.Equal(t, "apps/web/lib/utils.ts", modify["file_path"])
		mutations := modify["mutations"].([]any)
		require.Len(t, mutations, 1)
		first := mutations[0].(map[string]any)
		require.Equal(t, "create", first["type"])
		require.Equal(t, "legacy body", first["content"])
		_, hasFilePath := first["file_path"]
		require.False(t, hasFilePath)
	})

	t.Run("multi-file payload survives save reopen and removal", func(t *testing.T) {
		one, zero := intPtrForFileToolTest(1), intPtrForFileToolTest(0)
		secretBody := strings.Repeat("old-a-secret ", 200)
		payload := streams.NewModifyFile("src/a.ts", []streams.FileMutation{
			{
				Type:      streams.MutationPatch,
				FilePath:  "src/a.ts",
				Diff:      "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-" + secretBody + "\n+new-a\n",
				StartLine: 2, EndLine: 4,
				Additions: one, Deletions: one,
			},
			{
				Type:     streams.MutationRename,
				FilePath: "src/old.ts",
				NewPath:  "src/new.ts",
				Diff:     "diff --git a/src/old.ts b/src/new.ts\nrename from " + secretBody + "\nrename to src/new.ts\n",
			},
			{
				Type:      streams.MutationCreate,
				FilePath:  "src/empty.ts",
				Content:   "",
				LineCount: zero,
			},
		})
		streams.CanonicalizeModifyFileTargets(payload.ModifyFile())
		payload.ModifyFile().Omitted = true
		before, err := json.Marshal(payload)
		require.NoError(t, err)
		message := &models.Message{
			ID:            "multi-file-tool",
			TaskID:        "task-file-tools",
			TaskSessionID: "session-file-tools",
			TurnID:        "turn-file-tools",
			AuthorType:    models.MessageAuthorAgent,
			Type:          models.MessageTypeToolEdit,
			Content:       "Edit files",
			Metadata: map[string]any{
				"tool_call_id": "multi-call",
				"status":       "complete",
				"normalized":   payload,
			},
		}
		require.NoError(t, repo.CreateMessage(ctx, message))
		after, err := json.Marshal(payload)
		require.NoError(t, err)
		require.Equal(t, string(before), string(after), "persisting mutated the source payload")

		reopened, err := repo.GetMessage(ctx, message.ID)
		require.NoError(t, err)
		raw, err := json.Marshal(reopened.Metadata)
		require.NoError(t, err)
		var decoded struct {
			Normalized struct {
				Kind       string `json:"kind"`
				ModifyFile struct {
					FilePath  string `json:"file_path"`
					Omitted   bool   `json:"omitted"`
					Mutations []struct {
						Type      string `json:"type"`
						FilePath  string `json:"file_path"`
						NewPath   string `json:"new_path"`
						Diff      string `json:"diff"`
						Additions *int   `json:"additions"`
						Deletions *int   `json:"deletions"`
						LineCount *int   `json:"line_count"`
						StartLine int    `json:"start_line"`
						EndLine   int    `json:"end_line"`
					} `json:"mutations"`
				} `json:"modify_file"`
			} `json:"normalized"`
		}
		require.NoError(t, json.Unmarshal(raw, &decoded))
		require.Equal(t, "modify_file", decoded.Normalized.Kind)
		mf := decoded.Normalized.ModifyFile
		require.Equal(t, "src/a.ts", mf.FilePath)
		require.True(t, mf.Omitted)
		require.Len(t, mf.Mutations, 3)
		require.Equal(t, "src/a.ts", mf.Mutations[0].FilePath)
		require.Equal(t, "patch", mf.Mutations[0].Type)
		require.Equal(t, 2, mf.Mutations[0].StartLine)
		require.Equal(t, 4, mf.Mutations[0].EndLine)
		require.NotNil(t, mf.Mutations[0].Additions)
		require.Equal(t, 1, *mf.Mutations[0].Additions)
		require.Equal(t, "src/old.ts", mf.Mutations[1].FilePath)
		require.Equal(t, "src/new.ts", mf.Mutations[1].NewPath)
		require.Equal(t, "rename", mf.Mutations[1].Type)
		require.Equal(t, "src/empty.ts", mf.Mutations[2].FilePath)
		require.NotNil(t, mf.Mutations[2].LineCount)
		require.Equal(t, 0, *mf.Mutations[2].LineCount)

		// Retention removal strips every file body and derived total while
		// preserving navigation identities and the omission marker.
		reduced, err := models.ReduceToolPayload(string(models.MessageTypeToolEdit), raw, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), models.ToolPayloadRuleSetV1)
		require.NoError(t, err)
		require.Empty(t, reduced.Reason)
		require.NotContains(t, string(reduced.Metadata), "secret")
		var reducedMetadata map[string]any
		require.NoError(t, json.Unmarshal(reduced.Metadata, &reducedMetadata))
		require.True(t, models.ToolPayloadRemoved(reducedMetadata))
		reopened.Metadata = reducedMetadata
		require.NoError(t, repo.UpdateMessage(ctx, reopened))

		final, err := repo.GetMessage(ctx, message.ID)
		require.NoError(t, err)
		require.True(t, models.ToolPayloadRemoved(final.Metadata))
		finalJSON, err := json.Marshal(final.Metadata)
		require.NoError(t, err)
		require.NotContains(t, string(finalJSON), "secret")
		require.False(t, strings.Contains(string(finalJSON), "old-a"))
		var finalDecoded struct {
			Normalized struct {
				ModifyFile struct {
					FilePath  string `json:"file_path"`
					Mutations []struct {
						FilePath string `json:"file_path"`
						NewPath  string `json:"new_path"`
						Diff     any    `json:"diff"`
						Content  any    `json:"content"`
					} `json:"mutations"`
				} `json:"modify_file"`
			} `json:"normalized"`
		}
		require.NoError(t, json.Unmarshal(finalJSON, &finalDecoded))
		require.Equal(t, "src/a.ts", finalDecoded.Normalized.ModifyFile.FilePath)
		require.Equal(t, "src/new.ts", finalDecoded.Normalized.ModifyFile.Mutations[1].NewPath)
		require.Nil(t, finalDecoded.Normalized.ModifyFile.Mutations[0].Diff)
		require.Nil(t, finalDecoded.Normalized.ModifyFile.Mutations[2].Content)
	})
}
