package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins/workspacedescriptor"
	"github.com/kandev/kandev/internal/runtimeprobe"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"go.uber.org/zap"
)

const (
	pluginExecutorInventoryMaxBytes     = 32 << 10
	pluginExecutorRuntimePort           = 8765
	pluginExecutorWorkspacePath         = "/workspace"
	pluginExecutorAgentctlPurpose       = "agentctl"
	pluginExecutorPhaseAllocating       = "allocating"
	pluginExecutorPhaseArtifactStaging  = "artifact_staging"
	pluginExecutorPhaseBootstrapping    = "bootstrapping"
	pluginExecutorPhaseProvisioned      = "provisioned"
	pluginExecutorPhaseReady            = "ready"
	pluginExecutorPhaseCleanupPending   = "cleanup_pending"
	pluginExecutorPhaseExpired          = "expired"
	pluginExecutorPhaseAbsent           = "absent"
	pluginExecutorPhaseCleanupProgress  = "cleanup_progress"
	pluginExecutorPhaseRecoveryProgress = "recovery_progress"
	pluginExecutorStateRunning          = "running"
	pluginExecutorStateSuspended        = "suspended"
	pluginExecutorStateTerminated       = "terminated"
	pluginExecutorStateUnknown          = "unknown"
	pluginExecutorStateUnavailable      = "unavailable"
	pluginExecutorRetentionBounded      = "bounded"
	pluginExecutorCleanupReasonTask     = "task_cleanup"
	pluginExecutorCleanupReasonLaunch   = "launch_failed"
)

type PluginExecutorLaunch struct {
	Profile models.ExecutorProviderLaunchProfile
	// Repositories and PlainEnv feed the provider's repository intent and
	// agent_env; they are read only when the provider requires that capability.
	Repositories []PluginRepositorySource
	PlainEnv     map[string]string
}

type PluginExecutorProviderOperations interface {
	ProvisionExecutorEnvironment(context.Context, *pluginsdk.ProvisionExecutorEnvironmentRequest) (*pluginsdk.ProvisionExecutorEnvironmentResponse, error)
	RecoverExecutorOperation(context.Context, *pluginsdk.RecoverExecutorOperationRequest) (*pluginsdk.RecoverExecutorOperationResponse, error)
	AttachExecutorEnvironment(context.Context, *pluginsdk.AttachExecutorEnvironmentRequest) (*pluginsdk.AttachExecutorEnvironmentResponse, error)
	InspectExecutorEnvironment(context.Context, *pluginsdk.InspectExecutorEnvironmentRequest) (*pluginsdk.InspectExecutorEnvironmentResponse, error)
	ResolveExecutorConnection(context.Context, *pluginsdk.ResolveExecutorConnectionRequest) (*pluginsdk.ResolveExecutorConnectionResponse, error)
	DestroyExecutorEnvironment(context.Context, *pluginsdk.DestroyExecutorEnvironmentRequest) (*pluginsdk.DestroyExecutorEnvironmentResponse, error)
}

// PluginExecutorTunnelOperations is implemented by a provider host that can open
// host-initiated tunnel streams. A launch whose lease asks for host_tunnel
// fails closed when the operations value does not implement it.
type PluginExecutorTunnelOperations interface {
	OpenExecutorTunnel(ctx context.Context, requestContext *pluginsdk.ExecutorProviderRequestContext, resource *pluginsdk.ExecutorResourceDescriptor, port uint32, allowedPorts []uint32, profile *pluginsdk.ExecutorProfileSnapshot) (net.Conn, error)
	CloseExecutorTunnels(installationID, environmentID string)
}

type PluginExecutorProfileLoader interface {
	ExecutorProviderProfileForLaunch(context.Context, string, string) (*models.ExecutorProviderLaunchProfile, error)
	ExecutorProviderProfileForRecovery(context.Context, string, string, string, string, int64, map[string]string, map[string]string) (*models.ExecutorProviderLaunchProfile, error)
}

