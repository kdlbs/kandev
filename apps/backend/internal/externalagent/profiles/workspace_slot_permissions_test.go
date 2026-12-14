package profiles

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceProviderSlotRequiresExecutionGrant(t *testing.T) {
	yes := true
	for _, native := range []controller.CreateProfileRequest{
		{AgentID: "agent-a", Name: "Slot intent", ProviderAPIKeyWorkspaceProvided: &yes},
		{AgentID: "agent-a", Name: "Slot identity", ProviderAPIKeyWorkspaceSlotID: "slot-1"},
	} {
		t.Run(native.Name, func(t *testing.T) {
			identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
			settings := &settingsFixture{agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude"}}
			authorization := &authorizationFixture{}
			service := NewService(settings, nil, authorization, authorization, &eventFixture{})
			_, err := service.CreateProfile(profileContext(identity), profileCaller(identity, nil, "agent_profiles"), "agent-a", CreateRequest{Native: native})
			require.ErrorIs(t, err, ErrForbidden)
			require.Zero(t, settings.createCalls)
		})
	}
}
