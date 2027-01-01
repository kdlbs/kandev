package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/workflow/models"
)

func TestResolveSyncBlockersUsesLiveIdentityAndTasks(t *testing.T) {
	svc, provider, ops := setupSyncService(t)
	ctx := context.Background()
	addSyncedWorkflow(provider, "wf-old", "ws-1", "Build", "old/build.yml")
	addSyncedWorkflow(provider, "wf-new", "ws-1", "Build", "new/build.yml")
	ops.blockerTasks["wf-old"] = []taskmodels.WorkflowSyncBlockerTask{
		{ID: "task-1", WorkflowID: "wf-old", Title: "Review logs"},
		{ID: "task-2", WorkflowID: "wf-old", Title: "Check release"},
	}

	groups, err := svc.ResolveSyncBlockers(ctx, "ws-1", []models.SyncBlockerRef{
		{WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build", WarningIndex: 0},
		{WorkflowID: "wf-old", SourcePath: "new/build.yml", Name: "Build", WarningIndex: 1},
		{WorkflowID: "wf-missing", SourcePath: "gone/build.yml", Name: "Build", WarningIndex: 2},
	})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	assert.Equal(t, "wf-old", groups[0].WorkflowID)
	assert.Equal(t, []models.SyncBlockerTask{
		{ID: "task-1", Title: "Review logs"},
		{ID: "task-2", Title: "Check release"},
	}, groups[0].Tasks)

	ops.blockerTasks["wf-old"] = nil
	groups, err = svc.ResolveSyncBlockers(ctx, "ws-1", []models.SyncBlockerRef{
		{WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build", WarningIndex: 0},
	})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	assert.NotNil(t, groups[0].Tasks)
	assert.Empty(t, groups[0].Tasks)
}