type PluginExecutorInventoryStore interface {
	CheckpointPluginExecutorInventory(context.Context, *models.ExecutorRunning) error
	DeletePluginExecutorInventoryIfCurrent(context.Context, string, string, int64) error
	GetExecutorRunningBySessionID(context.Context, string) (*models.ExecutorRunning, error)
	AcquireTaskEnvironmentRecoveryClaim(context.Context, models.TaskEnvironmentRecoveryClaimRequest) (*models.TaskEnvironmentRecoveryClaim, error)
	ReleaseTaskEnvironmentRecoveryClaim(context.Context, *models.TaskEnvironmentRecoveryClaim) error
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
	ListExecutorsRunningPluginRemote(context.Context) ([]*models.ExecutorRunning, error)
	ListUnrecordedPluginExecutors(context.Context, string, string) ([]*models.UnrecordedPluginExecutor, error)
	ListAllUnrecordedPluginExecutors(context.Context) ([]*models.UnrecordedPluginExecutor, error)
	DeleteUnrecordedPluginExecutor(context.Context, string) error
}

type pluginTokenControlClientFactory func(context.Context, agentctl.ConnectionLeaseResolver, *logger.Logger, string) (*agentctl.ControlClient, error)

type pluginControlClientFactory func(context.Context, agentctl.ConnectionLeaseResolver, *logger.Logger, string) (*agentctl.ControlClient, string, error)
type pluginAgentctlClientFactory func(context.Context, agentctl.ConnectionLeaseResolver, *logger.Logger, string, string, bool) (*agentctl.Client, error)
type pluginRecoveredAgentctlInstanceReader func(context.Context, agentctl.ConnectionLeaseResolver, *logger.Logger, string, string) (*agentctl.InstanceInfo, error)
type pluginAgentctlReadinessCheck func(context.Context, *agentctl.Client) error

type PluginRemoteExecutor struct {
	operations                  PluginExecutorProviderOperations
	logger                      *logger.Logger
	profileLoader               PluginExecutorProfileLoader
	inventoryStore              PluginExecutorInventoryStore
	newAgentctlControlClient    pluginControlClientFactory
	newTokenControlClient       pluginTokenControlClientFactory
	newAgentctlClient           pluginAgentctlClientFactory
	recoveredAgentctlInfoReader pluginRecoveredAgentctlInstanceReader
	ready                       pluginAgentctlReadinessCheck
	drainRuntime                pluginRuntimeDrainer
	runtimeSecrets              PluginExecutorRuntimeSecrets
	hostAPIURL                  string
	hostAPIProbes               *runtimeprobe.Registry
	hostAPIProbeInterval        time.Duration
	cleanupClaimWait            time.Duration
	launching                   sync.Map
	cleanupClaimRetry           time.Duration
	claimEpoch                  string
	cleanupSweepInterval        time.Duration
	cleanupSweep                pluginExecutorCleanupSweep
}

func (r *PluginRemoteExecutor) SetRecoveryDependencies(loader PluginExecutorProfileLoader, inventory PluginExecutorInventoryStore) {
	r.profileLoader = loader
	r.inventoryStore = inventory
}

