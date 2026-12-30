// Package codexappserver translates Codex's native app-server protocol into
// Kandev's agent stream contract.
package codexappserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	agenttypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	"go.uber.org/zap"
)

const (
	serverName             = "codex"
	serverVersion          = protocol.SupportedCodexVersion
	maxQueuedUpdates       = 128
	maxCompletedTurns      = 128
	backgroundPollInterval = 2 * time.Second
)

var errNoActiveThread = errors.New("codex app-server thread is not active")

// errTurnChangedBeforeInterrupt reports that the turn a cancel waited for ended
// and a successor started before the cancel resumed. The successor is not the
// turn the cancel targeted, so it must not be interrupted.
var errTurnChangedBeforeInterrupt = errors.New("codex app-server turn ended before the cancel could interrupt it")

type serverRequestDisposition uint8

const (
	serverRequestUnknown serverRequestDisposition = iota
	serverRequestRejected
	serverRequestSupported
)

var serverRequestDispositions = map[string]serverRequestDisposition{
	protocol.ServerRequestCommandExecutionApproval: serverRequestSupported,
	protocol.ServerRequestFileChangeApproval:       serverRequestSupported,
	protocol.ServerRequestToolUserInput:            serverRequestSupported,
	protocol.ServerRequestMCPElicitation:           serverRequestRejected,
	protocol.ServerRequestPermissionsApproval:      serverRequestRejected,
	protocol.ServerRequestDynamicToolCall:          serverRequestRejected,
	protocol.ServerRequestAuthTokensRefresh:        serverRequestRejected,
	protocol.ServerRequestAttestationGenerate:      serverRequestRejected,
	protocol.ServerRequestApplyPatchApproval:       serverRequestRejected,
	protocol.ServerRequestExecCommandApproval:      serverRequestRejected,
}

// AgentInfo is the connected provider identity. The adapter package wraps this
// value at its boundary to avoid a transport-to-factory import cycle.
type AgentInfo struct {
	Name    string
	Version string
}

type childBinding struct {
	toolCallID     string
	parentThreadID string
	generation     uint64
	description    string
	subagentType   string
	model          string
	activeTurnID   string
}

// Adapter owns one app-server connection and one Codex thread at a time.
// Process ownership remains with agentctl's process manager.
type Adapter struct {
	cfg *shared.Config
	log *logger.Logger

	mu                         sync.RWMutex
	client                     *protocol.Client
	info                       *AgentInfo
	providerVersion            string
	providerTurnStart          time.Time
	threadID                   string
	turnID                     string
	promptPending              bool
	turnStart                  chan struct{} // Closed when the pending turn/start is resolved.
	turnStartSeq               uint64        // Increments with each turn/start, so a waiter can detect a rollover.
	modelID                    string
	activeGeneration           uint64
	turnSequence               uint64
	models                     []streams.SessionModelInfo
	permission                 agenttypes.PermissionHandler
	userInputRequest           agenttypes.UserInputRequestHandler
	closed                     bool
	completed                  map[string]struct{}
	children                   map[string]childBinding
	childStatuses              map[string]string
	earlyChildActivities       map[string]string
	backgrounds                map[string]protocol.BackgroundTerminal
	backgroundSnapshotLoaded   bool
	backgroundCancel           context.CancelFunc
	latestTokenTotals          map[string]protocol.TokenUsageBreakdown
	latestContextWindows       map[string]int64
	threadActiveTurn           map[string]string
	threadTurnOrder            map[string][]string
	turnSnapshots              map[string]protocol.TokenUsageBreakdown
	turnReportedStarts         map[string]protocol.TokenUsageBreakdown
	turnBoundaryInvalid        map[string]bool
	responseSeen               map[string]bool
	turnTokenBaselines         map[string]protocol.TokenUsageBreakdown
	turnHasTokenBaseline       map[string]bool
	turnModels                 map[string]string
	turnGenerations            map[string]uint64
	turnResponseObserved       map[string]bool
	turnFallbackSelected       map[string]bool
	completedProviderTurns     map[string]bool
	updates                    chan streams.AgentEvent
	updatesDone                chan struct{}
	updatesMu                  sync.RWMutex
	updatesOnce                sync.Once
	noticeBinding              sessionNoticeBinding
	catalogHandshakeGeneration uint64
	catalogDiscovery           *sessioncatalog.Discovery
}

