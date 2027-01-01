package acp

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/acp-go-sdk"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	openCodeChildUpdateMethod         = "opencode/session/child_update"
	openCodeChildSessionCapabilityKey = "opencode/child-session-updates"
	openCodeChildSessionMetaKey       = "opencode/child-session"
	openCodeSubagentToolName          = "subagent"
	maxOpenCodePendingChildFrames     = 64
	maxOpenCodeLaunchRecords          = 256
	maxOpenCodeChildResultBytes       = 64 * 1024
)

const (
	openCodeChildStatusCreated     = "created"
	openCodeChildStatusRunning     = "running"
	openCodeChildStatusUnknown     = "unknown"
	openCodeChildToolStatusRunning = "running"
	openCodeChildToolStatusPending = "pending"
	openCodeChildStatusCompleted   = "completed"
	openCodeChildStatusFailed      = "failed"
	openCodeChildStatusInterrupted = "interrupted"
)

type openCodeChildEnvelope struct {
	RootSessionID   string          `json:"rootSessionId"`
	ParentSessionID string          `json:"parentSessionId"`
	ChildSessionID  string          `json:"childSessionId"`
	Depth           int             `json:"depth"`
	Title           string          `json:"title,omitempty"`
	Type            string          `json:"type"`
	Status          string          `json:"status,omitempty"`
	Update          json.RawMessage `json:"update,omitempty"`
}

type openCodeChildNotification struct {
	frame            openCodeChildEnvelope
	rootSessionID    string
	nativeGeneration uint64
	promptGeneration uint64
}

type openCodeChildTracker struct {
	rootSessionID    string
	nativeGeneration uint64
	children         map[string]*openCodeChild
	pending          []openCodeChildNotification
	launches         map[openCodeLaunchKey]*openCodeLaunch
	launchOrder      []openCodeLaunchKey
}

type openCodeChild struct {
	rootSessionID    string
	nativeGeneration uint64
	childID          string
	parentID         string
	depth            int
	title            string
	parentCardID     string
	cardID           string
	launchCallID     string
	launched         bool
	description      string
	prompt           string
	agent            string
	nextDescription  string
	nextPrompt       string
	nextAgent        string
	status           string
	terminal         bool
	active           bool
	workID           string
	cardEmitted      bool
	resultText       string
	output           openCodeChildOutput
	followUpPending  bool
	followUpLaunch   *openCodeLaunch
}

type openCodeLaunchKey struct {
	parentChildID string
	toolCallID    string
}

type openCodeSubagentInput struct {
	agent           string
	description     string
	prompt          string
	targetSessionID string
}

type openCodeLaunch struct {
	key              openCodeLaunchKey
	parentSessionID  string
	parentCardID     string
	parentDepth      int
	rootSessionID    string
	nativeGeneration uint64
	inputMap         map[string]any
	input            openCodeSubagentInput
	hasInput         bool
	followUp         bool
	targetChildID    string
	invalidTarget    bool
	resolved         bool
	childID          string
	promptGeneration uint64
}

type openCodeChildPreparedUpdate struct {
	parentCardID string
	update       acp.SessionUpdate
}

type openCodeChildResult struct {
	events      []AgentEvent
	toolUpdates []openCodeChildPreparedUpdate
}

func (a *Adapter) clearOpenCodeChildrenLocked() {
	a.openCodeChildren = nil
}

func (a *Adapter) flushOpenCodeChildrenLocked() []AgentEvent {
	if a.openCodeChildren == nil {
		return nil
	}
	var events []AgentEvent
	for _, child := range a.openCodeChildren.children {
		if event, ok := child.output.flush(child); ok {
			events = append(events, event)
		}
	}
	return events
}

// retireOpenCodeChildrenLocked reports active children as unknown on native
// session replacement: their prior root can no longer deliver terminal frames.
// Each retired card and its job withdraw the running claim without fabricating
// a terminal outcome.
func (a *Adapter) retireOpenCodeChildrenLocked(replacementSessionID string) []AgentEvent {
	if a.openCodeChildren == nil {
		return nil
	}
	var retired []AgentEvent
	for _, child := range a.openCodeChildren.children {
		if !child.active || child.terminal || child.workID == "" {
			continue
		}
		if event, ok := child.output.flush(child); ok {
			event.SessionID = replacementSessionID
			if event.BackgroundWorkOutput != nil {
				event.BackgroundWorkOutput.SessionID = replacementSessionID
			}
			retired = append(retired, event)
		}
		event := a.openCodeChildCardEventLocked(child, openCodeChildStatusUnknown)
		event.SessionID = replacementSessionID
		if event.BackgroundWork != nil {
			event.BackgroundWork.SessionID = replacementSessionID
		}
		retired = append(retired, event)
	}
	return retired
}

