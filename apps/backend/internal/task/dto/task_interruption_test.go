package dto

import (
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestTaskInterruptionStampTracksCurrentWarningIdentity(t *testing.T) {
	const interruptedAt = "2026-12-20T10:00:00Z"
	taskWithMarkers := func(firstToken, secondToken string) *models.Task {
		return &models.Task{
			ID: "task-1",
			Metadata: map[string]interface{}{
				models.MetaKeyInterruptedAt: interruptedAt,
				models.MetaKeyInterruptedSessions: map[string]models.InterruptedSessionMarker{
					"session-a": {IncarnationID: "inc-a", InterruptedAt: interruptedAt, Token: firstToken},
					"session-b": {IncarnationID: "inc-b", InterruptedAt: interruptedAt, Token: secondToken},
				},
			},
		}
	}
	stamp := func(task *models.Task) string {
		t.Helper()
		encoded, err := json.Marshal(FromTask(task))
		require.NoError(t, err)
		var payload map[string]interface{}
		require.NoError(t, json.Unmarshal(encoded, &payload))
		value, _ := payload["interruption_stamp"].(string)
		return value
	}

	first := stamp(taskWithMarkers("token-a", "token-b"))
	require.NotEmpty(t, first, "a visible warning needs a compare-and-dismiss identity")
	require.Equal(t, first, stamp(taskWithMarkers("token-a", "token-b")), "map iteration order must not change the stamp")
	require.NotEqual(t, first, stamp(taskWithMarkers("token-a-replaced", "token-b")), "a same-time replacement must rotate the stamp")
	require.Empty(t, stamp(&models.Task{ID: "task-1"}), "tasks without a warning have no dismissal identity")
}

func TestTaskDTOAlwaysSerializesAuthoritativeInterruptionState(t *testing.T) {
	encoded, err := json.Marshal(FromTask(&models.Task{ID: "task-1"}))
	require.NoError(t, err)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &payload))
	require.Contains(t, payload, "interrupted")
	require.Contains(t, payload, "interruption_stamp")
	require.Equal(t, false, payload["interrupted"])
	require.Equal(t, "", payload["interruption_stamp"])
}
