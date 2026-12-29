package acpv2

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

type AgentInfo struct{ Name, Version string }

// Adapter holds the protocol state of one ACP v2 subprocess.
type Adapter struct {
	shared.AutomaticControl
	cfg *shared.Config
	log *logger.Logger

	ctx     context.Context
	cancel  context.CancelFunc
	closing sync.Once
	emitMu  emitGate
	updates chan streams.AgentEvent

	// projectMu keeps projected events ordered across state changes and channel delivery.
	projectMu sync.Mutex
	// toolImages is guarded by projectMu.
	toolImages map[string]*toolImageOwner
	// commands serializes setup and configuration RPCs with prompt admission.
	// Notifications and server requests use mu and can run during those RPCs.
	commands               chan struct{}
	updateOrder            *updateSequencer
	mu                     sync.Mutex
	client                 *wire.ClientSideConnection
	info                   *wire.InitializeResponse
	session                wire.SessionID
	sessionStarted         time.Time
	turnStartedAt          time.Time
	attach                 *sessionAttachment
	state                  projection
	blocked                bool
	turn                   *promptTurn
	scope                  *interactionScope
	childScopes            map[wire.SessionID]*interactionScope
	settings               []streams.ConfigOption
	settingsComplete       bool
	titleForwarded         bool
	sessionUsage           map[wire.SessionID]*sessionUsageCounter
	verifiedOptionIDs      []string
	revision               uint64
	configGeneration       uint64
	approval               types.PermissionHandler
	input                  types.UserInputRequestHandler
	scheduledOwnership     *shared.ScheduledTurnOwnership
	contextWindowOwnership *shared.ContextWindowOwnership
}

func NewAdapter(cfg *shared.Config, log *logger.Logger) *Adapter {
	ctx, cancel := context.WithCancel(context.Background())
	return &Adapter{
		cfg: cfg, log: log, ctx: ctx, cancel: cancel,
		commands:               make(chan struct{}, 1),
		updates:                make(chan streams.AgentEvent, 128),
		scheduledOwnership:     shared.NewScheduledTurnOwnership(),
		contextWindowOwnership: shared.NewContextWindowOwnership(),
		sessionUsage:           make(map[wire.SessionID]*sessionUsageCounter),
		updateOrder:            newUpdateSequencer(),
	}
}

func (*Adapter) PrepareEnvironment() (map[string]string, error) { return nil, nil }
func (*Adapter) PrepareCommandArgs() []string                   { return nil }

func (a *Adapter) Connect(stdin io.Writer, stdout io.Reader) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil || a.ctx.Err() != nil {
		return errors.New("ACP v2 adapter cannot be connected again")
	}
	client := wire.NewClientSideConnection(wire.ClientHandlers{
		SessionUpdate:     a.handleUpdate,
		RequestPermission: a.requestPermission,
		CreateElicitation: a.createElicitation,
	}, stdin, newUpdateOrderingReader(stdout, a.updateOrder),
		acp.WithMaxQueuedNotifications(a.cfg.NotificationQueueCapacity),
		acp.WithMaxQueuedNotificationBytes(deliverylimits.ACPNotificationQueueBytes),
	)
	a.client = client
	go a.watchConnection(client)
	return nil
}

func (a *Adapter) watchConnection(client *wire.ClientSideConnection) {
	select {
	case <-client.Done():
		if a.updateOrder != nil {
			a.updateOrder.close()
		}
		a.mu.Lock()
		if a.client == client {
			a.retireInteractionsLocked("connection_lost")
		}
		a.mu.Unlock()
	case <-a.ctx.Done():
	}
}