func NewAdapter(cfg *shared.Config, log *logger.Logger) *Adapter {
	if cfg == nil {
		cfg = &shared.Config{}
	}
	return &Adapter{
		cfg:                    cfg,
		log:                    log,
		completed:              make(map[string]struct{}),
		children:               make(map[string]childBinding),
		childStatuses:          make(map[string]string),
		earlyChildActivities:   make(map[string]string),
		backgrounds:            make(map[string]protocol.BackgroundTerminal),
		latestTokenTotals:      make(map[string]protocol.TokenUsageBreakdown),
		latestContextWindows:   make(map[string]int64),
		threadActiveTurn:       make(map[string]string),
		threadTurnOrder:        make(map[string][]string),
		turnSnapshots:          make(map[string]protocol.TokenUsageBreakdown),
		turnReportedStarts:     make(map[string]protocol.TokenUsageBreakdown),
		turnBoundaryInvalid:    make(map[string]bool),
		responseSeen:           make(map[string]bool),
		turnTokenBaselines:     make(map[string]protocol.TokenUsageBreakdown),
		turnHasTokenBaseline:   make(map[string]bool),
		turnModels:             make(map[string]string),
		turnGenerations:        make(map[string]uint64),
		turnResponseObserved:   make(map[string]bool),
		turnFallbackSelected:   make(map[string]bool),
		completedProviderTurns: make(map[string]bool),
		updates:                make(chan streams.AgentEvent, maxQueuedUpdates),
		updatesDone:            make(chan struct{}),
	}
}

func (a *Adapter) PrepareEnvironment() (map[string]string, error) { return nil, nil }
func (a *Adapter) PrepareCommandArgs() []string                   { return nil }

func (a *Adapter) Connect(stdin io.Writer, stdout io.Reader) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return protocol.ErrClosed
	}
	if a.client != nil {
		return errors.New("codex app-server adapter is already connected")
	}
	a.client = protocol.NewClient(stdin, stdout, protocol.Options{})
	a.client.SetNotificationHandler(a.handleNotification)
	a.client.SetRequestHandler(a.handleServerRequest)
	return nil
}

func (a *Adapter) Initialize(ctx context.Context) error {
	client := a.getClient()
	if client == nil {
		return errors.New("codex app-server adapter is not connected")
	}
	title := "Kandev"
	var response protocol.InitializeResponse
	if err := client.Call(ctx, protocol.MethodInitialize, protocol.InitializeParams{
		ClientInfo:   protocol.ClientInfo{Name: "kandev", Title: &title, Version: "1.0.0"},
		Capabilities: protocol.InitializeCapabilities{ExperimentalAPI: true},
	}, &response); err != nil {
		return fmt.Errorf("initialize Codex app-server: %w", err)
	}
	if err := client.Notify(ctx, protocol.MethodInitialized, struct{}{}); err != nil {
		return fmt.Errorf("complete Codex app-server initialization: %w", err)
	}
	models, err := a.fetchModels(ctx)
	if err != nil {
		return fmt.Errorf("read Codex model catalogue: %w", err)
	}
	name := strings.TrimSpace(response.UserAgent)
	if name == "" {
		name = "OpenAI Codex app-server"
	}
	a.mu.Lock()
	a.info = &AgentInfo{Name: name, Version: serverVersion}
	a.providerVersion = response.UserAgent
	a.models = models
	a.mu.Unlock()
	return nil
}

func (a *Adapter) GetAgentInfo() *AgentInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.info == nil {
		return nil
	}
	copy := *a.info
	return &copy
}

