//go:build !windows

package process

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestStopTurnProcessGroupRejectsStaleHandleAfterInventoryRefresh(t *testing.T) {
	target := startTurnGroupProcess(t, "sleep 38")
	manager := newTurnGroupTestManager(t)
	startedAt := time.Now().Add(-time.Second)

	first := listTurnGroups(t, manager, startedAt)
	var handle string
	for _, group := range first.Groups {
		if group.Command == "sleep 38" {
			handle = group.Handle
			break
		}
	}
	if handle == "" {
		t.Fatalf("target process group missing from initial inventory: %+v", first.Groups)
	}

	manager.cfg.McpServers = []config.McpServerConfig{
		{Command: "sh"},
		{Command: "sleep"},
	}
	refreshed := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: startedAt,
	})
	for _, group := range refreshed.Groups {
		if group.Command == "sleep 38" {
			t.Fatalf("refreshed inventory still contains the configured MCP group: %+v", refreshed)
		}
	}
	manager.turnProcessGroupMu.Lock()
	identity := manager.turnProcessGroups[handle]
	manager.turnProcessGroupMu.Unlock()
	inventory, found := manager.turnProcessGroupInventorySnapshot(
		identity.processGeneration, identity.processManagerID,
	)
	key := turnProcessGroupKey{
		leaderPID: identity.leaderPID, processGroupID: identity.processGroupID,
		startTimeDatum: identity.startTimeDatum,
	}
	if !found {
		t.Fatal("refreshed process-group inventory is unavailable")
	}
	if _, stillVerified := inventory.groups[key]; stillVerified {
		t.Fatalf("refreshed inventory retained excluded identity: %+v", inventory.groups[key])
	}

	if err := manager.StopTurnProcessGroup(context.Background(), handle); err != errTurnProcessGroupStale {
		t.Fatalf("stale handle stop error = %v, want %v", err, errTurnProcessGroupStale)
	}
	if !processGroupAlive(target.Process.Pid) {
		t.Fatal("stale handle stopped a process absent from the current verified inventory")
	}
}
