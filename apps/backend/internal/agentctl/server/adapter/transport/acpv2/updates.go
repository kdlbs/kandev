package acpv2

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	legacy "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type projection struct {
	mcpCalls                 map[string]mcpCallState
	trustedMCP               map[string]map[string]struct{}
	backgroundComplete       bool
	backgroundReported       string
	messages                 map[messageKey][]wire.ContentBlock
	tools                    map[string]wire.ToolCallUpdate
	toolPayloads             map[string]*streams.NormalizedPayload
	toolFileOrders           map[string][]string
	toolInputConflicts       map[string]bool
	toolFileEvidence         map[string]*streams.ModifyFilePayload
	terminals                map[string]terminalState
	children                 map[wire.SessionID]childReference
	subagents                map[wire.SessionID]subagentProjection
	backgroundWork           map[backgroundWorkKey]backgroundWorkRecord
	providerRunning          bool
	providerBackground       bool
	providerTerminals        []wire.TerminalID
	compactions              map[string]*streams.NormalizedPayload
	unsolicitedRunning       bool
	unsolicitedActivity      bool
	unsolicitedOtherActivity bool
	usage                    map[wire.SessionID]*usageProjection
	tokens                   turnTokens
	// rootModel is the latest model the root conversation is known to have used.
	rootModel string
}

type promptIdentity struct {
	generation   uint64
	submissionID string
}

func (i promptIdentity) available() bool { return i.generation != 0 }

func promptIdentityFromEvent(event *streams.AgentEvent) promptIdentity {
	if event == nil || event.PromptGeneration == 0 {
		return promptIdentity{}
	}
	return promptIdentity{generation: event.PromptGeneration, submissionID: event.DeliverySubmissionID}
}

type childReference struct {
	parent             wire.SessionID
	toolCallID         string
	origin             promptIdentity
	hasLaunchReference bool
	frozen             bool
}

type subagentProjection struct {
	update wire.SubagentUpdate
	// prompt and result are the latest texts exchanged with the parent session.
	prompt, result string
}

type messageKey struct {
	session wire.SessionID
	id      wire.MessageID
	kind    wire.SessionUpdateType
}

func (a *Adapter) handleUpdate(_ context.Context, notification wire.UpdateSessionNotification) error {
	defer a.updateOrder.noteHandled()
	a.logRawUpdate(notification)
	a.project(func(batch *eventBatch) {
		if a.ctx.Err() != nil {
			return
		}
		if attach := a.attach; attach != nil {
			a.stageUpdate(attach, notification)
		} else {
			a.projectUpdate(notification, batch, true, false)
		}
	})
	return nil
}

func (a *Adapter) logRawUpdate(notification wire.UpdateSessionNotification) {
	if !shared.ACPDebugEnabled() {
		return
	}
	rawData, err := json.Marshal(notification)
	if err != nil || len(rawData) == 0 {
		return
	}
	shared.LogRawEvent(shared.ProtocolACP, a.cfg.AgentID,
		string(notification.SessionID), "session_notification", rawData)
}

func (a *Adapter) stageUpdate(attach *sessionAttachment, notification wire.UpdateSessionNotification) {
	// The attached session stays live until the replacement commits. A state
	// replayed for the same session is history and carries no authority.
	if state, ok := notification.Update.Value.(*wire.StateUpdate); ok && notification.SessionID == a.session &&
		(attach.session != a.session || attach.replayed) {
		a.syncChildScopesLocked(state)
	}
	if attach.session == "" || attach.replayed {
		attach.live = append(attach.live, notification)
		return
	}
	if notification.Update.Type() == wire.UpdateReplayComplete && notification.SessionID == attach.session {
		attach.replayed = true
		close(attach.replay)
		return
	}
	if state, ok := notification.Update.Value.(*wire.StateUpdate); ok && notification.SessionID == attach.session {
		attach.state.recordProviderActivity(state)
	}
	if usage, ok := notification.Update.Value.(*wire.UsageUpdate); ok {
		if notification.SessionID == attach.session {
			a.mergeUsage(&attach.state, attach.session, usage)
		}
		return
	}
	a.projectEntity(&attach.state, attach.session, notification, nil)
}

