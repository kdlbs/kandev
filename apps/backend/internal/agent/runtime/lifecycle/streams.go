package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/common/constants"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type streamExecutionEligibility struct {
	status             v1.AgentStatus
	deliveryMode       DurableDeliveryMode
	runtimeName        agentruntime.Runtime
	passthrough        bool
	workspaceRebinding bool
	suspended          bool
}

func streamExecutionEligibilityFor(current *AgentExecution) streamExecutionEligibility {
	return streamExecutionEligibility{
		status:             current.Status,
		deliveryMode:       current.DeliveryMode,
		runtimeName:        current.RuntimeName,
		passthrough:        isPassthroughExecution(current),
		workspaceRebinding: current.workspaceRebindDisconnectGeneration.Load() != 0,
		suspended:          current.idleSuspensionInProgress.Load() || current.idleSuspensionAgentStopped.Load(),
	}
}

// StreamCallbacks defines callbacks for stream events
type StreamCallbacks struct {
	OnAgentEvent               func(execution *AgentExecution, event agentctl.AgentEvent)
	PrepareCanonicalAgentEvent func(execution *AgentExecution, event *agentctl.AgentEvent)
	// BeforeCanonicalAgentEvent can suppress transcript projection after the
	// lifecycle manager has consumed a held wakeup event.
	BeforeCanonicalAgentEvent func(execution *AgentExecution, event *agentctl.AgentEvent, startupGeneration uint64) bool
	// OnDurableTerminalUsage runs before terminal delivery is acknowledged so a
	// failed terminal's accounting event remains replayable if publication fails.
	OnDurableTerminalUsage func(execution *AgentExecution, event agentctl.AgentEvent) error
	OnStreamDisconnect     func(execution *AgentExecution, err error, promptGeneration uint64)
	OnSessionNotice        func(context.Context, *AgentExecution, models.SessionNotice)
	// Generation-aware callbacks are used for startup replacement streams. The
	// lifecycle manager owns the completion signal and callback lease for this
	// path; the legacy callbacks remain available to isolated callers and tests.
	OnAgentEventWithGeneration       func(execution *AgentExecution, event agentctl.AgentEvent, startupGeneration uint64)
	OnStreamDisconnectWithGeneration func(execution *AgentExecution, err error, promptGeneration, startupGeneration uint64)
	OnGitStatus                      func(execution *AgentExecution, update *agentctl.GitStatusUpdate)
	OnGitCommit                      func(execution *AgentExecution, commit *agentctl.GitCommitNotification)
	OnGitReset                       func(execution *AgentExecution, reset *agentctl.GitResetNotification)
	OnBranchSwitch                   func(execution *AgentExecution, branchSwitch *agentctl.GitBranchSwitchNotification)
	OnFileChange                     func(execution *AgentExecution, notification *agentctl.FileChangeNotification)
	OnWorktreeInventory              func(execution *AgentExecution, inventory *agentctl.WorktreeInventory)
	OnShellOutput                    func(execution *AgentExecution, data string)
	OnShellExit                      func(execution *AgentExecution, code int)
	OnProcessOutput                  func(execution *AgentExecution, output *agentctl.ProcessOutput)
	OnProcessStatus                  func(execution *AgentExecution, status *agentctl.ProcessStatusUpdate)
}