type pluginExecutorInventory struct {
	PluginID               string                                `json:"plugin_id"`
	InstallationID         string                                `json:"installation_id"`
	ProviderKey            string                                `json:"provider_key"`
	ProviderIdentity       string                                `json:"provider_identity"`
	EnvironmentID          string                                `json:"environment_id"`
	ContractVersion        int                                   `json:"contract_version"`
	SupportedStateVersions []int                                 `json:"supported_state_versions"`
	StateVersion           uint32                                `json:"state_version,omitempty"`
	NegotiatedCapabilities []string                              `json:"negotiated_capabilities,omitempty"`
	WorkspaceDescriptor    *workspacedescriptor.Descriptor       `json:"workspace_descriptor,omitempty"`
	WorkspacePreparation   string                                `json:"workspace_preparation,omitempty"`
	Repositories           []pluginExecutorRepository            `json:"repositories,omitempty"`
	ProfileID              string                                `json:"profile_id"`
	ProfileConfig          map[string]string                     `json:"profile_config,omitempty"`
	SecretReferences       map[string]string                     `json:"secret_references,omitempty"`
	OperationID            string                                `json:"operation_id"`
	InputDigest            string                                `json:"input_digest"`
	RuntimeIdentity        string                                `json:"runtime_identity,omitempty"`
	InstancePort           uint32                                `json:"instance_port,omitempty"`
	Phase                  string                                `json:"phase"`
	Resource               *pluginsdk.ExecutorResourceDescriptor `json:"resource,omitempty"`
	Platform               string                                `json:"platform,omitempty"`
	Capabilities           models.ExecutorProviderCapabilities   `json:"capabilities"`
	ExpiresAt              string                                `json:"expires_at,omitempty"`
	ExpiryCheckAt          string                                `json:"expiry_check_at,omitempty"`
	LastInspectionState    string                                `json:"last_inspection_state,omitempty"`
	Claim                  *pluginExecutorClaimState             `json:"claim,omitempty"`
	DrainOutcome           string                                `json:"drain_outcome,omitempty"`
	DrainReceiptID         string                                `json:"drain_receipt_id,omitempty"`
	DrainClaim             string                                `json:"drain_claim,omitempty"`
	HandshakeStarted       bool                                  `json:"handshake_started,omitempty"`
	CredentialRecorded     *bool                                 `json:"credential_recorded,omitempty"`
	HandshakeRejected      bool                                  `json:"handshake_rejected,omitempty"`
	PublishPending         bool                                  `json:"publish_pending,omitempty"`
	CleanupRequested       bool                                  `json:"cleanup_requested,omitempty"`
	// AbandonReason marks a launch that can never become ready. It is
	// checkpointed before the environment is failed, so a crash at any later
	// step still ends in the environment failed and the resource destroyed.
	AbandonReason         string `json:"abandon_reason,omitempty"`
	Revision              uint64 `json:"revision"`
	Generation            uint64 `json:"generation"`
	EnvironmentGeneration int64  `json:"environment_generation"`
}

// credentialRecorded reports whether the host recorded an agentctl credential
// for the environment. The field is sticky: once true it is never cleared.
func (i pluginExecutorInventory) credentialRecorded() bool {
	return i.CredentialRecorded != nil && *i.CredentialRecorded
}

// recordCredential marks that the checkpoint being written names the token
// secret. It always stores a fresh value, so inventories copied earlier are
// not changed.
func (i *pluginExecutorInventory) recordCredential() {
	recorded := true
	i.CredentialRecorded = &recorded
}

// initialCredentialRecorded is the credential_recorded a new environment is
// admitted with: an explicit false under drain_receipt version 2, which tells a
// host that never recorded a credential from a record written before the field
// existed; absent under any other version, so those records keep their shape.
func initialCredentialRecorded(negotiated []string) *bool {
	if negotiatedVersion(negotiated, pluginExecutorCapabilityDrainReceipt) < pluginDrainReceiptNeverHeldCredential {
		return nil
	}
	recorded := false
	return &recorded
}