func (a *Adapter) NewSession(ctx context.Context, servers []agenttypes.McpServer) (string, error) {
	catalogGeneration := a.beginCatalogHandshake()
	catalogSuccess := false
	defer func() { a.finishCatalogHandshake(catalogGeneration, catalogSuccess) }()
	client := a.getClient()
	if client == nil {
		return "", errors.New("codex app-server adapter is not connected")
	}
	policy := any("on-request")
	if a.cfg.AutoApprove {
		policy = "never"
	}
	params := protocol.ThreadStartParams{
		CWD:            a.cfg.WorkDir,
		ApprovalPolicy: policy,
		Sandbox:        "workspace-write",
		Config:         codexConfig(servers),
	}
	var response protocol.ThreadStartResponse
	a.beginNoticeBinding()
	noticeThreadID := ""
	defer func() { a.finishNoticeBinding(noticeThreadID) }()
	if err := client.Call(ctx, protocol.MethodThreadStart, params, &response); err != nil {
		return "", fmt.Errorf("start Codex thread: %w", err)
	}
	if strings.TrimSpace(response.Thread.ID) == "" {
		return "", errors.New("start Codex thread: response omitted thread ID")
	}
	a.mu.Lock()
	a.threadID = response.Thread.ID
	a.turnID = ""
	a.resolveTurnStartLocked()
	a.children = make(map[string]childBinding)
	a.childStatuses = make(map[string]string)
	a.earlyChildActivities = make(map[string]string)
	a.backgrounds = make(map[string]protocol.BackgroundTerminal)
	a.backgroundSnapshotLoaded = false
	if response.Model != "" {
		a.modelID = response.Model
	}
	a.mu.Unlock()
	noticeThreadID = response.Thread.ID
	a.emit(streams.AgentEvent{Type: streams.EventTypeSessionStatus, SessionID: response.Thread.ID, SessionStatus: streams.SessionStatusNew})
	a.emitModelState()
	catalogSuccess = true
	return response.Thread.ID, nil
}

func (a *Adapter) LoadSession(ctx context.Context, threadID string, servers []agenttypes.McpServer) error {
	catalogGeneration := a.beginCatalogHandshake()
	catalogSuccess := false
	defer func() { a.finishCatalogHandshake(catalogGeneration, catalogSuccess) }()
	client := a.getClient()
	if client == nil {
		return errors.New("codex app-server adapter is not connected")
	}
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return errors.New("resume Codex thread: thread ID is required")
	}
	policy := any("on-request")
	if a.cfg.AutoApprove {
		policy = "never"
	}
	params := protocol.ThreadResumeParams{
		ThreadID:       threadID,
		CWD:            a.cfg.WorkDir,
		ApprovalPolicy: policy,
		Sandbox:        "workspace-write",
		Config:         codexConfig(servers),
	}
	var response protocol.ThreadStartResponse
	a.beginNoticeBinding()
	noticeThreadID := ""
	defer func() { a.finishNoticeBinding(noticeThreadID) }()
	if err := client.Call(ctx, protocol.MethodThreadResume, params, &response); err != nil {
		return fmt.Errorf("resume Codex thread %q: %w", threadID, err)
	}
	if response.Thread.ID != "" && response.Thread.ID != threadID {
		return errors.New("resume Codex thread: provider returned a different thread ID")
	}
	a.mu.Lock()
	a.threadID = threadID
	a.turnID = ""
	a.resolveTurnStartLocked()
	if response.Model != "" {
		a.modelID = response.Model
	}
	a.mu.Unlock()
	noticeThreadID = threadID
	a.restoreThreadBindings(ctx, threadID)
	a.refreshBackgroundTerminals(ctx, threadID)
	a.emit(streams.AgentEvent{Type: streams.EventTypeSessionStatus, SessionID: threadID, SessionStatus: streams.SessionStatusResumed})
	a.emitModelState()
	catalogSuccess = true
	return nil
}

