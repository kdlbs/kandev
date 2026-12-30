package hostutility

import (
	"container/list"
	"context"
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/registry"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/executors/policy"
	"github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/tempartifacts"
	"github.com/kandev/kandev/pkg/agent"
)

// Manager owns the per-agent-type warm agentctl instances used for boot probes,
// capability refresh, and sessionless utility execution.
//
// Lifecycle:
//   - Start(ctx): creates a process-scoped tmp parent dir, iterates enabled
//     ACP-capable inference agents, and for each creates an agentctl instance
//     (tmp subdir, no agent subprocess) and runs ProbeAgent in parallel.
//   - ExecutePrompt / RawPrompt: picks the instance for the agent type and runs
//     an ephemeral ACP session (same path as task-scoped utility calls).
//   - RefreshAgent: re-runs the probe against the existing instance.
//   - Stop(ctx): deletes each instance from agentctl and removes the tmp parent.
type Manager struct {
	executionPolicy *policy.Policy
	registry        *registry.Registry
	controlHost     string
	controlPort     int
	controlClient   *agentctlclient.ControlClient
	runtimeOwner    *agentctlclient.RuntimeOwner
	authToken       string // per-launch auth token for instance clients
	log             *logger.Logger
	profileResolver interface {
		Resolve(context.Context, string) (*settingsmodels.AgentProfile, error)
	}
	providerGatewayAuthResolver ProviderGatewayAuthResolver
	profileEnvironmentResolver  ProfileEnvironmentResolver

	parentTmpDir            string
	tempArtifacts           *tempartifacts.Registry
	tempLease               *tempartifacts.Lease
	cache                   *cache
	modelCache              *modelConfigCache
	profileCache            *profileCapabilityCache
	profileKey              []byte
	copilotPluginRunnerImpl copilotplugins.Runner

	mu                            sync.RWMutex
	instances                     map[string]*instance // keyed by agent type
	hostCLIRunner                 hostcli.Runner
	codexLogin                    *codexAttempt
	capabilityGenerations         map[string]uint64
	createGroup                   singleflight.Group
	modelGroup                    singleflight.Group
	modelGenerationMu             sync.Mutex
	modelGenerations              map[string]uint64
	profileGenerations            map[string]uint64
	profileContextGenerations     map[string]uint64
	profileContextGenerationNodes map[string]*list.Element
	profileContextGenerationOrder *list.List
	nextProfileContextGeneration  uint64
	profileGroup                  singleflight.Group
	profileFlightMu               sync.Mutex
	profileDiscoveryFlights       map[uint64]profileDiscoveryFlight
	nextProfileDiscoveryFlight    uint64
	managedRuntimeSelections      managedruntime.SelectionReader
	managedRuntimeSingleUserOwner func() (string, bool)
	loginMu                       sync.Mutex
	loginAttempt                  *antigravityLoginAttempt
	startCancel                   context.CancelFunc
	runtimeCtx                    context.Context
	runtimeCancel                 context.CancelFunc
	runtimeRebindWG               sync.WaitGroup
	runtimeRebindEpoch            uint64
	stopped                       bool
	runtimeEpoch                  uint64
}

// ProviderGatewayAuthResolver resolves provider authentication for a saved
// profile. The lifecycle manager owns profile and secret resolution; the host
// utility only forwards the resulting ACP data to agentctl.
type ProviderGatewayAuthResolver func(
	context.Context,
	string,
	string,
) (*acpprovider.GatewayAuth, string, string, error)

// SetProfileResolver wires the profile eligibility and launch-policy reader.
func (m *Manager) SetProfileResolver(resolver interface {
	Resolve(context.Context, string) (*settingsmodels.AgentProfile, error)
}) {
	m.profileResolver = resolver
}

// SetProviderGatewayAuthResolver wires the lifecycle-owned provider resolver.
func (m *Manager) SetProviderGatewayAuthResolver(resolver ProviderGatewayAuthResolver) {
	m.providerGatewayAuthResolver = resolver
}

// instance is a single warm agentctl instance bound to an agent type.
type instance struct {
	agentType         string
	instanceID        string
	runtimeEpoch      uint64
	workDir           string
	client            *agentctlclient.Client
	operationGateOnce sync.Once
	operationGate     *semaphore.Weighted
}

// Local aliases keep provider-specific helpers on the approved hostutility
// runtime-client boundary instead of adding new direct runtime imports.
type (
	agentctlClient                = agentctlclient.Client
	agentctlCreateInstanceRequest = agentctlclient.CreateInstanceRequest
	agentctlAgentEvent            = agentctlclient.AgentEvent
)

// Shared probes and prompts each take one slot. Repair takes every slot so it
// cannot remove an npm execution tree while another utility process uses it.
const managedRuntimeSystemOwnerUserID = "system"

const hostUtilityOperationCapacity int64 = 1 << 20

func (i *instance) acquireOperation(ctx context.Context, exclusive bool) (func(), error) {
	i.operationGateOnce.Do(func() {
		i.operationGate = semaphore.NewWeighted(hostUtilityOperationCapacity)
	})
	weight := int64(1)
	if exclusive {
		weight = hostUtilityOperationCapacity
	}
	if err := i.operationGate.Acquire(ctx, weight); err != nil {
		return nil, err
	}
	return func() { i.operationGate.Release(weight) }, nil
}

// NewManager constructs a HostUtilityManager.
func NewManager(
	reg *registry.Registry,
	controlHost string,
	controlPort int,
	controlClient *agentctlclient.ControlClient,
	log *logger.Logger,
) *Manager {
	profileKey := make([]byte, 32)
	if _, err := cryptorand.Read(profileKey); err != nil {
		panic("host utility profile cache key initialization failed")
	}
	return &Manager{
		registry:                      reg,
		controlHost:                   controlHost,
		controlPort:                   controlPort,
		controlClient:                 controlClient,
		log:                           log.WithFields(zap.String("component", "host-utility")),
		cache:                         newCache(),
		modelCache:                    newModelConfigCache(),
		profileCache:                  newProfileCapabilityCache(),
		profileKey:                    profileKey,
		instances:                     make(map[string]*instance),
		hostCLIRunner:                 hostcli.ExecRunner{},
		capabilityGenerations:         make(map[string]uint64),
		modelGenerations:              make(map[string]uint64),
		profileGenerations:            make(map[string]uint64),
		profileContextGenerations:     make(map[string]uint64),
		profileContextGenerationNodes: make(map[string]*list.Element),
		profileContextGenerationOrder: list.New(),
		profileDiscoveryFlights:       make(map[uint64]profileDiscoveryFlight),
	}
}

// SetAuthToken sets the per-launch auth token for authenticating instance clients.
func (m *Manager) SetAuthToken(token string) {
	m.authToken = token
}

// SetRuntimeOwner makes local utility instances follow the shared standalone
// agentctl binding instead of retaining startup endpoint and credential data.
func (m *Manager) SetRuntimeOwner(owner *agentctlclient.RuntimeOwner) {
	m.runtimeOwner = owner
	if owner != nil {
		m.controlHost = ""
		m.controlPort = 0
		m.controlClient = nil
		m.authToken = ""
	}
}

// SetManagedRuntimeSelectionStore wires the install-wide exact-version
// resolver used by every host-local managed-runtime command path.
func (m *Manager) SetManagedRuntimeSelectionStore(store managedruntime.SelectionReader) {
	m.managedRuntimeSelections = store
}

func (m *Manager) SetTemporaryArtifactRegistry(registry *tempartifacts.Registry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tempArtifacts = registry
}