// StreamManager manages WebSocket streams to agent executions
type StreamManager struct {
	builtinActionResolver          BuiltinActionResolver
	logger                         *logger.Logger
	callbacks                      StreamCallbacks
	reconciliationMu               sync.Mutex
	deliveryReconciliations        map[string]*deliveryReconciliationCycle
	stoppedReconciliations         map[string]struct{}
	reconciliationContext          context.Context
	reconciliationCancel           context.CancelFunc
	reconciliationNow              func() time.Time
	reconciliationWait             func(context.Context, time.Duration) error
	deliveryHealthClock            func() time.Time
	deliveryHealthWait             func(context.Context, time.Duration) error
	deliveryHealthProbeInterval    time.Duration
	deliveryHealthProbeTimeout     time.Duration
	deliveryHealthRecoveryCooldown time.Duration
	runtimeStorageProbeInterval    time.Duration
	runtimeStorageSlots            chan struct{}
	reattachBackoff                []time.Duration
	runtimeStorageAdvisories       sync.Map
	onRuntimeStorageProbe          func(context.Context, *AgentExecution, RuntimeStorageProbeResult)
	onRuntimeStoragePressure       func(context.Context, *AgentExecution, RuntimeStoragePressure)
	onRuntimeStorageDetached       func(*AgentExecution, *deliveryStreamAttachment)
	deliveryAttachmentMu           sync.Mutex
	deliveryAttachments            sync.Map
	isExecutionCurrent             func(*AgentExecution) bool
	executionEligibilityState      func(*AgentExecution) (streamExecutionEligibility, bool)
	restoreSSHDelivery             func(context.Context, *AgentExecution) error
	onDeliveryReconciliationPhase  func(*AgentExecution, DeliveryReconciliationIdentity, DeliveryReconciliationPhase)
	deliverySubmissionSettler      func(context.Context, *AgentExecution, DeliveryReconciliationIdentity, *journal.Submission) (bool, error)
	deliveryMu                     sync.RWMutex
	delivery                       AgentDeliveryRepository
	streamConnectionsMu            sync.Mutex
	streamConnections              map[*AgentExecution]map[*streamConnectionMarker]struct{}
	startupNoticeRetryMu           sync.Mutex
	startupNoticeRetries           map[string]struct{}
	startupNoticeRetryDelays       []time.Duration
	startupNoticeRetryInterval     time.Duration
	ackMu                          sync.Mutex
	ackWorkers                     map[string]*durableDeliveryAckWorker
	ackStopped                     bool
	ackWG                          sync.WaitGroup
	mcpMu                          sync.RWMutex
	mcpHandler                     agentctl.MCPHandler
	// mcpIdentityScoper scopes in-session MCP dispatches to the owner of the
	// stream's task. Nil leaves dispatch unscoped (single-user instances and
	// isolated tests); set via Manager.SetMCPIdentityScoper.
	mcpIdentityScoper MCPIdentityScoper
	// mcpPrincipalScoper attaches the trusted task/session/surface principal.
	mcpPrincipalScoper MCPPrincipalScoper
	// stopCh is the Manager-owned shutdown signal. The retry/backoff and
	// connected `<-ws.Done() / <-stop>` select read from it so they drain on
	// Manager.Stop. May be nil when isolated tests don't care about external
	// shutdown; waitCh below covers Wait-driven drains in that case.
	stopCh <-chan struct{}
	// waitCh is closed by Wait() so retry/backoff and the connected select
	// drain even when the external stopCh isn't closed by the caller (or is
	// nil). Together with stopCh this makes Wait an absolute drain barrier,
	// which goleak.VerifyTestMain depends on under CI load.
	waitCh     chan struct{}
	waitChOnce sync.Once
	wg         sync.WaitGroup
	wgMu       sync.Mutex
	stopped    bool

	e2eStreamHoldMu sync.Mutex
	e2eStreamHolds  map[string]*e2eStreamHold
}

// stopChannelContext wraps a parent ctx with two auxiliary stop channels.
// Done() returns a per-instance merged channel that closes when any of
// parent.Done(), primary or secondary fires. The merge goroutine spawned by
// Done() exits as soon as any signal fires, and Wait()'s waitCh close
// guarantees that happens at teardown time.
//
// We keep merge spawn behind a sync.Once so repeated Done() calls (the runtime
// re-asks every select tick) don't pile up goroutines. The optional wg field
// lets a StreamManager track the merge goroutine so sm.wg.Wait remains a true
// drain barrier even when the outer stream goroutine returns first (the
// connectUpdatesStream path returns immediately after the dial, so without
// this the merge goroutine could outlive sm.wg.Wait and trip goleak).
type stopChannelContext struct {
	context.Context
	primary   <-chan struct{}
	secondary <-chan struct{}

	wg *sync.WaitGroup

	once   sync.Once
	merged chan struct{}
}

func (c *stopChannelContext) Done() <-chan struct{} {
	if c.primary == nil && c.secondary == nil {
		return c.Context.Done()
	}
	c.once.Do(func() {
		c.merged = make(chan struct{})
		if c.wg != nil {
			c.wg.Add(1)
		}
		go c.mergeStops()
	})
	return c.merged
}

func (c *stopChannelContext) mergeStops() {
	defer close(c.merged)
	if c.wg != nil {
		defer c.wg.Done()
	}
	switch {
	case c.primary != nil && c.secondary != nil:
		select {
		case <-c.primary:
		case <-c.secondary:
		case <-c.Context.Done():
		}
	case c.primary != nil:
		select {
		case <-c.primary:
		case <-c.Context.Done():
		}
	default:
		select {
		case <-c.secondary:
		case <-c.Context.Done():
		}
	}
}

func (c *stopChannelContext) Err() error {
	if c.primary != nil {
		select {
		case <-c.primary:
			return context.Canceled
		default:
		}
	}
	if c.secondary != nil {
		select {
		case <-c.secondary:
			return context.Canceled
		default:
		}
	}
	return c.Context.Err()
}