// ForkSession creates a native child thread through a completed turn. It
// leaves this adapter bound to the source thread.
func (a *Adapter) ForkSession(ctx context.Context, sourceSessionID, completedTurnID string) (string, error) {
	a.mu.RLock()
	threadID, activeTurn := a.threadID, a.turnID
	activeChild := hasActiveChild(a.childStatuses, a.earlyChildActivities)
	activeBackground := len(a.backgrounds) != 0
	a.mu.RUnlock()
	if sourceSessionID == "" || sourceSessionID != threadID {
		return "", fmt.Errorf("%w: source does not match the active thread", protocol.ErrForkPrecondition)
	}
	if completedTurnID == "" {
		return "", fmt.Errorf("%w: a completed turn ID is required", protocol.ErrForkPrecondition)
	}
	if activeTurn != "" || activeChild || activeBackground {
		return "", fmt.Errorf("%w: thread must be idle without active background work", protocol.ErrForkPrecondition)
	}
	client := a.getClient()
	if client == nil {
		return "", fmt.Errorf("%w: app-server adapter is not connected", protocol.ErrForkPrecondition)
	}
	thread, err := client.ForkThread(ctx, protocol.ThreadForkParams{ThreadID: threadID, LastTurnID: &completedTurnID})
	if err != nil {
		return "", fmt.Errorf("fork Codex thread: %w", err)
	}
	return thread.ID, nil
}

func (a *Adapter) Prompt(ctx context.Context, message string, attachments []v1.MessageAttachment, generation uint64) error {
	if len(attachments) != 0 {
		return errors.New("codex app-server image and file attachments are not supported yet")
	}
	client := a.getClient()
	if client == nil {
		return errors.New("codex app-server adapter is not connected")
	}
	a.mu.Lock()
	threadID := a.threadID
	modelID := a.modelID
	if threadID == "" {
		a.mu.Unlock()
		return errNoActiveThread
	}
	if a.turnID != "" || a.promptPending {
		a.mu.Unlock()
		return errors.New("codex app-server thread already has an active turn")
	}
	if generation == 0 {
		a.turnSequence++
		generation = a.turnSequence
	}
	a.activeGeneration = generation
	a.promptPending = true
	a.turnStart = make(chan struct{})
	a.turnStartSeq++
	a.providerTurnStart = time.Now()
	a.mu.Unlock()
	input := []protocol.UserInput{{Type: "text", Text: message}}
	params := protocol.TurnStartParams{ThreadID: threadID, Input: input}
	if modelID != "" {
		params.Model = &modelID
	}
	go func() {
		var response protocol.TurnStartResponse
		if err := client.Call(ctx, protocol.MethodTurnStart, params, &response); err != nil {
			if flushErr := client.FlushInbound(context.Background()); flushErr != nil {
				a.log.Warn("failed to flush Codex events before turn error", zap.Error(flushErr))
			}
			a.emitTerminal(threadID, "", generation, err.Error(), streams.ReplyDispositionExcluded, false)
			return
		}
		if isTerminal(response.Turn.Status) {
			if err := client.FlushInbound(context.Background()); err != nil {
				a.log.Warn("failed to flush Codex events before turn completion", zap.Error(err))
			}
			a.emitTerminal(threadID, response.Turn.ID, generation, turnError(response.Turn), codexReplyDisposition(response.Turn.Status), false)
		}
	}()
	return nil
}

// resolveTurnStartLocked ends the interval in which turn/start was sent and its
// turn ID is unknown. The caller holds a.mu.
func (a *Adapter) resolveTurnStartLocked() {
	a.promptPending = false
	if a.turnStart != nil {
		close(a.turnStart)
		a.turnStart = nil
	}
}

// interruptibleTurn returns the active turn. A pending turn/start has no turn ID
// to interrupt yet, so it waits for that request to resolve. The waited start is
// identified by its sequence: if a later turn/start began meanwhile, the turn the
// caller targeted has ended and the current turn is not interrupted.
func (a *Adapter) interruptibleTurn(ctx context.Context) (threadID, turnID string, err error) {
	a.mu.RLock()
	threadID, turnID, turnStart, startSeq := a.threadID, a.turnID, a.turnStart, a.turnStartSeq
	a.mu.RUnlock()
	if turnID != "" || turnStart == nil {
		return threadID, turnID, nil
	}
	select {
	case <-turnStart:
	case <-a.updatesDone:
	case <-ctx.Done():
		return "", "", fmt.Errorf("wait for Codex turn start: %w", ctx.Err())
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.turnStartSeq != startSeq {
		return "", "", errTurnChangedBeforeInterrupt
	}
	return a.threadID, a.turnID, nil
}

func (a *Adapter) Cancel(ctx context.Context) error {
	threadID, turnID, err := a.interruptibleTurn(ctx)
	if err != nil {
		return err
	}
	if threadID == "" || turnID == "" {
		return errors.New("codex app-server has no active turn to interrupt")
	}
	client := a.getClient()
	if client == nil {
		return errors.New("codex app-server adapter is not connected")
	}
	return client.Call(ctx, protocol.MethodTurnInterrupt, protocol.TurnInterruptParams{ThreadID: threadID, TurnID: turnID}, nil)
}

func (a *Adapter) Updates() <-chan streams.AgentEvent { return a.updates }

func (a *Adapter) GetSessionID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.threadID
}

