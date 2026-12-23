package lifecycle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	"github.com/kdlbs/kandev/pluginsdk"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

func (r *PluginRemoteExecutor) StopInstance(ctx context.Context, instance *ExecutorInstance, _ bool) error {
	if instance == nil {
		return nil
	}
	if instance.StopReason == StopReasonBackendShutdown {
		if instance.Client != nil {
			instance.Client.Close()
		}
		return nil
	}
	var stopErr error
	if instance.Client != nil {
		stopErr = instance.Client.Stop(ctx)
		instance.Client.Close()
	}
	// Archive and delete stops only stop agentctl. The task-environment cleanup
	// job is the single authority that drains and destroys the environment; a
	// stop that raced it for the cleanup claim could only be fenced by it.
	// A parked or stopped environment has no agentctl for the job to drain,
	// so the stop that ends it destroys it.
	if instance.StopReason == StopReasonLaunchRollback ||
		(instance.EnvironmentAtRest && shouldRunExecutorCleanup(instance.StopReason)) {
		if err := r.cleanupPluginExecutorInstance(ctx, instance); err != nil {
			return errors.Join(stopErr, err)
		}
	}
	return stopErr
}

func (r *PluginRemoteExecutor) RecoverInstances(ctx context.Context, records []*models.ExecutorRunning) ([]*ExecutorInstance, error) {
	instances, _, err := r.RecoverInstancesDetailed(ctx, records)
	return instances, err
}

func (r *PluginRemoteExecutor) GetInteractiveRunner() *process.InteractiveRunner { return nil }
func (r *PluginRemoteExecutor) RequiresCloneURL() bool                           { return true }
func (r *PluginRemoteExecutor) ShouldApplyPreferredShell() bool                  { return false }
func (r *PluginRemoteExecutor) IsAlwaysResumable() bool                          { return false }

func isPluginExecutorSharedWorkspace(metadata map[string]interface{}) bool {
	workspace, _ := metadata["workspace"].(map[string]interface{})
	mode, _ := workspace["mode"].(string)
	return mode == "shared_group" || mode == "inherit_parent"
}

func validatePluginRuntimeAPIURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return "", errors.New("plugin executor requires a reachable HTTPS Kandev API URL")
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && (ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsPrivate()) {
		return "", errors.New("plugin executor Kandev API URL cannot use a local or private address")
	}
	if strings.EqualFold(parsed.Hostname(), "localhost") || strings.HasSuffix(strings.ToLower(parsed.Hostname()), ".localhost") {
		return "", errors.New("plugin executor Kandev API URL cannot use localhost")
	}
	return parsed.String(), nil
}

func pluginExecutorInputDigest(profile models.ExecutorProviderLaunchProfile) (string, error) {
	return pluginExecutorInputDigestWith(profile, nil, nil)
}

