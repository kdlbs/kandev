package acp

import (
	"encoding/json"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

const (
	grokSessionNotificationMethod = "_x.ai/session_notification"

	grokSubagentSpawnedUpdate  = "subagent_spawned"
	grokSubagentFinishedUpdate = "subagent_finished"

	grokTaskCallIDMetaKey = "taskCallId"
	grokSubagentProvider  = "grok"

	maxGrokPendingChildFrames = 32
	maxGrokPendingChildBytes  = 64 << 10
)

type grokSessionNotification struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		SessionUpdate   string `json:"sessionUpdate"`
		SubagentID      string `json:"subagent_id"`
		ParentSessionID string `json:"parent_session_id"`
		ChildSessionID  string `json:"child_session_id"`
		SubagentType    string `json:"subagent_type"`
		Description     string `json:"description"`
		Model           string `json:"model"`
		Status          string `json:"status"`
		ToolCalls       *int   `json:"tool_calls"`
		Turns           int    `json:"turns"`
		DurationMs      int64  `json:"duration_ms"`
		TokensUsed      int64  `json:"tokens_used"`
		Output          string `json:"output"`
		WillWake        bool   `json:"will_wake"`
	} `json:"update"`

	rootSessionID    string
	nativeGeneration uint64
	promptGeneration uint64
}

func (n grokSessionNotification) childSessionID() string {
	if n.Update.ChildSessionID != "" {
		return n.Update.ChildSessionID
	}
	return n.Update.SubagentID
}

type grokChildTracker struct {
	rootSessionID    string
	nativeGeneration uint64
	children         map[string]*grokChild
	byCall           map[string]*grokChild
	cards            map[string]*grokCardState
	foreign          map[string]struct{}
}

// markForeign reports whether sessionID is a newly seen unknown session. The
// set is bounded so an agent cannot grow it without limit.
func (t *grokChildTracker) markForeign(sessionID string) bool {
	if _, seen := t.foreign[sessionID]; seen || len(t.foreign) >= maxGrokPendingChildFrames {
		return false
	}
	t.foreign[sessionID] = struct{}{}
	return true
}

type grokChild struct {
	sessionID       string
	agentID         string
	callID          string
	bound           bool
	parentSessionID string
	description     string
	subagentType    string
	model           string
	spawnSeen       bool
	startedAt       time.Time
	pending         []grokPendingFrame
	pendingBytes    int
	droppedOverflow int
	overflowLogged  bool
	finish          *grokFinishState
	finishEmitted   bool
}

type grokPendingFrame struct {
	notif            acp.SessionNotification
	promptGeneration uint64
	size             int
}

type grokFinishState struct {
	status      string
	state       streams.RunState
	resultText  string
	durationMs  int64
	toolCalls   *int
	totalTokens int64
}

type grokCardState struct {
	payload          *streams.NormalizedPayload
	toolName         string
	toolTitle        string
	toolStatus       string
	parentToolCallID string
	promptGeneration uint64
}

type grokBindResult struct {
	cardEvent   *AgentEvent
	pending     []grokPendingFrame
	finishEvent *AgentEvent
}

func newGrokChildTracker(root string, generation uint64) *grokChildTracker {
	return &grokChildTracker{
		rootSessionID:    root,
		nativeGeneration: generation,
		children:         make(map[string]*grokChild),
		byCall:           make(map[string]*grokChild),
		cards:            make(map[string]*grokCardState),
		foreign:          make(map[string]struct{}),
	}
}

func grokSubagentCapabilities() streams.WorkloadCapabilities {
	return streams.WorkloadCapabilities{
		Discovery:  "events_only",
		Output:     streams.WorkloadOutputNone,
		Transcript: true,
	}
}

// clearGrokChildrenLocked drops all child bindings and pending frames. A
// nonempty nextRoot names the successor root while the native transition is
// publishing its session identity.
func (a *Adapter) clearGrokChildrenLocked(nextRoot string) {
	if tracker := a.grokChildren; tracker != nil {
		a.logGrokPendingDroppedLocked(tracker)
	}
	a.grokChildren = nil
	if a.agentID == grokAgentID && nextRoot != "" {
		a.grokReplacementRoot = nextRoot
		return
	}
	a.grokReplacementRoot = ""
}

