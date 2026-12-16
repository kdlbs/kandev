package sqlite

import (
	"context"
	"testing"
)

func TestPluginExecutorInventoryCheckpointAddsRemoteFlagToExistingRow(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedPluginExecutorInventory(t, repo, 7)

	legacy := pluginExecutorRunningFixture("execution-legacy", 7, "allocating")
	delete(legacy.Metadata, pluginExecutorIsRemoteKey)
	if err := repo.CheckpointPluginExecutorInventory(ctx, legacy); err != nil {
		t.Fatalf("initial checkpoint: %v", err)
	}
	stored, err := repo.GetExecutorRunningBySessionID(ctx, legacy.SessionID)
	if err != nil {
		t.Fatalf("GetExecutorRunningBySessionID: %v", err)
	}
	if _, ok := stored.Metadata[pluginExecutorIsRemoteKey]; ok {
		t.Fatalf("legacy fixture already stores %q: %#v", pluginExecutorIsRemoteKey, stored.Metadata)
	}

	checkpoint := pluginExecutorRunningFixture(legacy.AgentExecutionID, 7, "ready")
	checkpoint.ExpectedPluginExecutorRevision = legacy.ExpectedPluginExecutorRevision
	checkpoint.Metadata[pluginExecutorIsRemoteKey] = true
	if err := repo.CheckpointPluginExecutorInventory(ctx, checkpoint); err != nil {
		t.Fatalf("recovery checkpoint: %v", err)
	}
	stored, err = repo.GetExecutorRunningBySessionID(ctx, legacy.SessionID)
	if err != nil {
		t.Fatalf("GetExecutorRunningBySessionID: %v", err)
	}
	if remote, _ := stored.Metadata[pluginExecutorIsRemoteKey].(bool); !remote {
		t.Fatalf("stored %q = %v, want true", pluginExecutorIsRemoteKey, stored.Metadata[pluginExecutorIsRemoteKey])
	}
}