func NewPluginRemoteExecutor(operations PluginExecutorProviderOperations, log *logger.Logger) *PluginRemoteExecutor {
	if log == nil {
		log = logger.Default()
	}
	runtime := &PluginRemoteExecutor{operations: operations, logger: log.WithFields(zap.String("runtime", string(executor.NamePluginRemote)))}
	runtime.claimEpoch = uuid.NewString()
	runtime.cleanupSweepInterval = pluginExecutorCleanupSweepInterval
	runtime.cleanupClaimWait, runtime.cleanupClaimRetry = pluginExecutorCleanupClaimWait, pluginExecutorCleanupClaimRetry
	runtime.newAgentctlControlClient = createPluginEndpointControlClient
	runtime.newTokenControlClient = createPluginEndpointTokenControlClient
	runtime.drainRuntime = defaultPluginRuntimeDrainer
	runtime.newAgentctlClient = func(ctx context.Context, resolver agentctl.ConnectionLeaseResolver, log *logger.Logger, executionID, token string, scopedMCPRoutes bool) (*agentctl.Client, error) {
		return agentctl.NewEndpointClient(ctx, resolver, log,
			agentctl.WithExecutionID(executionID), agentctl.WithAuthToken(token),
			agentctl.WithBuiltinMCPScopedRoutes(scopedMCPRoutes))
	}
	runtime.recoveredAgentctlInfoReader = func(
		ctx context.Context,
		resolver agentctl.ConnectionLeaseResolver,
		log *logger.Logger,
		executionID string,
		token string,
	) (*agentctl.InstanceInfo, error) {
		control, err := agentctl.NewEndpointControlClient(ctx, resolver, log, agentctl.WithControlAuthToken(token))
		if err != nil {
			return nil, err
		}
		defer control.Close()
		return control.GetInstance(ctx, executionID)
	}
	runtime.ready = func(ctx context.Context, client *agentctl.Client) error { return client.Health(ctx) }
	runtime.hostAPIProbeInterval = hostAPIProbeInterval
	return runtime
}

// createPluginEndpointControlClient performs the bootstrap handshake with agentctl's
// control server and returns the credential its instances accept.
// createPluginEndpointTokenControlClient opens the control server with a
// credential an earlier handshake produced, without handshaking again.
func createPluginEndpointTokenControlClient(ctx context.Context, resolver agentctl.ConnectionLeaseResolver, log *logger.Logger, token string) (*agentctl.ControlClient, error) {
	control, err := agentctl.NewEndpointControlClient(ctx, resolver, log)
	if err != nil {
		return nil, err
	}
	control.SetAuthToken(token)
	return control, nil
}

func createPluginEndpointControlClient(ctx context.Context, resolver agentctl.ConnectionLeaseResolver, log *logger.Logger, nonce string) (*agentctl.ControlClient, string, error) {
	control, err := agentctl.NewEndpointControlClient(ctx, resolver, log)
	if err != nil {
		return nil, "", err
	}
	token, err := control.Handshake(ctx, nonce)
	if err != nil {
		control.Close()
		return nil, "", err
	}
	return control, token, nil
}

func (r *PluginRemoteExecutor) Name() executor.Name { return executor.NamePluginRemote }

func (r *PluginRemoteExecutor) HealthCheck(context.Context) error {
	if r.operations == nil {
		return errors.New("plugin executor provider service is unavailable")
	}
	return nil
}

func (r *PluginRemoteExecutor) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	if req != nil && req.WorkspaceReuseRequired {
		return r.attachRetainedPluginExecutor(ctx, req)
	}
	launch, err := r.preparePluginExecutorLaunch(ctx, req)
	if err != nil {
		return nil, err
	}
	r.launching.Store(req.InstanceID, struct{}{})
	defer r.launching.Delete(req.InstanceID)
	resource, err := r.provisionPluginExecutor(ctx, launch)
	if err != nil {
		return nil, err
	}
	client, token, err := r.startPluginExecutorAgentctl(ctx, launch, resource)
	if err != nil {
		return nil, err
	}
	r.uploadPluginExecutorAgentCredentials(ctx, client, launch.request)
	r.applyPluginExecutorGitIdentity(ctx, client, launch.request)
	return r.finishPluginExecutorLaunch(ctx, launch, resource, client, token)
}

type pluginExecutorLaunchState struct {
	request          *ExecutorCreateRequest
	profile          models.ExecutorProviderLaunchProfile
	operationContext *pluginsdk.ExecutorProviderRequestContext
	snapshot         *pluginsdk.ExecutorProfileSnapshot
	apiURL           string
	hostAPIURL       string
	workerAPIURL     string
	nonce            string
	inventory        pluginExecutorInventory
	intent           []*pluginsdk.ExecutorRepositoryIntent
	agentEnv         map[string]string
}

