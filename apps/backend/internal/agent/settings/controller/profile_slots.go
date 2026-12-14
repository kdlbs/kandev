package controller

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

func cloneSlotID(id string) string {
	if id == "" {
		return ""
	}
	return uuid.NewString()
}

func prepareProviderSlot(p, previous *models.AgentProfile, intent *bool, sourceTouched bool) error {
	oldID := ""
	if previous != nil {
		oldID = previous.ProviderAPIKeyWorkspaceSlotID
	}
	if p.ProviderAPIKeyWorkspaceSlotID != "" && p.ProviderAPIKeyWorkspaceSlotID != oldID {
		return fmt.Errorf("%w: invalid workspace provider slot identity", ErrInvalidProviderConfig)
	}
	requested := intent != nil && *intent
	if intent == nil {
		if sourceTouched && oldID != "" {
			return fmt.Errorf("%w: workspace provider source requires explicit intent", ErrInvalidProviderConfig)
		}
	} else if !requested {
		p.ProviderAPIKeyWorkspaceSlotID = ""
	}
	if requested || p.ProviderAPIKeyWorkspaceSlotID != "" {
		if strings.TrimSpace(p.ProviderKind) != models.ProviderKindOpenAICompatible || p.ProviderAPIKeySecretID != "" {
			return fmt.Errorf("%w: workspace provider source requires an exclusive OpenAI-compatible key input", ErrInvalidProviderConfig)
		}
		changed := providerSlotRecipientChanged(previous, p)
		if p.ProviderAPIKeyWorkspaceSlotID == "" || changed {
			p.ProviderAPIKeyWorkspaceSlotID = uuid.NewString()
		}
	}
	return nil
}

func providerSlotRecipientChanged(previous, current *models.AgentProfile) bool {
	return previous != nil && (strings.TrimSpace(previous.ProviderKind) != strings.TrimSpace(current.ProviderKind) || strings.TrimSpace(previous.ProviderBaseURL) != strings.TrimSpace(current.ProviderBaseURL))
}

func profileEnvHasWorkspaceSlots(entries []dto.ProfileEnvVarDTO) bool {
	for _, entry := range entries {
		if entry.WorkspaceSecretSlotID != "" || (entry.WorkspaceProvided != nil && *entry.WorkspaceProvided) {
			return true
		}
	}
	return false
}
func workspaceProviderRequested(slotID string, intent *bool) bool {
	return slotID != "" || (intent != nil && *intent)
}

func dynamicUpdateHasWorkspaceSlots(req UpdateProfileRequest) bool {
	if req.EnvVars != nil && profileEnvHasWorkspaceSlots(*req.EnvVars) {
		return true
	}
	id := ""
	if req.ProviderAPIKeyWorkspaceSlotID != nil {
		id = *req.ProviderAPIKeyWorkspaceSlotID
	}
	return workspaceProviderRequested(id, req.ProviderAPIKeyWorkspaceProvided)
}