func (a *Adapter) ensureOpenCodeTrackerLocked(rootSessionID string, generation uint64) *openCodeChildTracker {
	if a.openCodeChildren == nil || a.openCodeChildren.rootSessionID != rootSessionID ||
		a.openCodeChildren.nativeGeneration != generation {
		a.openCodeChildren = &openCodeChildTracker{
			rootSessionID:    rootSessionID,
			nativeGeneration: generation,
			children:         make(map[string]*openCodeChild),
			launches:         make(map[openCodeLaunchKey]*openCodeLaunch),
		}
	}
	return a.openCodeChildren
}

func (a *Adapter) enqueueOpenCodeChildNotification(params json.RawMessage) {
	if a == nil || a.agentID != openCodeAgentID || len(params) == 0 {
		return
	}
	var frame openCodeChildEnvelope
	if json.Unmarshal(params, &frame) != nil {
		return
	}
	a.mu.RLock()
	root, generation := a.sessionID, a.nativeGeneration
	ready := !a.closed && root != "" && generation != 0 && a.lifetimeCtx != nil
	a.mu.RUnlock()
	if !ready || frame.RootSessionID != root {
		return
	}
	weight := a.chargeableNotificationBytes(len(params))
	work := &openCodeChildNotification{
		frame: frame, rootSessionID: root, nativeGeneration: generation,
		promptGeneration: a.currentPromptGeneration(),
	}
	a.admitNotifWork(notifWork{openCodeChild: work, weight: weight})
}

func (a *Adapter) observeOpenCodeChildNotification(work openCodeChildNotification) {
	a.mu.Lock()
	if a.closed || a.sessionID == "" || a.isLoadingSession ||
		work.rootSessionID != a.sessionID || work.nativeGeneration == 0 ||
		work.nativeGeneration != a.nativeGeneration {
		a.mu.Unlock()
		return
	}
	if work.frame.RootSessionID != a.sessionID {
		a.mu.Unlock()
		return
	}
	tracker := a.ensureOpenCodeTrackerLocked(a.sessionID, a.nativeGeneration)
	result := &openCodeChildResult{}
	a.processOpenCodeChildEnvelopeLocked(work, tracker, result, true)
	a.resolvePendingOpenCodeChildrenLocked(tracker, result)
	a.mu.Unlock()
	a.dispatchOpenCodeChildResult(work.rootSessionID, work.nativeGeneration, result)
}

func (a *Adapter) dispatchOpenCodeChildResult(
	rootSessionID string, generation uint64, result *openCodeChildResult,
) {
	for _, event := range result.events {
		if a.openCodeBindingCurrent(rootSessionID, generation) {
			a.sendUpdate(event)
		}
	}
	for _, prepared := range result.toolUpdates {
		if !a.openCodeBindingCurrent(rootSessionID, generation) {
			return
		}
		if event := a.convertOpenCodeChildPreparedUpdate(rootSessionID, prepared); event != nil &&
			a.openCodeBindingCurrent(rootSessionID, generation) {
			a.sendUpdate(*event)
		}
	}
}

func (a *Adapter) openCodeBindingCurrent(rootSessionID string, generation uint64) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.closed && a.sessionID == rootSessionID &&
		(generation == 0 || a.nativeGeneration == generation)
}