func (a *Adapter) logGrokPendingDroppedLocked(tracker *grokChildTracker) {
	for id, child := range tracker.children {
		if child.bound || len(child.pending) == 0 || child.overflowLogged {
			continue
		}
		a.logDroppedGrokChildFrames(id, len(child.pending))
	}
}

func (a *Adapter) logDroppedGrokChildFrames(sessionID string, count int) {
	if a.logger == nil || sessionID == "" || count <= 0 {
		return
	}
	a.logger.Warn("dropping Grok child notification frames",
		zap.String("session_id", sessionID),
		zap.Int("count", count))
}

func (a *Adapter) grokRootSessionLocked() (string, bool) {
	trackerValid := a.grokChildren != nil &&
		a.grokChildren.nativeGeneration == a.nativeGeneration &&
		a.grokChildren.rootSessionID != ""
	if a.isLoadingSession {
		if a.loadingSessionID != "" {
			return a.loadingSessionID, true
		}
		if trackerValid {
			return a.grokChildren.rootSessionID, true
		}
		if a.sessionID != "" {
			return a.sessionID, true
		}
		return "", false
	}
	// The successor's ID is unknown until session/new returns, so its first
	// frames must not be judged against the outgoing root.
	if a.sessionCreationPending {
		return "", false
	}
	if a.grokReplacementRoot != "" {
		return a.grokReplacementRoot, true
	}
	if trackerValid && a.sessionID == a.grokChildren.rootSessionID {
		return a.sessionID, true
	}
	if a.sessionID != "" {
		return a.sessionID, true
	}
	if trackerValid {
		return a.grokChildren.rootSessionID, true
	}
	return "", false
}

func (a *Adapter) ensureGrokTrackerLocked(root string) *grokChildTracker {
	if a.grokChildren != nil && a.grokChildren.rootSessionID == root &&
		a.grokChildren.nativeGeneration == a.nativeGeneration {
		return a.grokChildren
	}
	if existing := a.grokChildren; existing != nil {
		a.logGrokPendingDroppedLocked(existing)
	}
	tracker := newGrokChildTracker(root, a.nativeGeneration)
	a.grokChildren = tracker
	return tracker
}

func (a *Adapter) enqueueGrokSessionNotification(params json.RawMessage) {
	if a == nil || a.agentID != grokAgentID || len(params) == 0 {
		return
	}
	work, ok := decodeGrokSessionNotification(params)
	if !ok {
		return
	}
	a.mu.RLock()
	root, known := a.grokRootSessionLocked()
	closed := a.closed
	generation := a.nativeGeneration
	hasLifetime := a.lifetimeCtx != nil
	a.mu.RUnlock()
	if closed || !hasLifetime || !known || root == "" || work.SessionID != root {
		return
	}
	work.rootSessionID = root
	work.nativeGeneration = generation
	work.promptGeneration = a.currentPromptGeneration()
	weight := a.chargeableNotificationBytes(len(params))
	a.admitNotifWork(notifWork{grokNotification: &work, weight: weight})
}

func decodeGrokSessionNotification(params json.RawMessage) (grokSessionNotification, bool) {
	var work grokSessionNotification
	if json.Unmarshal(params, &work) != nil || work.SessionID == "" {
		return grokSessionNotification{}, false
	}
	switch work.Update.SessionUpdate {
	case grokSubagentSpawnedUpdate, grokSubagentFinishedUpdate:
		return work, true
	default:
		return grokSessionNotification{}, false
	}
}

func (a *Adapter) handleGrokSessionNotification(work grokSessionNotification) {
	a.mu.Lock()
	if a.closed || a.agentID != grokAgentID {
		a.mu.Unlock()
		return
	}
	root, known := a.grokRootSessionLocked()
	if !known || root == "" || work.SessionID != root || work.rootSessionID != root ||
		work.nativeGeneration != a.nativeGeneration {
		a.mu.Unlock()
		return
	}
	tracker := a.ensureGrokTrackerLocked(root)
	var events []AgentEvent
	switch work.Update.SessionUpdate {
	case grokSubagentSpawnedUpdate:
		events = a.observeGrokSpawnLocked(tracker, root, work)
	case grokSubagentFinishedUpdate:
		events = a.observeGrokFinishLocked(tracker, root, work)
	}
	a.mu.Unlock()
	for i := range events {
		a.sendUpdate(events[i])
	}
}

