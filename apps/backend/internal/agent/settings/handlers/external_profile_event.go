package handlers

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
)

// BroadcastExternalProfileEvent lets the external profile adapter publish
// successful mutations through the same workspace-aware event path as the
// settings HTTP handlers.
func (h *Handlers) BroadcastExternalProfileEvent(
	ctx context.Context,
	action string,
	profile *dto.AgentProfileDTO,
) {
	h.broadcastProfileEvent(ctx, action, profile)
}