// Start boots one warm instance per ACP-capable inference agent and runs an
// initial probe against each in parallel. Individual agent failures are
// captured in the cache but do not abort the other agents.
func (m *Manager) Start(ctx context.Context) error {
	startCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		cancel()
		return nil
	}
	runtimeCtx, runtimeCancel := context.WithCancel(ctx)
	m.runtimeCtx = runtimeCtx
	m.runtimeCancel = runtimeCancel
	m.startCancel = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.startCancel = nil
		m.mu.Unlock()
		cancel()
	}()
	if err := m.reconcileRuntimeEpoch(ctx); err != nil {
		return fmt.Errorf("acquire local agent runtime for host utilities: %w", err)
	}

	m.mu.RLock()
	artifactRegistry := m.tempArtifacts
	m.mu.RUnlock()
	var tempRoot string
	var err error
	if artifactRegistry != nil {
		if err := artifactRegistry.ValidateRoot(); err != nil {
			return fmt.Errorf("resolve host utility tmp root: %w", err)
		}
		tempRoot = artifactRegistry.TempRoot()
	} else {
		tempRoot, err = storage.ResolveDefaultTempRoot()
		if err != nil {
			return fmt.Errorf("resolve host utility tmp root: %w", err)
		}
	}

	// Create a process-scoped parent dir so concurrent kandev processes do not
	// share state, and so Stop only removes dirs owned by this process.
	parent, err := os.MkdirTemp(tempRoot, fmt.Sprintf("kandev-host-utility-%d-*", os.Getpid()))
	if err != nil {
		return fmt.Errorf("create host utility tmp dir: %w", err)
	}
	var tempLease *tempartifacts.Lease
	if artifactRegistry != nil {
		tempLease, err = artifactRegistry.RegisterExisting(
			ctx, storage.TemporaryArtifactKindHostUtility, parent, nil,
		)
		if err != nil {
			_ = os.RemoveAll(parent)
			return fmt.Errorf("register host utility tmp dir: %w", err)
		}
	}
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		if tempLease != nil {
			_ = tempLease.Remove(context.Background())
		} else if err := os.RemoveAll(parent); err != nil {
			m.log.Warn("failed to remove unused host utility parent tmp dir",
				zap.String("path", parent), zap.Error(err))
		}
		return nil
	}
	m.parentTmpDir = parent
	m.tempLease = tempLease
	m.mu.Unlock()
	m.log.Info("host utility parent tmp dir created", zap.String("path", parent))

	if m.executionPolicy.Check("local") != nil {
		return nil
	}
	targets := m.eligibleAgents()
	if len(targets) == 0 {
		m.log.Info("no ACP-capable inference agents enabled; host utility idle")
		return nil
	}

	g, gctx := errgroup.WithContext(startCtx)
	g.SetLimit(maxConcurrentBootstraps)
	for _, ag := range targets {
		ag := ag
		g.Go(func() error {
			m.bootstrapAgent(gctx, ag)
			return nil // Never fail the group; per-agent failures land in cache.
		})
	}
	_ = g.Wait()
	return nil
}

// Stop deletes all warm instances and removes the process-scoped tmp parent.
// Only dirs owned by this process are removed; other kandev processes' dirs
// are untouched.
func (m *Manager) Stop(ctx context.Context) {
	if m.modelCache != nil {
		m.modelCache.clear()
	}
	if m.profileCache != nil {
		m.profileCache.clear()
	}
	m.mu.Lock()
	m.stopped = true
	startCancel := m.startCancel
	m.startCancel = nil
	runtimeCancel := m.runtimeCancel
	m.runtimeCancel = nil
	m.runtimeCtx = nil
	codexLogin := m.codexLogin
	instances := make([]*instance, 0, len(m.instances))
	for _, inst := range m.instances {
		instances = append(instances, inst)
	}
	m.instances = make(map[string]*instance)
	parentTmpDir := m.parentTmpDir
	m.parentTmpDir = ""
	tempLease := m.tempLease
	m.tempLease = nil
	m.mu.Unlock()

	if startCancel != nil {
		startCancel()
	}
	if runtimeCancel != nil {
		runtimeCancel()
	}
	m.cancelProfileDiscoveryFlights("")
	m.runtimeRebindWG.Wait()
	if codexLogin != nil {
		codexLogin.cancel()
		<-codexLogin.done
	}

	m.loginMu.Lock()
	login := m.loginAttempt
	m.loginMu.Unlock()
	if login != nil {
		login.finish("cancelled", "cancelled", "Antigravity sign-in was cancelled")
		login.cancel()
		select {
		case <-login.done:
		case <-ctx.Done():
		}
	}

	for _, inst := range instances {
		deleteCtx, cancel := hostUtilityDeleteContext(ctx)
		m.deleteInstance(deleteCtx, inst)
		cancel()
	}

	if tempLease != nil {
		if err := tempLease.Remove(ctx); err != nil {
			m.log.Warn("failed to remove host utility parent tmp dir", zap.String("path", parentTmpDir), zap.Error(err))
		}
	} else if parentTmpDir != "" {
		if err := os.RemoveAll(parentTmpDir); err != nil {
			m.log.Warn("failed to remove host utility parent tmp dir",
				zap.String("path", parentTmpDir), zap.Error(err))
		}
	}
}

const hostUtilityDeleteTimeout = 2 * time.Second

func hostUtilityDeleteContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), hostUtilityDeleteTimeout)
}

func (m *Manager) deleteInstance(ctx context.Context, inst *instance) {
	if inst == nil {
		return
	}
	if m.runtimeOwner != nil {
		m.deleteRuntimeInstance(ctx, inst)
	} else if m.controlClient != nil {
		if err := m.controlClient.DeleteInstance(ctx, inst.instanceID); err != nil {
			m.log.Warn("failed to delete host utility instance",
				zap.String("agent_type", inst.agentType),
				zap.String("instance_id", inst.instanceID),
				zap.Error(err))
		}
	}
	if inst.client != nil {
		inst.client.Close()
	}
	if inst.workDir == "" {
		return
	}
	if err := os.RemoveAll(inst.workDir); err != nil {
		m.log.Warn("failed to remove host utility work dir",
			zap.String("agent_type", inst.agentType),
			zap.String("path", inst.workDir),
			zap.Error(err))
	}
}

func (m *Manager) deleteRuntimeInstance(ctx context.Context, inst *instance) {
	lease, err := m.runtimeOwner.Acquire(ctx)
	if err != nil {
		return
	}
	defer lease.Close()
	if lease.Epoch() != inst.runtimeEpoch {
		return
	}
	control := lease.NewControlClient(m.log)
	if control == nil {
		return
	}
	if err := control.DeleteInstance(lease.Context(), inst.instanceID); err != nil {
		m.log.Warn("failed to delete host utility instance",
			zap.String("agent_type", inst.agentType),
			zap.String("instance_id", inst.instanceID),
			zap.Error(err))
	}
}

func (m *Manager) reconcileRuntimeEpoch(ctx context.Context) error {
	if m.runtimeOwner == nil {
		return nil
	}
	lease, err := m.runtimeOwner.Acquire(ctx)
	if err != nil {
		return err
	}
	epoch := lease.Epoch()
	lease.Close()

	m.mu.Lock()
	if m.runtimeEpoch == epoch {
		m.mu.Unlock()
		return nil
	}
	shouldRebootstrap := m.runtimeEpoch != 0
	oldInstances := make([]*instance, 0, len(m.instances))
	for _, inst := range m.instances {
		oldInstances = append(oldInstances, inst)
	}
	m.instances = make(map[string]*instance)
	m.runtimeEpoch = epoch
	m.mu.Unlock()

	m.cache.clear()
	m.modelCache.clear()
	for _, inst := range oldInstances {
		m.deleteInstance(ctx, inst)
	}
	if shouldRebootstrap {
		m.scheduleRuntimeEpochRebootstrap(epoch)
	}
	return nil
}

