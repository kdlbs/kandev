package sqlite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

func TestUpdateAgentInstancePatchPreservesConcurrentPermissionChanges(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	initialPermissions := `{"can_update_tasks":true}`
	agent := fullAgentInstance("patch-agent", "ws-1", "Before")
	agent.Permissions = initialPermissions
	if err := repo.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("CreateAgentInstance: %v", err)
	}

	stale, err := repo.GetAgentInstance(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgentInstance stale snapshot: %v", err)
	}
	current, err := repo.GetAgentInstance(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgentInstance current snapshot: %v", err)
	}
	current.Permissions = `{"can_update_tasks":false}`
	if err := repo.UpdateAgentInstancePatch(ctx, current, &initialPermissions); err != nil {
		t.Fatalf("revoke task update permission: %v", err)
	}

	stale.Name = "Saved after revocation"
	if err := repo.UpdateAgentInstance(ctx, stale); err != nil {
		t.Fatalf("save unrelated field through a background update: %v", err)
	}
	if err := repo.UpdateAgentInstancePatch(ctx, stale, nil); err != nil {
		t.Fatalf("save unrelated profile field: %v", err)
	}
	if stale.Permissions != `{"can_update_tasks":false}` {
		t.Fatalf("patch response permissions = %q, want current revoked value", stale.Permissions)
	}
	got, err := repo.GetAgentInstance(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgentInstance after unrelated save: %v", err)
	}
	if got.Name != stale.Name || got.Permissions != `{"can_update_tasks":false}` {
		t.Fatalf("agent after unrelated save = name %q, permissions %q", got.Name, got.Permissions)
	}

	stale.Permissions = initialPermissions
	if err := repo.UpdateAgentInstancePatch(ctx, stale, &initialPermissions); !errors.Is(err, shared.ErrAgentPermissionsChanged) {
		t.Fatalf("stale permission replacement error = %v, want %v", err, shared.ErrAgentPermissionsChanged)
	}
	got, err = repo.GetAgentInstance(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgentInstance after stale replacement: %v", err)
	}
	if got.Permissions != `{"can_update_tasks":false}` {
		t.Fatalf("permissions after stale replacement = %q, want revoked value", got.Permissions)
	}
}