func (a *Adapter) GetOperationID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.turnID
}

func (a *Adapter) SetPermissionHandler(handler agenttypes.PermissionHandler) {
	a.mu.Lock()
	a.permission = handler
	a.mu.Unlock()
}

func (a *Adapter) SetUserInputRequestHandler(handler agenttypes.UserInputRequestHandler) {
	a.mu.Lock()
	a.userInputRequest = handler
	a.mu.Unlock()
}

func (a *Adapter) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	client := a.client
	backgroundCancel := a.backgroundCancel
	a.mu.Unlock()
	if backgroundCancel != nil {
		backgroundCancel()
	}
	var err error
	if client != nil {
		err = client.Close()
	}
	a.updatesOnce.Do(func() {
		close(a.updatesDone)
		a.updatesMu.Lock()
		close(a.updates)
		a.updatesMu.Unlock()
	})
	return err
}

func (a *Adapter) RequiresProcessKill() bool           { return a.cfg.RequiresProcessKill }
func (*Adapter) SupportsProviderTurnEndEvidence() bool { return true }

func (a *Adapter) SetModel(_ context.Context, modelID string) error {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return errors.New("codex model ID is required")
	}
	a.mu.Lock()
	a.modelID = modelID
	a.mu.Unlock()
	return nil
}

func (a *Adapter) GetSessionModelState() *streams.SessionModelState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return &streams.SessionModelState{
		CurrentModelID:       a.modelID,
		Models:               append([]streams.SessionModelInfo(nil), a.models...),
		ConfigOptionsSettled: true,
	}
}

func (a *Adapter) getClient() *protocol.Client {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.client
}

func (a *Adapter) fetchModels(ctx context.Context) ([]streams.SessionModelInfo, error) {
	choices, err := ReadModelCatalog(ctx, a.getClient())
	if err != nil {
		return nil, err
	}
	models := make([]streams.SessionModelInfo, 0, len(choices))
	for _, choice := range choices {
		models = append(models, streams.SessionModelInfo{ModelID: choice.ID, Name: choice.Name, Description: choice.Description})
	}
	return models, nil
}

func (a *Adapter) emitModelState() {
	state := a.GetSessionModelState()
	a.emit(streams.AgentEvent{
		Type:           streams.EventTypeSessionModels,
		SessionID:      a.GetSessionID(),
		CurrentModelID: state.CurrentModelID,
		SessionModels:  state.Models,
	})
}

func (a *Adapter) handleNotification(_ context.Context, method string, raw json.RawMessage) {
	if method == "warning" {
		a.handleSessionWarning(raw)
		return
	}
	// Usage frames can arrive after another prompt starts. They never own
	// prompt progress or the active turn used for interruption.
	switch method {
	case protocol.NotificationTokenUsage, protocol.NotificationRawResponse:
		a.handleUsageNotification(method, raw)
		return
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		return
	}
	threadID := stringField(params, "threadId")
	activeThreadID := a.GetSessionID()
	turnID := notificationTurnID(params)
	itemID := stringField(params, "itemId")
	if threadID == "" {
		threadID = activeThreadID
	}
	isRootThread := threadID == activeThreadID
	rootThreadID, parentToolCallID, _ := a.eventScope(threadID)
	switch method {
	case "turn/started":
		a.handleTurnStarted(threadID, rootThreadID, turnID, isRootThread)
	case "item/agentMessage/delta":
		a.emitTextDelta(params, rootThreadID, turnID, itemID, parentToolCallID, false)
	case "item/reasoning/summaryTextDelta", "item/reasoning/textDelta":
		a.emitTextDelta(params, rootThreadID, turnID, itemID, parentToolCallID, true)
	case "item/started":
		a.emitItem(params, rootThreadID, threadID, parentToolCallID, turnID, false)
	case "item/completed":
		a.emitItem(params, rootThreadID, threadID, parentToolCallID, turnID, true)
	case "turn/completed":
		a.handleTurnCompleted(params, threadID, rootThreadID, turnID, isRootThread)
	}
}

