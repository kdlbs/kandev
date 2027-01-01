package acp

import (
	"regexp"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

var openCodeChildLaunchReceipt = regexp.MustCompile(
	`^The subagent is working in the background \(sessionID: ([^\s)]+)\)\. ` +
		`You will receive a <background-result kind="subagent"> message when it goes idle` +
		`(?:, and again after each later round of work)?\.`,
)

type openCodeLaunchParent struct {
	rootSessionID    string
	nativeGeneration uint64
	parentChildID    string
	parentSessionID  string
	parentCardID     string
	depth            int
}

func (a *Adapter) openCodeRootParentLocked(sessionID string) (openCodeLaunchParent, *openCodeChildTracker, bool) {
	if a.agentID != openCodeAgentID || a.closed || a.isLoadingSession || sessionID == "" {
		return openCodeLaunchParent{}, nil, false
	}
	if a.sessionID != "" && a.sessionID != sessionID {
		return openCodeLaunchParent{}, nil, false
	}
	root := sessionID
	if a.sessionID != "" {
		root = a.sessionID
	}
	tracker := a.ensureOpenCodeTrackerLocked(root, a.nativeGeneration)
	return openCodeLaunchParent{
		rootSessionID: root, nativeGeneration: a.nativeGeneration,
		parentSessionID: root,
	}, tracker, true
}

func (a *Adapter) handleOpenCodeSubagentCallFrame(
	sessionID string, call *acp.SessionUpdateToolCall, promptGeneration uint64,
) (*AgentEvent, bool) {
	if a.agentID != openCodeAgentID || call == nil {
		return nil, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	parent, tracker, ok := a.openCodeRootParentLocked(sessionID)
	if !ok {
		return nil, false
	}
	key := openCodeLaunchKey{toolCallID: strings.TrimSpace(string(call.ToolCallId))}
	if _, exists := tracker.launches[key]; !exists {
		if !isOpenCodeSubagentToolCall(call.Name, call.Title, call.RawInput) {
			return nil, false
		}
	}
	result := &openCodeChildResult{}
	a.handleOpenCodeSubagentCallLocked(parent, string(call.ToolCallId),
		call.Title, call.RawInput, promptGeneration, tracker, result)
	if len(result.events) > 0 {
		return &result.events[0], true
	}
	return nil, true
}

func (a *Adapter) handleOpenCodeSubagentResultFrame(
	sessionID string, update *acp.SessionToolCallUpdate, promptGeneration uint64,
) (*AgentEvent, bool) {
	if a.agentID != openCodeAgentID || update == nil {
		return nil, false
	}
	toolCallID := strings.TrimSpace(string(update.ToolCallId))
	if toolCallID == "" {
		return nil, false
	}
	a.mu.Lock()
	parent, tracker, ok := a.openCodeRootParentLocked(sessionID)
	if !ok {
		a.mu.Unlock()
		return nil, false
	}
	key := openCodeLaunchKey{toolCallID: toolCallID}
	_, exists := tracker.launches[key]
	if !exists && !isOpenCodeSubagentUpdateIdentity(update) {
		a.mu.Unlock()
		return nil, false
	}
	result := &openCodeChildResult{}
	a.handleOpenCodeSubagentResultLocked(parent, toolCallID, update,
		promptGeneration, tracker, result)
	a.resolvePendingOpenCodeChildrenLocked(tracker, result)
	rootSessionID := parent.rootSessionID
	events := append([]AgentEvent(nil), result.events...)
	prepared := append([]openCodeChildPreparedUpdate(nil), result.toolUpdates...)
	a.mu.Unlock()
	for _, item := range prepared {
		if event := a.convertOpenCodeChildPreparedUpdate(rootSessionID, item); event != nil {
			events = append(events, *event)
		}
	}
	if len(events) == 0 {
		return nil, true
	}
	first := events[0]
	if len(events) > 1 {
		first.TrailingEvents = events[1:]
	}
	return &first, true
}

func (a *Adapter) convertOpenCodeChildPreparedUpdate(
	rootSessionID string, prepared openCodeChildPreparedUpdate,
) *AgentEvent {
	a.opencodeChildConversion.Store(true)
	var event *AgentEvent
	if prepared.update.ToolCall != nil {
		event = a.convertToolCallUpdateForGeneration(rootSessionID, prepared.update.ToolCall, 0)
	} else if prepared.update.ToolCallUpdate != nil {
		event = a.convertToolCallResultUpdateForGeneration(rootSessionID, prepared.update.ToolCallUpdate, 0)
	}
	a.opencodeChildConversion.Store(false)
	if event != nil {
		event.ParentToolCallID = prepared.parentCardID
		a.trackToolCallLineage(event.ToolCallID, prepared.parentCardID)
	}
	return event
}

func isOpenCodeSubagentUpdateIdentity(update *acp.SessionToolCallUpdate) bool {
	if update == nil {
		return false
	}
	return isOpenCodeSubagentToolCall(update.Name, derefStr(update.Title), update.RawInput)
}

func isOpenCodeSubagentToolCall(name *string, title string, rawInput any) bool {
	if isOpenCodeSubagentCall(name, title) {
		return true
	}
	if (name != nil && strings.TrimSpace(*name) != "") || strings.TrimSpace(title) != "" {
		return false
	}
	_, complete := parseOpenCodeSubagentInput(openCodeSubagentRawInput(rawInput))
	return complete
}

func (a *Adapter) handleOpenCodeSubagentCallLocked(
	parent openCodeLaunchParent,
	toolCallID, title string,
	rawInput any,
	promptGeneration uint64,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
) {
	toolCallID = strings.TrimSpace(toolCallID)
	if toolCallID == "" {
		return
	}
	key := openCodeLaunchKey{parentChildID: parent.parentChildID, toolCallID: toolCallID}
	launch := tracker.launches[key]
	if launch != nil && launch.resolved {
		return
	}
	if launch == nil {
		launch = &openCodeLaunch{
			key: key, parentSessionID: parent.parentSessionID,
			parentCardID: parent.parentCardID, parentDepth: parent.depth,
			rootSessionID: parent.rootSessionID, nativeGeneration: parent.nativeGeneration,
			promptGeneration: promptGeneration,
		}
		tracker.launches[key] = launch
		tracker.launchOrder = append(tracker.launchOrder, key)
		a.pruneOpenCodeLaunchesLocked(tracker)
	}
	if parent.rootSessionID != tracker.rootSessionID ||
		(parent.nativeGeneration != tracker.nativeGeneration && parent.nativeGeneration != 0) {
		return
	}
	a.mergeOpenCodeLaunchInputLocked(launch, rawInput, tracker)
}

func (a *Adapter) mergeOpenCodeLaunchInputLocked(
	launch *openCodeLaunch, rawInput any, tracker *openCodeChildTracker,
) {
	launchMeta := openCodeSubagentRawInput(rawInput)
	if launchMeta == nil {
		return
	}
	if launch.inputMap == nil {
		launch.inputMap = map[string]any{}
	}
	for key, value := range launchMeta {
		launch.inputMap[key] = value
	}
	parsed, complete := parseOpenCodeSubagentInput(launch.inputMap)
	if !complete {
		return
	}
	launch.input = parsed
	launch.hasInput = true
	if parsed.targetSessionID != "" {
		a.bindOpenCodeFollowUpLocked(launch, parsed.targetSessionID, tracker)
	}
}

func openCodeSubagentRawInput(raw any) map[string]any {
	value, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	filtered := map[string]any{}
	for _, key := range []string{"agent", "description", "prompt", "sessionID"} {
		if value[key] != nil {
			filtered[key] = value[key]
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func parseOpenCodeSubagentInput(input map[string]any) (openCodeSubagentInput, bool) {
	if input == nil {
		return openCodeSubagentInput{}, false
	}
	agent, _ := input["agent"].(string)
	description, _ := input["description"].(string)
	prompt, _ := input["prompt"].(string)
	sessionID, _ := input["sessionID"].(string)
	if strings.TrimSpace(agent) == "" || strings.TrimSpace(description) == "" ||
		strings.TrimSpace(prompt) == "" {
		return openCodeSubagentInput{}, false
	}
	return openCodeSubagentInput{
		agent: strings.TrimSpace(agent), description: strings.TrimSpace(description),
		prompt: prompt, targetSessionID: strings.TrimSpace(sessionID),
	}, true
}

func (a *Adapter) bindOpenCodeFollowUpLocked(
	launch *openCodeLaunch, targetID string, tracker *openCodeChildTracker,
) {
	target, ok := tracker.children[targetID]
	if !ok || target.parentID != launch.parentSessionID {
		launch.invalidTarget = true
		return
	}
	launch.followUp = true
	launch.targetChildID = target.childID
	launch.invalidTarget = false
	if launch.hasInput {
		target.nextDescription = launch.input.description
		target.nextPrompt = launch.input.prompt
		target.nextAgent = launch.input.agent
	}
	target.followUpLaunch = launch
	if target.terminal {
		target.followUpPending = true
	}
}

func (a *Adapter) handleOpenCodeSubagentResultLocked(
	parent openCodeLaunchParent,
	toolCallID string,
	update *acp.SessionToolCallUpdate,
	promptGeneration uint64,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
) {
	toolCallID = strings.TrimSpace(toolCallID)
	if toolCallID == "" || update == nil {
		return
	}
	key := openCodeLaunchKey{parentChildID: parent.parentChildID, toolCallID: toolCallID}
	launch := a.ensureOpenCodeLaunchLocked(parent, key, promptGeneration, tracker)
	if launch.resolved {
		return
	}
	a.mergeOpenCodeLaunchInputLocked(launch, update.RawInput, tracker)
	a.resolveOpenCodeSubagentResultLocked(launch, update, tracker, result)
}

func (a *Adapter) ensureOpenCodeLaunchLocked(
	parent openCodeLaunchParent,
	key openCodeLaunchKey,
	promptGeneration uint64,
	tracker *openCodeChildTracker,
) *openCodeLaunch {
	if launch := tracker.launches[key]; launch != nil {
		return launch
	}
	launch := &openCodeLaunch{
		key: key, parentSessionID: parent.parentSessionID,
		parentCardID: parent.parentCardID, parentDepth: parent.depth,
		rootSessionID: parent.rootSessionID, nativeGeneration: parent.nativeGeneration,
		promptGeneration: promptGeneration,
	}
	tracker.launches[key] = launch
	tracker.launchOrder = append(tracker.launchOrder, key)
	a.pruneOpenCodeLaunchesLocked(tracker)
	return launch
}

func (a *Adapter) resolveOpenCodeSubagentResultLocked(
	launch *openCodeLaunch,
	update *acp.SessionToolCallUpdate,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
) {
	status := ""
	if update.Status != nil {
		status = string(*update.Status)
	}
	failed := openCodeLaunchResultFailed(status)
	if launch.followUp || launch.invalidTarget {
		if failed {
			launch.resolved = true
			a.clearOpenCodeFollowUpLocked(launch, tracker)
			a.appendOpenCodeLaunchOutcomeLocked(launch, update, result, openCodeChildStatusFailed)
			return
		}
		if openCodeLaunchResultCompleted(status) {
			launch.resolved = true
		}
		return
	}
	if failed {
		launch.resolved = true
		a.appendOpenCodeLaunchOutcomeLocked(launch, update, result, openCodeChildStatusFailed)
		return
	}
	if status != "" && !openCodeLaunchResultCompleted(status) {
		return
	}
	childID, evidenceValid := openCodeLaunchChildID(update)
	if childID == "" || !evidenceValid {
		if openCodeLaunchResultCompleted(status) && status != "" {
			launch.resolved = true
			a.appendOpenCodeLaunchOutcomeLocked(launch, update, result, openCodeChildStatusCompleted)
		}
		return
	}
	if launch.hasInput && launch.input.targetSessionID != "" {
		launch.followUp = true
		return
	}
	launch.resolved = true
	launch.childID = childID
	a.applyOpenCodeChildLaunchLocked(launch, childID, tracker, result)
}

func openCodeLaunchResultFailed(status string) bool {
	switch status {
	case string(acp.ToolCallStatusFailed), toolStatusError, toolStatusErrored:
		return true
	default:
		return false
	}
}

func openCodeLaunchResultCompleted(status string) bool {
	return status == string(acp.ToolCallStatusCompleted) || status == toolStatusComplete
}

func (a *Adapter) clearOpenCodeFollowUpLocked(
	launch *openCodeLaunch, tracker *openCodeChildTracker,
) {
	if launch == nil || !launch.followUp || launch.targetChildID == "" {
		return
	}
	target, ok := tracker.children[launch.targetChildID]
	if !ok || target.followUpLaunch != launch {
		return
	}
	target.followUpPending = false
	target.followUpLaunch = nil
	target.nextDescription, target.nextPrompt, target.nextAgent = "", "", ""
}

func (a *Adapter) appendOpenCodeLaunchOutcomeLocked(
	launch *openCodeLaunch, update *acp.SessionToolCallUpdate,
	result *openCodeChildResult, status string,
) {
	if launch == nil || update == nil || result == nil {
		return
	}
	description := strings.TrimSpace(launch.input.description)
	if description == "" {
		description = strings.TrimSpace(derefStr(update.Title))
	}
	title := description
	if title == "" {
		title = openCodeSubagentToolName
	}
	resultText := toolErrorText(update.RawOutput, a.convertToolCallContents(update.Content))
	toolStatus := toolStatusComplete
	if status == openCodeChildStatusFailed {
		toolStatus = toolStatusError
	}
	payload := streams.NewSubagentTask(description, launch.input.prompt, launch.input.agent)
	task := payload.SubagentTask()
	task.Status = status
	task.ResultText = resultText
	payload.SetToolName(openCodeSubagentToolName)
	result.events = append(result.events, AgentEvent{
		Type:              streams.EventTypeToolCall,
		SessionID:         launch.rootSessionID,
		ToolCallID:        launch.key.toolCallID,
		ParentToolCallID:  launch.parentCardID,
		ToolName:          openCodeSubagentToolName,
		ToolTitle:         title,
		ToolStatus:        toolStatus,
		NormalizedPayload: payload,
	})
}

func openCodeLaunchChildID(update *acp.SessionToolCallUpdate) (string, bool) {
	if update == nil {
		return "", false
	}
	metadataID, metadataValid := openCodeLaunchMetadataChildID(update.RawOutput)
	receiptID := ""
	for _, block := range update.Content {
		if block.Content == nil || block.Content.Content.Text == nil {
			continue
		}
		if match := openCodeChildLaunchReceipt.FindStringSubmatch(block.Content.Content.Text.Text); len(match) == 2 {
			receiptID = match[1]
			break
		}
	}
	if metadataID != "" && receiptID != "" && metadataID != receiptID {
		return "", false
	}
	if metadataID != "" {
		return metadataID, metadataValid || receiptID != ""
	}
	if receiptID != "" {
		return receiptID, true
	}
	return "", false
}

func openCodeLaunchMetadataChildID(rawOutput any) (string, bool) {
	root, ok := rawOutput.(map[string]any)
	if !ok {
		return "", false
	}
	if wrapped, ok := root["rawOutput"].(map[string]any); ok {
		root = wrapped
	}
	metadata, ok := root["metadata"].(map[string]any)
	if !ok {
		return "", false
	}
	status, _ := metadata["status"].(string)
	sessionID, _ := metadata["sessionID"].(string)
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" || (status != "" && status != openCodeChildStatusRunning) {
		return "", false
	}
	return sessionID, status == openCodeChildStatusRunning
}

func (a *Adapter) applyOpenCodeChildLaunchLocked(
	launch *openCodeLaunch,
	childID string,
	tracker *openCodeChildTracker,
	result *openCodeChildResult,
) {
	child, ok := a.openCodeLaunchChildLocked(launch, childID, tracker)
	if !ok {
		return
	}
	changed := applyOpenCodeLaunchInputLocked(launch, child)
	if !child.terminal && !child.active {
		a.startOpenCodeChildFromLaunchLocked(child, result)
		return
	}
	if changed && (!child.terminal || child.cardEmitted) {
		result.events = append(result.events, a.openCodeChildCardEventLocked(child, child.status))
	}
}

func (a *Adapter) openCodeLaunchChildLocked(
	launch *openCodeLaunch, childID string, tracker *openCodeChildTracker,
) (*openCodeChild, bool) {
	if childID == "" || childID == tracker.rootSessionID || childID == launch.key.parentChildID {
		return nil, false
	}
	if child, exists := tracker.children[childID]; exists {
		if child.parentID != launch.parentSessionID || child.depth != launch.parentDepth+1 {
			return nil, false
		}
		if child.launchCallID != "" && child.launchCallID != launch.key.toolCallID {
			return nil, false
		}
		return child, true
	}
	child := &openCodeChild{
		rootSessionID: launch.rootSessionID, nativeGeneration: launch.nativeGeneration,
		childID: childID, parentID: launch.parentSessionID, depth: launch.parentDepth + 1,
		title: launch.input.description, parentCardID: launch.parentCardID,
		cardID: launch.key.toolCallID,
	}
	tracker.children[childID] = child
	return child, true
}

func applyOpenCodeLaunchInputLocked(launch *openCodeLaunch, child *openCodeChild) bool {
	changed := !child.launched || child.description != launch.input.description ||
		child.prompt != launch.input.prompt || child.agent != launch.input.agent
	child.launchCallID = launch.key.toolCallID
	child.launched = true
	if launch.hasInput {
		child.description = launch.input.description
		child.prompt = launch.input.prompt
		child.agent = launch.input.agent
	}
	return changed
}

func (a *Adapter) startOpenCodeChildFromLaunchLocked(
	child *openCodeChild, result *openCodeChildResult,
) {
	if child.workID == "" {
		child.workID = uuid.NewString()
	}
	child.active = true
	child.status = openCodeChildStatusRunning
	result.events = append(result.events, a.openCodeChildCardEventLocked(child, child.status))
}

func (a *Adapter) pruneOpenCodeLaunchesLocked(tracker *openCodeChildTracker) {
	for len(tracker.launchOrder) > maxOpenCodeLaunchRecords {
		evict := 0
		for index, key := range tracker.launchOrder {
			if launch, ok := tracker.launches[key]; !ok || launch.resolved {
				evict = index
				break
			}
		}
		key := tracker.launchOrder[evict]
		tracker.launchOrder = append(tracker.launchOrder[:evict], tracker.launchOrder[evict+1:]...)
		delete(tracker.launches, key)
	}
}

func isOpenCodeSubagentCall(name *string, title string) bool {
	if name != nil && strings.TrimSpace(*name) != "" {
		return strings.EqualFold(strings.TrimSpace(*name), openCodeSubagentToolName)
	}
	return strings.EqualFold(strings.TrimSpace(title), openCodeSubagentToolName)
}