func (a *Adapter) acquire(ctx context.Context) error {
	select {
	case a.commands <- struct{}{}:
		if err := ctx.Err(); err != nil {
			a.release()
			return err
		}
		if err := a.ctx.Err(); err != nil {
			a.release()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-a.ctx.Done():
		return a.ctx.Err()
	}
}

func (a *Adapter) release() { <-a.commands }

func (a *Adapter) Initialize(ctx context.Context) error {
	if err := a.acquire(ctx); err != nil {
		return err
	}
	defer a.release()
	a.mu.Lock()
	client, initialized, hasInput := a.client, a.info != nil, a.input != nil
	a.mu.Unlock()
	if initialized {
		return nil
	}
	if client == nil {
		return errors.New("ACP v2 adapter is disconnected")
	}
	request := wire.InitializeRequest{
		ProtocolVersion: 2, Info: wire.Implementation{Name: "kandev", Version: "1.0.0"},
	}
	if hasInput {
		request.Capabilities = &wire.ClientCapabilities{
			Elicitation: &wire.ElicitationCapabilities{Form: &wire.Capability{}},
		}
	}
	ctx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.cfg.AgentID, "initialize")
	defer span.End()
	response, err := client.Initialize(ctx, request)
	if err != nil {
		var legacy *wire.LegacyPeerError
		if errors.As(err, &legacy) {
			return legacy
		}
		return errors.New("ACP v2 initialization failed")
	}
	a.mu.Lock()
	a.info = &response
	a.mu.Unlock()
	a.publishCapabilities()
	a.log.Info("ACP initialized", zap.String("agent_id", a.cfg.AgentID),
		zap.String("agent_version", response.Info.Version), zap.Uint16("requested_version", 2),
		zap.Uint16("selected_version", response.ProtocolVersion))
	return nil
}

func (a *Adapter) publishCapabilities() {
	event := streams.AgentEvent{
		Type: streams.EventTypeAgentCapabilities, AuthMethods: a.GetSessionOperationAuthMethods(),
	}
	if caps := a.promptCapabilities(); caps != nil {
		event.SupportsImage = caps.Image != nil
	}
	a.emit(event)
}

func (a *Adapter) GetAgentInfo() *AgentInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.info == nil {
		return nil
	}
	return &AgentInfo{Name: a.info.Info.Name, Version: a.info.Info.Version}
}

func (a *Adapter) ACPProtocolVersion() uint16 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.info == nil {
		return 0
	}
	return a.info.ProtocolVersion
}

func (a *Adapter) GetSessionID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return string(a.session)
}

func (a *Adapter) GetOperationID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.turn == nil {
		return ""
	}
	return a.turn.messageID
}

func (a *Adapter) SetPermissionHandler(handler types.PermissionHandler) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.approval = handler
}

func (a *Adapter) SetUserInputRequestHandler(handler types.UserInputRequestHandler) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.input = handler
}