func (m *Manager) scheduleRuntimeEpochRebootstrap(epoch uint64) {
	targets := m.eligibleAgents()
	if len(targets) == 0 {
		return
	}

	m.mu.Lock()
	if m.stopped || m.runtimeCtx == nil || m.runtimeEpoch != epoch || m.runtimeRebindEpoch == epoch {
		m.mu.Unlock()
		return
	}
	ctx := m.runtimeCtx
	m.runtimeRebindEpoch = epoch
	m.runtimeRebindWG.Add(1)
	for _, ia := range targets {
		m.cache.set(AgentCapabilities{
			AgentType:     ia.(agents.Agent).ID(),
			Status:        StatusProbing,
			LastCheckedAt: time.Now(),
		})
	}
	m.mu.Unlock()

	go func() {
		defer m.runtimeRebindWG.Done()
		g, gctx := errgroup.WithContext(ctx)
		g.SetLimit(maxConcurrentBootstraps)
		for _, ia := range targets {
			ia := ia
			g.Go(func() error {
				m.rebootstrapAgent(gctx, ia, epoch)
				return nil
			})
		}
		_ = g.Wait()
	}()
}

func (m *Manager) rebootstrapAgent(ctx context.Context, ia agents.InferenceAgent, epoch uint64) {
	ag, ok := ia.(agents.Agent)
	if !ok {
		return
	}
	generation, current := m.beginCapabilityGenerationForEpoch(ag.ID(), epoch, false)
	if !current {
		return
	}
	inst, resolvedAgent, err := m.getInstance(ctx, ag.ID())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		status := StatusFailed
		if errors.Is(err, errAgentNotInstalled) {
			status = StatusNotInstalled
		}
		caps := probeFailureCapabilities(ag.ID(), status, err.Error(), 0, time.Now())
		m.stampConfiguredRuntime(ctx, &caps, ia)
		caps.HostSetup = m.hostSetupReadiness(ctx, ia, caps, nil, time.Now())
		m.publishCapabilitiesForEpoch(epoch, nil, caps, generation)
		return
	}
	caps := m.probe(ctx, inst, resolvedAgent, false)
	m.publishCapabilitiesForEpoch(epoch, inst, caps, generation)
}

func (m *Manager) beginCapabilityGeneration(agentType string, publishProbing bool) uint64 {
	m.mu.Lock()
	generation := m.nextCapabilityGenerationLocked(agentType)
	if publishProbing {
		m.cache.set(AgentCapabilities{
			AgentType:     agentType,
			Status:        StatusProbing,
			LastCheckedAt: time.Now(),
		})
	}
	m.mu.Unlock()
	return generation
}

// beginCapabilityGenerationForEpoch allocates a generation only while the
// manager is running in the requested runtime epoch.
func (m *Manager) beginCapabilityGenerationForEpoch(
	agentType string,
	epoch uint64,
	publishProbing bool,
) (uint64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || m.runtimeEpoch != epoch {
		return 0, false
	}
	generation := m.nextCapabilityGenerationLocked(agentType)
	if publishProbing {
		m.cache.set(AgentCapabilities{
			AgentType:     agentType,
			Status:        StatusProbing,
			LastCheckedAt: time.Now(),
		})
	}
	return generation, true
}

func (m *Manager) nextCapabilityGenerationLocked(agentType string) uint64 {
	if m.capabilityGenerations == nil {
		m.capabilityGenerations = make(map[string]uint64)
	}
	m.capabilityGenerations[agentType]++
	return m.capabilityGenerations[agentType]
}

func (m *Manager) currentCapabilityGeneration(agentType string) uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.capabilityGenerations[agentType]
}

// publishCapabilitiesIfCurrent publishes a probe result only when no newer
// refresh began after the probe captured its generation.
func (m *Manager) publishCapabilitiesIfCurrent(
	agentType string,
	epoch, generation uint64,
	caps AgentCapabilities,
) bool {
	m.mu.Lock()
	current := !m.stopped && m.runtimeEpoch == epoch
	current = current && m.capabilityGenerations[agentType] == generation
	if current {
		m.nextCapabilityGenerationLocked(agentType)
		m.cache.set(caps)
	}
	m.mu.Unlock()
	if !current {
		return false
	}
	m.invalidateModelConfigCache(agentType)
	m.invalidateProfileCapabilities(agentType)
	return true
}

func (m *Manager) publishCapabilitiesForEpoch(
	epoch uint64,
	inst *instance,
	caps AgentCapabilities,
	generation uint64,
) bool {
	m.mu.Lock()
	current := !m.stopped && m.runtimeEpoch == epoch
	current = current && m.capabilityGenerations[caps.AgentType] == generation
	if inst != nil {
		current = current && m.instances[inst.agentType] == inst && inst.runtimeEpoch == epoch
	}
	if current {
		m.cache.set(caps)
	}
	m.mu.Unlock()
	return current
}

func (m *Manager) currentRuntimeEpoch() uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.runtimeEpoch
}

// eligibleAgents returns enabled agents that implement supported inference
// transports.
func (m *Manager) eligibleAgents() []agents.InferenceAgent {
	all := m.registry.ListInferenceAgents()
	out := make([]agents.InferenceAgent, 0, len(all))
	for _, ia := range all {
		ag, ok := ia.(agents.Agent)
		if !ok || !ag.Enabled() {
			continue
		}
		rt := ag.Runtime()
		if rt == nil || (rt.Protocol != agent.ProtocolACP && rt.Protocol != agent.ProtocolCodexAppServer) {
			continue
		}
		out = append(out, ia)
	}
	return out
}

// bootstrapAgent creates a warm instance for one agent type and runs the
// initial probe. Failures are recorded in the cache with the appropriate
// status so the UI can surface them.
func (m *Manager) bootstrapAgent(ctx context.Context, ia agents.InferenceAgent) {
	ctx, release, err := m.executionPolicy.AdmitLocalJob(ctx)
	if err != nil {
		return
	}
	defer release()
	ag := ia.(agents.Agent)
	agentType := ag.ID()
	log := m.log.WithFields(zap.String("agent_type", agentType))
	epoch := m.currentRuntimeEpoch()
	generation := m.beginCapabilityGeneration(agentType, true)
	publish := func(inst *instance, caps AgentCapabilities) {
		m.publishCapabilitiesForEpoch(epoch, inst, caps, generation)
	}
	publishFailure := func(caps AgentCapabilities) {
		m.stampConfiguredRuntime(ctx, &caps, ia)
		caps.HostSetup = m.hostSetupReadiness(ctx, ia, caps, nil, time.Now())
		publish(nil, caps)
	}

	// Publish "probing" synchronously so the UI can distinguish "not started"
	// (cache miss) from "in flight".
	publish(nil, AgentCapabilities{
		AgentType:     agentType,
		Status:        StatusProbing,
		LastCheckedAt: time.Now(),
	})

	cfg := inferenceConfigForHostUtility(ia)
	if cfg == nil || !cfg.Supported {
		publishFailure(AgentCapabilities{
			AgentType:     agentType,
			Status:        StatusNotConfigured,
			Error:         "inference config not available",
			LastCheckedAt: time.Now(),
		})
		return
	}

	// Pre-check installation so we can skip expensive probes.
	if disc, err := ag.IsInstalled(ctx); err != nil || disc == nil || !disc.Available {
		msg := "agent not installed"
		if err != nil {
			msg = err.Error()
		}
		log.Info("skipping host utility bootstrap: agent not installed")
		publishFailure(AgentCapabilities{
			AgentType:     agentType,
			Status:        StatusNotInstalled,
			Error:         msg,
			LastCheckedAt: time.Now(),
		})
		return
	}

	inst, err := m.createInstance(ctx, agentType)
	if err != nil {
		log.Warn("failed to create host utility instance", zap.Error(err))
		publishFailure(AgentCapabilities{
			AgentType:     agentType,
			Status:        StatusFailed,
			Error:         err.Error(),
			LastCheckedAt: time.Now(),
		})
		return
	}

	if ctx.Err() != nil {
		deleteCtx, cancel := hostUtilityDeleteContext(ctx)
		m.deleteInstance(deleteCtx, inst)
		cancel()
		return
	}

	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		deleteCtx, cancel := hostUtilityDeleteContext(ctx)
		m.deleteInstance(deleteCtx, inst)
		cancel()
		return
	}
	m.instances[agentType] = inst
	m.mu.Unlock()

	caps := m.probe(ctx, inst, ia, false)
	publish(inst, caps)
	log.Info("host utility bootstrap completed",
		zap.String("status", string(caps.Status)),
		zap.Int("models", len(caps.Models)),
		zap.Int("modes", len(caps.Modes)))
}

