package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

type staticAgentProfiles struct {
	profile *settingsmodels.AgentProfile
}

func (s staticAgentProfiles) GetAgentProfile(context.Context, string) (*settingsmodels.AgentProfile, error) {
	return s.profile, nil
}

func TestResolveExternalLaunchAdmissionFailsClosedWithoutDependencies(t *testing.T) {
	svc := &Service{agentProfiles: staticAgentProfiles{profile: &settingsmodels.AgentProfile{
		ID: "profile-1", Enabled: true,
	}}}
	_, _, err := svc.ResolveExternalLaunchAdmission(context.Background(), "ws-1", "profile-1")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrInvalidExternalLaunchProfile)
}
