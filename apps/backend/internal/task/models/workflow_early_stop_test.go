package models

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadWorkflowEarlyStopRecordAcceptsInitialEntry(t *testing.T) {
	record, ok := LoadWorkflowEarlyStopRecord(map[string]interface{}{
		SessionMetaKeyWorkflowEarlyStop: map[string]interface{}{
			"step_id": "step", "entry_id": 0, "turn_id": "turn", "pending": true,
		},
	})
	require.True(t, ok)
	require.Equal(t, int64(0), record.EntryID)
}