// safeAgentTypeName validates that the string is safe for use as a single
// filesystem path segment: only letters, digits, dash, and underscore. The
// ACP agent IDs registered in the agent registry always satisfy this (they
// are hardcoded Go identifiers), but we enforce it explicitly so CodeQL's
// taint analysis can see that the value cannot escape the parent tmp dir.
var safeAgentTypeName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// createInstance asks the control client to create a new workspace-only
// agentctl instance in a tmp subdirectory dedicated to this agent type.
func (m *Manager) createInstance(ctx context.Context, agentType string) (*instance, error) {
	ctx, release, err := m.executionPolicy.AdmitLocalJob(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	m.mu.RLock()
	parentTmpDir := m.parentTmpDir
	m.mu.RUnlock()
	if parentTmpDir == "" {
		return nil, errors.New("host utility manager not started")
	}
	workDir := filepath.Join(parentTmpDir, agentType)
	req := &agentctlclient.CreateInstanceRequest{
		WorkspacePath: workDir,
		AgentType:     agentType,
		// No AgentCommand / Protocol / AutoStart: the instance is workspace-only
		// and never runs a persistent agent subprocess. Probe/Prompt calls
		// spawn their own ephemeral ACP subprocesses via InferencePrompt/Probe.
	}
	return m.createInstanceWithRequest(ctx, agentType, workDir, req)
}

func (m *Manager) createInstanceWithRequest(
	ctx context.Context,
	agentType, workDir string,
	req *agentctlclient.CreateInstanceRequest,
) (*instance, error) {
	if !safeAgentTypeName.MatchString(agentType) {
		return nil, fmt.Errorf("invalid agent type %q: must match %s", agentType, safeAgentTypeName.String())
	}
	m.mu.RLock()
	parentTmpDir := m.parentTmpDir
	stopped := m.stopped
	m.mu.RUnlock()
	if stopped {
		return nil, errManagerStopped
	}
	if parentTmpDir == "" {
		return nil, errors.New("host utility manager not started")
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", workDir, err)
	}
	if req == nil {
		req = &agentctlclient.CreateInstanceRequest{}
	}
	req.WorkspacePath = workDir
	req.AgentType = agentType
	control, controlCtx, lease, release, err := m.hostControl(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	resp, err := control.CreateInstance(controlCtx, req)
	if err != nil {
		return nil, fmt.Errorf("create instance: %w", err)
	}
	if lease != nil {
		if err := lease.CheckBound(); err != nil {
			return nil, fmt.Errorf("host utility instance creation outcome is uncertain after runtime retirement: %w", err)
		}
	}
	client := m.newInstanceClient(lease, resp)
	if err := m.waitForInstanceHealth(ctx, agentType, workDir, resp.ID, client); err != nil {
		return nil, err
	}
	if lease != nil && lease.CheckBound() != nil {
		client.Close()
		return nil, agentctlclient.ErrRuntimeLeaseRetired
	}
	return &instance{
		agentType:  agentType,
		instanceID: resp.ID,
		runtimeEpoch: func() uint64 {
			if lease == nil {
				return 0
			}
			return lease.Epoch()
		}(),
		workDir: workDir,
		client:  client,
	}, nil
}

func (m *Manager) hostControl(
	ctx context.Context,
) (*agentctlclient.ControlClient, context.Context, *agentctlclient.RuntimeLease, func(), error) {
	if m.runtimeOwner != nil {
		lease, err := m.runtimeOwner.Acquire(ctx)
		if err != nil {
			return nil, ctx, nil, func() {}, err
		}
		control := lease.NewControlClient(m.log)
		if control == nil {
			lease.Close()
			return nil, ctx, nil, func() {}, agentctlclient.ErrRuntimeLeaseRetired
		}
		return control, lease.Context(), lease, lease.Close, nil
	}
	if m.controlClient == nil {
		return nil, ctx, nil, func() {}, errors.New("host utility control client unavailable")
	}
	return m.controlClient, ctx, nil, func() {}, nil
}

func (m *Manager) newInstanceClient(
	lease *agentctlclient.RuntimeLease,
	resp *agentctlclient.CreateInstanceResponse,
) *agentctlclient.Client {
	if lease != nil {
		return lease.NewBoundInstanceClient(resp.Port, m.log, agentctlclient.WithExecutionID(resp.ID))
	}
	return agentctlclient.NewClient(m.controlHost, resp.Port, m.log,
		agentctlclient.WithExecutionID(resp.ID),
		agentctlclient.WithAuthToken(m.authToken))
}

func (m *Manager) waitForInstanceHealth(
	ctx context.Context,
	agentType, workDir, instanceID string,
	client *agentctlclient.Client,
) error {
	healthCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := waitForClientHealthy(healthCtx, client); err != nil {
		deleteCtx, deleteCancel := hostUtilityDeleteContext(ctx)
		m.deleteInstance(deleteCtx, &instance{
			agentType:  agentType,
			instanceID: instanceID,
			workDir:    workDir,
			client:     client,
		})
		deleteCancel()
		return fmt.Errorf("instance %s not healthy: %w", instanceID, err)
	}
	return nil
}

func waitForClientHealthy(ctx context.Context, c *agentctlclient.Client) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		if err := c.Health(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// errAgentNotInstalled is returned from getInstance when the agent CLI is not
// installed on the host. The Refresh path uses it to classify Status
// accurately instead of lumping every error into StatusFailed.
var errAgentNotInstalled = errors.New("agent not installed")
var errManagerStopped = errors.New("host utility manager stopped")

// getInstance returns the warm instance for the agent type, lazily recreating
// it if missing (e.g. after a previous failure or crash).
func (m *Manager) getInstance(ctx context.Context, agentType string) (*instance, agents.InferenceAgent, error) {
	if err := m.executionPolicy.Check("local"); err != nil {
		return nil, nil, err
	}
	if err := m.reconcileRuntimeEpoch(ctx); err != nil {
		return nil, nil, err
	}
	ia, ok := m.registry.GetInferenceAgent(agentType)
	if !ok {
		return nil, nil, fmt.Errorf("agent %q not found or not inference-capable", agentType)
	}
	ag, ok := ia.(agents.Agent)
	if !ok || !ag.Enabled() {
		return nil, nil, fmt.Errorf("agent %q is not a full agent type", agentType)
	}
	if rt := ag.Runtime(); rt == nil || (rt.Protocol != agent.ProtocolACP && rt.Protocol != agent.ProtocolCodexAppServer) {
		return nil, nil, fmt.Errorf("agent %q is not ACP-capable", agentType)
	}

	m.mu.RLock()
	if m.stopped {
		m.mu.RUnlock()
		return nil, nil, errManagerStopped
	}
	inst := m.instances[agentType]
	parentTmpDir := m.parentTmpDir
	m.mu.RUnlock()
	if inst != nil {
		if err := m.staleInstanceCause(ctx, inst); err == nil {
			return inst, ia, nil
		} else if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
	}

	if parentTmpDir == "" {
		return nil, nil, errors.New("host utility manager not started")
	}

	// Serialize instance creation per agent type via singleflight so two
	// concurrent callers don't both spawn a process and then race to cache
	// the result.
	v, err, _ := m.createGroup.Do(agentType, func() (interface{}, error) {
		// Double-check inside the singleflight window.
		m.mu.RLock()
		existing := m.instances[agentType]
		m.mu.RUnlock()
		if existing != nil {
			if err := m.staleInstanceCause(ctx, existing); err == nil {
				return existing, nil
			} else if ctx.Err() != nil {
				return nil, ctx.Err()
			} else {
				m.dropStaleInstance(ctx, agentType, existing, err)
			}
		}
		// Pre-check installation so Refresh surfaces `not_installed`
		// instead of collapsing it into `failed` via createInstance errors.
		if disc, derr := ag.IsInstalled(ctx); derr != nil || disc == nil || !disc.Available {
			return nil, errAgentNotInstalled
		}
		created, cerr := m.createInstance(ctx, agentType)
		if cerr != nil {
			return nil, cerr
		}
		m.mu.Lock()
		if m.stopped {
			m.mu.Unlock()
			deleteCtx, cancel := hostUtilityDeleteContext(ctx)
			m.deleteInstance(deleteCtx, created)
			cancel()
			return nil, errManagerStopped
		}
		m.instances[agentType] = created
		m.mu.Unlock()
		return created, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return v.(*instance), ia, nil
}

const instanceHealthCheckTimeout = 500 * time.Millisecond

func (m *Manager) staleInstanceCause(ctx context.Context, inst *instance) error {
	if inst == nil || inst.client == nil {
		return errors.New("host utility instance client missing")
	}
	healthCtx, cancel := context.WithTimeout(ctx, instanceHealthCheckTimeout)
	defer cancel()
	err := inst.client.Health(healthCtx)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (m *Manager) dropStaleInstance(ctx context.Context, agentType string, inst *instance, cause error) {
	m.log.Warn("host utility instance unhealthy; recreating",
		zap.String("agent_type", agentType),
		zap.String("instance_id", inst.instanceID),
		zap.Error(cause))
	deleteCtx, cancel := hostUtilityDeleteContext(ctx)
	m.deleteInstance(deleteCtx, inst)
	cancel()

	m.mu.Lock()
	if current := m.instances[agentType]; current == inst {
		delete(m.instances, agentType)
	}
	m.mu.Unlock()
}

// ProbeTimeout caps each ACP probe so an agent that hangs (e.g. one that
// blocks waiting for interactive auth) doesn't keep its UI badge stuck on
// "Probing". 60s is generous enough for cold npm fetches and ACP handshake,
// short enough that the user sees a definitive Error/AuthRequired status
// quickly. Without this bound the only ceiling is the 5-minute HTTP client
// timeout on the agentctl call. Synchronous probe responses size their write
// deadline from it.
const ProbeTimeout = 60 * time.Second

// maxConcurrentBootstraps caps how many agents are warmed and probed at once at
// boot. Unbounded, every ACP-capable agent starts together, and each spawns its
// runtime through `npx -y <package>`, which installs the package when missing.
// On a cold npm cache they starve each other: measured on Windows with five
// installed agents, every probe hit the 60s probeTimeout and none succeeded,
// while the same five capped at two produced two usable results.
//
// With a warm cache the cap makes no measurable difference, so this is not a
// speed-up — it stops a cold sweep from failing wholesale and leaving the
// capability cache empty for every agent.
const maxConcurrentBootstraps = 2

// probe runs an ACP probe against the given instance and translates the result
// into an AgentCapabilities record suitable for the cache.
func (m *Manager) probe(ctx context.Context, inst *instance, ia agents.InferenceAgent, refresh bool) AgentCapabilities {
	return m.probeWithOverrides(ctx, inst, ia, refresh, agents.Command{}, "", nil, nil, true)
}

func (m *Manager) probeWithCommand(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	refresh bool,
	command agents.Command,
) AgentCapabilities {
	return m.probeWithOverrides(ctx, inst, ia, refresh, command, "", nil, nil, false)
}

func (m *Manager) probeWithOverrides(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	refresh bool,
	command agents.Command,
	workDir string,
	env map[string]string,
	stripEnv []string,
	checkHostSetup bool,
) AgentCapabilities {
	started := time.Now()
	ctx, release, err := m.executionPolicy.AdmitLocalJob(ctx)
	if err != nil {
		return probeFailureCapabilities(inst.agentType, StatusFailed, err.Error(), 0, time.Now())
	}
	defer release()
	probeCtx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	req := buildProbeRequest(inst, ia, refresh, command)
	if workDir != "" {
		req.InferenceConfig.WorkDir = workDir
	}
	if len(env) > 0 {
		if req.InferenceConfig.Env == nil {
			req.InferenceConfig.Env = make(map[string]string)
		}
		for key, value := range env {
			req.InferenceConfig.Env[key] = value
		}
	}
	if len(stripEnv) > 0 {
		req.InferenceConfig.StripEnv = append(req.InferenceConfig.StripEnv, stripEnv...)
	}
	resp, resolvedCommand, err := m.probeManagedRuntime(probeCtx, inst, ia, command, req)
	if err != nil {
		caps := probeFailureCapabilities(inst.agentType, StatusFailed, err.Error(), 0, time.Now())
		stampConfiguredRuntimeVersion(&caps, ia, resolvedCommand)
		if checkHostSetup {
			caps.HostSetup = m.hostSetupForCommand(probeCtx, ia, caps, nil, started, resolvedCommand)
		}
		return caps
	}
	caps := capabilitiesFromProbe(inst.agentType, resp, time.Now())
	stampConfiguredRuntimeVersion(&caps, ia, resolvedCommand)
	if checkHostSetup {
		caps.HostSetup = m.hostSetupForCommand(probeCtx, ia, caps, resp.SetupAuth, started, resolvedCommand)
	}
	return caps
}

// managedRuntimeProbeInstallContext fingerprints the complete authorized
// utility child environment. It carries no physical path or raw value.
func managedRuntimeProbeInstallContext(
	cfg *agentctlutil.InferenceConfigDTO,
	ownerScope string,
) *agentctltypes.ManagedRuntimeInstallContext {
	if cfg == nil || ownerScope == "" {
		return nil
	}
	values := make(map[string]string, len(cfg.Env))
	for key, value := range cfg.Env {
		values[key] = value
	}
	for _, key := range cfg.StripEnv {
		values["strip:"+key] = ""
	}
	digest := managedruntime.InstallerEnvironmentDigest(values)
	if digest == "" {
		return nil
	}
	return &agentctltypes.ManagedRuntimeInstallContext{
		InstallerEnvDigest: digest,
		OwnerScope:         ownerScope,
	}
}

// managedRuntimeProbeOwnerScope binds discovery to the authenticated actor.
// Profile callers pass the settings layer's authorization scope; other probes
// use the shared owner policy, retaining the explicit system scope for internal
// discovery when no real actor or disabled-mode fallback applies.
func (m *Manager) managedRuntimeProbeOwnerScope(ctx context.Context, profileScope string) string {
	if profileScope != "" {
		return managedruntime.RepairOwnerScopeProfile(profileScope)
	}
	input := managedruntime.RepairOwnerInput{}
	if identity, ok := authn.IdentityFromContext(ctx); ok {
		input.ActorUserID = identity.UserID
		input.ActorSynthetic = identity.Synthetic
	}
	if m.managedRuntimeSingleUserOwner != nil {
		input.SingleUserFallbackUserID, input.SingleUserFallbackAllowed = m.managedRuntimeSingleUserOwner()
	}
	owner := managedruntime.ResolveRepairOwner(input)
	if owner == "" {
		owner = managedRuntimeSystemOwnerUserID
	}
	return managedruntime.RepairOwnerScopeAgentWide(owner)
}

// SetManagedRuntimeSingleUserOwner wires the live authentication mode and the
// established single-user identity. The callback must return allowed=false for
// setup, enabled, unknown, or unavailable authentication.
func (m *Manager) SetManagedRuntimeSingleUserOwner(owner func() (string, bool)) {
	m.managedRuntimeSingleUserOwner = owner
}

func (m *Manager) probeManagedRuntime(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	override agents.Command,
	req *agentctlutil.ProbeRequest,
) (*agentctlutil.ProbeResponse, agents.Command, error) {
	command, localEnv, release, err := m.acquireInferenceCommand(ctx, inst, ia, override)
	if err != nil {
		return nil, command, err
	}
	req = cloneProbeRequestWithCommand(req, ia, command)
	req.InferenceConfig.Env = mergeInferenceEnv(req.InferenceConfig.Env, localEnv)
	req.InstallContext = managedRuntimeProbeInstallContext(
		req.InferenceConfig,
		m.managedRuntimeProbeOwnerScope(ctx, ""),
	)
	resp, err := inst.client.Probe(ctx, req)
	release()
	if err != nil || !managedRuntimeProbeFailureRecoverable(resp) {
		return resp, command, err
	}
	return m.retryManagedRuntimeProbe(ctx, inst, ia, override, command, req, resp, nil, false), command, nil
}

func mergeInferenceEnv(env, extra map[string]string) map[string]string {
	if len(extra) == 0 {
		return env
	}
	merged := make(map[string]string, len(env)+len(extra))
	for key, value := range env {
		merged[key] = value
	}
	for key, value := range extra {
		merged[key] = value
	}
	return merged
}

func (m *Manager) recoverManagedRuntimeProbe(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	failedCommand agents.Command,
	failedRequest *agentctlutil.ProbeRequest,
	initial *agentctlutil.ProbeResponse,
) *agentctlutil.ProbeResponse {
	if ctx.Err() != nil {
		return initial
	}
	if !managedRuntimeProbeFailureRecoverable(initial) {
		return initial
	}
	managed, ok := ia.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return initial
	}
	spec := managed.ManagedNPMRuntime()
	if openCode, ok := ia.(*agents.OpenCodeACP); ok {
		if reader, hasSelection := m.managedRuntimeSelections.(managedruntime.OpenCodeSelectionReader); hasSelection {
			selected, err := openCode.ResolveSelectedRuntimeWithReader(ctx, reader)
			if err != nil {
				m.log.Warn("could not resolve selected OpenCode runtime for probe recovery", zap.Error(err))
				return initial
			}
			spec = selected.Spec
		}
	}
	retryCommand, packageSpec, ok := managedRuntimeProbeRetry(failedCommand, spec)
	if !ok {
		return initial
	}
	var preparation *agentctltypes.ManagedRuntimePreparationDirective
	if initial.FailureCode == agentctlutil.ProbeFailureManagedRuntimeCacheIncomplete {
		config := failedRequest.InferenceConfig
		if config == nil || config.OperatorDefined || len(config.CommandPrefix) != 0 ||
			!config.LaunchWrapper.IsZero() ||
			initial.CacheEvidence == nil ||
			initial.CacheEvidence.Condition != agentctltypes.ManagedRuntimeCacheRootManifestMissing ||
			initial.CacheEvidence.PackageSpec != packageSpec || packageSpec == "" ||
			initial.CacheEvidence.ProbeAttemptID == "" {
			return initial
		}
		preparation = &agentctltypes.ManagedRuntimePreparationDirective{
			Condition:      initial.CacheEvidence.Condition,
			PackageSpec:    packageSpec,
			ProbeAttemptID: initial.CacheEvidence.ProbeAttemptID,
		}
	}
	recoveryCommand := retryCommand
	if preparation != nil {
		recoveryCommand = failedCommand
	}
	m.log.Info("recovering managed runtime host capability probe",
		zap.String("agent_type", inst.agentType),
		zap.String("recovery_scope", "host_capability_probe"),
		zap.Int("attempt", 1))
	retryRequest := cloneProbeRequestWithCommand(failedRequest, ia, recoveryCommand)
	retryRequest.Preparation = preparation
	response, err := inst.client.Probe(ctx, retryRequest)
	if err != nil {
		m.log.Warn("managed runtime host capability probe retry failed",
			zap.String("agent_type", inst.agentType),
			zap.String("recovery_scope", "host_capability_probe"),
			zap.String("outcome", "failed"),
			zap.Error(err))
		return &agentctlutil.ProbeResponse{Success: false, Error: err.Error()}
	}
	m.log.Info("managed runtime host capability probe retry completed",
		zap.String("agent_type", inst.agentType),
		zap.String("recovery_scope", "host_capability_probe"),
		zap.String("outcome", string(capabilityStatus(response))))
	return response
}

func managedRuntimeProbeFailureRecoverable(response *agentctlutil.ProbeResponse) bool {
	return response != nil && !response.Success &&
		(response.FailureCode == agentctlutil.ProbeFailureManagedRuntimeNPMResolution ||
			response.FailureCode == agentctlutil.ProbeFailureManagedRuntimeCacheIncomplete)
}

func (m *Manager) retryManagedRuntimeProbe(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	override agents.Command,
	failedCommand agents.Command,
	failedRequest *agentctlutil.ProbeRequest,
	initial *agentctlutil.ProbeResponse,
	contextCurrent func() bool,
	requireSameCommand bool,
) *agentctlutil.ProbeResponse {
	if ctx.Err() != nil || !managedRuntimeProbeFailureRecoverable(initial) {
		return initial
	}
	release, err := inst.acquireOperation(ctx, true)
	if err != nil {
		return initial
	}
	defer release()
	if ctx.Err() != nil || (contextCurrent != nil && !contextCurrent()) {
		return initial
	}
	command, localEnv, err := m.resolveInferenceCommand(ctx, inst.agentType, ia, override)
	if err != nil {
		m.log.Warn("could not resolve selected runtime for probe recovery", zap.Error(err))
		return initial
	}
	if requireSameCommand && !slices.Equal(command.Args(), failedCommand.Args()) {
		return initial
	}
	if ctx.Err() != nil || (contextCurrent != nil && !contextCurrent()) {
		return initial
	}
	retryRequest := cloneProbeRequestWithCommand(failedRequest, ia, command)
	retryRequest.InferenceConfig.Env = mergeInferenceEnv(retryRequest.InferenceConfig.Env, localEnv)
	return m.recoverManagedRuntimeProbe(ctx, inst, ia, command, retryRequest, initial)
}

func cloneProbeRequestWithCommand(
	request *agentctlutil.ProbeRequest,
	ia agents.InferenceAgent,
	command agents.Command,
) *agentctlutil.ProbeRequest {
	retry := *request
	config := *request.InferenceConfig
	config.Command = command.Args()
	config.AuthPolicy = hostUtilityAuthPolicy(ia, command)
	retry.InferenceConfig = &config
	return &retry
}

func capabilityStatus(response *agentctlutil.ProbeResponse) Status {
	if response != nil && response.Success {
		return StatusOK
	}
	if response != nil && response.FailureCode == agentctlutil.ProbeFailureUnsupportedContext {
		return StatusUnsupported
	}
	return StatusFailed
}

func managedRuntimeProbeRetry(
	command agents.Command,
	spec agents.ManagedNPMRuntimeSpec,
) (agents.Command, string, bool) {
	args := command.Args()
	invocation, ok := spec.MatchRuntimeCommand(args)
	if !ok || len(args) <= invocation.PreferenceIndex || args[invocation.PreferenceIndex] != "--prefer-offline" {
		return agents.Command{}, "", false
	}
	recovered := invocation.WithNpmPreference(true)
	return agents.NewCommand(recovered...), invocation.PackageSpec, true
}

func capabilitiesFromProbe(agentType string, resp *agentctlutil.ProbeResponse, now time.Time) AgentCapabilities {
	if !resp.Success {
		status := StatusFailed
		if resp.FailureCode == agentctlutil.ProbeFailureUnsupportedContext {
			status = StatusUnsupported
		} else if resp.FailureCode == agentctlutil.ProbeFailureAuthenticationRequired || isAuthError(resp.Error) {
			status = StatusAuthRequired
		}
		return probeFailureCapabilities(agentType, status, resp.Error, resp.DurationMs, now)
	}
	caps := AgentCapabilities{
		AgentType:       agentType,
		AgentName:       resp.AgentName,
		AgentVersion:    resp.AgentVersion,
		RuntimeInfo:     resp.RuntimeInfo,
		Status:          StatusOK,
		ProtocolVersion: resp.ProtocolVersion,
		LoadSession:     resp.LoadSession,
		PromptCapabilities: PromptCapabilities{
			Image:           resp.PromptCapabilities.Image,
			Audio:           resp.PromptCapabilities.Audio,
			EmbeddedContext: resp.PromptCapabilities.EmbeddedContext,
		},
		CurrentModelID: resp.CurrentModelID,
		CurrentModeID:  resp.CurrentModeID,
		DurationMs:     resp.DurationMs,
		LastCheckedAt:  now,
	}
	for _, m := range resp.AuthMethods {
		caps.AuthMethods = append(caps.AuthMethods, AuthMethod{
			ID: m.ID, Name: m.Name, Description: m.Description, Meta: m.Meta,
		})
	}
	for _, m := range resp.Models {
		caps.Models = append(caps.Models, Model{
			ID: m.ID, Name: m.Name, Description: m.Description, Meta: m.Meta,
		})
	}
	for _, m := range resp.Modes {
		caps.Modes = append(caps.Modes, Mode{
			ID: m.ID, Name: m.Name, Description: m.Description, Meta: m.Meta,
		})
	}
	caps.ConfigOptions = configOptionsFromProbe(resp.ConfigOptions)
	for _, c := range resp.Commands {
		caps.Commands = append(caps.Commands, Command{Name: c.Name, Description: c.Description})
	}
	return caps
}

func stampConfiguredRuntimeVersion(caps *AgentCapabilities, ia agents.InferenceAgent, command agents.Command) {
	if caps == nil {
		return
	}
	if registered, ok := ia.(agents.Agent); ok && acpcompat.IsAntigravity(registered.ID()) {
		caps.RuntimeVariant = acpcompat.AntigravityRuntimeForCommand(command.Args())
	}
	if caps.RuntimeInfo == nil {
		return
	}
	managed, ok := ia.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return
	}
	packageName := managed.ManagedNPMRuntime().Package
	if packageName == "" {
		return
	}
	version := ""
	for _, arg := range command.Args() {
		prefix := packageName + "@"
		if !strings.HasPrefix(arg, prefix) || managedruntime.ValidateExactPackageSpec(arg) != nil {
			continue
		}
		candidate := strings.TrimPrefix(arg, prefix)
		if _, err := managedruntime.ParseStableVersion(candidate); err == nil {
			version = candidate
		}
	}
	if version == "" {
		return
	}
	for index := range caps.RuntimeInfo.Components {
		component := &caps.RuntimeInfo.Components[index]
		if component.Role == agents.RuntimeComponentBridge && component.Package == packageName {
			component.EffectiveVersion = version
			return
		}
	}
}

func (m *Manager) stampConfiguredRuntime(ctx context.Context, caps *AgentCapabilities, ia agents.InferenceAgent) {
	ag, ok := ia.(agents.Agent)
	if !ok {
		return
	}
	command, _, err := m.resolveInferenceCommand(ctx, ag.ID(), ia, agents.Command{})
	if err != nil {
		return
	}
	stampConfiguredRuntimeVersion(caps, ia, command)
}

// resolveInferenceCommand selects the trusted exact host version for ordinary
// probes and prompts. A non-empty override is reserved for candidate probes.
func (m *Manager) resolveInferenceCommand(
	ctx context.Context,
	agentType string,
	ia agents.InferenceAgent,
	override agents.Command,
) (agents.Command, map[string]string, error) {
	if !override.IsEmpty() {
		return override, nil, nil
	}
	cfg := inferenceConfigForHostUtility(ia)
	if cfg == nil || !cfg.Supported {
		return agents.Command{}, nil, errors.New("inference config not available")
	}
	command := cfg.Command
	if resolver, ok := ia.(agents.LocalRuntimeAgent); ok {
		selection, err := resolver.ResolveLocalRuntime(ctx)
		return selection.Command, selection.Env, err
	}
	ag, ok := ia.(agents.Agent)
	if !ok || m.managedRuntimeSelections == nil {
		return command, nil, nil
	}
	openCode, isOpenCode := ag.(*agents.OpenCodeACP)
	reader, hasSelectionReader := m.managedRuntimeSelections.(managedruntime.OpenCodeSelectionReader)
	if isOpenCode && hasSelectionReader {
		resolved, err := m.resolveOpenCodeInferenceCommand(ctx, openCode, reader)
		return resolved, nil, err
	}
	managed, ok := ag.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return command, nil, nil
	}
	spec := managed.ManagedNPMRuntime()
	if spec.NativeBinaryOnPath() {
		return spec.NativeCommand(), nil, nil
	}
	selection, found, err := m.managedRuntimeSelections.Get(ctx, agentType, spec.Package)
	if err != nil {
		return agents.Command{}, nil, fmt.Errorf("resolve active managed runtime version for %s: %w", agentType, err)
	}
	version := spec.DefaultVersion
	if found && selection.Package == spec.Package {
		version = selection.Version
	}
	if cfg.Protocol == agent.ProtocolCodexAppServer {
		return spec.RuntimeCommand(version), nil, nil
	}
	return spec.ACPCommand(version), nil, nil
}

func (m *Manager) resolveOpenCodeInferenceCommand(
	ctx context.Context,
	openCode *agents.OpenCodeACP,
	reader managedruntime.OpenCodeSelectionReader,
) (agents.Command, error) {
	selection, err := openCode.ResolveSelectedRuntimeWithReader(ctx, reader)
	if err != nil {
		return agents.Command{}, fmt.Errorf("resolve OpenCode runtime selection: %w", err)
	}
	if selection.Source != managedruntime.OpenCodeSourceNative || !selection.Spec.NativeBinaryOnPath() {
		return selection.Spec.ACPCommand(selection.Version), nil
	}
	return nativeOpenCodeInferenceCommand(ctx, selection.Spec.NativeBinary)
}

func nativeOpenCodeInferenceCommand(ctx context.Context, binary string) (agents.Command, error) {
	native, found, err := agents.DetectOpenCodeNativeRuntime(ctx)
	if err != nil {
		return agents.Command{}, err
	}
	if !found {
		return agents.Command{}, errors.New("selected native OpenCode runtime is unavailable")
	}
	args, err := agents.OpenCodeACPArgsForVersion(native.Version)
	if err != nil {
		return agents.Command{}, err
	}
	return agents.NewCommand(append([]string{binary}, args...)...), nil
}

func (m *Manager) acquireInferenceCommand(
	ctx context.Context,
	inst *instance,
	ia agents.InferenceAgent,
	override agents.Command,
) (agents.Command, map[string]string, func(), error) {
	release, err := inst.acquireOperation(ctx, false)
	if err != nil {
		return agents.Command{}, nil, nil, err
	}
	command, localEnv, err := m.resolveInferenceCommand(ctx, inst.agentType, ia, override)
	if err != nil {
		release()
		return agents.Command{}, nil, nil, err
	}
	if policy := hostUtilityAuthPolicy(ia, command); policy != nil {
		if err := inst.client.RequireCapability(ctx, acpcompat.AntigravityRuntimeCapability(policy)); err != nil {
			release()
			return agents.Command{}, nil, nil, err
		}
	}
	return command, localEnv, release, nil
}

const modelConfigResolveTimeout = 60 * time.Second

func buildProbeRequest(
	inst *instance,
	ia agents.InferenceAgent,
	refresh bool,
	command agents.Command,
) *agentctlutil.ProbeRequest {
	cfg := inferenceConfigForHostUtility(ia)
	probeCommand := cfg.Command
	if !command.IsEmpty() {
		probeCommand = command
	}
	return &agentctlutil.ProbeRequest{
		AgentID:            inst.agentType,
		Refresh:            refresh,
		RuntimeObservation: runtimeObservationDescriptor(ia, cfg, probeCommand),
		InferenceConfig: &agentctlutil.InferenceConfigDTO{
			Protocol:        cfg.Protocol,
			Command:         probeCommand.Args(),
			ModelFlag:       cfg.ModelFlag.Args(),
			WorkDir:         inst.workDir,
			Env:             agents.RuntimeEnvFor(ia),
			StripEnv:        agents.StripEnvFor(ia),
			OperatorDefined: cfg.OperatorDefined,
			AuthPolicy:      hostUtilityAuthPolicy(ia, probeCommand),
		},
	}
}

func runtimeObservationDescriptor(
	ia agents.InferenceAgent,
	cfg *agents.InferenceConfig,
	command agents.Command,
) *agents.RuntimeObservationDescriptor {
	if cfg == nil || (cfg.Protocol != "" && cfg.Protocol != agent.ProtocolACP) {
		return nil
	}
	registered, ok := ia.(agents.Agent)
	if !ok {
		return nil
	}
	bridge := runtimeObservationBridgeDescriptor(ia, registered, cfg, command)
	descriptor := &agents.RuntimeObservationDescriptor{Bridge: bridge}
	if provider, ok := ia.(agents.RuntimeObservationAgent); ok {
		component := provider.RuntimeProviderObservation()
		descriptor.Provider = &component
	}
	return descriptor
}

func runtimeObservationBridgeDescriptor(
	ia agents.InferenceAgent,
	registered agents.Agent,
	cfg *agents.InferenceConfig,
	command agents.Command,
) agents.RuntimeComponentDescriptor {
	bridge := agents.RuntimeComponentDescriptor{
		Name:   registered.DisplayName(),
		Source: agents.RuntimeComponentUnknown,
		Owner:  agents.RuntimeComponentOwnerUnknown,
	}
	if managed, ok := ia.(agents.ManagedNPMRuntimeAgent); ok {
		return managedRuntimeObservationBridge(bridge, managed, registered, command)
	}
	if cfg.OperatorDefined || !slices.Equal(command.Args(), cfg.Command.Args()) {
		return bridge
	}
	if _, ok := registered.(agents.RuntimeReleaseAgent); !ok {
		return bridge
	}
	capability := agents.RuntimeUpdateCapabilities(registered)
	if capability.Management != "manual" || capability.Owner != "external" {
		return bridge
	}
	bridge.Source = agents.RuntimeComponentExternal
	bridge.Owner = agents.RuntimeComponentOwnerExternal
	bridge.GuidanceURL = capability.Source.GuidanceURL
	return bridge
}

func managedRuntimeObservationBridge(
	bridge agents.RuntimeComponentDescriptor,
	managed agents.ManagedNPMRuntimeAgent,
	registered agents.Agent,
	command agents.Command,
) agents.RuntimeComponentDescriptor {
	spec := managed.ManagedNPMRuntime()
	if spec.NativeBinary != "" && slices.Equal(command.Args(), spec.NativeCommand().Args()) {
		bridge.Source = agents.RuntimeComponentExternal
		bridge.Owner = agents.RuntimeComponentOwnerExternal
		bridge.GuidanceURL = runtimeManualGuidanceURL(registered)
		return bridge
	}
	if managedRuntimeCommandVersion(command, spec) == "" {
		return bridge
	}
	bridge.Package = spec.Package
	bridge.Source = agents.RuntimeComponentManaged
	bridge.Owner = agents.RuntimeComponentOwnerKandev
	return bridge
}

func runtimeManualGuidanceURL(registered agents.Agent) string {
	if releaseAgent, ok := registered.(agents.RuntimeReleaseAgent); ok {
		return releaseAgent.RuntimeReleaseSource().GuidanceURL
	}
	capability := agents.RuntimeUpdateCapabilities(registered)
	if capability.Management == "manual" {
		return capability.Source.GuidanceURL
	}
	return ""
}

func managedRuntimeCommandVersion(command agents.Command, spec agents.ManagedNPMRuntimeSpec) string {
	if spec.Package == "" {
		return ""
	}
	args := command.Args()
	prefix := spec.Package + "@"
	for _, arg := range args {
		if !strings.HasPrefix(arg, prefix) || managedruntime.ValidateExactPackageSpec(arg) != nil {
			continue
		}
		version := strings.TrimPrefix(arg, prefix)
		if _, err := managedruntime.ParseStableVersion(version); err != nil {
			continue
		}
		if slices.Equal(args, spec.ACPCommand(version).Args()) {
			return version
		}
	}
	return ""
}

func hostUtilityAuthPolicy(ia agents.InferenceAgent, commands ...agents.Command) *acpcompat.AuthPolicy {
	ag, ok := ia.(agents.Agent)
	if !ok || !acpcompat.IsAntigravity(ag.ID()) {
		return nil
	}
	variant := acpcompat.AntigravityRuntimeStandalone
	if len(commands) > 0 {
		variant = acpcompat.AntigravityRuntimeForCommand(commands[0].Args())
	}
	return acpcompat.AntigravityAuthPolicyForRuntime(variant, "", false)
}

func inferenceConfigForHostUtility(ia agents.InferenceAgent) *agents.InferenceConfig {
	if hostAgent, ok := ia.(agents.HostUtilityInferenceAgent); ok {
		return hostAgent.HostUtilityInferenceConfig()
	}
	return ia.InferenceConfig()
}

func probeFailureCapabilities(
	agentType string,
	status Status,
	errorMessage string,
	durationMs int,
	checkedAt time.Time,
) AgentCapabilities {
	return AgentCapabilities{
		AgentType:     agentType,
		Status:        status,
		Error:         errorMessage,
		DurationMs:    durationMs,
		LastCheckedAt: checkedAt,
	}
}

// isAuthError is a coarse heuristic — ACP auth failures bubble up as string
// errors from the SDK without a distinct code. We match obvious markers so
// the UI can route the user to the auth flow; anything unmatched stays as
// StatusFailed.
func isAuthError(s string) bool {
	lower := strings.ToLower(s)
	for _, needle := range []string{"auth", "login", "unauthorized", "credential", "api key", "token"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}
