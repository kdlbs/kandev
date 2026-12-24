package lifecycle

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/common/mcpmode"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
)

type executionCreateWorkspaceInputs struct {
	taskID             string
	executionID        string
	profileInfo        *AgentProfileInfo
	managedGoCachePath string
}

// prepareExecutionWorkspace resolves retained workspace bindings, permissions
// and control authentication before request assembly reveals the bootstrap nonce.
func (m *Manager) prepareExecutionWorkspace(ctx context.Context, info *WorkspaceInfo, inputs executionCreateWorkspaceInputs) (*ExecutorCreateRequest, error) {
	metadata := copyExecutionCreateMetadata(info.Metadata)
	retainedResourceCircuitIdentity, hasRetainedResourceCircuitIdentity := metadata[MetadataKeyResourceCircuitIdentity]
	captureResourceCircuitIdentity(metadata, inputs.executionID, inputs.profileInfo)
	retainedBuiltinBinding, hasRetainedBuiltinBinding := metadata[mcpprofile.BuiltinBindingMetadataKey]
	delete(metadata, mcpprofile.BuiltinBindingMetadataKey)
	m.seedExecutionBaseBranches(ctx, inputs.taskID, inputs.executionID, metadata)
	if inputs.managedGoCachePath != "" {
		metadata[managedGoCacheMetadataKey] = inputs.managedGoCachePath
	}
	remoteContributions, err := remoteContributionsFromMetadata(metadata)
	if err != nil {
		return nil, err
	}
	contributionDestinations, err := contributionDestinationsFromMetadata(metadata)
	if err != nil {
		return nil, err
	}
	comparisonTargets, err := comparisonTargetsFromMetadata(metadata)
	if err != nil {
		return nil, err
	}
	if len(comparisonTargets) == 0 {
		comparisonTargets, err = comparisonTargetsFromWorkspaceRepositories(info.WorkspaceRepositories, info.ExecutorType)
		if err != nil {
			return nil, err
		}
	}
	autoApprove := false
	var autoApproveOverride *bool
	if inputs.profileInfo != nil {
		autoApprove = inputs.profileInfo.AutoApprove
		autoApproveOverride = boolPtr(inputs.profileInfo.AutoApprove)
	}
	// Coordinator permission policy permits only its exact tool set, independent
	// of the historical profile's general auto-approve preference.
	if info.McpMode == mcpmode.Coordinator {
		autoApprove = false
		autoApproveOverride = boolPtr(false)
	}
	if raw, ok := metadata[mcpprofile.ProjectDelegationMetadataKey]; ok {
		if policy, parseErr := mcpprofile.ParseProjectDelegationPolicyMetadata(raw); parseErr == nil && policy.Enforced {
			autoApprove = false
			autoApproveOverride = boolPtr(false)
		}
	}
	credentials, err := m.resolveLaunchRuntimeSecrets(ctx, runtimeLaunchBinding{
		taskID: inputs.taskID, sessionID: info.SessionID, environmentID: info.TaskEnvironmentID,
		previousID: info.AgentExecutionID, executorType: info.ExecutorType, generation: info.ValidatedTaskEnvironmentGeneration,
		reuse: getMetadataString(metadata, MetadataKeyContainerID) != "",
	}, metadata)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace runtime credentials: %w", err)
	}
	request := &ExecutorCreateRequest{
		Metadata: metadata, RemoteContributions: remoteContributions,
		ContributionDestinations: contributionDestinations, ComparisonTargets: comparisonTargets,
		AutoApprovePermissions: autoApprove, AutoApprovePermissionsOverride: autoApproveOverride,
		AuthToken: credentials.authToken, BootstrapNonce: credentials.bootstrapNonce,
	}
	if hasRetainedBuiltinBinding {
		request.RetainedBuiltinBinding = retainedBuiltinBinding
	}
	if hasRetainedResourceCircuitIdentity {
		request.RetainedResourceCircuitIdentity = retainedResourceCircuitIdentity
	}
	return request, nil
}

// A recreated execution receives the retained metadata except for the managed
// cache path, which is resolved for this admission rather than copied forward.
func copyExecutionCreateMetadata(source map[string]interface{}) map[string]interface{} {
	metadata := make(map[string]interface{}, len(source)+1)
	for key, value := range source {
		if mcpprofile.IsProviderMCPMetadataKey(key) {
			continue
		}
		metadata[key] = value
	}
	delete(metadata, managedGoCacheMetadataKey)
	return metadata
}

func workspaceJournalOwnerID(info *WorkspaceInfo) string {
	if info.SessionID != "" {
		return info.SessionID
	}
	return info.TaskEnvironmentID
}