func (a *Adapter) processOpenCodeChildEnvelopeLocked(
	work openCodeChildNotification,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
	allowPending bool,
) {
	env := work.frame
	if !validOpenCodeChildEnvelope(env) || env.RootSessionID != tracker.rootSessionID ||
		work.rootSessionID != tracker.rootSessionID {
		return
	}
	parentCardID, parentDepth, known := a.resolveOpenCodeChildParentLocked(env, tracker)
	if !known {
		if allowPending {
			a.addPendingOpenCodeChildLocked(work, tracker)
		}
		return
	}
	if openCodeChildAncestryCycles(env, tracker) || env.Depth != parentDepth+1 {
		return
	}
	child, exists := tracker.children[env.ChildSessionID]
	if exists {
		if child.parentID != env.ParentSessionID || child.depth != env.Depth {
			return
		}
	} else {
		child = &openCodeChild{
			rootSessionID:    tracker.rootSessionID,
			nativeGeneration: tracker.nativeGeneration,
			childID:          env.ChildSessionID,
			parentID:         env.ParentSessionID,
			depth:            env.Depth,
			title:            strings.TrimSpace(env.Title),
			parentCardID:     parentCardID,
			cardID:           env.ChildSessionID,
		}
		tracker.children[child.childID] = child
	}
	if child.title == "" && strings.TrimSpace(env.Title) != "" {
		child.title = strings.TrimSpace(env.Title)
	}
	if env.Type == "status" {
		a.applyOpenCodeChildStatusLocked(child, env, result)
		return
	}
	a.processOpenCodeChildUpdateLocked(child, env, work, tracker, result)
}

func validOpenCodeChildEnvelope(env openCodeChildEnvelope) bool {
	if strings.TrimSpace(env.RootSessionID) == "" || strings.TrimSpace(env.ParentSessionID) == "" ||
		strings.TrimSpace(env.ChildSessionID) == "" || env.Depth <= 0 ||
		env.ChildSessionID == env.RootSessionID || env.ChildSessionID == env.ParentSessionID {
		return false
	}
	switch env.Type {
	case "status":
		return len(env.Update) == 0 && isOpenCodeChildStatus(env.Status)
	case "update":
		return validOpenCodeChildUpdateEnvelope(env)
	default:
		return false
	}
}

