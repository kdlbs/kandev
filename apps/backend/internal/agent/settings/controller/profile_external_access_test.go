package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

func TestProfileOwnershipReturnsCanonicalAgentAndWorkspace(t *testing.T) {
	ctrl, repo := newSQLiteBackedController(t)
	ctx := context.Background()
	profile := &models.AgentProfile{AgentID: "agent-a", Name: "Office profile", WorkspaceID: "workspace-a"}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatalf("create profile: %v", err)
	}

	got, err := ctrl.ProfileOwnership(ctx, profile.ID)
	if err != nil {
		t.Fatalf("ProfileOwnership: %v", err)
	}
	if got.ID != profile.ID || got.AgentID != "agent-a" || got.WorkspaceID != "workspace-a" {
		t.Fatalf("ProfileOwnership = %+v, want stored profile identity and scope", got)
	}
}

func TestProfileOwnershipHidesMissingAndDeletedProfiles(t *testing.T) {
	ctrl, repo := newSQLiteBackedController(t)
	ctx := context.Background()

	if _, err := ctrl.ProfileOwnership(ctx, "missing"); !errors.Is(err, ErrAgentProfileNotFound) {
		t.Fatalf("missing profile error = %v, want ErrAgentProfileNotFound", err)
	}
	profile := &models.AgentProfile{AgentID: "agent-a", Name: "Deleted profile"}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	if _, err := ctrl.DeleteProfile(ctx, profile.ID, false); err != nil {
		t.Fatalf("DeleteProfile: %v", err)
	}
	if _, err := ctrl.ProfileOwnership(ctx, profile.ID); !errors.Is(err, ErrAgentProfileNotFound) {
		t.Fatalf("deleted profile error = %v, want ErrAgentProfileNotFound", err)
	}
}