// NewStreamManager creates a new StreamManager.
//
// stopCh is the Manager-owned shutdown signal used by the workspace-stream
// retry backoff to drain cleanly. Pass nil from tests that exercise the
// manager in isolation; production callers wire it from Manager.stopCh.
// Either way, Wait() closes a per-StreamManager internal channel that the
// same drain sites observe — so Wait remains an absolute drain barrier.
func NewStreamManager(log *logger.Logger, callbacks StreamCallbacks, mcpHandler agentctl.MCPHandler, stopCh <-chan struct{}) *StreamManager {
	reconciliationContext, reconciliationCancel := context.WithCancel(context.Background())
	return &StreamManager{
		logger:                         log.WithFields(zap.String("component", "stream-manager")),
		callbacks:                      callbacks,
		mcpHandler:                     mcpHandler,
		stopCh:                         stopCh,
		waitCh:                         make(chan struct{}),
		ackWorkers:                     make(map[string]*durableDeliveryAckWorker),
		startupNoticeRetries:           make(map[string]struct{}),
		startupNoticeRetryInterval:     30 * time.Second,
		deliveryReconciliations:        make(map[string]*deliveryReconciliationCycle),
		stoppedReconciliations:         make(map[string]struct{}),
		reconciliationContext:          reconciliationContext,
		reconciliationCancel:           reconciliationCancel,
		reconciliationNow:              time.Now,
		reconciliationWait:             waitForReconciliation,
		deliveryHealthClock:            time.Now,
		deliveryHealthProbeInterval:    defaultDeliveryHealthProbeInterval,
		deliveryHealthProbeTimeout:     defaultDeliveryHealthProbeTimeout,
		deliveryHealthRecoveryCooldown: defaultDeliveryHealthCooldown,
		runtimeStorageSlots:            make(chan struct{}, defaultRuntimeStorageConcurrency),
	}
}

// ConnectAll connects to all streams for an execution.
// If ready is non-nil, it is closed when the updates stream connection attempt
// completes (success or failure). Agent operations require the updates stream;
// workspace stream readiness is handled independently.
func (sm *StreamManager) ConnectAll(execution *AgentExecution, ready chan<- struct{}) {
	sm.connectUpdatesStreamAsync(execution, ready)
	sm.ConnectWorkspaceStream(execution, nil)
}

