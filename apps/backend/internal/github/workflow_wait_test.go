package github

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTaskPRWorkflowWaitCursorIsOpaqueAndTracksChecks(t *testing.T) {
	updated := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	pr := &TaskPR{
		ID: "candidate-one", State: "open", HeadSHA: "private-head-sha",
		ChecksState: "pending", ChecksTotal: 4, ChecksPassing: 3, UpdatedAt: updated,
	}
	cursor := TaskPRWorkflowWaitCursor(pr)
	require.NotEmpty(t, cursor)
	require.NotContains(t, cursor, pr.HeadSHA)
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(pr))

	synced := *pr
	syncAt := updated.Add(time.Minute)
	synced.UpdatedAt = syncAt
	synced.LastSyncedAt = &syncAt
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(&synced),
		"sync timestamps are observation metadata and must not wake a CI wait")

	changed := *pr
	changed.ChecksState = "success"
	changed.ChecksPassing = 4
	changed.UpdatedAt = updated.Add(time.Minute)
	require.NotEqual(t, cursor, TaskPRWorkflowWaitCursor(&changed))
}
