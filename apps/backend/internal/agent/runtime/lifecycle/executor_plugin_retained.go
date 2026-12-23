package lifecycle

import (
	"context"
	"errors"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (r *PluginRemoteExecutor) attachRetainedPluginExecutor(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	state, err := r.loadRetainedPluginExecutor(ctx, req)
	if err != nil {
		return nil, err
	}
	resource, inspection, err := r.inspectAndAttachRetainedPluginExecutor(ctx, state)
	if err != nil {
		return nil, err
	}
	inventory := state.inventory
	inventory.Resource = resource
	inventory.RuntimeIdentity = state.runtimeIdentity
	inventory.StateVersion = resource.GetStateVersion()
	inventory.Platform = resource.GetPlatform()
	inventory.ExpiresAt, err = pluginExecutorEarlierExpiry(inventory.ExpiresAt, inspection.GetExpiresAt())
	if err != nil {
		return nil, err
	}
	inventory.LastInspectionState = pluginExecutorStateRunning
	inventory.Phase = pluginExecutorPhaseReady
	inventory.Revision++
	inventory.Generation++
	recoveryState := &pluginExecutorRecoveryState{
		inventory: inventory, operationContext: state.operationContext, resource: resource,
		snapshot: state.snapshot,
	}
	info, err := r.readRecoveredAgentctlInstance(
		ctx, state.record, recoveryState, state.runtimeIdentity, state.token,
	)
	if err != nil {
		return nil, err
	}
	client, err := r.newAgentctlClient(ctx,
		r.connectionResolver(state.operationContext, resource, state.inventory.InstancePort, state.snapshot), r.logger,
		info.ID, state.token, info.ScopedMCPRoutes)
	if err != nil {
		return nil, errors.New("plugin executor retained agentctl transport is unavailable")
	}
	if err := r.ready(ctx, client); err != nil {
		client.Close()
		return nil, errors.New("plugin executor retained agentctl readiness check failed")
	}
	r.uploadPluginExecutorAgentCredentials(ctx, client, req)
	r.applyPluginExecutorGitIdentity(ctx, client, req)
	metadata := clonePluginExecutorMetadata(req.Metadata)
	delete(metadata, MetadataKeyBootstrapNonceSecret)
	copyPluginJournalMetadata(metadata, state.record.Metadata)
	metadata[MetadataKeyPluginExecutor] = inventory
	return &ExecutorInstance{
		InstanceID: req.InstanceID, TaskID: req.TaskID, SessionID: req.SessionID,
		RuntimeName: agentruntime.RuntimePluginRemote, Client: client, WorkspacePath: inventory.workspacePath(),
		Metadata: metadata, AuthToken: state.token, BootstrapNonce: req.BootstrapNonce,
		AgentProfileID: req.AgentProfileID,
	}, nil
}

type retainedPluginExecutorState struct {
	record           *models.ExecutorRunning
	inventory        pluginExecutorInventory
	profile          *models.ExecutorProviderLaunchProfile
	token            string
	runtimeIdentity  string
	operationContext *pluginsdk.ExecutorProviderRequestContext
	snapshot         *pluginsdk.ExecutorProfileSnapshot
}

func (r *PluginRemoteExecutor) loadRetainedPluginExecutor(ctx context.Context, req *ExecutorCreateRequest) (*retainedPluginExecutorState, error) {
	if err := r.validateRetainedPluginExecutorRequest(req); err != nil {
		return nil, err
	}
	record, err := r.inventoryStore.GetExecutorRunningBySessionID(ctx, req.SessionID)
	if err != nil || record == nil || record.Runtime != agentruntime.RuntimePluginRemote ||
		record.TaskID != req.TaskID || record.AgentExecutionID != req.PreviousExecutionID {
		return nil, models.ErrExecutionRotated
	}
	inventory, err := decodePluginExecutorInventory(record.Metadata)
	if err != nil {
		return nil, err
	}
	if !pluginExecutorInventoryRetainedAttachable(inventory, req.TaskEnvironmentID) {
		return nil, errors.New("plugin executor retained environment is not attachable")
	}
	profile, err := r.profileLoader.ExecutorProviderProfileForRecovery(
		ctx, inventory.ProfileID, record.TaskID, inventory.EnvironmentID, inventory.ProviderIdentity,
		inventory.EnvironmentGeneration, inventory.ProfileConfig, inventory.SecretReferences,
	)
	if err != nil || profile == nil {
		return nil, errors.New("plugin executor retained provider profile is unavailable")
	}
	provider := profile.Provider
	if !pluginExecutorProviderMatchesInventory(provider, inventory) {
		return nil, errors.New("recorded plugin executor provider is unavailable or incompatible")
	}
	if err := validatePluginExecutorResourceForProvider(provider, inventory.Resource); err != nil {
		return nil, err
	}
	if err := validatePluginExecutorJournalBinding(record.Metadata, inventory.Resource); err != nil {
		return nil, err
	}
	if err := requireRecordedPluginExecutorWorkspace(inventory); err != nil {
		return nil, err
	}
	if err := checkRetainedPluginExecutorProfileSize(inventory, profile); err != nil {
		return nil, err
	}
	if err := r.confirmRetainedPluginExecutorCapabilities(ctx, inventory, profile); err != nil {
		return nil, err
	}
	token := req.AuthToken
	if token == "" {
		token = record.TransientAuthToken
	}
	if token == "" {
		return nil, errors.New("plugin executor agentctl authorization is unavailable")
	}
	snapshot, err := pluginExecutorProfileSnapshot(*profile, inventory.NegotiatedCapabilities)
	if err != nil {
		return nil, errors.New("plugin executor retained provider profile is unavailable")
	}
	return &retainedPluginExecutorState{
		record: record, inventory: inventory, profile: profile, token: token, snapshot: snapshot,
		runtimeIdentity:  pluginExecutorRuntimeIdentity(inventory, record.AgentExecutionID),
		operationContext: pluginExecutorRequestContextForRecord(record, inventory, *profile),
	}, nil
}

func (r *PluginRemoteExecutor) validateRetainedPluginExecutorRequest(req *ExecutorCreateRequest) error {
	if r.operations == nil || r.profileLoader == nil || r.inventoryStore == nil {
		return errors.New("plugin executor retained-environment dependencies are unavailable")
	}
	if !pluginExecutorRetainedRequestIdentityComplete(req) {
		return errors.New("plugin executor retained-environment identity is incomplete")
	}
	if isPluginExecutorSharedWorkspace(req.Metadata) {
		return errors.New("plugin executor requires an isolated session workspace")
	}
	return nil
}

func pluginExecutorRetainedRequestIdentityComplete(req *ExecutorCreateRequest) bool {
	return req != nil && req.InstanceID != "" && req.TaskID != "" && req.SessionID != "" &&
		req.TaskEnvironmentID != "" && req.PreviousExecutionID != ""
}

func pluginExecutorInventoryRetainedAttachable(inventory pluginExecutorInventory, environmentID string) bool {
	return inventory.Phase == pluginExecutorPhaseReady && inventory.Resource != nil && inventory.InstancePort != 0 && inventory.EnvironmentID == environmentID &&
		inventory.EnvironmentGeneration > 0 && inventory.ProfileID != "" && inventory.OperationID != "" && inventory.InputDigest != ""
}

func pluginExecutorProviderMatchesInventory(provider models.ExecutorProvider, inventory pluginExecutorInventory) bool {
	return provider.Available && provider.PluginID == inventory.PluginID && provider.InstallationID == inventory.InstallationID &&
		provider.Key == inventory.ProviderKey && provider.Identity == inventory.ProviderIdentity &&
		provider.ContractVersion == inventory.ContractVersion
}

func (r *PluginRemoteExecutor) inspectAndAttachRetainedPluginExecutor(ctx context.Context, state *retainedPluginExecutorState) (*pluginsdk.ExecutorResourceDescriptor, *pluginsdk.InspectExecutorEnvironmentResponse, error) {
	inventory, provider := state.inventory, state.profile.Provider
	if err := r.validateRetainedPluginExecutorRunning(ctx, state); err != nil {
		return nil, nil, err
	}
	attached, err := r.operations.AttachExecutorEnvironment(ctx, &pluginsdk.AttachExecutorEnvironmentRequest{
		Context: state.operationContext, Resource: inventory.Resource, ExpectedRuntimeIdentity: state.runtimeIdentity, Profile: state.snapshot,
	})
	if err != nil || attached == nil || attached.GetError() != nil {
		return nil, nil, errors.New("plugin executor retained environment attachment is unavailable")
	}
	resource := attached.GetResource()
	if err := validatePluginExecutorResourceForProvider(provider, resource); err != nil {
		return nil, nil, err
	}
	if err := rejectSecretInProviderState(state.profile.SecretValues, resource); err != nil {
		return nil, nil, err
	}
	if _, err := resolvePluginExecutorWorkspace(inventory.NegotiatedCapabilities, inventory.WorkspaceDescriptor, resource); err != nil {
		return nil, nil, err
	}
	if resource.GetResourceHandle() != inventory.Resource.GetResourceHandle() || resource.GetStateVersion() != inventory.Resource.GetStateVersion() {
		return nil, nil, errors.New("provider attachment changed the recorded resource identity")
	}
	if err := validatePluginExecutorJournalBinding(state.record.Metadata, resource); err != nil {
		return nil, nil, err
	}
	inspection, err := r.inspectAttachedRetainedPluginExecutor(ctx, state, resource)
	if err != nil {
		return nil, nil, err
	}
	return resource, inspection, nil
}

func (r *PluginRemoteExecutor) validateRetainedPluginExecutorRunning(ctx context.Context, state *retainedPluginExecutorState) error {
	inspection, err := r.operations.InspectExecutorEnvironment(ctx, &pluginsdk.InspectExecutorEnvironmentRequest{
		Context: state.operationContext, Resource: state.inventory.Resource, Profile: state.snapshot,
	})
	if err != nil || inspection == nil || inspection.GetError() != nil {
		return errors.New("plugin executor retained environment inspection is unavailable")
	}
	switch strings.ToLower(strings.TrimSpace(inspection.GetState())) {
	case pluginExecutorPhaseAbsent:
		if err := r.settleAbsentPluginExecutor(ctx, state.record, state.inventory, state.inventory.Resource); err != nil {
			return err
		}
		return errors.New("plugin executor retained environment is absent; replacement provisioning is not automatic")
	case pluginExecutorStateRunning, pluginExecutorStateSuspended:
		return nil
	default:
		return errors.New("plugin executor retained environment is not running")
	}
}

func (r *PluginRemoteExecutor) inspectAttachedRetainedPluginExecutor(
	ctx context.Context,
	state *retainedPluginExecutorState,
	resource *pluginsdk.ExecutorResourceDescriptor,
) (*pluginsdk.InspectExecutorEnvironmentResponse, error) {
	inspection, err := r.operations.InspectExecutorEnvironment(ctx, &pluginsdk.InspectExecutorEnvironmentRequest{
		Context: state.operationContext, Resource: resource, Profile: state.snapshot,
	})
	if err != nil || inspection == nil || inspection.GetError() != nil ||
		!strings.EqualFold(strings.TrimSpace(inspection.GetState()), pluginExecutorStateRunning) {
		return nil, errors.New("plugin executor retained environment did not become ready after attachment")
	}
	return inspection, nil
}

func pluginExecutorRuntimeIdentity(inventory pluginExecutorInventory, fallback string) string {
	if strings.TrimSpace(inventory.RuntimeIdentity) != "" {
		return inventory.RuntimeIdentity
	}
	return fallback
}