func (a *Adapter) observeGrokSpawnLocked(
	tracker *grokChildTracker, root string, work grokSessionNotification,
) []AgentEvent {
	update := work.Update
	childID := work.childSessionID()
	if childID == "" || childID == root {
		return nil
	}
	if update.ParentSessionID != "" && update.ParentSessionID != root {
		return nil
	}
	child := tracker.children[childID]
	if child == nil {
		child = &grokChild{
			sessionID:       childID,
			parentSessionID: root,
			startedAt:       time.Now().UTC(),
		}
		tracker.children[childID] = child
	}
	if update.SubagentID != "" {
		child.agentID = update.SubagentID
	}
	if update.Description != "" {
		child.description = update.Description
	}
	if update.SubagentType != "" {
		child.subagentType = update.SubagentType
	}
	if update.Model != "" {
		child.model = update.Model
	}
	child.spawnSeen = true
	if child.startedAt.IsZero() {
		child.startedAt = time.Now().UTC()
	}
	var events []AgentEvent
	if child.bound {
		if card := tracker.cards[child.callID]; card != nil &&
			applyGrokChildMetadata(card.payload.SubagentTask(), child) {
			card.payload = card.payload.Snapshot()
			events = append(events, grokCardEvent(root, child.callID, card, work.promptGeneration, "", nil))
		}
	}
	if child.finish == nil {
		observation := a.grokSpawnObservationLocked(tracker, root, child)
		events = append(events, AgentEvent{
			Type:             streams.EventTypeBackgroundWorkUpdated,
			SessionID:        root,
			PromptGeneration: work.promptGeneration,
			BackgroundWork:   observation,
		})
	}
	return events
}

func (a *Adapter) observeGrokFinishLocked(
	tracker *grokChildTracker, root string, work grokSessionNotification,
) []AgentEvent {
	update := work.Update
	childID := work.childSessionID()
	if childID == "" || childID == root {
		return nil
	}
	child := tracker.children[childID]
	if child == nil {
		child = &grokChild{
			sessionID:       childID,
			parentSessionID: root,
			startedAt:       time.Now().UTC(),
		}
		tracker.children[childID] = child
	}
	if update.SubagentID != "" {
		child.agentID = update.SubagentID
	}
	if update.Description != "" && child.description == "" {
		child.description = update.Description
	}
	finish := &grokFinishState{
		status:     "unknown",
		state:      streams.RunStateUnknown,
		resultText: update.Output,
		durationMs: update.DurationMs,
	}
	if update.Status == toolStatusCompleted {
		finish.status = toolStatusCompleted
		finish.state = streams.RunStateCompleted
	}
	if update.ToolCalls != nil {
		count := *update.ToolCalls
		finish.toolCalls = &count
	}
	if update.TokensUsed > 0 {
		finish.totalTokens = update.TokensUsed
	}
	child.finish = finish
	if child.finishEmitted {
		return nil
	}
	if !child.bound {
		return []AgentEvent{{
			Type:             streams.EventTypeBackgroundWorkUpdated,
			SessionID:        root,
			PromptGeneration: work.promptGeneration,
			BackgroundWork:   a.grokFinishObservationLocked(tracker, root, child),
		}}
	}
	event, ok := a.buildGrokFinishEventLocked(root, tracker, child, work.promptGeneration)
	if !ok {
		return nil
	}
	return []AgentEvent{event}
}

func (a *Adapter) grokSpawnObservationLocked(
	tracker *grokChildTracker, root string, child *grokChild,
) *streams.WorkloadRunObservation {
	observation := &streams.WorkloadRunObservation{
		SessionID:    root,
		WorkID:       child.sessionID,
		RunID:        child.sessionID,
		Kind:         streams.WorkloadKindSubagent,
		Title:        grokChildTitleLocked(tracker, child),
		State:        streams.RunStateRunning,
		SourceCallID: child.callID,
		Capabilities: grokSubagentCapabilities(),
	}
	if !child.startedAt.IsZero() {
		started := child.startedAt
		observation.StartedAt = &started
	}
	return observation
}

func (a *Adapter) grokFinishObservationLocked(
	tracker *grokChildTracker, root string, child *grokChild,
) *streams.WorkloadRunObservation {
	observation := &streams.WorkloadRunObservation{
		SessionID:    root,
		WorkID:       child.sessionID,
		RunID:        child.sessionID,
		Kind:         streams.WorkloadKindSubagent,
		Title:        grokChildTitleLocked(tracker, child),
		State:        child.finish.state,
		SourceCallID: child.callID,
		Capabilities: grokSubagentCapabilities(),
	}
	if !child.startedAt.IsZero() {
		started := child.startedAt
		observation.StartedAt = &started
	}
	if child.finish.state.IsTerminal() {
		finished := time.Now().UTC()
		observation.FinishedAt = &finished
	}
	return observation
}

