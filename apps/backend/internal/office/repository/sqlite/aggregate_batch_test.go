package sqlite_test

import (
	"context"
	"fmt"
	"testing"

	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

func TestCountAgentInstancesByWorkspaceIDsBatchesAndFiltersRows(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	working := fullAgentInstance("agent-working", "workspace-a", "Working")
	working.Status = officemodels.AgentStatusWorking
	idle := fullAgentInstance("agent-idle", "workspace-a", "Idle")
	outside := fullAgentInstance("agent-outside", "workspace-outside", "Outside")
	for _, agent := range []*officemodels.AgentInstance{working, idle, outside} {
		if err := repo.CreateAgentInstance(ctx, agent); err != nil {
			t.Fatalf("create agent %s: %v", agent.ID, err)
		}
	}
	if err := repo.DeleteAgentInstance(ctx, idle.ID); err != nil {
		t.Fatalf("soft-delete agent: %v", err)
	}

	workspaceIDs := make([]string, 401)
	for i := range workspaceIDs {
		workspaceIDs[i] = fmt.Sprintf("workspace-%03d", i)
	}
	workspaceIDs[len(workspaceIDs)-1] = "workspace-a"

	got, err := repo.CountAgentInstancesByWorkspaceIDs(ctx, workspaceIDs)
	if err != nil {
		t.Fatalf("CountAgentInstancesByWorkspaceIDs: %v", err)
	}
	if len(got) != 1 || got["workspace-a"] != (officemodels.AgentWorkspaceCounts{Total: 1, Running: 1}) {
		t.Fatalf("agent counts = %#v, want only the live workspace-a agent", got)
	}
}