func (a *Adapter) projectUpdate(
	notification wire.UpdateSessionNotification, batch *eventBatch, allowSynthetic, requireFreshCycle bool,
) {
	if update, ok := notification.Update.Value.(*wire.TokenUsageUpdate); ok {
		a.recordTokenUsageLocked(notification.SessionID, update)
		return
	}
	// While the scoped plugin owns an attributed scheduled run, its ordered
	// observations are the sole transcript producer for that run. Suppress
	// unsolicited ACP frames from the bound root session so the same native
	// content cannot project twice.
	if a.suppressesScheduledUnsolicitedUpdate(notification) {
		return
	}
	if allowSynthetic && a.cfg.AgentBackgroundWorkEnabled && a.cfg.AgentID == claudeShellAgentID {
		defer a.stampBackgroundActivity(batch, len(batch.events))
	}
	if notification.SessionID == a.session {
		before := len(batch.events)
		if a.projectRootUpdate(notification.Update.Value, batch, allowSynthetic, requireFreshCycle) {
			a.noteUnsolicitedForegroundActivity(
				notification, batch, before, len(batch.events) > before, allowSynthetic,
			)
			return
		}
	}
	before := len(batch.events)
	projected := a.projectEntity(&a.state, a.session, notification, batch)
	a.noteUnsolicitedForegroundActivity(notification, batch, before, projected, allowSynthetic)
}

func (a *Adapter) suppressesScheduledUnsolicitedUpdate(notification wire.UpdateSessionNotification) bool {
	return a.turn == nil && notification.SessionID == a.session &&
		a.scheduledOwnership != nil && a.scheduledOwnership.Active()
}

func (a *Adapter) projectRootUpdate(
	update wire.SessionUpdateValue, batch *eventBatch, allowSynthetic, requireFreshCycle bool,
) bool {
	switch value := update.(type) {
	case *wire.StateUpdate:
		a.projectRootState(value, batch, allowSynthetic, requireFreshCycle)
	case *wire.ConfigOptionUpdate:
		a.projectSettings(value.ConfigOptions, "", map[string]any{
			streams.ConfigOptionsSourceKey: streams.ConfigOptionsSourceProviderUpdate,
		}, batch)
	case *wire.AvailableCommandsUpdate:
		a.projectCommands(value.AvailableCommands, batch)
	case *wire.SessionInfoUpdate:
		a.projectSessionInfo(value, batch)
	case *wire.UsageUpdate:
		a.projectUsage(value, batch)
	case *wire.PlanUpdate:
		a.projectPlan(value.Plan, batch)
	default:
		return false
	}
	return true
}

// projectSessionInfo skips metadata-only updates, which carry nothing Kandev
// stores.
func (a *Adapter) projectSessionInfo(update *wire.SessionInfoUpdate, batch *eventBatch) {
	if !update.Title.IsSet() && !update.UpdatedAt.IsSet() {
		return
	}
	title, _ := update.Title.Get()
	updatedAt, _ := update.UpdatedAt.Get()
	batch.add(streams.AgentEvent{
		Type: streams.EventTypeSessionInfo, SessionID: string(a.session),
		SessionTitle: title, SessionUpdatedAt: updatedAt,
		TaskTitleCandidate: title != "" && !a.titleForwarded && a.info != nil &&
			shared.NativeTaskTitleQualified(a.cfg.AgentID, a.info.Info.Version),
	})
}

func (a *Adapter) projectRootState(update *wire.StateUpdate, batch *eventBatch, live, requireFreshCycle bool) {
	start := len(batch.events)
	a.state.recordProviderActivity(update)
	a.state.backgroundComplete = live && completeBackgroundList(update)
	a.projectBackgroundSnapshot(&a.state, a.session, update, batch)
	a.observeForeground(update, batch)
	if live {
		a.syncChildScopesLocked(update)
	}
	if live && a.turn == nil {
		a.state.tokens.observeState(update)
		a.observeUnsolicitedRootState(update, batch, requireFreshCycle)
	}
	if live && update.State == wire.StateIdle {
		a.emitBackgroundEvidenceWithoutDelta(batch, start)
	}
}

