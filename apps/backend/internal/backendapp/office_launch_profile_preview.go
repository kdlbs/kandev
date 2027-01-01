package backendapp

import (
	"context"
	"fmt"

	officemodels "github.com/kandev/kandev/internal/office/models"
)

type officeLaunchProfileAgentReader interface {
	GetAgentInstance(ctx context.Context, id string) (*officemodels.AgentInstance, error)
}

type officeLaunchProfileResolver interface {
	PreviewExecutionProfile(ctx context.Context, logicalProfileID string) (string, error)
}

// officeLaunchProfilePreview answers which concrete execution profile a new
// Office launch of an identity would use, using the shared resolver read-only.
type officeLaunchProfilePreview struct {
	agents   officeLaunchProfileAgentReader
	resolver officeLaunchProfileResolver
}

// Preview returns the shared resolver's preview for the Office identity.
func (p *officeLaunchProfilePreview) Preview(ctx context.Context, workspaceID, agentID string) (string, error) {
	agent, err := p.agents.GetAgentInstance(ctx, agentID)
	if err != nil {
		return "", fmt.Errorf("load office agent %q: %w", agentID, err)
	}
	if agent == nil {
		return "", fmt.Errorf("load office agent %q: not found", agentID)
	}
	if workspaceID != "" && agent.WorkspaceID != "" && agent.WorkspaceID != workspaceID {
		return "", fmt.Errorf("load office agent %q: workspace mismatch", agentID)
	}
	if p.resolver == nil {
		return "", nil
	}
	preview, err := p.resolver.PreviewExecutionProfile(ctx, agentID)
	if err != nil {
		return "", fmt.Errorf("preview office execution profile: %w", err)
	}
	return preview, nil
}