func validOpenCodeChildUpdateEnvelope(env openCodeChildEnvelope) bool {
	if env.Status != "" || len(env.Update) == 0 {
		return false
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(env.Update, &raw) != nil || len(raw["sessionUpdate"]) == 0 {
		return false
	}
	var update acp.SessionUpdate
	return json.Unmarshal(env.Update, &update) == nil &&
		validOpenCodeChildUpdatePayload(update, env)
}

func validOpenCodeChildUpdatePayload(update acp.SessionUpdate, env openCodeChildEnvelope) bool {
	switch {
	case update.ToolCall != nil:
		return validOpenCodeChildToolPayload(
			update.ToolCall.Meta, env, string(update.ToolCall.ToolCallId))
	case update.ToolCallUpdate != nil:
		return validOpenCodeChildToolPayload(
			update.ToolCallUpdate.Meta, env, string(update.ToolCallUpdate.ToolCallId))
	case update.AgentMessageChunk != nil:
		return isOpenCodeChildMetaValid(
			update.AgentMessageChunk.Meta, env.ChildSessionID, env.ParentSessionID, env.Depth)
	default:
		return false
	}
}

func validOpenCodeChildToolPayload(meta map[string]any, env openCodeChildEnvelope, callID string) bool {
	return validOpenCodeChildCallID(env.ChildSessionID, callID) &&
		isOpenCodeChildMetaValid(meta, env.ChildSessionID, env.ParentSessionID, env.Depth)
}

func validOpenCodeChildCallID(childID, callID string) bool {
	prefix := childID + ":"
	return childID != "" && callID == strings.TrimSpace(callID) &&
		strings.HasPrefix(callID, prefix) &&
		strings.TrimSpace(strings.TrimPrefix(callID, prefix)) != ""
}

func isOpenCodeChildStatus(status string) bool {
	switch status {
	case openCodeChildStatusCreated, openCodeChildStatusRunning,
		openCodeChildStatusCompleted, openCodeChildStatusFailed, openCodeChildStatusInterrupted:
		return true
	default:
		return false
	}
}

func (a *Adapter) resolveOpenCodeChildParentLocked(
	env openCodeChildEnvelope, tracker *openCodeChildTracker,
) (string, int, bool) {
	if env.ParentSessionID == env.RootSessionID {
		return "", 0, true
	}
	parent, ok := tracker.children[env.ParentSessionID]
	if !ok {
		return "", 0, false
	}
	return parent.cardID, parent.depth, true
}

func openCodeChildAncestryCycles(env openCodeChildEnvelope, tracker *openCodeChildTracker) bool {
	seen := map[string]struct{}{env.ChildSessionID: {}}
	current := env.ParentSessionID
	for current != "" && current != env.RootSessionID {
		if _, cycle := seen[current]; cycle {
			return true
		}
		seen[current] = struct{}{}
		parent, ok := tracker.children[current]
		if !ok {
			return false
		}
		current = parent.parentID
	}
	return false
}

func (a *Adapter) addPendingOpenCodeChildLocked(
	work openCodeChildNotification, tracker *openCodeChildTracker,
) {
	tracker.pending = append(tracker.pending, work)
	if len(tracker.pending) > maxOpenCodePendingChildFrames {
		tracker.pending = append([]openCodeChildNotification(nil),
			tracker.pending[len(tracker.pending)-maxOpenCodePendingChildFrames:]...)
	}
}

func (a *Adapter) resolvePendingOpenCodeChildrenLocked(
	tracker *openCodeChildTracker, result *openCodeChildResult,
) {
	for pass := 0; pass < maxOpenCodePendingChildFrames && len(tracker.pending) > 0; pass++ {
		queue := tracker.pending
		tracker.pending = nil
		progressed := false
		remaining := make([]openCodeChildNotification, 0, len(queue))
		for _, work := range queue {
			env := work.frame
			_, _, known := a.resolveOpenCodeChildParentLocked(env, tracker)
			if !known {
				remaining = append(remaining, work)
				continue
			}
			a.processOpenCodeChildEnvelopeLocked(work, tracker, result, false)
			progressed = true
		}
		tracker.pending = append(remaining, tracker.pending...)
		if len(tracker.pending) > maxOpenCodePendingChildFrames {
			tracker.pending = tracker.pending[len(tracker.pending)-maxOpenCodePendingChildFrames:]
		}
		if !progressed {
			return
		}
	}
}

func (a *Adapter) applyOpenCodeChildStatusLocked(
	child *openCodeChild,
	env openCodeChildEnvelope,
	result *openCodeChildResult,
) {
	switch env.Status {
	case openCodeChildStatusCreated:
		if child.status == "" && !child.terminal {
			child.status = openCodeChildStatusCreated
		}
	case openCodeChildStatusRunning:
		if child.terminal {
			if !child.followUpPending || child.followUpLaunch == nil {
				return
			}
			a.startOpenCodeChildRoundLocked(child, true, result)
			return
		}
		if child.active && child.workID != "" && child.status == openCodeChildStatusRunning {
			return
		}
		a.startOpenCodeChildRoundLocked(child, false, result)
	case openCodeChildStatusCompleted, openCodeChildStatusFailed, openCodeChildStatusInterrupted:
		if child.terminal {
			return
		}
		a.finishOpenCodeChildLocked(child, env.Status, result)
	}
}

func (a *Adapter) startOpenCodeChildRoundLocked(
	child *openCodeChild, newRound bool, result *openCodeChildResult,
) {
	if newRound {
		child.terminal = false
		child.followUpPending = false
		child.followUpLaunch = nil
		child.resultText = ""
		child.output.reset()
		if child.nextDescription != "" {
			child.description = child.nextDescription
		}
		if child.nextPrompt != "" {
			child.prompt = child.nextPrompt
		}
		if child.nextAgent != "" {
			child.agent = child.nextAgent
		}
		child.nextDescription, child.nextPrompt, child.nextAgent = "", "", ""
	}
	if child.workID == "" || newRound {
		child.workID = uuid.NewString()
	}
	child.active = true
	child.terminal = false
	child.status = openCodeChildStatusRunning
	result.events = append(result.events, a.openCodeChildCardEventLocked(child, child.status))
}

func (a *Adapter) finishOpenCodeChildLocked(
	child *openCodeChild, status string, result *openCodeChildResult,
) {
	if child.workID == "" {
		child.workID = uuid.NewString()
	}
	child.active = false
	child.terminal = true
	child.status = status
	child.followUpPending = false
	child.followUpLaunch = nil
	if event, ok := child.output.flush(child); ok {
		result.events = append(result.events, event)
	}
	result.events = append(result.events, a.openCodeChildCardEventLocked(child, status))
}

func (a *Adapter) openCodeChildCardEventLocked(child *openCodeChild, status string) AgentEvent {
	description := strings.TrimSpace(child.description)
	if description == "" {
		description = child.title
	}
	payload := streams.NewSubagentTask(description, child.prompt, child.agent)
	task := payload.SubagentTask()
	task.ChildSessionID = child.childID
	task.Status = status
	task.ResultText = child.resultText
	payload.SetToolName(openCodeSubagentToolName)
	toolStatus := openCodeChildToolStatus(status)
	terminal := openCodeChildStatusTerminal(status)
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, child.workID, true, terminal)
	payload.SetBackgroundWorkRunID(child.workID)
	capabilities := openCodeChildCapabilities()
	payload.SetBackgroundWorkCapabilities(capabilities)
	eventType := streams.EventTypeToolUpdate
	if !child.cardEmitted {
		eventType = streams.EventTypeToolCall
		child.cardEmitted = true
	}
	title := description
	if title == "" {
		title = child.agent
	}
	if title == "" {
		title = "Subagent"
	}
	observation := &streams.WorkloadRunObservation{
		SessionID:    child.rootSessionID,
		WorkID:       child.workID,
		RunID:        child.workID,
		Kind:         streams.WorkloadKindSubagent,
		Title:        title,
		State:        openCodeChildRunState(status),
		SourceCallID: child.cardID,
		Capabilities: capabilities,
	}
	if terminal {
		finished := time.Now().UTC()
		observation.FinishedAt = &finished
	}
	return AgentEvent{
		Type:              eventType,
		SessionID:         child.rootSessionID,
		ToolCallID:        child.cardID,
		ParentToolCallID:  child.parentCardID,
		ToolName:          openCodeSubagentToolName,
		ToolTitle:         title,
		ToolStatus:        toolStatus,
		NormalizedPayload: payload,
		BackgroundWork:    observation,
	}
}

