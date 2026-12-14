package coordinator

import (
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestWorkspaceProfileSlotsDoNotProveCredentialContainment(t *testing.T) {
	for _, source := range []string{"agent env", "executor env", "provider"} {
		t.Run(source, func(t *testing.T) {
			fixture := contained()
			slot := taskmodels.ProfileEnvVar{Key: "TOKEN", WorkspaceSecretSlotID: "slot-1"}
			switch source {
			case "agent env":
				fixture.agent.EnvVars = []taskmodels.ProfileEnvVar{slot}
			case "executor env":
				fixture.execProfile.EnvVars = []taskmodels.ProfileEnvVar{slot}
			case "provider":
				fixture.agent.ProviderAPIKeyWorkspaceSlotID = "slot-1"
			}
			result := newChecker(fixture).Check(t.Context(), testCoordinator())
			require.False(t, result.Contained)
			got := condition(t, result, ConditionNoKandevCredential)
			require.False(t, got.Met)
			require.Equal(t, DetailUnverifiedSource, got.Detail)
		})
	}
	require.True(t, newChecker(contained()).Check(t.Context(), testCoordinator()).Contained)
}