func (a *Adapter) handleTurnStarted(threadID, rootThreadID, turnID string, isRootThread bool) {
	a.beginProviderTurn(threadID, turnID)
	if !isRootThread {
		a.mu.Lock()
		if binding, ok := a.children[threadID]; ok {
			binding.activeTurnID = turnID
			a.children[threadID] = binding
		}
		a.mu.Unlock()
		a.emitChildStatus(threadID, childStatusRunning)
		return
	}
	a.mu.Lock()
	generation := a.activeGeneration
	if a.promptPending && turnID != "" {
		a.turnID = turnID
		a.resolveTurnStartLocked()
	}
	a.mu.Unlock()
	a.emit(streams.AgentEvent{Type: streams.EventTypeTurnStarted, SessionID: rootThreadID, OperationID: turnID, PromptGeneration: generation})
}

func (a *Adapter) emitTextDelta(params map[string]any, rootThreadID, turnID, itemID, parentToolCallID string, reasoning bool) {
	text := stringField(params, "delta")
	if text == "" {
		return
	}
	event := streams.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: rootThreadID, OperationID: turnID,
		ProtocolMessageID: itemID, ParentToolCallID: parentToolCallID, Role: "assistant", Text: text,
	}
	if reasoning {
		event.Type = streams.EventTypeReasoning
		event.ReasoningSummary = text
		event.Text = ""
	}
	a.emit(event)
}

func (a *Adapter) handleTurnCompleted(params map[string]any, threadID, rootThreadID, turnID string, isRootThread bool) {
	turn := decodedCompletedTurn(params, turnID)
	a.finalizeProviderTurn(threadID, turn.ID)
	if !isRootThread {
		a.emitChildStatus(threadID, turn.Status)
		return
	}
	a.emitTerminal(rootThreadID, turn.ID, 0, turnError(turn), codexReplyDisposition(turn.Status), true)
	go a.refreshBackgroundTerminals(context.Background(), rootThreadID)
}

func decodedCompletedTurn(params map[string]any, turnID string) protocol.Turn {
	var turn protocol.Turn
	if rawTurn, ok := params["turn"]; ok {
		if data, err := json.Marshal(rawTurn); err == nil {
			_ = json.Unmarshal(data, &turn)
		}
	}
	if turn.ID == "" {
		turn.ID = turnID
	}
	return turn
}

func (a *Adapter) emitItem(params map[string]any, rootThreadID, sourceThreadID, parentToolCallID, turnID string, completed bool) {
	item, ok := params["item"].(map[string]any)
	if !ok {
		return
	}
	itemType := stringField(item, "type")
	switch itemType {
	case "collabAgentToolCall":
		a.emitCollabToolCall(item, rootThreadID, turnID, completed)
		return
	case "subAgentActivity":
		a.emitSubagentActivity(item)
		return
	case "commandExecution":
		a.emitCommandExecution(item, rootThreadID, parentToolCallID, completed)
		return
	}
	if itemType == "" || itemType == "agentMessage" || itemType == "reasoning" || itemType == "userMessage" || itemType == "plan" {
		return
	}
	itemID := stringField(item, "id")
	name := itemType
	if rawName, ok := item["toolName"].(string); ok && rawName != "" {
		name = rawName
	}
	title := stringField(item, "title")
	status := "started"
	typeName := streams.EventTypeToolCall
	if completed {
		status = "completed"
		typeName = streams.EventTypeToolUpdate
	}
	event := streams.AgentEvent{Type: typeName, SessionID: rootThreadID, OperationID: turnID, ParentToolCallID: parentToolCallID, ToolCallID: itemID, ToolName: name, ToolTitle: title, ToolStatus: status}
	if itemType == "mcpToolCall" && itemID != "" {
		applyNativeMCP(&event, item)
	}
	if itemID == "" {
		event.ToolCallID = turnID + ":" + name
	}
	a.emit(event)
	_ = sourceThreadID
}

