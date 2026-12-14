package controller

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

// ProfileOwnership is the canonical identity and scope of a live profile.
// External adapters use it before dispatch so a path cannot retarget a
// mutation to another agent or workspace.
type ProfileOwnership struct {
	ID          string
	AgentID     string
	WorkspaceID string
}

// ProfileOwnership returns the stored agent and workspace identity for a live
// profile without projecting its configuration or secret-bearing fields.
func (c *Controller) ProfileOwnership(ctx context.Context, id string) (ProfileOwnership, error) {
	profile, err := c.repo.GetAgentProfile(ctx, id)
	if err != nil {
		if isProfileNotFoundErr(err) {
			return ProfileOwnership{}, ErrAgentProfileNotFound
		}
		return ProfileOwnership{}, err
	}
	if profile == nil {
		return ProfileOwnership{}, ErrAgentProfileNotFound
	}
	return profileOwnership(profile), nil
}

func profileOwnership(profile *models.AgentProfile) ProfileOwnership {
	return ProfileOwnership{ID: profile.ID, AgentID: profile.AgentID, WorkspaceID: profile.WorkspaceID}
}