func (r *PluginRemoteExecutor) preparePluginExecutorLaunch(ctx context.Context, req *ExecutorCreateRequest) (*pluginExecutorLaunchState, error) {
	if err := r.validateLaunch(req); err != nil {
		return nil, err
	}
	profile := req.PluginExecutor.Profile
	apiURL, hostAPIURL, err := r.resolvePluginExecutorAPIEndpoints(profile.Provider, req.Env)
	if err != nil {
		return nil, err
	}
	if err := r.rejectExpiredPluginExecutorEnvironment(ctx, req.TaskEnvironmentID, profile.OwnershipGeneration); err != nil {
		return nil, err
	}
	if err := r.confirmPluginExecutorCapabilities(ctx, profile); err != nil {
		return nil, err
	}
	intent, agentEnv, err := pluginRepositoryHandoff(req, profile.Provider)
	if err != nil {
		return nil, err
	}
	operationID := strings.TrimSpace(req.InstanceID)
	digest, err := pluginExecutorInputDigestWith(profile, intent, agentEnv)
	if err != nil {
		return nil, err
	}
	nonce, err := newPluginExecutorNonce()
	if err != nil {
		return nil, errors.New("plugin executor bootstrap could not be initialized")
	}
	operationContext := pluginExecutorRequestContext(ctx, req, profile, operationID, digest)
	inventory := pluginExecutorLaunchInventory(req, profile, operationID, digest)
	snapshot, err := pluginExecutorProfileSnapshot(profile, inventory.NegotiatedCapabilities)
	if err != nil {
		return nil, err
	}
	if pluginExecutorDurableBootstrap(inventory) {
		if err := r.persistDurableNonce(ctx, req, nonce); err != nil {
			return nil, err
		}
	}
	if err := checkpointPluginExecutor(ctx, req, inventory); err != nil {
		r.settlePluginExecutorSecrets(ctx, inventory, req.InstanceID)
		return nil, fmt.Errorf("persist plugin executor allocation intent: %w", err)
	}
	return &pluginExecutorLaunchState{
		request: req, profile: profile, operationContext: operationContext, snapshot: snapshot,
		apiURL: apiURL, hostAPIURL: hostAPIURL, nonce: nonce, inventory: inventory,
		intent: intent, agentEnv: agentEnv,
	}, nil
}

func pluginExecutorLaunchInventory(req *ExecutorCreateRequest, profile models.ExecutorProviderLaunchProfile, operationID, digest string) pluginExecutorInventory {
	return pluginExecutorInventory{
		PluginID: profile.Provider.PluginID, InstallationID: profile.Provider.InstallationID,
		ProviderKey: profile.Provider.Key, ProviderIdentity: profile.Provider.Identity,
		EnvironmentID:          req.TaskEnvironmentID,
		ContractVersion:        profile.Provider.ContractVersion,
		SupportedStateVersions: append([]int(nil), profile.Provider.SupportedStateVersions...),
		NegotiatedCapabilities: negotiatedCapabilities(profile.Provider),
		WorkspacePreparation:   pluginWorkspacePreparationMode(profile.Provider),
		ProfileID:              profile.ProfileID, ProfileConfig: clonePluginExecutorStringMap(profile.Config),
		SecretReferences: clonePluginExecutorStringMap(profile.SecretReferences),
		OperationID:      operationID, InputDigest: digest, RuntimeIdentity: req.InstanceID, Phase: pluginExecutorPhaseAllocating,
		Capabilities: profile.Provider.Capabilities, EnvironmentGeneration: profile.OwnershipGeneration,
		CredentialRecorded: initialCredentialRecorded(negotiatedCapabilities(profile.Provider)),
	}
}