func (a *Adapter) noteUnsolicitedForegroundActivity(
	notification wire.UpdateSessionNotification, batch *eventBatch, before int,
	projected, allowSynthetic bool,
) {
	if !allowSynthetic || !projected || notification.SessionID != a.session ||
		a.turn != nil || len(batch.events) <= before {
		return
	}
	primary := batch.events[before]
	if compactionUpdateArmsUnsolicitedActivity(notification, &primary) {
		a.state.unsolicitedActivity = true
		return
	}
	if a.isUnsolicitedForegroundUpdate(notification) &&
		!unsolicitedBackgroundWork(&primary) {
		a.state.unsolicitedActivity = true
	}
	if a.unsolicitedUpdateIsOtherWork(notification, &primary) {
		a.state.unsolicitedOtherActivity = true
	}
}

func unsolicitedBackgroundWork(event *streams.AgentEvent) bool {
	return event != nil && event.NormalizedPayload != nil &&
		event.NormalizedPayload.BackgroundWork() != nil
}

// unsolicitedUpdateIsOtherWork classifies foreground content that makes an
// armed notification cycle more than provider maintenance. It is deliberately
// broader than isUnsolicitedForegroundUpdate, which decides whether an update
// may arm settlement by itself.
func (a *Adapter) unsolicitedUpdateIsOtherWork(
	notification wire.UpdateSessionNotification, event *streams.AgentEvent,
) bool {
	if event == nil || unsolicitedBackgroundWork(event) {
		return false
	}
	if event.NormalizedPayload != nil && event.NormalizedPayload.ContextCompaction() != nil {
		return false
	}
	switch notification.Update.Value.(type) {
	case *wire.MessageChunk, *wire.MessageUpdate:
		return true
	case *wire.PlanUpdate:
		return event.Type == streams.EventTypePlan || event.Type == streams.EventTypeAgentPlan
	case *wire.ToolCallUpdate, *wire.ToolCallContentChunk:
		return unsolicitedToolEventIsOtherWork(event)
	default:
		return false
	}
}

func unsolicitedToolEventIsOtherWork(event *streams.AgentEvent) bool {
	if event.ToolStatusMissing {
		return false
	}
	switch event.Type {
	case streams.EventTypeToolCall:
		return true
	case streams.EventTypeToolUpdate:
		status := toolStatus(event.ToolStatus)
		return status == toolStatusRunning || status == "started"
	default:
		return false
	}
}

// compactionUpdateArmsUnsolicitedActivity accepts a live root compaction's
// first projection or any update that reports it still in progress. A known
// compaction's terminal update cannot manufacture an idle completion.
func compactionUpdateArmsUnsolicitedActivity(
	notification wire.UpdateSessionNotification, event *streams.AgentEvent,
) bool {
	if _, ok := notification.Update.Value.(*wire.CompactionUpdate); !ok || event == nil {
		return false
	}
	if event.Type == streams.EventTypeToolCall {
		return true
	}
	if event.NormalizedPayload == nil {
		return false
	}
	compaction := event.NormalizedPayload.ContextCompaction()
	return compaction != nil && compaction.Status == v2CompactionStatusInProgress
}

func (a *Adapter) isUnsolicitedForegroundUpdate(
	notification wire.UpdateSessionNotification,
) bool {
	switch value := notification.Update.Value.(type) {
	case *wire.MessageChunk, *wire.MessageUpdate:
		return true
	case *wire.ToolCallUpdate:
		return toolUpdateReportsActiveStatus(value) &&
			!a.toolIsTerminalBound(notification.SessionID, value.ToolCallID)
	default:
		return false
	}
}