// ConnectAllAndWait waits until the updates stream connection attempt has
// finished and verifies the stream is attached before callers admit prompts.
// The stream itself keeps the execution and manager lifetime, not this waiter's
// shorter recovery-attempt context.
func (sm *StreamManager) ConnectAllAndWait(ctx context.Context, execution *AgentExecution) error {
	if sm == nil || execution == nil {
		return errors.New("stream manager or execution is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if client, releaseClient := execution.AcquireAgentCtlClient(); client != nil {
		err := ctx.Err()
		connected := client.HasAgentStream()
		releaseClient()
		if err != nil {
			return err
		}
		if connected {
			sm.ConnectWorkspaceStream(execution, nil)
			return execution.deliveryStreamFailureSnapshot()
		}
	} else {
		return errors.New("agentctl client is unavailable")
	}

	startup, cancel := context.WithTimeout(ctx, constants.AgentLaunchTimeout)
	defer cancel()
	generation := execution.startupAttemptSnapshot()
	result := make(chan error, 1)
	if !sm.start(func() {
		result <- sm.dialUpdatesStream(execution, nil, updatesStreamDialOptions{
			startupGeneration: generation, startup: startup,
		})
	}) {
		return errors.New("stream manager stopped before updates stream connected")
	}
	sm.ConnectWorkspaceStream(execution, nil)
	select {
	case err := <-result:
		if err != nil && !errors.Is(err, agentctl.ErrUpdatesStreamAlreadyActive) {
			return err
		}
	case <-startup.Done():
		return fmt.Errorf("wait for agent stream: %w", startup.Err())
	case <-sm.waitCh:
		return errors.New("stream manager stopped before updates stream connected")
	case <-sm.stopCh:
		return errors.New("stream manager stopped before updates stream connected")
	}
	if err := startup.Err(); err != nil {
		return err
	}
	if generation != execution.startupAttemptSnapshot() {
		return errUpdatesStreamReattachSuperseded
	}
	if err := execution.deliveryStreamFailureSnapshot(); err != nil {
		return err
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return errors.New("agentctl client became unavailable before updates stream connected")
	}
	connected := client.HasAgentStream()
	releaseClient()
	if !connected {
		if err := execution.deliveryStreamFailureSnapshot(); err != nil {
			return err
		}
		return errors.New("agent updates stream did not connect")
	}
	return nil
}

func (sm *StreamManager) connectAllAndRefreshMCPCatalog(ctx context.Context, execution *AgentExecution) error {
	if err := sm.ConnectAllAndWait(ctx, execution); err != nil {
		return err
	}
	sm.refreshMCPCatalogAfterRecovery(execution)
	return nil
}

func (sm *StreamManager) refreshMCPCatalogAfterRecovery(execution *AgentExecution) {
	if execution == nil {
		return
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return
	}
	defer releaseClient()
	ctx, cancel := context.WithTimeout(execution.SessionTraceContext(), 10*time.Second)
	refreshCtx := &stopChannelContext{Context: ctx, primary: sm.stopCh, secondary: sm.waitCh}
	// This request owns its stop watcher and drains it before returning.
	defer func() {
		cancel()
		<-refreshCtx.Done()
	}()
	if err := client.RefreshMCPCatalog(refreshCtx); err != nil {
		if errors.Is(err, agentctl.ErrMCPCatalogRefreshUnsupported) {
			sm.logger.Debug("agentctl does not support MCP catalog refresh",
				zap.String("instance_id", execution.ID), zap.Error(err))
			return
		}
		sm.logger.Warn("failed to refresh MCP catalog after stream recovery",
			zap.String("instance_id", execution.ID), zap.Error(err))
	}
}

func (sm *StreamManager) connectUpdatesStreamAsync(execution *AgentExecution, ready chan<- struct{}) {
	if !sm.start(func() {
		sm.connectUpdatesStream(execution, ready)
	}) && ready != nil {
		close(ready)
	}
}

// ConnectWorkspaceStream starts the workspace stream and tracks the goroutine
// so shutdown and tests can wait for it to drain after stopCh closes.
func (sm *StreamManager) ConnectWorkspaceStream(execution *AgentExecution, ready chan<- struct{}) {
	if !sm.start(func() {
		sm.connectWorkspaceStream(execution, ready)
	}) && ready != nil {
		close(ready)
	}
}

// ConnectMCPStream opens the passthrough MCP proxy stream under goroutine
// tracking so it drains cleanly on shutdown (mirrors ConnectWorkspaceStream).
func (sm *StreamManager) ConnectMCPStream(execution *AgentExecution) {
	sm.start(func() {
		sm.connectMCPStream(execution)
	})
}

// Wait blocks until all StreamManager-owned stream goroutines have exited.
// Closes the internal waitCh first so any goroutine still parked in the retry
// backoff or the connected `<-ws.Done() / <-stop>` select drains without
// depending on the caller having closed the external stopCh.
func (sm *StreamManager) Wait() {
	sm.wgMu.Lock()
	sm.stopped = true
	sm.wgMu.Unlock()
	sm.reconciliationCancel()
	sm.cancelAllDeliveryReconciliations()
	sm.waitChOnce.Do(func() { close(sm.waitCh) })
	sm.wg.Wait()
	sm.ackMu.Lock()
	sm.ackStopped = true
	for _, worker := range sm.ackWorkers {
		worker.cancel()
	}
	sm.ackMu.Unlock()
	sm.ackWG.Wait()
}

func waitForReconciliation(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (sm *StreamManager) start(fn func()) bool {
	sm.wgMu.Lock()
	defer sm.wgMu.Unlock()
	if sm.stopped {
		return false
	}
	sm.wg.Add(1)
	go func() {
		defer sm.wg.Done()
		fn()
	}()
	return true
}

// ReconnectAll reconnects to all streams (used after backend restart).
// This waits for agentctl to be ready before connecting to streams.
func (sm *StreamManager) ReconnectAll(execution *AgentExecution) {
	sm.logger.Debug("reconnecting to agent streams after recovery",
		zap.String("instance_id", execution.ID),
		zap.String("task_id", execution.TaskID))

	// Wait a moment for any startup operations to settle. Selecting on
	// stopCh lets shutdown drain this goroutine without burning the full
	// 500ms when the manager is already stopping.
	if !sm.sleepOrStop(500 * time.Millisecond) {
		return
	}

	startupGeneration := execution.startupAttemptSnapshot()
	// Check if agentctl is responsive before attempting to reconnect.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		cancel()
		sm.logger.Warn("agentctl unavailable for stream reconnection", zap.String("instance_id", execution.ID))
		return
	}
	err := client.WaitForReady(ctx, 10*time.Second)
	releaseClient()
	cancel()
	if err != nil {
		sm.logger.Warn("agentctl not ready for stream reconnection",
			zap.String("instance_id", execution.ID),
			zap.Error(err))
		if !isRemoteDockerPendingStreamLoss(execution, err) {
			sm.ConnectAll(execution, nil)
			return
		}
		sm.ConnectWorkspaceStream(execution, nil)
	} else {
		err = sm.connectAllAndRefreshMCPCatalog(execution.SessionTraceContext(), execution)
		if err != nil {
			sm.logger.Warn("failed to reconnect agent streams after recovery",
				zap.String("instance_id", execution.ID), zap.Error(err))
		}
	}
	if isRemoteDockerPendingStreamLoss(execution, err) && startupGeneration == execution.startupAttemptSnapshot() {
		// A transport failure can precede the updates socket's disconnect callback.
		result := sm.reconcileDisconnectedSubmission(sm.streamContext(execution), execution)
		switch result.Outcome {
		case DeliveryReconciliationRunningAttached, DeliveryReconciliationTerminalSettled, DeliveryReconciliationOwnerMismatch:
		default:
			sm.handleUpdatesDisconnectWithGeneration(execution, errors.Join(ErrUncertainPromptDelivery, result.Err), startupGeneration)
		}
		return
	}

	sm.logger.Debug("agent streams reconnected",
		zap.String("instance_id", execution.ID),
		zap.String("task_id", execution.TaskID))
}

func isRemoteDockerPendingStreamLoss(execution *AgentExecution, err error) bool {
	return execution.RuntimeName == agentruntime.RuntimeRemoteDocker && execution.DeliveryMode == DurableDeliveryV1 &&
		sshDeliveryTransportError(err) && execution.deliverySubmissionIDSnapshot() != ""
}

// sleepOrStop blocks for d or until the Manager begins shutting down.
// Returns true when the timer fires, false when either the external stopCh
// or the internal Wait-driven waitCh fires first.
func (sm *StreamManager) sleepOrStop(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	if sm.stopCh == nil {
		select {
		case <-timer.C:
			return true
		case <-sm.waitCh:
			return false
		}
	}
	select {
	case <-timer.C:
		return true
	case <-sm.stopCh:
		return false
	case <-sm.waitCh:
		return false
	}
}

// streamContext preserves the execution's session trace values while making
// in-flight WebSocket dials cancellable by either the external Manager
// shutdown signal or StreamManager.Wait's internal drain signal.
func (sm *StreamManager) streamContext(execution *AgentExecution) context.Context {
	return &stopChannelContext{
		Context:   execution.SessionTraceContext(),
		primary:   sm.stopCh,
		secondary: sm.waitCh,
		wg:        &sm.wg,
	}
}

type streamConnectionMarker struct {
	manager   *StreamManager
	execution *AgentExecution
	once      sync.Once
}

func (sm *StreamManager) beginStreamConnection(execution *AgentExecution) *streamConnectionMarker {
	if sm == nil || execution == nil {
		return nil
	}
	marker := &streamConnectionMarker{manager: sm, execution: execution}
	sm.streamConnectionsMu.Lock()
	if sm.streamConnections == nil {
		sm.streamConnections = make(map[*AgentExecution]map[*streamConnectionMarker]struct{})
	}
	active := sm.streamConnections[execution]
	if active == nil {
		active = make(map[*streamConnectionMarker]struct{})
		sm.streamConnections[execution] = active
	}
	active[marker] = struct{}{}
	sm.streamConnectionsMu.Unlock()
	return marker
}

func (m *streamConnectionMarker) release() {
	if m == nil || m.manager == nil || m.execution == nil {
		return
	}
	m.once.Do(func() {
		m.manager.streamConnectionsMu.Lock()
		active := m.manager.streamConnections[m.execution]
		delete(active, m)
		if len(active) == 0 {
			delete(m.manager.streamConnections, m.execution)
		}
		m.manager.streamConnectionsMu.Unlock()
	})
}

func (sm *StreamManager) streamConnectionActive(execution *AgentExecution) bool {
	if sm == nil || execution == nil {
		return false
	}
	sm.streamConnectionsMu.Lock()
	defer sm.streamConnectionsMu.Unlock()
	return len(sm.streamConnections[execution]) > 0
}

// connectUpdatesStream handles the updates WebSocket stream with ready signaling
func (sm *StreamManager) connectUpdatesStream(execution *AgentExecution, ready chan<- struct{}) {
	_ = sm.dialUpdatesStream(execution, ready, updatesStreamDialOptions{})
}

// updatesStreamDialOptions narrows a dial made by stream re-attach. The zero
// value is an ordinary connect that replaces any existing stream or dial.
type updatesStreamDialOptions struct {
	// reattach makes the dial exclusive (it never replaces a live stream or a
	// pending dial) and binds it to startupGeneration instead of the current one.
	reattach          bool
	startupGeneration uint64
	startup           context.Context
}

// errUpdatesStreamReattachSuperseded reports that a newer startup replaced the
// generation a re-attach was retrying for, so the attempt did not dial.
var errUpdatesStreamReattachSuperseded = errors.New("updates stream re-attach superseded by a newer startup")

// dialUpdatesStream opens the updates stream and returns the dial error, if any.
func (sm *StreamManager) dialUpdatesStream(
	execution *AgentExecution,
	ready chan<- struct{},
	opts updatesStreamDialOptions,
) error {
	// ready reports that the connection attempt finished, success or failure.
	// StreamUpdates returns once the WebSocket is connected and its reader runs.
	if ready != nil {
		defer close(ready)
	}
	ctx := sm.streamContext(execution)
	if err := sm.waitForE2EStreamHold(ctx, execution); err != nil {
		return err
	}
	startupGeneration, attempt := execution.deliveryStreamStartupSnapshot()
	if (opts.reattach || opts.startup != nil) && startupGeneration != opts.startupGeneration {
		return errUpdatesStreamReattachSuperseded
	}
	startupLifetime, err := execution.deliveryStartupDialLifetime(startupGeneration)
	if err != nil {
		return err
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return errors.New("agentctl client is unavailable")
	}
	delivery := sm.deliveryRepository()
	preflight := opts.startup
	if preflight == nil {
		preflight = ctx
	}
	preflight, cancelPreflight := context.WithTimeout(preflight, constants.AgentLaunchTimeout)
	defer cancelPreflight()
	stopPreflight := context.AfterFunc(ctx, cancelPreflight)
	defer stopPreflight()
	stopSuperseded := context.AfterFunc(startupLifetime, cancelPreflight)
	defer stopSuperseded()
	after, cursorErr := sm.updatesStreamReplayCursor(preflight, execution, delivery, client, startupGeneration)
	if cursorErr != nil {
		releaseClient()
		return cursorErr
	}

	if err := preflight.Err(); err != nil {
		releaseClient()
		return err
	}
	if execution.startupAttemptSnapshot() != startupGeneration {
		releaseClient()
		return errUpdatesStreamReattachSuperseded
	}
	// Bind this connection to the startup attempt captured before the replay
	// RPC. Reconnects and replacement attempts must never complete this gate.
	processor := newStreamEventProcessor(sm, ctx, execution, client, delivery, startupGeneration, attempt)
	processor.setReplayCursor(after)
	execution.clearStreamRecoveryStateForStartup(startupGeneration)
	execution.noteStreamProjectionProgress(startupGeneration, after)
	monitorCtx, monitorCancel := context.WithCancel(ctx)
	var attachment *deliveryStreamAttachment
	// Processor failure cancels only this connection, including when no later
	// frame arrives. Disconnect handling reports the original processing error.
	dialCtx := processor.ctx
	if opts.reattach || opts.startup != nil {
		dialCtx = agentctl.WithExclusiveUpdatesDial(dialCtx)
	}
	dialDeadline, cancelDial := context.WithTimeout(preflight, 10*time.Second)
	defer cancelDial()
	marker := sm.beginStreamConnection(execution)
	callbackOwnsMarker := false
	defer func() {
		if !callbackOwnsMarker {
			marker.release()
		}
	}()
	err = client.StreamUpdatesFromWithDialContext(dialCtx, dialDeadline, func(event agentctl.AgentEvent) {
		processor.enqueue(event)
	}, sm.mcpHandlerFor(execution), func(disconnectErr error) {
		defer marker.release()
		if attachment != nil {
			attachment.close()
		}
		monitorCancel()
		sm.handleUpdatesStreamDrop(ctx, execution, processor, startupGeneration, disconnectErr)
	}, after, func(ownerID uint64) {
		processor.progress.ownerID = ownerID
		stage, ok := client.UpdateStreamStage()
		if ok && stage.OwnerID == ownerID {
			execution.installStreamProgress(processor.progress)
			attachment = sm.startDeliveryHealthMonitor(
				monitorCtx, monitorCancel, execution, client, ownerID, startupGeneration,
			)
		}
	})
	if err == nil {
		callbackOwnsMarker = true
	}
	// A refused exclusive dial means another path owns the stream; it is not a
	// failure of this startup's stream.
	refused := errors.Is(err, agentctl.ErrUpdatesStreamAlreadyActive)
	if !refused {
		execution.recordDeliveryStreamFailure(startupGeneration, err)
	}
	if err != nil {
		if attachment != nil {
			attachment.close()
		}
		monitorCancel()
	}
	releaseClient()
	if err != nil {
		processor.fail(err)
		_ = processor.close()
		if !refused {
			sm.logger.Error("failed to connect to updates stream",
				zap.String("instance_id", execution.ID),
				zap.Error(err))
		}
	}
	return err
}

// updatesStreamReplayCursor loads the durable replay cursor for a new updates
// connection, records a load failure against startupGeneration, and schedules
// the acknowledgement of an already-projected durable cursor.
func (sm *StreamManager) updatesStreamReplayCursor(
	ctx context.Context,
	execution *AgentExecution,
	delivery AgentDeliveryRepository,
	client *agentctl.Client,
	startupGeneration uint64,
) (uint64, error) {
	streamID := execution.DeliveryStreamID
	if streamID == "" {
		streamID = execution.SessionID
	}
	after, err := sm.initialDeliveryReplayCursor(ctx, execution, delivery, client, streamID)
	execution.recordDeliveryStreamFailure(startupGeneration, err)
	if err != nil {
		sm.logger.Error("failed to load durable delivery replay cursor",
			zap.String("instance_id", execution.ID),
			zap.String("stream_id", streamID),
			zap.Error(err))
		return 0, err
	}
	if ctx.Err() == nil && execution.acceptsStartupAttempt(startupGeneration) && execution.DeliveryMode == DurableDeliveryV1 && after > 0 {
		sm.scheduleDurableDeliveryAck(execution, client, agentctl.AgentEvent{DeliveryStreamID: streamID, DeliverySequence: after})
	}
	return after, nil
}

// handleUpdatesStreamDrop classifies an updates-stream disconnect after the
// connection's processor has drained and either recovers the stream or
// reports the disconnect for the startup generation the stream belonged to.
func (sm *StreamManager) handleUpdatesStreamDrop(
	ctx context.Context,
	execution *AgentExecution,
	processor *streamEventProcessor,
	startupGeneration uint64,
	disconnectErr error,
) {
	processErr := processor.close()
	projectedCursor := sm.streamProjectionCursor(ctx, execution, processor)
	failedSequence := uint64(0)
	if processor != nil {
		failedSequence = processor.failedSequence.Load()
	}
	if failedSequence == 0 && projectedCursor != ^uint64(0) {
		failedSequence = projectedCursor + 1
	}
	if processErr != nil {
		sm.logger.Error("durable agent event processing failed",
			zap.String("instance_id", execution.ID),
			zap.Uint64("projected_cursor", projectedCursor),
			zap.Uint64("event_sequence", failedSequence),
			zap.Error(processErr))
		if disconnectErr == nil {
			disconnectErr = processErr
		} else {
			disconnectErr = errors.Join(disconnectErr, processErr)
		}
	}
	if disconnectErr == nil {
		return
	}
	if errors.Is(disconnectErr, errDeliveryReplayReconciled) {
		sm.reconnectAfterExpiredDeliveryReplay(execution)
		return
	}
	overloaded := errors.Is(disconnectErr, agentctl.ErrAgentEventQueueFull) ||
		errors.Is(disconnectErr, errStreamEventProcessorQueueFull)
	if overloaded && execution.DeliveryMode != DurableDeliveryV1 {
		disconnectErr = fmt.Errorf("%w: %v", ErrUncertainPromptDelivery, disconnectErr)
		sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, startupGeneration)
		return
	}
	if sm.shouldReconnectAfterStreamOverload(execution, disconnectErr) {
		return
	}
	if execution.DeliveryMode == DurableDeliveryV1 && execution.deliverySubmissionIDSnapshot() != "" {
		result := sm.reconcileDisconnectedSubmission(ctx, execution)
		switch result.Outcome {
		case DeliveryReconciliationRunningAttached, DeliveryReconciliationTerminalSettled,
			DeliveryReconciliationOwnerMismatch:
			return
		default:
			if processErr != nil && streamRecoveryFailureCounts(processErr) {
				_, blocked, newlyBlocked := execution.recordStreamProcessingFailure(
					startupGeneration, projectedCursor, failedSequence,
				)
				if blocked && newlyBlocked {
					sm.logStreamRecoveryBlocked(execution, startupGeneration, projectedCursor, failedSequence)
				}
			}
			disconnectErr = errors.Join(ErrUncertainPromptDelivery, result.Err)
			sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, startupGeneration)
			return
		}
	}
	if processErr != nil {
		if execution.DeliveryMode != DurableDeliveryV1 || !streamRecoveryFailureCounts(processErr) {
			sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, startupGeneration)
			return
		}
		failures, blocked, newlyBlocked := execution.recordStreamProcessingFailure(
			startupGeneration, projectedCursor, failedSequence,
		)
		if blocked {
			if !newlyBlocked {
				sm.logger.Debug("agent stream recovery is already blocked",
					zap.String("execution_id", execution.ID),
					zap.Uint64("startup_generation", startupGeneration),
					zap.Uint64("projected_cursor", projectedCursor))
				return
			}
			sm.logStreamRecoveryBlocked(execution, startupGeneration, projectedCursor, failedSequence)
			blockedErr := fmt.Errorf("%w at cursor %d after %d failures: %v",
				errStreamRecoveryBlocked, projectedCursor, failures, processErr)
			sm.handleUpdatesDisconnectWithGeneration(execution, blockedErr, startupGeneration)
			return
		}
		processingErr := newStreamProcessingFailure(processErr, projectedCursor, failedSequence)
		switch sm.scheduleStreamReattachAtCursor(
			execution, processingErr, startupGeneration, streamRecoveryStarterDrop, projectedCursor,
		) {
		case streamReattachScheduled, streamReattachAlreadyActive:
			return
		}
		sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, startupGeneration)
		return
	}
	switch sm.scheduleStreamReattachAtCursor(
		execution, disconnectErr, startupGeneration, streamRecoveryStarterDrop, projectedCursor,
	) {
	case streamReattachScheduled, streamReattachAlreadyActive:
		return
	}
	sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, startupGeneration)
}