// pluginExecutorBootstrapJSON is the provider-facing bootstrap. A provider that
// requires drain_receipt also receives idle_timeout_seconds 0, which the
// provider maps to a disabled agentctl idle reaper so a retained environment is
// never reaped from inside; other providers keep agentctl's default.
func pluginExecutorBootstrapJSON(launch *pluginExecutorLaunchState) (string, error) {
	fields := map[string]any{
		"nonce": launch.nonce, "runtime_port": pluginExecutorRuntimePort,
		logFieldExecutionID: launch.request.InstanceID, "artifact_id": pluginExecutorAgentctlPurpose,
	}
	if launch.hostAPIURL != "" {
		fields["host_api_url"] = launch.hostAPIURL
	} else {
		fields["api_url"] = launch.apiURL
	}
	if negotiatedDeclares(launch.inventory.NegotiatedCapabilities, pluginExecutorCapabilityDrainReceipt) {
		fields["idle_timeout_seconds"] = 0
	}
	encoded, err := json.Marshal(fields)
	return string(encoded), err
}

func (r *PluginRemoteExecutor) provisionPluginExecutor(ctx context.Context, launch *pluginExecutorLaunchState) (*pluginsdk.ExecutorResourceDescriptor, error) {
	bootstrap, err := pluginExecutorBootstrapJSON(launch)
	if err != nil {
		return nil, errors.New("plugin executor bootstrap could not be encoded")
	}
	provisioned, err := r.operations.ProvisionExecutorEnvironment(ctx, &pluginsdk.ProvisionExecutorEnvironmentRequest{
		Context:       launch.operationContext,
		Profile:       launch.snapshot,
		BootstrapJson: bootstrap,
		Repositories:  launch.intent,
		AgentEnv:      launch.agentEnv,
	})
	if err != nil || provisioned == nil || provisioned.GetResource() == nil || provisioned.GetResource().GetResourceHandle() == "" {
		if err == nil && provisioned.GetError() != nil {
			err = pluginExecutorProviderError(provisioned.GetError())
		}
		return nil, r.recoverOrRetainFailedProvision(ctx, launch.request, launch.operationContext, launch.profile, launch.inventory, err)
	}
	resource := provisioned.GetResource()
	r.reachCrashBarrier(ctx, BarrierAfterSideEffect)
	if provisioned.GetError() != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"provision_rejected", pluginExecutorProviderError(provisioned.GetError()))
	}
	if err := rejectSecretInProviderState(launch.profile.SecretValues, resource); err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"secret_in_state", err)
	}
	if stage, err := launch.checkProvisionedDescriptor(resource); err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			stage, err)
	}
	descriptor, err := resolvePluginExecutorWorkspace(launch.inventory.NegotiatedCapabilities, launch.inventory.WorkspaceDescriptor, resource)
	if err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"workspace_descriptor", err)
	}
	launch.inventory.WorkspaceDescriptor = descriptor
	repositories, err := checkPluginExecutorRepositories(launch.inventory, descriptor, resource, launch.intent)
	if err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			cleanupStageRepositoryInventory, err)
	}
	launch.inventory.Repositories = repositories
	launch.inventory.Resource = withoutPluginExecutorRepositories(resource)
	launch.inventory.StateVersion = resource.GetStateVersion()
	launch.inventory.Platform = resource.GetPlatform()
	launch.inventory.ExpiresAt = resource.GetExpiresAt()
	launch.inventory.Capabilities = intersectPluginExecutorCapabilities(launch.profile.Provider.Capabilities, resource.GetCapabilities(), resource.GetRetention())
	launch.inventory.Phase = pluginExecutorPhaseProvisioned
	if err := checkPluginExecutorEnvelopeBudget(launch.inventory, pluginExecutorStateBudget(launch.profile.Provider)); err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"state_budget", err)
	}
	if err := checkpointPluginExecutor(ctx, launch.request, launch.inventory); err != nil {
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"provision_checkpoint", err)
	}
	return resource, nil
}