func grokChildTitleLocked(tracker *grokChildTracker, child *grokChild) string {
	if child == nil {
		return ""
	}
	if child.description != "" {
		return child.description
	}
	if tracker == nil {
		return ""
	}
	card := tracker.cards[child.callID]
	if card == nil || card.payload == nil || card.payload.SubagentTask() == nil {
		return ""
	}
	return card.payload.SubagentTask().Description
}

func (a *Adapter) buildGrokFinishEventLocked(
	root string, tracker *grokChildTracker, child *grokChild, promptGeneration uint64,
) (AgentEvent, bool) {
	if child == nil || child.finish == nil || child.callID == "" {
		return AgentEvent{}, false
	}
	card := tracker.cards[child.callID]
	if card == nil || card.payload == nil || card.payload.SubagentTask() == nil {
		payload := streams.NewSubagentTask(child.description, "", "")
		payload.SubagentTask().Provider = grokSubagentProvider
		card = &grokCardState{
			payload:    payload,
			toolName:   grokSubagentToolName,
			toolTitle:  child.description,
			toolStatus: toolStatusComplete,
		}
		tracker.cards[child.callID] = card
	}
	payload := card.payload.Snapshot()
	task := payload.SubagentTask()
	if task == nil {
		return AgentEvent{}, false
	}
	applyGrokChildMetadata(task, child)
	applyGrokFinishToTask(task, child.finish)
	card.payload = payload.Snapshot()
	card.toolStatus = toolStatusComplete
	if card.toolTitle == "" {
		card.toolTitle = child.description
	}
	child.finishEmitted = true
	observation := a.grokFinishObservationLocked(tracker, root, child)
	return grokCardEvent(root, child.callID, card, promptGeneration, toolStatusComplete, observation), true
}

func grokCardEvent(
	root, callID string,
	card *grokCardState,
	promptGeneration uint64,
	status string,
	observation *streams.WorkloadRunObservation,
) AgentEvent {
	if status == "" {
		status = card.toolStatus
	}
	if status == "" {
		status = toolStatusInProgress
	}
	toolName := card.toolName
	if toolName == "" {
		toolName = grokSubagentToolName
	}
	title := card.toolTitle
	if title == "" && card.payload != nil && card.payload.SubagentTask() != nil {
		title = card.payload.SubagentTask().Description
	}
	return AgentEvent{
		Type:              streams.EventTypeToolUpdate,
		SessionID:         root,
		ToolCallID:        callID,
		ParentToolCallID:  card.parentToolCallID,
		ToolName:          toolName,
		ToolTitle:         title,
		ToolStatus:        status,
		NormalizedPayload: card.payload.Snapshot(),
		BackgroundWork:    observation,
		PromptGeneration:  promptGeneration,
	}
}

func applyGrokChildMetadata(task *streams.SubagentTaskPayload, child *grokChild) bool {
	if task == nil || child == nil {
		return false
	}
	changed := false
	if child.sessionID != "" && task.ChildSessionID != child.sessionID {
		task.ChildSessionID = child.sessionID
		changed = true
	}
	if child.agentID != "" && task.AgentID != child.agentID {
		task.AgentID = child.agentID
		changed = true
	}
	if child.description != "" && task.Description == "" {
		task.Description = child.description
		changed = true
	}
	if child.subagentType != "" && task.SubagentType != child.subagentType {
		task.SubagentType = child.subagentType
		changed = true
	}
	if child.model != "" && task.Model != child.model {
		task.Model = child.model
		changed = true
	}
	if task.Provider == "" {
		task.Provider = grokSubagentProvider
		changed = true
	}
	return changed
}

func applyGrokFinishToTask(task *streams.SubagentTaskPayload, finish *grokFinishState) {
	if task == nil || finish == nil {
		return
	}
	task.Status = finish.status
	if finish.resultText != "" {
		task.ResultText = finish.resultText
	}
	if finish.durationMs > 0 {
		task.DurationMs = finish.durationMs
	}
	if finish.toolCalls != nil {
		count := *finish.toolCalls
		task.ToolUseCount = &count
	}
	if finish.totalTokens > 0 {
		task.TotalTokens = finish.totalTokens
	}
}