func (sm *StreamManager) logStreamRecoveryBlocked(
	execution *AgentExecution,
	startupGeneration, projectedCursor, eventSequence uint64,
) {
	sm.logger.Warn("agent stream recovery blocked after repeated processing failures",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Uint64("startup_generation", startupGeneration),
		zap.Uint64("projected_cursor", projectedCursor),
		zap.Uint64("event_sequence", eventSequence))
}

func (sm *StreamManager) streamProjectionCursor(
	ctx context.Context,
	execution *AgentExecution,
	processor *streamEventProcessor,
) uint64 {
	var cursor uint64
	if processor != nil {
		cursor = processor.projectedCursor.Load()
	}
	if execution == nil {
		return cursor
	}
	delivery := sm.deliveryRepository()
	if delivery == nil {
		return cursor
	}
	streamID := execution.DeliveryStreamID
	if streamID == "" {
		streamID = execution.SessionID
	}
	if streamID == "" {
		return cursor
	}
	repoCursor, err := delivery.GetAgentDeliveryCursor(ctx, streamID)
	if err != nil || repoCursor == nil || repoCursor.ProjectedSequence <= 0 {
		return cursor
	}
	if projected := uint64(repoCursor.ProjectedSequence); projected > cursor {
		cursor = projected
	}
	return cursor
}

