package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestApplySyncedWorkflows_DeletesAfterLastBlockerLeaves pins the boundary
// between retaining a removed workflow and authorizing its deletion: the same
// sync that reports no blockers removes the workflow and emits no reference.
func TestApplySyncedWorkflows_DeletesAfterLastBlockerLeaves(t *testing.T) {
	svc, provider, ops := setupSyncService(t)
	ctx := context.Background()
	addSyncedWorkflow(provider, "wf-gone", "ws-1", "Build", "old/build.yml")
	ops.tasksPerWorkflow["wf-gone"] = 1

	blocked, err := svc.ApplySyncedWorkflows(ctx, "ws-1", nil)
	require.NoError(t, err)
	require.Len(t, blocked.BlockedWorkflows, 1)
	assert.Empty(t, blocked.Deleted)

	ops.tasksPerWorkflow["wf-gone"] = 0
	deleted, err := svc.ApplySyncedWorkflows(ctx, "ws-1", nil)
	require.NoError(t, err)
	assert.Empty(t, deleted.BlockedWorkflows)
	assert.Equal(t, []string{"Build"}, deleted.Deleted)
	assert.Empty(t, deleted.Warnings)
	assert.Equal(t, []string{"wf-gone"}, ops.deleted)
}