// startPluginExecutorAgentctl handshakes with agentctl's control server, creates the
// session's instance, and returns a client bound to the instance port.
func (r *PluginRemoteExecutor) startPluginExecutorAgentctl(ctx context.Context, launch *pluginExecutorLaunchState, resource *pluginsdk.ExecutorResourceDescriptor) (*agentctl.Client, string, error) {
	fail := func(stage string, err error) (*agentctl.Client, string, error) {
		return nil, "", r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource, stage, err)
	}
	binding, err := resolvePluginJournalBinding(launch.request, resource)
	if err != nil {
		return fail("journal_descriptor", err)
	}
	applyPluginJournalMetadata(launch.request, binding)
	durable := pluginExecutorDurableBootstrap(launch.inventory)
	launch.inventory.HandshakeStarted = true
	if err := checkpointPluginExecutor(ctx, launch.request, launch.inventory); err != nil {
		return fail("handshake_checkpoint", err)
	}
	control, token, err := r.newAgentctlControlClient(ctx, r.connectionResolver(launch.operationContext, resource, pluginExecutorRuntimePort, launch.snapshot), r.logger, launch.nonce)
	if err != nil {
		launch.inventory.HandshakeRejected = launch.inventory.HandshakeRejected || errors.Is(err, agentctl.ErrHandshakeRejected)
		return fail("control_handshake", err)
	}
	launch.request.rollbackToken = token
	if durable {
		r.reachCrashBarrier(ctx, BarrierAfterHandshake)
		if err := r.persistDurableToken(ctx, launch.request, token); err != nil {
			control.Close()
			return fail("token_persist", err)
		}
		launch.inventory.recordCredential()
		if err := checkpointPluginExecutor(ctx, launch.request, launch.inventory); err != nil {
			control.Close()
			return fail("token_checkpoint", err)
		}
	}
	if launch.hostAPIURL != "" {
		if err := r.probeForwardedHostAPI(ctx, launch, control); err != nil {
			control.Close()
			return fail(cleanupReasonAPIUnreachable, err)
		}
	}
	created, err := createPluginAgentctlInstance(ctx, control, launch.request, launch.inventory)
	control.Close()
	if err != nil {
		return fail("instance_create", err)
	}
	launch.inventory.InstancePort = uint32(created.Port)
	if err := checkpointPluginExecutor(ctx, launch.request, launch.inventory); err != nil {
		return fail("instance_checkpoint", err)
	}
	client, err := r.newAgentctlClient(ctx, r.connectionResolver(launch.operationContext, resource, uint32(created.Port), launch.snapshot), r.logger,
		created.ID, token, created.ScopedMCPRoutes)
	if err != nil {
		return fail("instance_connect", err)
	}
	if err := r.ready(ctx, client); err != nil {
		client.Close()
		return fail("agentctl_health", err)
	}
	return client, token, nil
}

func pluginAgentctlCreateRequest(req *ExecutorCreateRequest, workspacePath string) (agentctl.CreateInstanceRequest, error) {
	instanceReq := agentctlInstanceRequest(req, workspacePath)
	journalPath, err := pluginAgentctlJournalPath(req)
	if err != nil {
		return agentctl.CreateInstanceRequest{}, err
	}
	instanceReq.DurableJournalPath = journalPath
	if journalPath != "" {
		instanceReq.DurableJournalInitialize = boolPtr(true)
	}
	return instanceReq, nil
}

func createPluginAgentctlInstance(ctx context.Context, control *agentctl.ControlClient, req *ExecutorCreateRequest, inventory pluginExecutorInventory) (*agentctl.CreateInstanceResponse, error) {
	instanceReq, err := pluginAgentctlCreateRequest(req, inventory.workspacePath())
	if err != nil {
		return nil, err
	}
	created, err := control.CreateInstance(ctx, &instanceReq)
	if err != nil {
		return nil, err
	}
	if created.Port <= 0 || created.Port > 65535 {
		return nil, errors.New("agentctl created an instance without a usable port")
	}
	return created, nil
}