func (a *Adapter) emitTerminal(
	threadID, turnID string,
	generation uint64,
	message string,
	disposition streams.ReplyDisposition,
	providerTurnEndEvidence bool,
) {
	a.mu.Lock()
	if generation == 0 {
		generation = a.activeGeneration
	}
	key := turnID
	if key == "" {
		key = fmt.Sprintf("%s:%d", threadID, generation)
	}
	if _, exists := a.completed[key]; exists {
		a.mu.Unlock()
		return
	}
	a.completed[key] = struct{}{}
	if a.turnID == turnID {
		a.turnID = ""
	}
	if a.activeGeneration == generation {
		a.activeGeneration = 0
		a.resolveTurnStartLocked()
	}
	a.mu.Unlock()
	if message != "" {
		a.emit(streams.AgentEvent{
			Type: streams.EventTypeError, SessionID: threadID, OperationID: turnID,
			PromptGeneration: generation, Error: message, ReplyDisposition: streams.ReplyDispositionExcluded,
		})
	}
	a.emit(streams.AgentEvent{
		Type:                    streams.EventTypeComplete,
		SessionID:               threadID,
		OperationID:             turnID,
		PromptGeneration:        generation,
		ReplyDisposition:        disposition,
		ProviderTurnEndEvidence: providerTurnEndEvidence,
	})
}

// codexReplyDisposition preserves the root turn's native status as presentation
// evidence. Only an ordinary completed turn establishes success; interrupted,
// failed, cancelled and unknown statuses are excluded even without error text.
func codexReplyDisposition(status string) streams.ReplyDisposition {
	if strings.EqualFold(status, "completed") {
		return streams.ReplyDispositionCompleted
	}
	return streams.ReplyDispositionExcluded
}

func (a *Adapter) emit(event streams.AgentEvent) {
	event = streams.PrepareToolEvent(event)
	a.updatesMu.RLock()
	defer a.updatesMu.RUnlock()
	a.mu.RLock()
	closed := a.closed
	a.mu.RUnlock()
	if closed || a.updatesDone == nil {
		return
	}
	select {
	case a.updates <- event:
	case <-a.updatesDone:
	}
}

func codexConfig(servers []agenttypes.McpServer) map[string]any {
	if len(servers) == 0 {
		return nil
	}
	mcpServers := make(map[string]any, len(servers))
	for _, server := range servers {
		name := strings.TrimSpace(server.Name)
		if name == "" {
			continue
		}
		serverType := strings.ToLower(server.Type)
		if serverType == "sse" {
			continue
		}
		if _, exists := mcpServers[name]; exists {
			continue
		}
		entry := make(map[string]any)
		switch serverType {
		case "http", "streamable_http":
			entry["url"] = server.URL
			if len(server.Headers) != 0 {
				entry["http_headers"] = server.Headers
			}
		default:
			entry["command"] = server.Command
			entry["args"] = server.Args
			if len(server.Env) != 0 {
				entry["env"] = server.Env
			}
		}
		mcpServers[name] = entry
	}
	if len(mcpServers) == 0 {
		return nil
	}
	return map[string]any{"mcp_servers": mcpServers}
}

func stringField(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return value
}

func notificationTurnID(params map[string]any) string {
	if turnID := stringField(params, "turnId"); turnID != "" {
		return turnID
	}
	turn, _ := params["turn"].(map[string]any)
	return stringField(turn, "id")
}

func isTerminal(status string) bool {
	switch strings.ToLower(status) {
	case "completed", "failed", "interrupted", "cancelled":
		return true
	default:
		return false
	}
}

func turnError(turn protocol.Turn) string {
	if strings.EqualFold(turn.Status, "failed") && len(turn.Error) != 0 {
		var detail struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(turn.Error, &detail) == nil && detail.Message != "" {
			return detail.Message
		}
		return string(turn.Error)
	}
	return ""
}
