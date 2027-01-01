package runtime

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/agent/agents"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

// PreviewExecutionProfile returns the concrete execution profile a new launch
// of logicalProfileID would likely use, without claiming a route generation or
// writing route state. Office preparation uses it to bind a prepared runtime.
// An unbound dynamic profile with no enabled candidate returns "".
func (r *ProfileExecutionResolver) PreviewExecutionProfile(ctx context.Context, logicalProfileID string) (string, error) {
	if r == nil || r.profiles == nil || logicalProfileID == "" {
		return "", nil
	}
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, "", logicalProfileID); ok {
		if fallbackErr != nil {
			return "", fallbackErr
		}
		return execution.ExecutionProfileID, nil
	}
	source, err := r.previewSourceProfile(ctx, logicalProfileID)
	if err != nil {
		return "", err
	}
	agent, err := r.profiles.GetAgent(ctx, source.AgentID)
	if err != nil {
		return "", err
	}
	if agent.Name != agents.DynamicAgentID {
		return source.ID, nil
	}
	if !r.enabled.Load() {
		return "", ErrDynamicRoutingDisabled
	}
	profile, err := r.loadDynamicProfile(ctx, logicalProfileID, "")
	if err != nil {
		return "", err
	}
	for _, candidate := range profile.Candidates {
		if candidate.Enabled {
			return candidate.ID, nil
		}
	}
	return "", nil
}

func (r *ProfileExecutionResolver) previewSourceProfile(
	ctx context.Context, logicalProfileID string,
) (*agentsettingsmodels.AgentProfile, error) {
	logical, err := r.profiles.GetAgentProfile(ctx, logicalProfileID)
	if err != nil {
		return nil, err
	}
	if logical == nil || logical.DeletedAt != nil || !logical.Enabled {
		return nil, errors.New("execution profile is unavailable")
	}
	if logical.ExecutionAgentProfileID == "" {
		return logical, nil
	}
	bound, err := r.profiles.GetAgentProfile(ctx, logical.ExecutionAgentProfileID)
	if err != nil {
		return nil, err
	}
	if bound == nil || bound.DeletedAt != nil || !bound.Enabled {
		return nil, errors.New("bound execution profile is unavailable")
	}
	if bound.WorkspaceID != "" && bound.WorkspaceID != logical.WorkspaceID {
		return nil, errors.New("bound execution profile belongs to another workspace")
	}
	return bound, nil
}