func (r *PluginRemoteExecutor) finishPluginExecutorLaunch(ctx context.Context, launch *pluginExecutorLaunchState, resource *pluginsdk.ExecutorResourceDescriptor, client *agentctl.Client, token string) (*ExecutorInstance, error) {
	launch.inventory.Phase = pluginExecutorPhaseReady
	launch.inventory.Generation++
	delete(launch.request.Metadata, MetadataKeyBootstrapNonceSecret)
	if err := checkpointPluginExecutor(ctx, launch.request, launch.inventory); err != nil {
		client.Close()
		return nil, r.cleanupAfterPluginExecutorFailure(ctx, launch.request, launch.operationContext, launch.inventory, resource,
			"ready_checkpoint", err)
	}
	if pluginExecutorDurableBootstrap(launch.inventory) {
		r.settlePluginExecutorNonce(ctx, launch.request.InstanceID)
	}
	metadata := clonePluginExecutorMetadata(launch.request.Metadata)
	metadata[MetadataKeyPluginExecutor] = launch.inventory
	copyPluginJournalMetadata(metadata, launch.request.Metadata)
	return &ExecutorInstance{
		InstanceID: launch.request.InstanceID, TaskID: launch.request.TaskID, SessionID: launch.request.SessionID,
		RuntimeName: agentruntime.RuntimePluginRemote, Client: client,
		WorkspacePath: launch.inventory.workspacePath(), Metadata: metadata, AuthToken: token,
		ReleaseRuntimeInventory: launch.request.ReleaseRuntimeInventory,
	}, nil
}

func (r *PluginRemoteExecutor) validateLaunch(req *ExecutorCreateRequest) error {
	if r.operations == nil {
		return errors.New("plugin executor provider service is unavailable")
	}
	if !pluginExecutorLaunchIdentityComplete(req) {
		return errors.New("plugin executor launch identity is incomplete")
	}
	if req.WorkspaceReuseRequired || isPluginExecutorSharedWorkspace(req.Metadata) {
		return errors.New("plugin executor requires an isolated session workspace")
	}
	if req.CheckpointRuntimeInventory == nil || req.ReleaseRuntimeInventory == nil {
		return errors.New("plugin executor durable inventory callbacks are unavailable")
	}
	provider := req.PluginExecutor.Profile.Provider
	if !pluginExecutorProviderIdentityComplete(provider) {
		return errors.New("plugin executor provider is unavailable")
	}
	if req.PluginExecutor.Profile.ProfileID == "" {
		return errors.New("plugin executor profile is required")
	}
	return nil
}

func pluginExecutorLaunchIdentityComplete(req *ExecutorCreateRequest) bool {
	return req != nil && req.PluginExecutor != nil && req.InstanceID != "" && req.TaskID != "" &&
		req.SessionID != "" && req.TaskEnvironmentID != ""
}

func pluginExecutorProviderIdentityComplete(provider models.ExecutorProvider) bool {
	return provider.Available && provider.PluginID != "" && provider.InstallationID != "" &&
		provider.Key != "" && provider.Identity != ""
}

func (r *PluginRemoteExecutor) rejectExpiredPluginExecutorEnvironment(ctx context.Context, environmentID string, generation int64) error {
	if r.inventoryStore == nil {
		return nil
	}
	records, err := r.inventoryStore.ListExecutorsRunningPluginRemote(ctx)
	if err != nil {
		return fmt.Errorf("read plugin executor expiry inventory: %w", err)
	}
	for _, record := range records {
		if record == nil || record.Runtime != agentruntime.RuntimePluginRemote {
			continue
		}
		inventory, err := decodePluginExecutorInventory(record.Metadata)
		if err != nil {
			return err
		}
		if inventory.EnvironmentID == environmentID && inventory.EnvironmentGeneration == generation && inventory.Phase == pluginExecutorPhaseExpired {
			return errors.New("plugin executor environment expired; reset the environment before starting another run")
		}
	}
	return nil
}