func toolUpdateReportsActiveStatus(update *wire.ToolCallUpdate) bool {
	if update == nil {
		return false
	}
	rawStatus, ok := update.Status.Get()
	if !ok {
		return false
	}
	status := toolStatus(rawStatus)
	return status == toolStatusRunning || status == "started"
}

func (a *Adapter) toolIsTerminalBound(session wire.SessionID, toolCallID wire.ToolCallID) bool {
	if toolCallID == "" {
		return false
	}
	toolID := entityID(session, toolCallID)
	if tool, ok := a.state.tools[toolID]; ok {
		content, _ := tool.Content.Get()
		for _, item := range content {
			if item.TerminalID != nil {
				return true
			}
		}
	}
	for _, terminal := range a.state.terminals {
		if terminal.sourceCallID == toolID {
			return true
		}
	}
	return false
}

// settleUnsolicitedNotification closes one agent-started notification turn
// after its live provider activity reaches an explicit idle boundary. It never
// runs while a foreground prompt turn owns completion. Completion requires the
// activity flag, and a refusal without output requires an observed running
// state, so duplicate or stale idle frames cannot manufacture a turn.
// Frames evaluated during reconnect commit also require a fresh running
// boundary after replay_complete.
func (a *Adapter) settleUnsolicitedNotification(
	update *wire.StateUpdate, batch *eventBatch, requireFreshCycle bool,
) {
	if update == nil || update.State != wire.StateIdle ||
		(requireFreshCycle && !a.state.unsolicitedRunning) {
		return
	}
	reason, ok := update.StopReason.Get()
	refused := reason == wire.StopReasonError && a.state.unsolicitedRunning && !a.state.unsolicitedActivity
	if !a.state.unsolicitedActivity && !refused {
		return
	}
	if !ok || (reason != wire.StopReasonError && !syntheticNotificationStopReason(reason)) {
		return
	}
	maintenanceOnly := !a.state.unsolicitedOtherActivity && !refused
	a.state.unsolicitedRunning = false
	a.state.unsolicitedActivity = false
	a.state.unsolicitedOtherActivity = false
	data := map[string]any{
		"stop_reason":                         string(reason),
		streams.AgentEventDataSynthetic:       true,
		streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
	}
	a.addBackgroundActivity(data)
	if maintenanceOnly {
		data[streams.AgentEventDataMaintenanceOnly] = true
	}
	event := streams.AgentEvent{
		Type:                    streams.EventTypeComplete,
		SessionID:               string(a.session),
		Data:                    data,
		ReplyDisposition:        streams.ReplyDispositionExcluded,
		ProviderTurnEndEvidence: true,
	}
	if reason == wire.StopReasonError {
		event.Type = streams.EventTypeError
		event.ProviderError = a.stateProviderErrorLocked(update)
		event.Error = streams.ACPForegroundFailureMessage
	}
	event.Usage, event.CurrentModelID = a.terminalObservationLocked(a.session, nil)
	batch.add(event)
}

func liveRootState(state wire.SessionState) bool {
	return state == wire.StateRunning || state == wire.StateRequiresAction
}

func (a *Adapter) observeUnsolicitedRootState(
	update *wire.StateUpdate, batch *eventBatch, requireFreshCycle bool,
) {
	if update == nil {
		return
	}
	if liveRootState(update.State) {
		// Armed activity survives frame reordering until an explicit idle
		// settles it. Only unarmed per-cycle classification resets when a new
		// live cycle starts; repeated live frames keep current-cycle work.
		if !a.state.unsolicitedRunning && !a.state.unsolicitedActivity {
			a.state.unsolicitedOtherActivity = false
		}
		a.state.unsolicitedRunning = true
		a.openInteractionScopeLocked(a.session)
		return
	}
	if update.State == wire.StateIdle {
		a.retireInteractionScopeLocked("idle")
		a.settleUnsolicitedNotification(update, batch, requireFreshCycle)
		if !a.state.unsolicitedActivity {
			a.state.unsolicitedOtherActivity = false
		}
		a.state.unsolicitedRunning = false
	}
}

