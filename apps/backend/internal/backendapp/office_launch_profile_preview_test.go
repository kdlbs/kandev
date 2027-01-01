package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	officemodels "github.com/kandev/kandev/internal/office/models"
)

type fakePreviewAgents struct {
	agent *officemodels.AgentInstance
	err   error
}

func (f fakePreviewAgents) GetAgentInstance(context.Context, string) (*officemodels.AgentInstance, error) {
	return f.agent, f.err
}

type fakePreviewResolver struct {
	profile string
	err     error
	gotID   string
}

func (f *fakePreviewResolver) PreviewExecutionProfile(_ context.Context, logicalProfileID string) (string, error) {
	f.gotID = logicalProfileID
	return f.profile, f.err
}

func TestOfficeLaunchProfilePreview_UsesSharedResolverPreview(t *testing.T) {
	resolver := &fakePreviewResolver{profile: "concrete-profile"}
	preview := &officeLaunchProfilePreview{
		agents:   fakePreviewAgents{agent: &officemodels.AgentInstance{ID: "agent-ceo", WorkspaceID: "ws-1"}},
		resolver: resolver,
	}
	got, err := preview.Preview(context.Background(), "ws-1", "agent-ceo")
	require.NoError(t, err)
	assert.Equal(t, "concrete-profile", got)
	assert.Equal(t, "agent-ceo", resolver.gotID)
}

func TestOfficeLaunchProfilePreview_NoCandidateKeepsAgentProfile(t *testing.T) {
	preview := &officeLaunchProfilePreview{
		agents:   fakePreviewAgents{agent: &officemodels.AgentInstance{ID: "agent-ceo", WorkspaceID: "ws-1"}},
		resolver: &fakePreviewResolver{},
	}
	got, err := preview.Preview(context.Background(), "ws-1", "agent-ceo")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestOfficeLaunchProfilePreview_PropagatesErrors(t *testing.T) {
	agentErr := errors.New("agent lookup failed")
	resolveErr := errors.New("routing unavailable")
	for name, preview := range map[string]*officeLaunchProfilePreview{
		"agent": {agents: fakePreviewAgents{err: agentErr}, resolver: &fakePreviewResolver{}},
		"resolve": {
			agents:   fakePreviewAgents{agent: &officemodels.AgentInstance{ID: "agent-ceo", WorkspaceID: "ws-1"}},
			resolver: &fakePreviewResolver{err: resolveErr},
		},
		"workspace": {
			agents:   fakePreviewAgents{agent: &officemodels.AgentInstance{ID: "agent-ceo", WorkspaceID: "other"}},
			resolver: &fakePreviewResolver{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := preview.Preview(context.Background(), "ws-1", "agent-ceo")
			assert.Error(t, err)
		})
	}
}