// WithDeliveryFence runs capture after every update already emitted by the
// adapter has crossed the manager's persistence barrier, while blocking later
// emissions until capture returns. This gives bridge requests an exact causal
// delivery position without relying on a lagging journal high-water mark.
// Admission and the fence wait both honor ctx cancellation and adapter close.
// A forwarding consumer that cannot certify preceding updates rejects the
// fence with an error instead of running capture. If the caller abandons the
// fence, a late consumer callback is a no-op.
func (a *Adapter) WithDeliveryFence(ctx context.Context, capture func()) error {
	if a == nil {
		return errors.New("ACP v2 adapter is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.emitMu.lockCancellable(ctx, a.ctx); err != nil {
		return err
	}
	defer a.emitMu.Unlock()
	if err := firstContextError(ctx, a.ctx); err != nil {
		return err
	}
	return a.waitDeliveryFence(ctx, capture)
}

func firstContextError(contexts ...context.Context) error {
	for _, ctx := range contexts {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

func (a *Adapter) waitDeliveryFence(ctx context.Context, capture func()) error {
	fence := &deliveryFence{
		adapter: a, ctx: ctx, capture: capture, done: make(chan error, 1),
	}
	event := streams.AgentEvent{DeliveryFence: fence.handle}
	select {
	case a.updates <- event:
	case <-ctx.Done():
		return ctx.Err()
	case <-a.ctx.Done():
		return a.ctx.Err()
	}
	select {
	case err := <-fence.done:
		return err
	case <-ctx.Done():
		fence.abandon()
		return ctx.Err()
	case <-a.ctx.Done():
		fence.abandon()
		return a.ctx.Err()
	}
}

// deliveryFence coordinates one callback on the adapter update stream with the
// caller waiting on its verdict.
type deliveryFence struct {
	adapter       *Adapter
	ctx           context.Context
	capture       func()
	done          chan error
	once          sync.Once
	mu            sync.Mutex
	abandonedFlag bool
}

func (f *deliveryFence) handle(certifyErr error) {
	f.once.Do(func() {
		if f.abandoned() {
			return
		}
		if certifyErr == nil {
			f.capture()
		}
		f.done <- certifyErr
	})
}

func (f *deliveryFence) abandoned() bool {
	if f.ctx.Err() != nil || f.adapter.ctx.Err() != nil {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.abandonedFlag
}

func (f *deliveryFence) abandon() {
	f.mu.Lock()
	f.abandonedFlag = true
	f.mu.Unlock()
}

func (a *Adapter) Updates() <-chan streams.AgentEvent  { return a.updates }
func (a *Adapter) RequiresProcessKill() bool           { return a.cfg.RequiresProcessKill }
func (*Adapter) SupportsProviderTurnEndEvidence() bool { return true }

// OwnsPromptDisconnect keeps a process exit from settling the turn while
// the adapter is still deciding whether the correlated prompt was accepted.
func (a *Adapter) OwnsPromptDisconnect() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.turn != nil || a.blocked
}

func (a *Adapter) SanitizeStderrLine(line string) (string, bool) {
	if a != nil && a.cfg != nil && a.cfg.AgentID == "opencode-acp" {
		return "", false
	}
	return line, true
}

type eventBatch struct {
	events  []streams.AgentEvent
	settled *promptTurn
}

func (b *eventBatch) add(event streams.AgentEvent) {
	b.events = append(b.events, event)
}

func (a *Adapter) project(update func(*eventBatch)) {
	a.projectMu.Lock()
	defer a.projectMu.Unlock()
	var batch eventBatch
	a.mu.Lock()
	update(&batch)
	settled := batch.settled
	settledContextToken := uint64(0)
	if settled != nil {
		settledContextToken = settled.contextTurnToken
		settled.contextTurnToken = 0
	}
	a.mu.Unlock()
	if settledContextToken != 0 {
		a.endContextWindowTurn(settledContextToken)
	}
	for i := range batch.events {
		event := &batch.events[i]
		if event.SessionID != "" {
			shared.LogNormalizedEvent(shared.ProtocolACP, a.cfg.AgentID, event.SessionID, event)
		}
		prepared, images := a.splitImages(*event)
		if len(images) == 0 || prepared.Type != streams.EventTypeMessageChunk ||
			prepared.Text != "" || prepared.ReplaceMessageContent {
			a.emit(prepared)
		}
		for _, message := range images {
			a.emit(message)
		}
	}
	if settled != nil {
		a.mu.Lock()
		a.turn = nil
		a.state.unsolicitedRunning = false
		a.state.unsolicitedActivity = false
		a.state.unsolicitedOtherActivity = false
		close(settled.done)
		a.mu.Unlock()
	}
}

func (a *Adapter) emit(event streams.AgentEvent) {
	a.emitMu.RLock()
	defer a.emitMu.RUnlock()
	if a.ctx.Err() != nil {
		return
	}
	select {
	case a.updates <- event:
	case <-a.ctx.Done():
	}
}

func (a *Adapter) Close() error {
	a.closing.Do(func() {
		if a.scheduledOwnership != nil {
			a.scheduledOwnership.Close()
		}
		a.revokeContextWindowOwnership()
		a.mu.Lock()
		a.retireInteractionsLocked("closed")
		a.mu.Unlock()
		if a.updateOrder != nil {
			a.updateOrder.close()
		}
		a.cancel()
		a.emitMu.Lock()
		defer a.emitMu.Unlock()
		close(a.updates)
	})
	return nil
}