// pluginExecutorInputDigestWith also covers the repository intent and agent
// environment; both are omitted when empty so a launch without them keeps the
// digest it always had.
func pluginExecutorInputDigestWith(profile models.ExecutorProviderLaunchProfile, intent []*pluginsdk.ExecutorRepositoryIntent, agentEnv map[string]string) (string, error) {
	type repository struct {
		ID, Locator, Branch, BaseBranch, CheckoutRef string
	}
	var repositories []repository
	for _, entry := range intent {
		repositories = append(repositories, repository{entry.GetId(), entry.GetLocator(), entry.GetBranch(), entry.GetBaseBranch(), entry.GetCheckoutRef()})
	}
	data, err := json.Marshal(struct {
		ProviderIdentity string            `json:"provider_identity"`
		ProfileID        string            `json:"profile_id"`
		Config           map[string]string `json:"config"`
		SecretReferences map[string]string `json:"secret_references"`
		Repositories     []repository      `json:"repositories,omitempty"`
		AgentEnv         map[string]string `json:"agent_env,omitempty"`
	}{profile.Provider.Identity, profile.ProfileID, profile.Config, profile.SecretReferences, repositories, agentEnv})
	if err != nil {
		return "", errors.New("plugin executor profile snapshot could not be hashed")
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

func pluginExecutorRequestContext(ctx context.Context, req *ExecutorCreateRequest, profile models.ExecutorProviderLaunchProfile, operationID, digest string) *pluginsdk.ExecutorProviderRequestContext {
	deadline := time.Now().Add(10 * time.Minute)
	if value, ok := ctx.Deadline(); ok {
		deadline = value
	}
	return &pluginsdk.ExecutorProviderRequestContext{
		PluginId: profile.Provider.PluginID, InstallationId: profile.Provider.InstallationID, ProviderKey: profile.Provider.Key,
		ContractVersion: int32(profile.Provider.ContractVersion), TaskId: req.TaskID, SessionId: req.SessionID,
		EnvironmentId: req.TaskEnvironmentID, ExecutionId: req.InstanceID, OperationId: operationID,
		Deadline: deadline.UTC().Format(time.RFC3339Nano), InputDigest: digest,
		EnvironmentGeneration: uint64(profile.OwnershipGeneration),
	}
}

func newPluginExecutorNonce() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func validatePluginExecutorResource(resource *pluginsdk.ExecutorResourceDescriptor) error {
	if resource == nil || resource.GetResourceHandle() == "" {
		return errors.New("provider returned no resource handle")
	}
	state := resource.GetStateJson()
	if len(state) > pluginExecutorInventoryMaxBytes {
		return errors.New("provider resource state exceeds the inventory limit")
	}
	if state == "" {
		return nil
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(state), &object); err != nil || object == nil {
		return errors.New("provider resource state is invalid")
	}
	return nil
}

func intersectPluginExecutorCapabilities(base models.ExecutorProviderCapabilities, reported *pluginsdk.ExecutorProviderCapabilities, resourceRetention ...string) models.ExecutorProviderCapabilities {
	retention := pluginExecutorEffectiveRetention(base.Retention, reported.GetRetention(), resourceRetention)
	maximum := pluginExecutorEffectiveMaximumLifetime(base.MaximumLifetimeSecs, reported.GetMaximumLifetimeSeconds())
	return models.ExecutorProviderCapabilities{
		Terminal: base.Terminal && reported.GetTerminal(), Files: base.Files && reported.GetFiles(),
		Git: base.Git && reported.GetGit(), EmbeddedEditor: base.EmbeddedEditor && reported.GetEmbeddedEditor(),
		Preview: base.Preview && reported.GetPreview(), Reattach: base.Reattach && reported.GetReattach(),
		Retention: retention, MaximumLifetimeSecs: maximum,
	}
}

func pluginExecutorEffectiveRetention(base, reported string, resourceRetention []string) string {
	retention := reported
	if len(resourceRetention) > 0 && resourceRetention[0] != "" {
		if retention == "" || pluginExecutorRetentionRank(resourceRetention[0]) < pluginExecutorRetentionRank(retention) {
			retention = resourceRetention[0]
		}
	}
	if retention == "" || base == pluginExecutorStateUnknown {
		retention = pluginExecutorStateUnknown
	} else if pluginExecutorRetentionRank(retention) > pluginExecutorRetentionRank(base) {
		retention = base
	}
	return retention
}

func pluginExecutorEffectiveMaximumLifetime(base int64, reported uint64) int64 {
	if reported > 0 && (base == 0 || int64(reported) < base) {
		return int64(reported)
	}
	return base
}

func pluginExecutorRetentionRank(retention string) int {
	switch retention {
	case "persistent":
		return 3
	case pluginExecutorRetentionBounded:
		return 2
	case "ephemeral":
		return 1
	default:
		return 0
	}
}

func checkpointPluginExecutor(ctx context.Context, req *ExecutorCreateRequest, inventory pluginExecutorInventory) error {
	if err := checkPluginExecutorEnvelopeBudget(inventory, pluginExecutorMaxStateBudget); err != nil {
		return err
	}
	data, err := json.Marshal(inventory)
	if err != nil || len(data) > pluginExecutorInventoryMaxBytes {
		return errors.New("plugin executor inventory exceeds the 32 KiB limit")
	}
	return req.CheckpointRuntimeInventory(ctx, map[string]interface{}{MetadataKeyPluginExecutor: inventory})
}

func (r *PluginRemoteExecutor) connectionResolver(operationContext *pluginsdk.ExecutorProviderRequestContext, resource *pluginsdk.ExecutorResourceDescriptor, runtimePort uint32, snapshot *pluginsdk.ExecutorProfileSnapshot) agentctl.ConnectionLeaseResolver {
	return func(ctx context.Context) (*agentctl.ConnectionLease, error) {
		requestContext := proto.Clone(operationContext).(*pluginsdk.ExecutorProviderRequestContext)
		requestContext.Deadline = time.Now().Add(15 * time.Second).UTC().Format(time.RFC3339Nano)
		response, err := r.operations.ResolveExecutorConnection(ctx, &pluginsdk.ResolveExecutorConnectionRequest{
			Context: requestContext, Resource: resource, Purpose: pluginExecutorAgentctlPurpose, RuntimePort: runtimePort, Profile: snapshot,
		})
		if err != nil || response == nil {
			return nil, errors.New("provider connection lease is unavailable")
		}
		if response.GetError() != nil {
			return nil, fmt.Errorf("provider connection lease was rejected: %w", pluginExecutorProviderError(response.GetError()))
		}
		if response.GetLease() == nil {
			return nil, errors.New("provider connection lease is unavailable")
		}
		lease := response.GetLease()
		expiresAt, err := time.Parse(time.RFC3339Nano, lease.GetExpiresAt())
		if err != nil {
			return nil, errors.New("provider connection lease expiry is invalid")
		}
		dial, err := r.tunnelDialer(lease.GetTransport(), operationContext, resource, runtimePort, snapshot)
		if err != nil {
			return nil, err
		}
		return &agentctl.ConnectionLease{
			Transport: lease.GetTransport(), Dial: dial,
			BaseURL: lease.GetBaseUrl(), HTTPHeaders: stringMapToHeader(lease.GetHttpHeaders()),
			WebSocketHeaders:      stringMapToHeader(lease.GetWebsocketHeaders()),
			WebSocketSubprotocols: append([]string(nil), lease.GetWebsocketSubprotocols()...),
			ExpiresAt:             expiresAt, Generation: lease.GetGeneration(),
		}, nil
	}
}

// tunnelDialer binds a host_tunnel lease to the environment, ownership
// generation and port of the call that resolved it. The allowed ports are the
// agentctl control port and the instance port being resolved.
func (r *PluginRemoteExecutor) tunnelDialer(transport string, operationContext *pluginsdk.ExecutorProviderRequestContext, resource *pluginsdk.ExecutorResourceDescriptor, port uint32, snapshot *pluginsdk.ExecutorProfileSnapshot) (agentctl.TunnelDialer, error) {
	if transport != agentctl.LeaseTransportHostTunnel {
		return nil, nil
	}
	tunnels, ok := r.operations.(PluginExecutorTunnelOperations)
	if !ok {
		return nil, errors.New("provider connection lease requires a host tunnel that is unavailable")
	}
	allowed := []uint32{pluginExecutorRuntimePort, port}
	return func(ctx context.Context) (net.Conn, error) {
		return tunnels.OpenExecutorTunnel(ctx, proto.Clone(operationContext).(*pluginsdk.ExecutorProviderRequestContext), resource, port, allowed, snapshot)
	}, nil
}

// closePluginExecutorTunnels closes every open tunnel stream of an environment
// before its provider resource is destroyed.
func (r *PluginRemoteExecutor) closePluginExecutorTunnels(operationContext *pluginsdk.ExecutorProviderRequestContext) {
	if tunnels, ok := r.operations.(PluginExecutorTunnelOperations); ok && operationContext != nil {
		tunnels.CloseExecutorTunnels(operationContext.GetInstallationId(), operationContext.GetEnvironmentId())
	}
}

func stringMapToHeader(values map[string]string) http.Header {
	header := make(http.Header, len(values))
	for key, value := range values {
		header.Set(key, value)
	}
	return header
}

func clonePluginExecutorStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	cloned := make(map[string]string, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

// clonePluginExecutorMetadata copies execution metadata and marks it remote.
// Plugin executors run agentctl and the workspace inside the provider's runtime,
// so shells and terminals must route through agentctl rather than the host.
// Every plugin execution/record metadata map is built through this helper
// (create, retained attach, recovery, inventory checkpoints), keeping the flag
// consistent with the other remote executors.
func clonePluginExecutorMetadata(source map[string]interface{}) map[string]interface{} {
	metadata := cloneKubernetesMetadata(source)
	metadata[MetadataKeyIsRemote] = true
	return metadata
}

func (r *PluginRemoteExecutor) recoverOrRetainFailedProvision(
	ctx context.Context,
	req *ExecutorCreateRequest,
	operationContext *pluginsdk.ExecutorProviderRequestContext,
	profile models.ExecutorProviderLaunchProfile,
	inventory pluginExecutorInventory,
	provisionErr error,
) error {
	snapshot, snapshotErr := pluginExecutorProfileSnapshot(profile, inventory.NegotiatedCapabilities)
	var recovery *pluginsdk.RecoverExecutorOperationResponse
	err := snapshotErr
	if snapshotErr == nil {
		// An archive cancels the launch context; the recovery that decides
		// whether a resource exists must not be cancelled with it.
		recoverCtx, cancelRecover := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		recovery, err = r.operations.RecoverExecutorOperation(recoverCtx, &pluginsdk.RecoverExecutorOperationRequest{Context: operationContext, Profile: snapshot})
		cancelRecover()
	}
	if err != nil || recovery == nil || recovery.GetOutcome() == pluginExecutorStateUnknown {
		return withPluginExecutorProviderRefusal(provisionErr, r.retainPendingLaunchCleanup(ctx, req, inventory, nil, "provision_recover_unknown", provisionErr,
			"plugin executor allocation outcome is unknown; cleanup inventory was retained"))
	}
	if recovery.GetOutcome() == pluginExecutorPhaseAbsent {
		claim, claimErr := r.acquirePluginExecutorCleanupClaim(ctx, req.TaskID, req.SessionID, inventory)
		if claimErr != nil {
			return withPluginExecutorProviderRefusal(provisionErr, r.retainPendingLaunchCleanup(ctx, req, inventory, nil, "provision_absent_fenced", provisionErr,
				"plugin executor allocation is absent but inventory cleanup is fenced"))
		}
		defer r.releasePluginExecutorCleanupClaim(claim)
		claimedCtx := recoveryclaim.WithClaim(ctx, claim)
		inventory.Phase = pluginExecutorPhaseAbsent
		if err := checkpointPluginExecutor(claimedCtx, req, inventory); err != nil {
			return err
		}
		if err := req.ReleaseRuntimeInventory(claimedCtx); err != nil {
			return fmt.Errorf("release absent plugin executor inventory: %w", err)
		}
		r.settlePluginExecutorSecrets(ctx, inventory, req.InstanceID)
		return withPluginExecutorProviderRefusal(provisionErr, errors.New("plugin executor allocation failed before creating a resource"))
	}
	resource := recovery.GetResource()
	if resource == nil || resource.GetResourceHandle() == "" {
		return withPluginExecutorProviderRefusal(provisionErr, r.retainPendingLaunchCleanup(ctx, req, inventory, nil, "provision_recover_no_handle", provisionErr,
			"plugin executor allocation outcome is unknown; cleanup inventory was retained"))
	}
	if err := validatePluginExecutorResourceForProvider(profile.Provider, resource); err != nil {
		return withPluginExecutorProviderRefusal(provisionErr, r.retainPendingLaunchCleanup(ctx, req, inventory, fixedSizePluginExecutorResource(resource), "provision_recovered_rejected", provisionErr,
			fmt.Sprintf("plugin executor recovered resource was rejected and cleanup was retained: %v", err)))
	}
	return r.cleanupAfterPluginExecutorFailure(ctx, req, operationContext, inventory, resource, "provision_recovered", provisionErr)
}

// retainPendingLaunchCleanup records the retry information of a failed launch as
// cleanup_pending and returns the error that says so. When the record cannot be
// written and a resource handle is known, the handle goes to the durable
// hand-off so the environment cleanup still removes it; without a handle the
// failure is logged because there is nothing left to hand off.
func (r *PluginRemoteExecutor) retainPendingLaunchCleanup(
	ctx context.Context,
	req *ExecutorCreateRequest,
	inventory pluginExecutorInventory,
	resource *pluginsdk.ExecutorResourceDescriptor,
	stage string,
	cause error,
	message string,
) error {
	inventory.Phase = pluginExecutorPhaseCleanupPending
	if resource != nil {
		inventory.Resource = resource
	}
	checkpointErr := checkpointPluginExecutor(ctx, req, inventory)
	if checkpointErr == nil {
		return errors.New(message)
	}
	if resource.GetResourceHandle() != "" {
		return r.handOffUnrecordedPluginExecutorResource(ctx, req, inventory, resource, stage, cause)
	}
	r.logger.Error("plugin executor cleanup retry information was not retained",
		zap.String("execution_id", req.InstanceID), zap.String("stage", stage), zap.Error(checkpointErr))
	return errors.New(message + "; the retry information could not be recorded")
}

// cleanupAfterPluginExecutorFailure logs the failed launch stage and removes the
// provisioned resource. The returned error names only the cleanup outcome.
func (r *PluginRemoteExecutor) cleanupAfterPluginExecutorFailure(
	ctx context.Context,
	req *ExecutorCreateRequest,
	operationContext *pluginsdk.ExecutorProviderRequestContext,
	inventory pluginExecutorInventory,
	resource *pluginsdk.ExecutorResourceDescriptor,
	stage string,
	cause error,
) error {
	if cause != nil {
		r.logger.Warn("plugin executor launch gate failed",
			zap.String("stage", stage),
			zap.String("execution_id", req.InstanceID),
			zap.String("session_id", req.SessionID),
			zap.String("cause_type", fmt.Sprintf("%T", cause)))
	}
	retained := retainedLaunchFailureResource(req, resource, cause)
	claim, claimErr := r.acquireLaunchCleanupClaim(context.WithoutCancel(ctx), req, inventory)
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if claimErr != nil {
		inventory.Resource = retained
		inventory.Phase = pluginExecutorPhaseCleanupPending
		if err := checkpointPluginExecutor(cleanupCtx, req, inventory); err != nil {
			r.logger.Warn("plugin executor launch cleanup is fenced and its retry information was not retained",
				zap.String("execution_id", req.InstanceID), zap.Error(err))
			return r.handOffUnrecordedPluginExecutorResource(ctx, req, inventory, retained, stage, cause)
		}
		return withPluginExecutorLaunchCode(cause, errors.New("plugin executor launch failed; cleanup is fenced and retry information was retained"))
	}
	defer r.releasePluginExecutorCleanupClaim(claim)
	cleanupCtx = recoveryclaim.WithClaim(cleanupCtx, claim)
	cleanupContext := proto.Clone(operationContext).(*pluginsdk.ExecutorProviderRequestContext)
	cleanupContext.Deadline = time.Now().Add(30 * time.Second).UTC().Format(time.RFC3339Nano)
	r.closePluginExecutorTunnels(cleanupContext)
	snapshot, snapshotErr := pluginExecutorProfileSnapshot(req.PluginExecutor.Profile, inventory.NegotiatedCapabilities)
	if snapshotErr != nil {
		return withPluginExecutorLaunchCode(cause, r.retainPendingLaunchCleanup(cleanupCtx, req, inventory, retained, stage, cause,
			"plugin executor launch failed; recorded profile is unavailable and cleanup remains pending"))
	}
	request := &pluginsdk.DestroyExecutorEnvironmentRequest{
		Context: cleanupContext, Resource: resource, CleanupReason: launchCleanupReason(stage), CleanupClaim: claim.OperationID,
		Profile: snapshot,
	}
	if negotiatedDeclares(inventory.NegotiatedCapabilities, pluginExecutorCapabilityDrainReceipt) {
		decision := r.drainPluginRuntime(cleanupCtx, req.rollbackToken, cleanupContext, inventory, resource, snapshot, claim.OperationID, request.CleanupReason)
		inventory.DrainClaim = claim.OperationID
		inventory.DrainOutcome = decision.outcome
		inventory.DrainReceiptID = decision.receipt.GetReceiptId()
		// A provider checkpoints artifact_staging and bootstrapping from inside
		// its provision call, so this launch's phase can be behind the stored
		// row and the store refuses a move back to allocating. Cleanup is owed
		// from here, and every live phase may move to cleanup_pending.
		inventory.Resource, inventory.Phase = retained, pluginExecutorPhaseCleanupPending
		if err := r.persistLaunchDrainOutcome(ctx, cleanupCtx, req, inventory, retained, stage, cause); err != nil {
			return err
		}
		decision.applyTo(request)
	}
	response, err := r.operations.DestroyExecutorEnvironment(cleanupCtx, request)
	_, inventory, retained = r.refreshAfterClaimCheckpoints(cleanupCtx, &models.ExecutorRunning{SessionID: req.SessionID, AgentExecutionID: req.InstanceID}, inventory, retained)
	if err == nil && response != nil && response.GetError() == nil && response.GetConfirmedAbsent() && latestPluginExecutorClaimCheckpointPersisted(inventory, claim) {
		inventory.Resource = retained
		inventory.Phase = pluginExecutorPhaseAbsent
		if checkpointErr := checkpointPluginExecutor(cleanupCtx, req, inventory); checkpointErr != nil {
			return fmt.Errorf("remote launch failed and absence checkpoint failed: %w", checkpointErr)
		}
		r.reachCrashBarrier(cleanupCtx, BarrierAfterDestroyConfirm)
		if releaseErr := req.ReleaseRuntimeInventory(cleanupCtx); releaseErr != nil {
			return fmt.Errorf("remote launch failed and inventory release failed: %w", releaseErr)
		}
		r.settlePluginExecutorSecrets(ctx, inventory, req.InstanceID)
		return withPluginExecutorLaunchCode(cause, errors.New("plugin executor launch failed; allocated resource was removed"))
	}
	inventory.Resource = retained
	inventory.Phase = pluginExecutorPhaseCleanupPending
	if checkpointErr := checkpointPluginExecutor(cleanupCtx, req, inventory); checkpointErr != nil {
		r.logger.Error("plugin executor resource is unrecorded and could not be removed",
			zap.String("execution_id", req.InstanceID), zap.String("stage", stage), zap.Error(checkpointErr))
		return withPluginExecutorLaunchCode(cause, errors.New("plugin executor launch failed; allocated resource was not recorded and was not removed"))
	}
	r.logger.Warn("plugin executor cleanup remains pending", zap.String("execution_id", req.InstanceID))
	return withPluginExecutorLaunchCode(cause, errors.New("plugin executor launch failed; resource cleanup remains pending"))
}

// pluginExecutorProviderFailure is a provider-declared refusal. Only its
// stable code and message id are kept.
type pluginExecutorProviderFailure struct{ code, messageID string }

func (e *pluginExecutorProviderFailure) Error() string {
	return fmt.Sprintf("provider error %q (%s)", e.code, e.messageID)
}

// acquireLaunchCleanupClaim takes the cleanup claim for a failed launch. An
// archive or a cascade cleanup can hold the claim at that moment; it releases
// once its own pass ends, so a busy claim is retried for a bounded time before
// the launch gives up and leaves the retry information behind.
func (r *PluginRemoteExecutor) acquireLaunchCleanupClaim(ctx context.Context, req *ExecutorCreateRequest, inventory pluginExecutorInventory) (*models.TaskEnvironmentRecoveryClaim, error) {
	waitCtx, cancel := context.WithTimeout(ctx, r.cleanupClaimWait)
	defer cancel()
	for {
		claim, err := r.acquirePluginExecutorCleanupClaim(ctx, req.TaskID, req.SessionID, inventory)
		if !errors.Is(err, recoveryclaim.ErrBusy) {
			return claim, err
		}
		timer := time.NewTimer(r.cleanupClaimRetry)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			return nil, err
		case <-timer.C:
		}
	}
}

func pluginExecutorProviderError(providerErr *pluginsdk.ExecutorProviderError) error {
	return &pluginExecutorProviderFailure{code: providerErr.GetCode(), messageID: providerErr.GetMessageId()}
}

// withPluginExecutorProviderRefusal keeps the provider's refusal visible
// through the host's allocation-outcome wording.
func withPluginExecutorProviderRefusal(cause, failure error) error {
	var refusal *pluginExecutorProviderFailure
	if errors.As(cause, &refusal) {
		return fmt.Errorf("%w: %v", refusal, failure)
	}
	return failure
}

var _ ExecutorBackend = (*PluginRemoteExecutor)(nil)

const logFieldExecutionID = "execution_id"

// retainedLaunchFailureResource is the resource a failed launch may record. A
// state that carries a revealed secret is never recorded, whichever gate
// refused the response first.
func retainedLaunchFailureResource(
	req *ExecutorCreateRequest, resource *pluginsdk.ExecutorResourceDescriptor, cause error,
) *pluginsdk.ExecutorResourceDescriptor {
	if errors.Is(cause, models.ErrExecutorStateTooLarge) || errors.Is(cause, models.ErrExecutorSecretInState) ||
		req.PluginExecutor != nil && rejectSecretInProviderState(req.PluginExecutor.Profile.SecretValues, resource) != nil {
		return fixedSizePluginExecutorResource(resource)
	}
	return resource
}

// persistLaunchDrainOutcome records the drain outcome before the destroy. Any
// failed write ends this cleanup: a retried write leaves it pending, and a
// second failure hands the resource off unrecorded.
func (r *PluginRemoteExecutor) persistLaunchDrainOutcome(
	ctx, cleanupCtx context.Context,
	req *ExecutorCreateRequest,
	inventory pluginExecutorInventory,
	retained *pluginsdk.ExecutorResourceDescriptor,
	stage string,
	cause error,
) error {
	if checkpointPluginExecutor(cleanupCtx, req, inventory) == nil {
		return nil
	}
	if checkpointPluginExecutor(cleanupCtx, req, inventory) != nil {
		return r.handOffUnrecordedPluginExecutorResource(ctx, req, inventory, retained, stage, cause)
	}
	return withPluginExecutorLaunchCode(cause, errors.New("plugin executor launch failed; drain outcome was not persisted and cleanup remains pending"))
}