func openCodeChildStatusTerminal(status string) bool {
	switch status {
	case openCodeChildStatusCompleted, openCodeChildStatusFailed, openCodeChildStatusInterrupted:
		return true
	default:
		return false
	}
}

func openCodeChildToolStatus(status string) string {
	switch status {
	case openCodeChildStatusRunning:
		return openCodeChildToolStatusRunning
	case openCodeChildStatusUnknown:
		return openCodeChildStatusUnknown
	case openCodeChildStatusCompleted:
		return toolStatusComplete
	case openCodeChildStatusFailed:
		return toolStatusError
	case openCodeChildStatusInterrupted:
		return toolStatusCancelled
	default:
		return openCodeChildToolStatusPending
	}
}

func openCodeChildRunState(status string) streams.RunState {
	switch status {
	case openCodeChildStatusRunning:
		return streams.RunStateRunning
	case openCodeChildStatusCompleted:
		return streams.RunStateCompleted
	case openCodeChildStatusFailed:
		return streams.RunStateFailed
	case openCodeChildStatusInterrupted:
		return streams.RunStateInterrupted
	default:
		return streams.RunStateUnknown
	}
}

func (a *Adapter) processOpenCodeChildUpdateLocked(
	child *openCodeChild,
	env openCodeChildEnvelope,
	work openCodeChildNotification,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
) {
	if child.terminal {
		return
	}
	var update acp.SessionUpdate
	if json.Unmarshal(env.Update, &update) != nil {
		return
	}
	if update.ToolCall == nil && update.ToolCallUpdate == nil && update.AgentMessageChunk == nil {
		return
	}
	if !child.active {
		if child.workID == "" {
			child.workID = uuid.NewString()
		}
		child.active = true
		child.status = openCodeChildStatusRunning
		result.events = append(result.events, a.openCodeChildCardEventLocked(child, child.status))
	}
	switch {
	case update.ToolCall != nil:
		a.processOpenCodeChildToolCallLocked(child, &update, tracker, work, result)
	case update.ToolCallUpdate != nil:
		a.processOpenCodeChildToolUpdateLocked(child, &update, tracker, work, result)
	case update.AgentMessageChunk != nil:
		text := ""
		if update.AgentMessageChunk.Content.Text != nil {
			text = update.AgentMessageChunk.Content.Text.Text
		}
		child.resultText = appendBoundedText(child.resultText, text, maxOpenCodeChildResultBytes)
		if event, ok := child.output.append(child, text); ok {
			result.events = append(result.events, event)
		}
	}
}

