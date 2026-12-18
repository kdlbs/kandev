package executor

import (
	"context"
	"fmt"
	"strings"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const sessionMetaProjectDelegationEnforced = "kandev_project_delegation_enforced"

// applyAgentProjectDelegationPolicy attaches the enforced coordinator policy
// after the launch MCP profile is resolved and re-verifies that a native
// resume never reuses an advisory or unverified provider session.
func (e *Executor) applyAgentProjectDelegationPolicy(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	req *LaunchAgentRequest,
) error {
	if task == nil || req == nil || task.AgentProjectID == "" ||
		task.AgentProjectTier != models.AgentProjectTierCoordinator {
		return nil
	}
	if e.agentProjectDelegationPolicyResolver == nil {
		return nil
	}
	policy, err := e.agentProjectDelegationPolicyResolver(
		ctx, task.WorkspaceID, task.AgentProjectID, task.AgentProjectTier,
	)
	if err != nil {
		return err
	}
	if policy == nil || !policy.Enforced {
		return nil
	}
	if err := policy.Validate(); err != nil {
		return fmt.Errorf("invalid enforced project delegation policy: %w", err)
	}
	profileContext := mcpprofile.New(
		mcpprofile.SurfaceProjectCoordinator,
		[]mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}, nil,
	)
	if req.McpProfile != nil {
		profileContext = mcpprofile.Normalize(*req.McpProfile)
		profileContext.Surface = mcpprofile.SurfaceProjectCoordinator
		profileContext.Capabilities = []mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}
	}
	profileContext.ProjectDelegation = policy
	req.McpProfile = &profileContext
	return e.markEnforcedCoordinator(ctx, session)
}

func (e *Executor) markEnforcedCoordinator(ctx context.Context, session *models.TaskSession) error {
	if session == nil {
		return nil
	}
	if sessionHasNativeResumeIdentity(session) &&
		!sessionProjectDelegationEnforced(session) {
		return fmt.Errorf("enforced project delegation cannot resume an advisory or unverified coordinator session")
	}
	if !sessionProjectDelegationEnforced(session) && e.repo != nil {
		if err := e.repo.SetSessionMetadataKey(ctx, session.ID, sessionMetaProjectDelegationEnforced, true); err != nil {
			return fmt.Errorf("persist enforced project delegation marker: %w", err)
		}
		if session.Metadata == nil {
			session.Metadata = map[string]interface{}{}
		}
		session.Metadata[sessionMetaProjectDelegationEnforced] = true
	}
	return nil
}

func sessionProjectDelegationEnforced(session *models.TaskSession) bool {
	if session == nil || session.Metadata == nil {
		return false
	}
	value, ok := session.Metadata[sessionMetaProjectDelegationEnforced]
	if !ok {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}

func sessionHasNativeResumeIdentity(session *models.TaskSession) bool {
	if session == nil {
		return false
	}
	if strings.TrimSpace(session.DownstreamACPSessionID) != "" {
		return true
	}
	for _, key := range []string{"acp_session_id", "downstream_acp_session_id", "native_session_id", "provider_session_id"} {
		if value, _ := session.Metadata[key].(string); strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}