func (sm *StreamManager) reconnectAfterExpiredDeliveryReplay(execution *AgentExecution) {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return
	}
	if !sm.start(func() {
		if sm.sleepOrStop(20 * time.Millisecond) {
			sm.connectUpdatesStream(execution, nil)
		}
	}) {
		sm.logger.Debug("skipping expired delivery replay reconnect during shutdown",
			zap.String("execution_id", execution.ID))
	}
}

// shouldReconnectAfterStreamOverload handles bounded queue pressure without
// converting a recoverable durable stream into a failed prompt. The next
// connection replays from the SQL projected cursor. Legacy streams have no
// retained cursor contract, so their overflow is classified as uncertain.
func (sm *StreamManager) shouldReconnectAfterStreamOverload(
	execution *AgentExecution,
	err error,
) bool {
	if execution == nil {
		return false
	}
	readerOverflow := errors.Is(err, agentctl.ErrAgentEventQueueFull)
	processorOverflow := errors.Is(err, errStreamEventProcessorQueueFull)
	if !readerOverflow && !processorOverflow {
		return false
	}
	if execution.DeliveryMode != DurableDeliveryV1 {
		return false
	}
	if !sm.start(func() {
		if !sm.sleepOrStop(20 * time.Millisecond) {
			return
		}
		sm.connectUpdatesStream(execution, nil)
	}) {
		sm.logger.Debug("skipping durable stream overload reconnect during shutdown",
			zap.String("execution_id", execution.ID))
	}
	return true
}