func (a *Adapter) processOpenCodeChildToolCallLocked(
	child *openCodeChild,
	update *acp.SessionUpdate,
	tracker *openCodeChildTracker,
	work openCodeChildNotification,
	result *openCodeChildResult,
) {
	call := update.ToolCall
	if call == nil || strings.TrimSpace(string(call.ToolCallId)) == "" {
		return
	}
	title := stripOpenCodeChildTitlePrefix(call.Title, child.title)
	if !isOpenCodeChildUpdateMetaValid(call.Meta, child) {
		return
	}
	if event, ok := child.output.afterTool(child); ok {
		result.events = append(result.events, event)
	}
	if !isOpenCodeSubagentToolCall(call.Name, title, call.RawInput) {
		copyCall := *call
		copyCall.Title = title
		result.toolUpdates = append(result.toolUpdates, openCodeChildPreparedUpdate{
			parentCardID: child.cardID,
			update:       acp.SessionUpdate{ToolCall: &copyCall},
		})
		return
	}
	a.handleOpenCodeSubagentCallLocked(openCodeChildLaunchParent(child), string(call.ToolCallId),
		title, call.RawInput, work.promptGeneration, tracker, result)
}

func (a *Adapter) processOpenCodeChildToolUpdateLocked(
	child *openCodeChild,
	update *acp.SessionUpdate,
	tracker *openCodeChildTracker,
	work openCodeChildNotification,
	result *openCodeChildResult,
) {
	call := update.ToolCallUpdate
	if call == nil || strings.TrimSpace(string(call.ToolCallId)) == "" {
		return
	}
	if !isOpenCodeChildUpdateMetaValid(call.Meta, child) {
		return
	}
	if event, ok := child.output.afterTool(child); ok {
		result.events = append(result.events, event)
	}
	key := openCodeLaunchKey{parentChildID: child.childID, toolCallID: strings.TrimSpace(string(call.ToolCallId))}
	if _, pending := tracker.launches[key]; pending {
		a.handleOpenCodeSubagentResultLocked(openCodeChildLaunchParent(child), string(call.ToolCallId),
			call, work.promptGeneration, tracker, result)
		return
	}
	copyCall := *call
	if copyCall.Title != nil {
		title := stripOpenCodeChildTitlePrefix(*copyCall.Title, child.title)
		copyCall.Title = &title
	}
	result.toolUpdates = append(result.toolUpdates, openCodeChildPreparedUpdate{
		parentCardID: child.cardID,
		update:       acp.SessionUpdate{ToolCallUpdate: &copyCall},
	})
}

func openCodeChildLaunchParent(child *openCodeChild) openCodeLaunchParent {
	return openCodeLaunchParent{
		rootSessionID:    child.rootSessionID,
		nativeGeneration: child.nativeGeneration,
		parentChildID:    child.childID,
		parentSessionID:  child.childID,
		parentCardID:     child.cardID,
		depth:            child.depth,
	}
}

func isOpenCodeChildUpdateMetaValid(meta map[string]any, child *openCodeChild) bool {
	if child == nil {
		return false
	}
	return isOpenCodeChildMetaValid(meta, child.childID, child.parentID, child.depth)
}

func isOpenCodeChildMetaValid(meta map[string]any, childID, parentID string, depth int) bool {
	if meta == nil {
		return true
	}
	raw, exists := meta[openCodeChildSessionMetaKey]
	if !exists {
		return true
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	id, _ := value["id"].(string)
	parent, _ := value["parentID"].(string)
	if id != childID || parent != parentID {
		return false
	}
	if reportedDepth, present := value["depth"]; present && asInt64(reportedDepth) != int64(depth) {
		return false
	}
	return true
}

func stripOpenCodeChildTitlePrefix(title, childTitle string) string {
	childTitle = strings.TrimSpace(childTitle)
	if childTitle == "" {
		return title
	}
	prefix := childTitle + ": "
	if strings.HasPrefix(title, prefix) {
		return strings.TrimPrefix(title, prefix)
	}
	return title
}

func appendBoundedText(dst, add string, limit int) string {
	if add == "" || len(dst) >= limit {
		return dst
	}
	remaining := limit - len(dst)
	if len(add) > remaining {
		add = add[:remaining]
		for len(add) > 0 && !utf8.ValidString(add) {
			_, size := utf8.DecodeLastRuneInString(add)
			if size <= 0 {
				return dst
			}
			add = add[:len(add)-size]
		}
	}
	return dst + add
}