// grokFailedLaunchState maps a launch call that ended without starting or
// completing its agent, which no finish notification follows.
func grokFailedLaunchState(status string) (streams.RunState, bool) {
	switch status {
	case toolStatusError, toolStatusErrored:
		return streams.RunStateFailed, true
	case toolStatusCancelled:
		return streams.RunStateInterrupted, true
	default:
		return "", false
	}
}

// trackGrokRootEvent keeps the current launch card snapshot for extension
// events that arrive without a call ID.
func (a *Adapter) trackGrokRootEvent(event *AgentEvent) {
	if a.agentID != grokAgentID || event == nil || event.NormalizedPayload == nil ||
		event.ToolCallID == "" {
		return
	}
	task := event.NormalizedPayload.SubagentTask()
	if task == nil || task.Provider != grokSubagentProvider {
		return
	}
	a.mu.Lock()
	root := event.SessionID
	if root == "" {
		root, _ = a.grokRootSessionLocked()
	}
	if root == "" {
		a.mu.Unlock()
		return
	}
	tracker := a.ensureGrokTrackerLocked(root)
	a.settleGrokRootEventLocked(tracker, root, task, event)
	card := tracker.cards[event.ToolCallID]
	if card == nil {
		card = &grokCardState{}
		tracker.cards[event.ToolCallID] = card
	}
	card.payload = event.NormalizedPayload.Snapshot()
	card.toolName = event.ToolName
	if card.toolName == "" {
		card.toolName = grokSubagentToolName
	}
	card.toolTitle = event.ToolTitle
	card.toolStatus = event.ToolStatus
	card.parentToolCallID = event.ParentToolCallID
	card.promptGeneration = event.PromptGeneration
	a.mu.Unlock()
}

// settleGrokRootEventLocked adds the child's metadata and outcome to its launch
// event, and reports each outcome as background work once. Caller holds a.mu.
func (a *Adapter) settleGrokRootEventLocked(
	tracker *grokChildTracker, root string, task *streams.SubagentTaskPayload, event *AgentEvent,
) {
	child := tracker.byCall[event.ToolCallID]
	if child == nil {
		return
	}
	applyGrokChildMetadata(task, child)
	if child.finish != nil {
		applyGrokFinishToTask(task, child.finish)
		if !child.finishEmitted && event.Type == streams.EventTypeToolUpdate {
			event.BackgroundWork = a.grokFinishObservationLocked(tracker, root, child)
			child.finishEmitted = true
		}
		return
	}
	if state, failed := grokFailedLaunchState(event.ToolStatus); failed {
		child.finish = &grokFinishState{status: event.ToolStatus, state: state}
		child.finishEmitted = true
		event.BackgroundWork = a.grokFinishObservationLocked(tracker, root, child)
	}
}

// applyGrokLaunchDetachedFallbackLocked classifies a completed launch without
// SubagentCompleted output as detached even when rawOutput carries no result map.
func applyGrokLaunchDetachedFallbackLocked(
	payload *streams.NormalizedPayload, rawOutput any, isTerminal bool, status string,
) {
	if !isTerminal || status != toolStatusComplete || payload == nil || payload.SubagentTask() == nil {
		return
	}
	if out, ok := rawOutput.(map[string]any); ok {
		if outputType, _ := out["type"].(string); outputType == grokSubagentCompletedOutputType {
			return
		}
	}
	task := payload.SubagentTask()
	task.IsAsync = true
	task.Status = subagentAsyncLaunchedStatus
	task.ResultText = ""
}

// reconcileGrokSubagentCardLocked restores spawn metadata and finish-event
// fields after a launch tool result rebuilds the card payload. Caller holds a.mu.
func (a *Adapter) reconcileGrokSubagentCardLocked(payload *streams.NormalizedPayload, callID string) {
	if payload == nil || payload.SubagentTask() == nil || a.grokChildren == nil {
		return
	}
	child := a.grokChildren.byCall[callID]
	if child == nil {
		return
	}
	applyGrokChildMetadata(payload.SubagentTask(), child)
	if child.finish != nil {
		applyGrokFinishToTask(payload.SubagentTask(), child.finish)
	}
}