func (sm *StreamManager) handleUpdatesDisconnect(execution *AgentExecution, disconnectErr error) {
	sm.handleUpdatesDisconnectWithGeneration(execution, disconnectErr, execution.startupAttemptSnapshot())
}

func (sm *StreamManager) handleUpdatesDisconnectWithGeneration(
	execution *AgentExecution,
	disconnectErr error,
	startupGeneration uint64,
) {
	sm.handleUpdatesDisconnectForGenerations(execution, disconnectErr, execution.promptGenerationSnapshot(), startupGeneration)
}

// handleUpdatesDisconnectForGenerations reports a disconnect against the prompt
// generation observed when the stream dropped, so a delayed report cannot fail
// a prompt admitted after the drop.
func (sm *StreamManager) handleUpdatesDisconnectForGenerations(
	execution *AgentExecution,
	disconnectErr error,
	promptGeneration uint64,
	startupGeneration uint64,
) {
	if sm.callbacks.OnStreamDisconnectWithGeneration != nil {
		// The lifecycle callback holds the startup lease across both the signal
		// and disconnect mutation. Signalling here first would leave a window in
		// which replacement startup could advance the generation before the old
		// callback reached its validation guard.
		sm.callbacks.OnStreamDisconnectWithGeneration(execution, disconnectErr, promptGeneration, startupGeneration)
		return
	}
	uncertainSubmissionID := execution.deliverySubmissionIDSnapshot()
	uncertain := uncertainSubmissionID != "" || errors.Is(disconnectErr, ErrUncertainPromptDelivery)
	signalError := "agent stream disconnected: " + disconnectErr.Error()
	if uncertain {
		signalError = fmt.Sprintf(
			"%s: %s; reconcile submission %q before retrying",
			ErrUncertainPromptDelivery,
			disconnectErr,
			uncertainSubmissionID,
		)
	}
	if !execution.signalPromptCompletionForStartupGeneration(
		startupGeneration,
		PromptCompletionSignal{
			IsError:          true,
			Uncertain:        uncertain,
			Error:            signalError,
			PromptGeneration: promptGeneration,
		},
	) {
		sm.logger.Debug("ignoring stale updates stream disconnect",
			zap.String("execution_id", execution.ID),
			zap.Uint64("stream_startup_generation", startupGeneration),
			zap.Uint64("current_startup_generation", execution.startupAttemptSnapshot()))
		return
	}
	if sm.callbacks.OnStreamDisconnect != nil {
		sm.callbacks.OnStreamDisconnect(execution, disconnectErr, promptGeneration)
	}
}

// applyCanonicalCompactionResult attaches committed count/reporting metadata to
// the live notification. It never recomputes the count: the projector is the
// only authority, and a lost publish is repaired by normal hydration.
func applyCanonicalCompactionResult(
	event *agentctl.AgentEvent,
	result models.CanonicalAgentDeliveryProjectionResult,
) {
	applyCanonicalCompactionMetadata(event, result.ContextCompactionCount, result.ContextCompactionReporting)
}

// applyCanonicalCompactionMetadata attaches committed count/reporting metadata
// to the live notification. It never recomputes the count: the projector is
// the only authority, and a lost publish is repaired by normal hydration.
func applyCanonicalCompactionMetadata(
	event *agentctl.AgentEvent,
	count *int64,
	reporting *streams.ContextCompactionReporting,
) {
	if event == nil || (count == nil && reporting == nil) {
		return
	}
	if event.Data == nil {
		event.Data = make(map[string]any)
	}
	if count != nil {
		event.Data[models.SessionMetaKeyContextCompactionCount] = *count
	}
	if reporting != nil {
		event.Data[models.SessionMetaKeyContextCompactionReporting] = reporting
	}
}