func (a *Adapter) openInteractionScopeLocked(root wire.SessionID) {
	if a.turn != nil || a.scope != nil || root == "" || a.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.scope = &interactionScope{root: root, ctx: ctx, cancel: cancel}
}

func (a *Adapter) retireInteractionScopeLocked(reason string) {
	scope := a.scope
	if scope == nil {
		return
	}
	a.scope = nil
	scope.cancel()
	a.logInteractionCancelled("scope", reason)
}

func syntheticNotificationStopReason(reason wire.StopReason) bool {
	switch reason {
	case wire.StopReasonEndTurn, wire.StopReasonCancelled, wire.StopReasonRefusal,
		wire.StopReasonMaxTokens, wire.StopReasonMaxTurnRequests:
		return true
	default:
		return false
	}
}

func (a *Adapter) projectEntity(
	state *projection, root wire.SessionID, notification wire.UpdateSessionNotification, batch *eventBatch,
) bool {
	session := notification.SessionID
	parent := state.children[session].toolCallID
	if root == "" || (session != root && parent == "") {
		return false
	}
	event := streams.AgentEvent{SessionID: string(root), ParentToolCallID: parent}
	live := batch != nil
	if live && a.turn != nil {
		event.PromptGeneration = a.turn.generation
		event.DeliverySubmissionID = a.turn.submissionID
	}
	var projected bool
	switch update := notification.Update.Value.(type) {
	case *wire.MessageChunk:
		key := makeMessageKey(session, update.MessageID, update.Kind)
		projected = a.projectMessage(state, key, []wire.ContentBlock{update.Content}, true, &event, batch)
	case *wire.MessageUpdate:
		key := makeMessageKey(session, update.MessageID, update.Kind)
		if update.Content.IsSet() {
			content, _ := update.Content.Get()
			projected = a.projectMessage(state, key, content, false, &event, batch)
		}
	case *wire.ToolCallUpdate:
		if a.projectMCPStartupWarning(session, update, &event) {
			projected = true
			break
		}
		projected = a.projectTool(state, session, *update, nil, &event, live)
	case *wire.ToolCallContentChunk:
		projected = a.projectTool(state, session, wire.ToolCallUpdate{ToolCallID: update.ToolCallID}, &update.Content, &event, live)
	case *wire.TerminalUpdate:
		projected = a.projectTerminalUpdate(state, session, *update, "", &event, live)
	case *wire.TerminalOutputChunk:
		projected = a.projectTerminalUpdate(state, session, wire.TerminalUpdate{TerminalID: update.TerminalID}, update.Data, &event, live)
	case *wire.SubagentUpdate:
		projected = a.projectSubagentUpdate(state, session, update, &event, live)
	case *wire.SessionMessage:
		projected = a.projectSubagentMessage(state, session, update, &event, live)
	case *wire.CompactionUpdate:
		projected = a.projectCompaction(state, session, update, &event)
	case *wire.CompactionSummaryChunk:
		projected = a.projectCompactionSummary(state, session, update, &event)
	case *wire.Notice:
		projected = a.projectNotice(update, &event)
	}
	if projected && live {
		batch.add(event)
	}
	// A terminal frame without an entry of its own still reports background work.
	if live && (projected || isTerminalFrame(notification)) {
		a.projectBackgroundEntityUpdate(state, session, notification, batch)
	}
	return projected && live
}

func makeMessageKey(session wire.SessionID, id wire.MessageID, kind wire.SessionUpdateType) messageKey {
	return messageKey{session: session, id: id, kind: wire.SessionUpdateType(strings.TrimSuffix(string(kind), "_chunk"))}
}

