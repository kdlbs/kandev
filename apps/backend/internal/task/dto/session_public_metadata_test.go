package dto

import (
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestSessionViewsOmitWindowsJobName(t *testing.T) {
	const stored = `{
		"agent_delivery_recovery": {
			"phase": "uncertain",
			"revision": 7,
			"original_runtime": {
				"pid": 42,
				"birth_token": "windows:123",
				"windows_job_name": "Local\\kandev-agentctl-fixture"
			},
			"extra_recovery_field": true
		},
		"other_metadata": "preserved"
	}`
	const want = `{
		"agent_delivery_recovery": {
			"phase": "uncertain",
			"revision": 7,
			"original_runtime": {"pid": 42, "birth_token": "windows:123"},
			"extra_recovery_field": true
		},
		"other_metadata": "preserved"
	}`
	session := &models.TaskSession{ID: "session-1", TaskID: "task-1"}
	require.NoError(t, json.Unmarshal([]byte(stored), &session.Metadata))

	for name, view := range map[string]interface{}{
		"detail":  FromTaskSession(session),
		"summary": FromTaskSessionSummary(session),
		"legacy":  session.ToAPI(),
	} {
		t.Run(name, func(t *testing.T) {
			projected := marshalSessionDTO(t, view)
			metadata, err := json.Marshal(projected["metadata"])
			require.NoError(t, err)
			require.JSONEq(t, want, string(metadata))
		})
	}

	metadata, err := json.Marshal(session.Metadata)
	require.NoError(t, err)
	require.JSONEq(t, stored, string(metadata))
}