func (a *Adapter) projectMessage(
	state *projection, key messageKey, content []wire.ContentBlock, appendChunk bool, event *streams.AgentEvent, batch *eventBatch,
) bool {
	if key.id == "" {
		return false
	}
	if state.messages == nil {
		state.messages = make(map[messageKey][]wire.ContentBlock)
	}
	oldBlocks, known := state.messages[key]
	if appendChunk {
		state.messages[key] = append(oldBlocks, content...)
	} else {
		state.messages[key] = content
	}
	if key.kind == wire.UpdateUserMessage {
		if batch != nil && !known && a.turn != nil && key.session == a.turn.session && a.turn.userMessage == "" {
			a.turn.userMessage = string(key.id)
			a.settleTurn(a.turn, batch)
		}
		return false
	}
	if batch == nil {
		return false
	}
	return setMessageEvent(key, oldBlocks, content, appendChunk, event)
}

func setMessageEvent(
	key messageKey, previous, content []wire.ContentBlock, appendChunk bool, event *streams.AgentEvent,
) bool {
	text := textContent(content)
	if key.kind == wire.UpdateAgentMessage {
		event.ContentBlocks = newMessageImages(previous, content, appendChunk)
	}
	if !appendChunk {
		old := textContent(previous)
		if suffix, ok := strings.CutPrefix(text, old); ok {
			text = suffix
		} else {
			event.ReplaceMessageContent = true
		}
	}
	if text == "" && !event.ReplaceMessageContent && len(event.ContentBlocks) == 0 {
		return false
	}
	event.ProtocolMessageID = entityID(key.session, string(key.id))
	if key.kind == wire.UpdateAgentThought {
		event.Type, event.ReasoningText = streams.EventTypeReasoning, text
	} else {
		event.Type, event.Text = streams.EventTypeMessageChunk, text
		event.Role = "assistant"
	}
	return true
}

func textContent(content []wire.ContentBlock) string {
	var text strings.Builder
	for _, block := range content {
		if block.Type == "text" {
			text.WriteString(valueOrZero(block.Text))
		}
	}
	return text.String()
}

func entityID[T ~string](session wire.SessionID, id T) string {
	return strconv.Quote(string(session)) + ":" + string(id)
}

func (a *Adapter) stateProviderErrorLocked(update *wire.StateUpdate) *streams.ProviderError {
	if update.Error == nil {
		return nil
	}
	var data any
	if len(update.Error.Data) > 0 && json.Unmarshal(update.Error.Data, &data) != nil {
		data = nil
	}
	providerID, modelID := a.providerErrorContextLocked()
	diagnostic := legacy.ProviderErrorFromError(&acp.RequestError{
		Code: update.Error.Code, Message: update.Error.Message, Data: data,
	}, providerID, modelID)
	if !diagnostic.Valid() {
		return nil
	}
	return diagnostic
}

func (a *Adapter) observeForeground(update *wire.StateUpdate, batch *eventBatch) {
	turn := a.turn
	if turn == nil {
		return
	}
	reason, _ := update.StopReason.Get()
	if !turn.terminal {
		turn.tokens.observeState(update)
	}
	wasTerminal := turn.terminal
	turn.observeState(string(update.State), string(reason))
	// The first terminal state owns the diagnostic even if acknowledgement arrives later.
	if !wasTerminal && turn.terminal && reason == wire.StopReasonError {
		turn.providerError = a.stateProviderErrorLocked(update)
	}
	if turn.active {
		a.signalTurnStarted(turn)
	}
	a.settleTurn(turn, batch)
}

func (a *Adapter) projectPlan(plan wire.Plan, batch *eventBatch) {
	event := streams.AgentEvent{Type: streams.EventTypePlan, SessionID: string(a.session)}
	switch plan.Type {
	case "items":
		for _, entry := range valueOrZero(plan.Entries) {
			event.PlanEntries = append(event.PlanEntries, streams.PlanEntry{
				Description: entry.Content, Priority: entry.Priority, Status: entry.Status,
			})
		}
	case "markdown":
		event.Type, event.PlanContent = streams.EventTypeAgentPlan, valueOrZero(plan.Content)
	default:
		return
	}
	batch.add(event)
}
