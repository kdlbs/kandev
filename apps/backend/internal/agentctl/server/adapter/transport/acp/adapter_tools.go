package acp

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/coder/acp-go-sdk"
	agentacpcompat "github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
	"go.uber.org/zap"
)

const (
	maxCodexCompletedSubagentCorrelations = 256
	codexSubagentRunningStatus            = "running"
)

// maxRetiredPayloads bounds the card snapshots kept for late results.
const maxRetiredPayloads = 128

type retiredToolCallKey struct {
	sessionID        string
	nativeGeneration uint64
	toolCallID       string
}

// retireToolCallLocked records positive evidence that a provider-local call was
// retired in this exact native session binding. Callers hold a.mu.
func (a *Adapter) retireToolCallLocked(sessionID, toolCallID string) {
	a.retireCancelledToolCallLocked(sessionID, toolCallID, nil)
}

// retireCancelledToolCallLocked also keeps the bounded payload of a call the
// adapter cancelled, so a late result still has its card data.
func (a *Adapter) retireCancelledToolCallLocked(sessionID, toolCallID string, payload *streams.NormalizedPayload) {
	if sessionID == "" || toolCallID == "" ||
		(a.sessionID != "" && a.sessionID != sessionID) {
		return
	}
	if a.retiredToolCalls == nil {
		a.retiredToolCalls = make(map[retiredToolCallKey]*streams.NormalizedPayload)
	}
	key := retiredToolCallKey{sessionID: sessionID, nativeGeneration: a.nativeGeneration, toolCallID: toolCallID}
	snapshot := streams.PrepareToolEvent(AgentEvent{Type: streams.EventTypeToolUpdate, NormalizedPayload: payload}).NormalizedPayload.Snapshot()
	a.retiredToolCalls[key] = snapshot
	if generation, known := a.toolCallGenerations[toolCallID]; known {
		if a.retiredToolGenerations == nil {
			a.retiredToolGenerations = make(map[retiredToolCallKey]uint64)
		}
		a.retiredToolGenerations[key] = generation
	}
	delete(a.toolCallGenerations, toolCallID)
	if snapshot == nil {
		return
	}
	a.retiredPayloadKeys = append(a.retiredPayloadKeys, key)
	if len(a.retiredPayloadKeys) > maxRetiredPayloads {
		oldest := a.retiredPayloadKeys[0]
		a.retiredPayloadKeys = a.retiredPayloadKeys[1:]
		// The entry stays, so a late update cannot revive the call.
		if _, retired := a.retiredToolCalls[oldest]; retired {
			a.retiredToolCalls[oldest] = nil
		}
	}
}

// recordToolCallGenerationLocked remembers which prompt opened an active call.
func (a *Adapter) recordToolCallGenerationLocked(toolCallID string, promptGeneration uint64) {
	if _, active := a.activeToolCalls[toolCallID]; !active {
		return
	}
	if a.toolCallGenerations == nil {
		a.toolCallGenerations = make(map[string]uint64)
	}
	a.toolCallGenerations[toolCallID] = promptGeneration
}

func (a *Adapter) clearRetiredToolCallLocked(sessionID, toolCallID string) {
	if sessionID == "" || toolCallID == "" {
		return
	}
	key := retiredToolCallKey{sessionID: sessionID, nativeGeneration: a.nativeGeneration, toolCallID: toolCallID}
	delete(a.retiredToolCalls, key)
	delete(a.retiredToolGenerations, key)
}

// takeCancelledToolPayloadLocked returns the payload once, for the first final
// result. Background work stays retired, so a late frame cannot revive it.
// Callers hold a.mu.
func (a *Adapter) takeCancelledToolPayloadLocked(sessionID, toolCallID string) *streams.NormalizedPayload {
	key := retiredToolCallKey{sessionID: sessionID, nativeGeneration: a.nativeGeneration, toolCallID: toolCallID}
	payload := a.retiredToolCalls[key]
	if payload == nil || payload.BackgroundWork() != nil {
		return nil
	}
	a.retiredToolCalls[key] = nil
	return payload
}

func (a *Adapter) isRetiredToolCallLocked(sessionID, toolCallID string) bool {
	if sessionID == "" || toolCallID == "" ||
		(a.sessionID != "" && a.sessionID != sessionID) {
		return false
	}
	_, retired := a.retiredToolCalls[retiredToolCallKey{
		sessionID:        sessionID,
		nativeGeneration: a.nativeGeneration,
		toolCallID:       toolCallID,
	}]
	return retired
}

type codexSubagentCorrelationKey struct {
	sessionID      string
	toolCallID     string
	childSessionID string
	occurrence     uint64
}

type codexSubagentCorrelation struct {
	emittedToolCallID string
	parentToolCallID  string
	payload           *streams.NormalizedPayload
	// validatedSpawn records that this correlation came from an exact spawnAgent title.
	validatedSpawn      bool
	spawnSenderThreadID string
	terminalSeen        bool
	lastSeen            uint64
}

// convertToolCallContents converts ACP ToolCallContent items to our protocol-agnostic type.
func (a *Adapter) convertToolCallContents(contents []acp.ToolCallContent) []streams.ToolCallContentItem {
	if len(contents) == 0 {
		return nil
	}
	items := make([]streams.ToolCallContentItem, 0, len(contents))
	for _, c := range contents {
		switch {
		case c.Diff != nil:
			items = append(items, streams.ToolCallContentItem{
				Type:    "diff",
				Path:    c.Diff.Path,
				OldText: c.Diff.OldText,
				NewText: c.Diff.NewText,
			})
		case c.Content != nil:
			cb := a.convertContentBlockToStreams(c.Content.Content)
			if cb != nil {
				items = append(items, streams.ToolCallContentItem{
					Type:    toolContentType,
					Content: cb,
				})
			}
		case c.Terminal != nil:
			items = append(items, streams.ToolCallContentItem{
				Type:       "terminal",
				TerminalID: string(c.Terminal.TerminalId),
			})
		}
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

// convertContentBlockToStreams converts an ACP ContentBlock to a streams.ContentBlock.
func (a *Adapter) convertContentBlockToStreams(cb acp.ContentBlock) *streams.ContentBlock {
	switch {
	case cb.Text != nil:
		return &streams.ContentBlock{Type: contentTypeText, Text: cb.Text.Text}
	case cb.Image != nil:
		return &streams.ContentBlock{Type: contentTypeImage, Data: cb.Image.Data, MimeType: cb.Image.MimeType, URI: derefStr(cb.Image.Uri)}
	case cb.Audio != nil:
		return &streams.ContentBlock{Type: contentTypeAudio, Data: cb.Audio.Data, MimeType: cb.Audio.MimeType}
	case cb.ResourceLink != nil:
		return &streams.ContentBlock{
			Type: "resource_link", URI: cb.ResourceLink.Uri, Name: cb.ResourceLink.Name,
			MimeType: derefStr(cb.ResourceLink.MimeType), Title: derefStr(cb.ResourceLink.Title),
			Description: derefStr(cb.ResourceLink.Description), Size: cb.ResourceLink.Size,
		}
	case cb.Resource != nil:
		block := &streams.ContentBlock{Type: "resource"}
		res := cb.Resource.Resource
		switch {
		case res.TextResourceContents != nil:
			block.URI = res.TextResourceContents.Uri
			block.Text = res.TextResourceContents.Text
			block.MimeType = derefStr(res.TextResourceContents.MimeType)
		case res.BlobResourceContents != nil:
			block.URI = res.BlobResourceContents.Uri
			block.Data = res.BlobResourceContents.Blob
			block.MimeType = derefStr(res.BlobResourceContents.MimeType)
		}
		return block
	default:
		return nil
	}
}

// convertToolCallUpdate converts a ToolCall notification to an AgentEvent.
func (a *Adapter) convertToolCallUpdate(sessionID string, tc *acp.SessionUpdateToolCall) *AgentEvent {
	return a.convertToolCallUpdateForGeneration(sessionID, tc, a.currentPromptGeneration())
}

func (a *Adapter) convertToolCallUpdateForGeneration(
	sessionID string,
	tc *acp.SessionUpdateToolCall,
	promptGeneration uint64,
) *AgentEvent {
	if a.agentID == openCodeAgentID && !a.opencodeChildConversion.Load() {
		if event, handled := a.handleOpenCodeSubagentCallFrame(sessionID, tc, promptGeneration); handled {
			return event
		}
	}
	args := map[string]any{}

	if tc.Kind != "" {
		args["kind"] = string(tc.Kind)
	}

	if len(tc.Locations) > 0 {
		for k, v := range locationsArgsFromACP(tc.Locations) {
			args[k] = v
		}
	}

	if tc.RawInput != nil {
		args["raw_input"] = tc.RawInput
	}

	// Title + meta let the normalizer detect subagent (Task) tool calls
	// (OpenCode keys off title, Claude off `_meta.claudeCode.toolName`).
	args[argKeyTitle] = tc.Title
	if tc.Meta != nil {
		args[argKeyMeta] = tc.Meta
	}

	toolKind := string(tc.Kind)
	toolName := resolveToolCallIdentity(a.agentID, toolKind, tc.Name, tc.Meta)
	normalizedPayload := a.normalizer.NormalizeToolCall(toolName, args)
	if frame, ok := a.dialect.parseMCPToolCall(tc.Name, tc.Meta, tc.RawInput); ok && a.mcpToolCallFrameTrusted(sessionID, frame) {
		toolName = frame.name
		normalizedPayload = streams.NewMCPTool(frame.name, frame.arguments)
	}
	normalizedPayload.SetToolCallStartedAt(time.Now().UTC())
	normalizedPayload.SetToolName(toolName)
	mergeToolCallFileContents(normalizedPayload, tc.Content)
	if statusFailed(tc.Status) && normalizedPayload != nil && normalizedPayload.ModifyFile() != nil {
		streams.ClearModifyFileTotals(normalizedPayload.ModifyFile())
		if text := toolErrorText(tc.RawOutput, a.convertToolCallContents(tc.Content)); text != "" {
			normalizedPayload.ModifyFile().Error = text
		}
	}

	toolCallID := string(tc.ToolCallId)
	a.recordToolCallName(sessionID, toolCallID, toolName)
	a.stampClaudeSubagentWorkID(normalizedPayload, toolCallID)
	normalizedPayload, eventType, codexSignal, emittedToolCallID, codexParentToolCallID, suppress := a.trackToolCallPayload(
		sessionID,
		toolCallID,
		normalizedPayload,
		tc,
	)
	if suppress {
		return nil
	}
	if _, isMonitorCall := recognizeMonitorTaskCall(tc); isMonitorCall && toolCallID != "" && !statusFailed(tc.Status) {
		if state := a.acquireClaudeMonitorReader(sessionID, toolCallID); state != nil {
			a.startClaudeMonitorCompletionReader(sessionID, state)
		}
	}
	a.mu.Lock()
	a.trackClaudeSubagentCallLocked(sessionID, emittedToolCallID, promptGeneration, normalizedPayload)
	a.recordToolCallGenerationLocked(emittedToolCallID, promptGeneration)
	a.mu.Unlock()

	// ScheduleWakeup tracking: meta carries `_meta.claudeCode.toolName`
	// on the initial tool_call; rawInput is usually empty here but record
	// the prompt eagerly when it does arrive in the same notification.
	a.handleWakeupEvent(sessionID, toolCallID, tc.Meta, tc.RawInput, false)

	// Detect tool type for logging
	toolType := DetectToolOperationType(toolName, args)
	_ = toolType // Used for normalization

	status := string(tc.Status)
	if status == "" {
		status = toolStatusInProgress
	}
	if codexSignal == codexSubagentSignalActivity {
		status = codexActivityToolStatus(normalizedPayload)
	}
	parentToolCallID := parentToolUseID(tc.Meta)
	if codexParentToolCallID != "" {
		parentToolCallID = codexParentToolCallID
	} else if parentToolCallID == "" && a.agentID == copilotAgentID {
		parentToolCallID = a.copilotSubagentParentToolCallID(sessionID, emittedToolCallID, tc.Meta)
	}
	a.trackToolCallLineage(emittedToolCallID, parentToolCallID)

	return &AgentEvent{
		Type:              eventType,
		SessionID:         sessionID,
		ToolCallID:        emittedToolCallID,
		ParentToolCallID:  parentToolCallID,
		ToolName:          toolName,
		ToolTitle:         tc.Title,
		ToolStatus:        status,
		NormalizedPayload: normalizedPayload.Snapshot(),
		ToolCallContents:  a.convertToolCallContents(tc.Content),
	}
}

func codexMCPStartupWarningEvent(agentID, sessionID string, call *acp.SessionUpdateToolCall) (*AgentEvent, bool) {
	if call == nil || !acpcompat.IsCodexMCPStartupReport(
		agentID,
		string(call.ToolCallId),
		call.Title,
		string(call.Kind),
		string(call.Status),
	) {
		return nil, false
	}

	var details []string
	for _, item := range call.Content {
		if item.Content != nil && item.Content.Content.Text != nil {
			details = append(details, item.Content.Content.Text.Text)
		}
	}
	message := streams.SanitizeProviderMessage(strings.Join(details, "\n"))
	if message == "" {
		message = streams.SanitizeProviderMessage(call.Title)
	}
	return &AgentEvent{
		Type:       streams.EventTypeMCPStartupWarning,
		SessionID:  sessionID,
		ToolCallID: string(call.ToolCallId),
		Text:       message,
	}, true
}

func (a *Adapter) trackToolCallPayload(
	sessionID string,
	toolCallID string,
	payload *streams.NormalizedPayload,
	call *acp.SessionUpdateToolCall,
) (*streams.NormalizedPayload, string, codexSubagentSignal, string, string, bool) {
	eventType := streams.EventTypeToolCall
	signal := codexSubagentSignalNone
	meta := call.Meta
	if a.agentID == codexAgentID {
		meta = codexSubagentMetadata(meta, call.Title, call.RawInput)
		signal = codexSubagentSignalFromFrame(meta, call.Title, call.RawInput)
	}
	if signal == codexSubagentSignalCollaboration && payload != nil && payload.SubagentTask() != nil && payload.SubagentTask().Status == "" {
		fillCodexStatus(payload.SubagentTask(), string(call.Status))
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.isStaleClaudeNativeToolFrameLocked(sessionID) {
		return nil, "", signal, "", "", true
	}
	if signal == codexSubagentSignalNone {
		a.trackCodexSubagentControlLocked(sessionID, toolCallID, payload)
		a.trackCopilotSubagentCallLocked(sessionID, toolCallID, payload)
		a.applyPendingCursorTaskMetaLocked(sessionID, toolCallID, payload)
		a.trackAntigravityPermissionToolNameLocked(sessionID, call)
		a.clearRetiredToolCallLocked(sessionID, toolCallID)
		a.activeToolCalls[toolCallID] = payload
		return payload, eventType, signal, toolCallID, "", false
	}

	correlation, duplicate, correlated := a.correlateCodexSubagentToolCallLocked(
		sessionID,
		toolCallID,
		payload,
		codexSenderThreadID(meta),
		signal == codexSubagentSignalCollaboration && call.Title == codexCollaborationSpawnAgent,
	)
	if !correlated {
		return nil, "", signal, "", "", true
	}
	if !duplicate {
		a.clearRetiredToolCallLocked(sessionID, toolCallID)
		a.clearRetiredToolCallLocked(sessionID, correlation.emittedToolCallID)
		a.activeToolCalls[correlation.emittedToolCallID] = correlation.payload
		return cloneSubagentPayload(correlation.payload), eventType, signal,
			correlation.emittedToolCallID, correlation.parentToolCallID, false
	}
	if correlation.terminalSeen {
		delete(a.activeToolCalls, correlation.emittedToolCallID)
	} else if active := a.activeToolCalls[correlation.emittedToolCallID]; sameCodexSubagentChild(active, correlation.payload) {
		a.activeToolCalls[correlation.emittedToolCallID] = correlation.payload
	}
	return cloneSubagentPayload(correlation.payload), streams.EventTypeToolUpdate, signal,
		correlation.emittedToolCallID, correlation.parentToolCallID, false
}

func (a *Adapter) correlateCodexSubagentToolCallLocked(
	sessionID string,
	toolCallID string,
	candidate *streams.NormalizedPayload,
	parentThreadID string,
	validatedSpawn bool,
) (*codexSubagentCorrelation, bool, bool) {
	if a.codexSubagentCorrelations == nil {
		a.codexSubagentCorrelations = make(map[codexSubagentCorrelationKey]*codexSubagentCorrelation)
	}
	childSessionID := codexSubagentChildID(candidate)
	if codexSubagentPayloadTerminal(candidate) {
		correlation, found := a.findCodexSubagentByChildLocked(sessionID, childSessionID)
		if !found {
			return nil, false, false
		}
		mergeCodexSubagentPayload(correlation.payload, candidate)
		correlation.terminalSeen = true
		a.touchCodexSubagentCorrelationLocked(correlation)
		a.pruneCodexCompletedCorrelationsLocked()
		return correlation, true, true
	}
	key, correlation, found := a.findCodexSubagentCorrelationLocked(sessionID, toolCallID, childSessionID)
	if found {
		mergeCodexSubagentPayload(correlation.payload, candidate)
		if validatedSpawn && !correlation.validatedSpawn {
			correlation.validatedSpawn = true
			correlation.spawnSenderThreadID = parentThreadID
		}
		a.touchCodexSubagentCorrelationLocked(correlation)
		if childSessionID != "" && key.childSessionID == "" {
			delete(a.codexSubagentCorrelations, key)
			key.childSessionID = childSessionID
			key.occurrence = 0
			a.codexSubagentCorrelations[key] = correlation
		}
		if correlation.parentToolCallID == "" {
			correlation.parentToolCallID = a.codexParentToolCallIDLocked(sessionID, parentThreadID)
		}
		a.pruneCodexCompletedCorrelationsLocked()
		return correlation, true, true
	}
	key = codexSubagentCorrelationKey{
		sessionID:      sessionID,
		toolCallID:     toolCallID,
		childSessionID: childSessionID,
	}
	correlation = &codexSubagentCorrelation{
		payload:             cloneSubagentPayload(candidate),
		validatedSpawn:      validatedSpawn,
		spawnSenderThreadID: parentThreadID,
	}
	if _, occupied := a.codexSubagentCorrelations[key]; occupied {
		key.occurrence = a.nextCodexCorrelationOccurrenceLocked(key)
	}
	correlation.emittedToolCallID = a.allocateCodexEmittedToolCallIDLocked(
		sessionID,
		toolCallID,
		childSessionID,
		correlation,
	)
	correlation.parentToolCallID = a.codexParentToolCallIDLocked(sessionID, parentThreadID)
	a.touchCodexSubagentCorrelationLocked(correlation)
	a.codexSubagentCorrelations[key] = correlation
	a.pruneCodexCompletedCorrelationsLocked()
	return correlation, false, true
}

func (a *Adapter) findCodexSubagentByChildLocked(
	sessionID string,
	childSessionID string,
) (*codexSubagentCorrelation, bool) {
	if childSessionID == "" {
		return nil, false
	}
	var live *codexSubagentCorrelation
	liveCount := 0
	var terminal *codexSubagentCorrelation
	terminalCount := 0
	for key, correlation := range a.codexSubagentCorrelations {
		if key.sessionID != sessionID || codexSubagentChildID(correlation.payload) != childSessionID {
			continue
		}
		if correlation.terminalSeen {
			terminal = correlation
			terminalCount++
			continue
		}
		live = correlation
		liveCount++
	}
	if liveCount == 1 {
		return live, true
	}
	if liveCount == 0 && terminalCount == 1 {
		return terminal, true
	}
	return nil, false
}

func (a *Adapter) findCodexSubagentCorrelationLocked(
	sessionID string,
	toolCallID string,
	childSessionID string,
) (codexSubagentCorrelationKey, *codexSubagentCorrelation, bool) {
	exactKey := codexSubagentCorrelationKey{
		sessionID:      sessionID,
		toolCallID:     toolCallID,
		childSessionID: childSessionID,
	}
	if exact, ok := a.codexSubagentCorrelations[exactKey]; ok {
		if childSessionID != "" {
			return exactKey, exact, true
		}
		if a.codexCorrelationSiblingCountLocked(sessionID, toolCallID) == 1 {
			return exactKey, exact, true
		}
		return codexSubagentCorrelationKey{}, nil, false
	}

	// A frame with a known child may adopt one earlier child-less frame only
	// when it is the sole, incomplete correlation for this tool ID. A
	// child-less frame may match the sole known child even after completion:
	// codex-acp can replay or overlap one side of the pair without its child
	// ID. Additional siblings make that identity ambiguous, so the caller
	// creates a conservative standalone card.
	var candidateKey codexSubagentCorrelationKey
	var candidate *codexSubagentCorrelation
	count := 0
	for key, correlation := range a.codexSubagentCorrelations {
		if key.sessionID != sessionID || key.toolCallID != toolCallID {
			continue
		}
		count++
		candidateKey = key
		candidate = correlation
	}
	if count == 1 {
		if childSessionID == "" {
			return candidateKey, candidate, true
		}
		if candidateKey.childSessionID == "" && !codexCorrelationComplete(candidate) {
			return candidateKey, candidate, true
		}
	}
	return codexSubagentCorrelationKey{}, nil, false
}

func (a *Adapter) codexCorrelationSiblingCountLocked(sessionID, toolCallID string) int {
	count := 0
	for key := range a.codexSubagentCorrelations {
		if key.sessionID == sessionID && key.toolCallID == toolCallID {
			count++
		}
	}
	return count
}

func codexCorrelationComplete(correlation *codexSubagentCorrelation) bool {
	return correlation != nil && correlation.terminalSeen
}

func codexSubagentChildID(payload *streams.NormalizedPayload) string {
	if payload == nil || payload.SubagentTask() == nil {
		return ""
	}
	return payload.SubagentTask().ChildSessionID
}

func sameCodexSubagentChild(left, right *streams.NormalizedPayload) bool {
	leftID, rightID := codexSubagentChildID(left), codexSubagentChildID(right)
	return left != nil && right != nil && leftID == rightID
}

func (a *Adapter) touchCodexSubagentCorrelationLocked(correlation *codexSubagentCorrelation) {
	a.codexSubagentSequence++
	correlation.lastSeen = a.codexSubagentSequence
}

func (a *Adapter) evictCodexSubagentCorrelationLocked() {
	key, found := a.oldestCodexSubagentCorrelationLocked()
	if found {
		delete(a.codexSubagentCorrelations, key)
	}
}

func (a *Adapter) oldestCodexSubagentCorrelationLocked() (codexSubagentCorrelationKey, bool) {
	var oldestKey codexSubagentCorrelationKey
	var oldestSequence uint64
	found := false
	for key, correlation := range a.codexSubagentCorrelations {
		if !codexCorrelationComplete(correlation) {
			continue
		}
		if !found || correlation.lastSeen < oldestSequence {
			oldestKey = key
			oldestSequence = correlation.lastSeen
			found = true
		}
	}
	return oldestKey, found
}

func (a *Adapter) pruneCodexCompletedCorrelationsLocked() {
	// Completed correlations are capped at 256, so this simple scan remains
	// bounded while keeping the correlation bookkeeping easy to audit.
	for a.codexCompletedCorrelationCountLocked() > maxCodexCompletedSubagentCorrelations {
		a.evictCodexSubagentCorrelationLocked()
	}
}

func (a *Adapter) codexCompletedCorrelationCountLocked() int {
	count := 0
	for _, correlation := range a.codexSubagentCorrelations {
		if codexCorrelationComplete(correlation) {
			count++
		}
	}
	return count
}

func (a *Adapter) nextCodexCorrelationOccurrenceLocked(key codexSubagentCorrelationKey) uint64 {
	occurrence := a.codexSubagentSequence + 1
	for {
		key.occurrence = occurrence
		if _, occupied := a.codexSubagentCorrelations[key]; !occupied {
			return occurrence
		}
		occurrence++
	}
}

func (a *Adapter) allocateCodexEmittedToolCallIDLocked(
	sessionID string,
	wireToolCallID string,
	childSessionID string,
	correlation *codexSubagentCorrelation,
) string {
	if a.codexEmittedToolCallIDs == nil {
		a.codexEmittedToolCallIDs = make(map[string]map[string]*codexSubagentCorrelation)
	}
	reserved := a.codexEmittedToolCallIDs[sessionID]
	if reserved == nil {
		reserved = make(map[string]*codexSubagentCorrelation)
		a.codexEmittedToolCallIDs[sessionID] = reserved
	}
	if _, exists := reserved[wireToolCallID]; !exists {
		reserved[wireToolCallID] = correlation
		return wireToolCallID
	}

	encodedChild := base64.RawURLEncoding.EncodeToString([]byte(childSessionID))
	base := wireToolCallID + "~codex-subagent~" + strconv.Itoa(len(childSessionID)) + "-" + encodedChild
	candidate := base
	for suffix := 2; reserved[candidate] != nil; suffix++ {
		candidate = base + "~" + strconv.Itoa(suffix)
	}
	reserved[candidate] = correlation
	return candidate
}

func (a *Adapter) codexParentToolCallIDLocked(sessionID, parentThreadID string) string {
	if parentThreadID == "" {
		return ""
	}
	var emittedID string
	matches := 0
	for key, correlation := range a.codexSubagentCorrelations {
		if key.sessionID != sessionID || codexSubagentChildID(correlation.payload) != parentThreadID {
			continue
		}
		emittedID = correlation.emittedToolCallID
		matches++
	}
	if matches == 1 {
		return emittedID
	}
	return ""
}

func (a *Adapter) codexSubagentUpdateTargetLocked(
	sessionID string,
	wireToolCallID string,
	meta map[string]any,
	title string,
	rawInput any,
	titleWasOmitted bool,
) (*streams.NormalizedPayload, string, string, string, bool) {
	payload := a.activeToolCalls[wireToolCallID]
	if a.agentID != codexAgentID {
		return payload, wireToolCallID, "", "", false
	}
	signal := codexSubagentSignalFromFrame(meta, title, rawInput)
	effectiveTitle := ""
	if signal == codexSubagentSignalNone && titleWasOmitted {
		inferredTitle, suppress := a.codexTitlelessSpawnUpdateTitleLocked(sessionID, wireToolCallID, meta, rawInput)
		if suppress {
			return nil, "", "", "", true
		}
		if inferredTitle != "" {
			title = inferredTitle
			effectiveTitle = inferredTitle
			signal = codexSubagentSignalCollaboration
		}
	}
	if signal == codexSubagentSignalNone {
		return payload, wireToolCallID, "", "", false
	}
	frame, ok := parseCodexSubagentFrame(meta, title, rawInput)
	if !ok {
		return nil, "", "", "", true
	}
	_, correlation, found := a.findCodexSubagentCorrelationLocked(
		sessionID,
		wireToolCallID,
		frame.result.ChildSessionID,
	)
	if !found {
		// A recognized Codex subagent update must never fall back to the bare
		// wire ID. codex-acp may reuse that ID for several sibling children;
		// without a unique child identity, mutating the active wire entry would
		// arbitrarily patch or complete the first sibling. Suppress the frame
		// until it can be correlated coherently.
		return nil, "", "", "", true
	}
	if effectiveTitle != "" && !correlation.validatedSpawn {
		return nil, "", "", "", true
	}
	a.touchCodexSubagentCorrelationLocked(correlation)
	a.pruneCodexCompletedCorrelationsLocked()
	return correlation.payload, correlation.emittedToolCallID, correlation.parentToolCallID, effectiveTitle, false
}

func (a *Adapter) codexTitlelessSpawnUpdateTitleLocked(
	sessionID string,
	wireToolCallID string,
	meta map[string]any,
	rawInput any,
) (string, bool) {
	if _, hasExplicitCodexMetadata := meta["codex"]; hasExplicitCodexMetadata {
		return "", false
	}
	spawnMeta := codexSubagentMetadata(meta, codexCollaborationSpawnAgent, rawInput)
	if codexSubagentSignalFromFrame(spawnMeta, "", rawInput) != codexSubagentSignalCollaboration {
		return "", false
	}
	frame, ok := parseCodexSubagentFrame(spawnMeta, "", rawInput)
	if !ok {
		return "", false
	}
	_, correlation, found := a.findCodexSubagentCorrelationLocked(
		sessionID,
		wireToolCallID,
		frame.result.ChildSessionID,
	)
	if found && correlation.validatedSpawn &&
		codexSenderThreadID(spawnMeta) == correlation.spawnSenderThreadID &&
		frame.prompt != "" && correlation.payload != nil && correlation.payload.SubagentTask() != nil &&
		correlation.payload.SubagentTask().Prompt == frame.prompt {
		return codexCollaborationSpawnAgent, false
	}
	return "", a.hasCodexValidatedSpawnLocked(sessionID, wireToolCallID)
}

func (a *Adapter) hasCodexValidatedSpawnLocked(sessionID, toolCallID string) bool {
	for key, correlation := range a.codexSubagentCorrelations {
		if key.sessionID == sessionID && key.toolCallID == toolCallID && correlation.validatedSpawn {
			return true
		}
	}
	return false
}

func (a *Adapter) clearCodexSubagentCorrelationsLocked(sessionID string) {
	if sessionID == "" {
		a.codexSubagentCorrelations = make(map[codexSubagentCorrelationKey]*codexSubagentCorrelation)
		a.codexEmittedToolCallIDs = make(map[string]map[string]*codexSubagentCorrelation)
		a.codexControlToolCalls = make(map[string]map[string]streams.SubagentControl)
		a.codexSubagentSequence = 0
		a.clearCopilotSubagentsLocked("")
		return
	}
	for key := range a.codexSubagentCorrelations {
		if key.sessionID == sessionID {
			delete(a.codexSubagentCorrelations, key)
		}
	}
	delete(a.codexEmittedToolCallIDs, sessionID)
	delete(a.codexControlToolCalls, sessionID)
	a.clearCopilotSubagentsLocked(sessionID)
}

func cloneSubagentPayload(payload *streams.NormalizedPayload) *streams.NormalizedPayload {
	return payload.Snapshot()
}

func mergeCodexSubagentPayload(current, candidate *streams.NormalizedPayload) {
	if current == nil || candidate == nil {
		return
	}
	dst, src := current.SubagentTask(), candidate.SubagentTask()
	if dst == nil || src == nil {
		return
	}
	fillIfEmpty(&dst.Description, src.Description)
	fillIfEmpty(&dst.Prompt, src.Prompt)
	fillIfEmpty(&dst.SubagentType, src.SubagentType)
	fillIfEmpty(&dst.Model, src.Model)
	fillIfEmpty(&dst.ChildSessionID, src.ChildSessionID)
	if codexSubagentStatusRank(src.Status) >= codexSubagentStatusRank(dst.Status) {
		fillCodexStatus(dst, src.Status)
	}
}

func fillCodexStatus(payload *streams.SubagentTaskPayload, status string) {
	if status != "" {
		payload.Status = status
	}
}

func codexSubagentStatusRank(status string) int {
	switch status {
	case toolStatusCompleted, toolStatusComplete, toolStatusErrored, toolStatusError,
		toolStatusInterrupted, toolStatusShutdown, toolStatusNotFound, toolStatusCancelled:
		return 3
	case codexSubagentRunningStatus, "inProgress", toolStatusInProgress:
		return 2
	case codexSubagentStarted, "pendingInit":
		return 1
	default:
		return 0
	}
}

func codexSubagentPayloadTerminal(payload *streams.NormalizedPayload) bool {
	return payload != nil &&
		payload.SubagentTask() != nil &&
		codexSubagentStatusRank(payload.SubagentTask().Status) == 3
}

func codexActivityToolStatus(payload *streams.NormalizedPayload) string {
	if codexSubagentPayloadTerminal(payload) {
		return toolStatusComplete
	}
	return toolStatusInProgress
}

// convertToolCallResultUpdate converts a ToolCallUpdate notification to an AgentEvent.
func (a *Adapter) convertToolCallResultUpdate(sessionID string, tcu *acp.SessionToolCallUpdate) *AgentEvent {
	return a.convertToolCallResultUpdateForGeneration(sessionID, tcu, a.currentPromptGeneration())
}

//nolint:gocognit,cyclop,funlen,maintidx // Correlated tool-call state changes remain in one adapter lock transaction.
func (a *Adapter) convertToolCallResultUpdateForGeneration(
	sessionID string,
	tcu *acp.SessionToolCallUpdate,
	promptGeneration uint64,
) *AgentEvent {
	if a.agentID == openCodeAgentID && !a.opencodeChildConversion.Load() {
		if event, handled := a.handleOpenCodeSubagentResultFrame(sessionID, tcu, promptGeneration); handled {
			return event
		}
	}
	toolCallID := string(tcu.ToolCallId)
	convertedContents := a.convertToolCallContents(tcu.Content)
	status := ""
	statusMissing := tcu.Status == nil
	if tcu.Status != nil {
		status = string(*tcu.Status)
	}
	// Normalize ACP status spellings for frontend and lifecycle consistency.
	switch status {
	case toolStatusCompleted:
		status = toolStatusComplete
	case "failed":
		status = toolStatusError
	}
	// Claude-acp sends incremental updates (title, rawInput, content) with no
	// Status field — e.g. the second tool_call_update for Bash carries the actual
	// command and human-readable title. The orchestrator only persists updates
	// with a known status, so without a synthesized "in_progress" here those
	// fields are silently dropped and the message stays on the placeholder
	// "Terminal" title from the initial pending tool_call.
	if status == "" && (tcu.Title != nil || tcu.RawInput != nil || len(tcu.Content) > 0 || len(tcu.Locations) > 0) {
		status = toolStatusInProgress
	}

	// Recognize Monitor registration: claude-acp sends `tool_call_update` with
	// status="completed" and a `Monitor started (task X, …)` rawOutput about a
	// second after the Monitor starts. That status is misleading — the Monitor
	// itself is just beginning. Override to "in_progress" so the card stays
	// open, and remember taskID -> toolCallID so subsequent task-notification
	// envelopes can route their events back to this card.
	monitorTaskID, isMonitorRegistrationCandidate := recognizeMonitorRegistration(tcu.Meta, tcu.RawOutput)

	// Cheap pre-lock inspection of the meta envelope. The override itself runs
	// under the lock so it can gate on payload kind (subagent_task only).
	isAsyncLaunchedSub := isSubagentAsyncLaunched(tcu.Meta)
	supplemental := toolCallUpdateSupplemental(tcu)
	mcpFrame, hasMCPFrame := a.dialect.parseMCPToolCall(tcu.Name, tcu.Meta, tcu.RawInput)
	if hasMCPFrame && !a.mcpToolCallFrameTrusted(sessionID, mcpFrame) {
		hasMCPFrame = false
	}
	pluginPromptGeneration := promptGeneration
	agentName, agentVersion := a.connectedAgentIdentity()
	var outputPath, terminalPath string
	var hasRawPath bool
	if a.backgroundWorkEnabled && verifiedClaudeTerminalBridge(a.agentID, agentName, agentVersion) {
		terminalPath = claudeTerminalLaunchPath(tcu.Meta, toolCallID, sessionID)
		if status == toolStatusComplete {
			stdout := normalizeFinalShellResult(tcu.RawOutput).stdout
			hasRawPath = strings.Contains(stdout, claudeShellOutputPrefix)
			outputPath, _ = claudeShellOutputPath(stdout, sessionID)
		}
	}

	a.mu.Lock()
	if a.isStaleClaudeNativeToolFrameLocked(sessionID) {
		a.mu.Unlock()
		return nil
	}
	if a.claudeMonitorToolCallSettledLocked(sessionID, toolCallID) {
		a.mu.Unlock()
		return nil
	}
	updateTitle := ""
	if tcu.Title != nil {
		updateTitle = *tcu.Title
	}
	payload, emittedToolCallID, codexParentToolCallID, codexEnrichmentTitle, suppressCodexUpdate := a.codexSubagentUpdateTargetLocked(
		sessionID,
		toolCallID,
		tcu.Meta,
		updateTitle,
		tcu.RawInput,
		tcu.Title == nil,
	)
	if suppressCodexUpdate {
		a.mu.Unlock()
		return nil
	}
	retiredToolUpdate := payload == nil && status != "" &&
		(a.isRetiredToolCallLocked(sessionID, toolCallID) ||
			(emittedToolCallID != "" && emittedToolCallID != toolCallID &&
				a.isRetiredToolCallLocked(sessionID, emittedToolCallID)))
	if retiredToolUpdate && !isMonitorRegistrationCandidate &&
		(status == toolStatusError || status == toolStatusComplete || status == toolStatusCancelled) {
		payload = a.takeCancelledToolPayloadLocked(sessionID, toolCallID)
	}
	monitorCommand := ""
	// Codex can open an MCP call with an update instead of a tool_call frame.
	if a.agentID == codexAgentID && payload == nil && hasMCPFrame && !retiredToolUpdate {
		payload = streams.NewMCPTool(mcpFrame.name, mcpFrame.arguments)
		payload.SetToolName(mcpFrame.name)
		payload.SetToolCallStartedAt(time.Now().UTC())
		a.activeToolCalls[emittedToolCallID] = payload
	}
	if payload != nil && !payload.IsMCPTool() && payload.Generic() != nil &&
		payload.Generic().Name == acpToolCallKindOther && tcu.RawInput != nil &&
		(a.agentID == cursorAgentID || a.agentID == grokAgentID) {
		if hasMCPFrame {
			promoted := streams.NewMCPTool(mcpFrame.name, mcpFrame.arguments)
			promoted.Generic().Output = payload.Generic().Output
			payload = promoted
			a.activeToolCalls[emittedToolCallID] = promoted
		}
	}
	canonicalMCPUpdate := payload != nil && payload.IsMCPTool() && payload.Generic() != nil
	if canonicalMCPUpdate && hasMCPFrame && a.agentID == agentacpcompat.AntigravityAgentID && payload.Generic().Name == mcpFrame.name {
		payload.Generic().Input = mcpFrame.arguments
	}
	updateToolName := a.resolveUpdateToolNameLocked(sessionID, toolCallID, payload, tcu.Name, tcu.Meta)
	if payload != nil && updateToolName != "" {
		payload.SetToolName(updateToolName)
	}
	if payload != nil && !canonicalMCPUpdate && (tcu.RawInput != nil || len(tcu.Locations) > 0) {
		a.normalizer.UpdatePayloadInput(payload, tcu.RawInput, supplemental)
	}
	if payload != nil && (tcu.Title != nil || tcu.Meta != nil || tcu.RawInput != nil || supplemental != nil) {
		enrichmentTitle := tcu.Title
		if enrichmentTitle == nil && codexEnrichmentTitle != "" {
			enrichmentTitle = &codexEnrichmentTitle
		}
		a.normalizer.EnrichFromToolCallUpdate(payload, enrichmentTitle, tcu.Meta, tcu.RawInput, supplemental)
	}

	isMonitorRegistration := false
	if isMonitorRegistrationCandidate {
		monitorCommand, isMonitorRegistration, status = a.registerMonitorRegistrationLocked(
			sessionID,
			monitorTaskID,
			toolCallID,
			payload,
			status,
		)
	}
	var earlyMonitorCompletion *claudeMonitorCompletion
	if isMonitorRegistration {
		if completion, ok := a.takePendingClaudeMonitorCompletionLocked(sessionID, monitorTaskID, toolCallID); ok {
			status, _ = claudeMonitorToolStatus(completion.State)
			statusMissing = false
			earlyMonitorCompletion = &completion
		}
	}
	var earlyMonitorSettlement *claudeMonitorSettlement
	var taskStopMonitorSettlement *claudeMonitorSettlement

	// A terminal tool_call_update for an already-tracked Monitor (the agent
	// proactively ended the watch). NormalizeToolResult would otherwise stomp
	// the `{monitor: …}` view in Generic.Output with the raw string body, so
	// we suppress the normalize call and let the closing-out logic below mark
	// the view as ended instead.
	isTrackedMonitor := !isMonitorRegistration && isMonitorMeta(tcu.Meta) && a.isTrackedMonitorLocked(sessionID, toolCallID)
	isTrackedMonitorTerminal := isTrackedMonitor && isTerminalToolUpdateStatus(status)

	// Recognize claude-acp's async-launched subagent envelope: the Task tool
	// successfully dispatched a background subagent. The dispatch IS terminal
	// for the Task tool itself — the subagent runs out-of-band and writes its
	// result to OutputFile, and no later tool_call_update arrives for it.
	// Override unconditionally (not gated on status == "") so a future SDK
	// version that adds Title/RawInput/Content to the async_launched frame
	// can't leave the card stuck after the earlier in_progress synthesis
	// kicked in. Gated on subagent_task payload kind so an unrelated
	// claudeCode-namespaced tool that happens to use the same status literal
	// can't accidentally terminate.
	if isAsyncLaunchedSub && payload != nil && payload.Kind() == streams.ToolKindSubagentTask {
		status = toolStatusComplete
	}

	// Update stored payload with tool result output. Skip for tracked-Monitor
	// terminal updates so Generic.Output stays the structured `{monitor: …}`
	// view rather than getting clobbered by the rawOutput string.
	recognizedShellUpdate := false
	var claudeTerminalObservation *streams.WorkloadRunObservation
	claudeOutputFinishID := ""
	if payload != nil && payload.Kind() == streams.ToolKindShellExec {
		recognizedShellUpdate = a.normalizer.NormalizeShellToolUpdate(payload, tcu.Meta, convertedContents, tcu.RawOutput)
		// A late result of a cancelled call repairs its card. It starts no work.
		if !retiredToolUpdate {
			a.normalizer.confirmBackgroundLaunch(payload, tcu.RawOutput)
		}
		if terminalPath != "" && payload.ShellExec().Output != nil {
			payload.ShellExec().Output.TerminalLaunchPath = terminalPath
		}
		if status == toolStatusComplete && verifiedClaudeTerminalBridge(a.agentID, agentName, agentVersion) &&
			payload.IsDetachedBackgroundLaunch() && payload.IsVerifiedBackgroundWork() &&
			payload.BackgroundWork().WorkID == "" {
			background := payload.BackgroundWork()
			payload.SetBackgroundWorkIdentity(background.Kind, toolCallID, background.Detached, background.Ended)
			if out := payload.ShellExec().Output; out != nil && out.TerminalLaunchPath != "" {
				if !hasRawPath {
					outputPath = out.TerminalLaunchPath
				} else if out.TerminalLaunchPath != outputPath {
					outputPath = ""
				}
				out.TerminalLaunchPath = ""
			}
		}
		if !retiredToolUpdate {
			a.registerClaudeShellOutputLocked(sessionID, payload, outputPath)
			if status == toolStatusComplete && sessionID == a.sessionID {
				a.recordOpenCodePluginClaimLocked(string(tcu.ToolCallId), pluginPromptGeneration, payload, tcu.RawOutput)
			}
		}
		if claudeBackgroundTerminalExit(
			a.agentID, agentName, agentVersion, tcu.Meta, toolCallID, payload,
		) {
			background := payload.BackgroundWork()
			payload.SetBackgroundWorkIdentity(background.Kind, background.WorkID, background.Detached, true)
			claudeTerminalObservation = detachedShellEndObservation(
				payload, emittedToolCallID, time.Now().UTC(),
			)
			claudeOutputFinishID = background.WorkID
		}
	} else if tcu.RawOutput != nil && payload != nil && !isTrackedMonitor {
		result := tcu.RawOutput
		if canonicalMCPUpdate {
			if normalizedResult, ok := a.dialect.normalizeMCPToolResult(tcu.RawOutput); ok {
				result = normalizedResult
			}
		}
		a.normalizer.NormalizeToolResult(payload, a.ompCardOutput(status, result))
	}
	var shellExitCode *int
	if payload != nil && payload.ShellExec() != nil && payload.ShellExec().Output != nil {
		shellExitCode = payload.ShellExec().Output.ExitCode
	}
	if status == "" && recognizedShellUpdate {
		status = toolStatusInProgress
	}
	if shellExitCode != nil && status != toolStatusCancelled {
		if *shellExitCode != 0 {
			status = toolStatusError
		} else if recognizedShellUpdate && status != toolStatusError {
			status = toolStatusComplete
		}
	}
	if shellExitCode != nil && payload != nil && payload.ShellExec() != nil {
		if background := payload.BackgroundWork(); background != nil && background.Kind == streams.BackgroundWorkKindShell {
			payload.SetBackgroundWorkIdentity(background.Kind, background.WorkID, background.Detached, true)
			if verifiedClaudeTerminalBridge(a.agentID, agentName, agentVersion) {
				claudeOutputFinishID = background.WorkID
			}
		}
	}
	if claudeTerminalObservation != nil {
		status = toolStatusComplete
		statusMissing = false
	}
	isTerminal := status == toolStatusComplete || status == toolStatusError || status == toolStatusCancelled
	if (a.agentID == claudeAgentID || a.agentID == mockAgentID) && status == toolStatusComplete && isTaskStopMeta(tcu.Meta) {
		if taskID, confirmed := recognizeTaskStopCompletedTaskID(tcu.Meta, tcu.RawOutput, tcu.RawInput, payload); confirmed {
			taskStopMonitorSettlement = a.settleTrackedMonitorFromTaskStopLocked(sessionID, taskID)
		}
	}

	// Subagent (Task) result metadata is split across meta (Claude) and
	// rawOutput (OpenCode/Cursor); enrich the stored payload from both.
	if payload != nil && payload.Kind() == streams.ToolKindSubagentTask {
		a.enrichSubagentResultLocked(
			sessionID,
			emittedToolCallID,
			promptGeneration,
			payload,
			tcu.Meta,
			tcu.RawOutput,
			isTerminal,
			status,
		)
	}

	// Preserve and mark-ended the Monitor view on tracked-Monitor terminal
	// updates so the card flips from "watching" to "ended" without losing
	// the accumulated event count or recent-events tail.
	var claudeMonitorObservation *streams.WorkloadRunObservation
	switch {
	case isMonitorRegistration && earlyMonitorCompletion != nil && payload != nil:
		seedMonitorView(payload, monitorTaskID, monitorCommand)
		if a.agentID == claudeAgentID || a.agentID == mockAgentID {
			payload.SetMonitorIdentity(monitorTaskID, false)
		}
		earlyMonitorSettlement = a.settleClaudeMonitorLocked(sessionID, *earlyMonitorCompletion, payload)
	case isMonitorRegistration && payload != nil:
		seedMonitorView(payload, monitorTaskID, monitorCommand)
		if a.agentID == claudeAgentID || a.agentID == mockAgentID {
			payload.SetMonitorIdentity(monitorTaskID, false)
		}
	case isTrackedMonitorTerminal && isTerminal && payload != nil:
		claudeMonitorObservation = a.settleTrackedMonitorFromACPUpdateLocked(sessionID, toolCallID, status, payload)
	}

	// Merge provider content diffs into modify_file after rawInput evidence so
	// confirmed diffs can supersede previews and multiple targets stay separate.
	if payload != nil && payload.Kind() == streams.ToolKindModifyFile {
		if mf := payload.ModifyFile(); mf != nil {
			mergeModifyFileContents(mf, tcu.Content)
			if statusFailedStatus(status) {
				streams.ClearModifyFileTotals(mf)
				if text := toolErrorText(tcu.RawOutput, convertedContents); text != "" {
					mf.Error = text
				}
			}
		}
	}

	parentToolCallID := parentToolUseID(tcu.Meta)
	if codexParentToolCallID != "" {
		parentToolCallID = codexParentToolCallID
	}
	if parentToolCallID == "" && a.agentID == copilotAgentID {
		parentToolCallID = a.copilotSubagentParentToolCallIDLocked(
			sessionID,
			copilotChildAgentID(tcu.Meta),
			emittedToolCallID,
		)
	}
	if parentToolCallID == "" {
		parentToolCallID = a.toolCallParents[emittedToolCallID]
	}
	var copilotShellSettlement *AgentEvent
	copilotShellLaunched := false
	if status == toolStatusComplete {
		copilotShellSettlement, copilotShellLaunched = a.trackCopilotShellLocked(
			sessionID, emittedToolCallID, parentToolCallID, payload, tcu.RawOutput, retiredToolUpdate,
		)
	}

	if isTerminal {
		delete(a.antigravityPermissionToolNames, permissionToolNameKey{
			sessionID: sessionID, toolCallID: toolCallID,
		})
		if payload == nil || !payload.IsActiveBackgroundWork() || copilotShellLaunched {
			if _, tracked := a.activeToolCalls[emittedToolCallID]; tracked {
				a.retireToolCallLocked(sessionID, toolCallID)
				if emittedToolCallID != toolCallID {
					a.retireToolCallLocked(sessionID, emittedToolCallID)
				}
			}
			delete(a.activeToolCalls, emittedToolCallID)
			a.deleteToolCallNameLocked(sessionID, toolCallID)
			a.forgetPromptHandoffToolLocked(emittedToolCallID)
		}
		// Also drop tracked Monitor: this terminal update is the
		// agent-emitted close, so the prompt-end sweep must not re-emit a
		// "Monitor exited" event for this same toolCallID.
		if isTrackedMonitorTerminal {
			a.dropMonitorByToolCallIDLocked(sessionID, toolCallID)
		}
	}
	var idleReader *claudeMonitorCompletionReader
	if state := a.claudeMonitorReaders[sessionID]; state != nil && (isMonitorRegistration || isTerminal) {
		if _, launched := state.launches[toolCallID]; launched {
			delete(state.launches, toolCallID)
			idleReader = a.releaseIdleClaudeMonitorReaderLocked(sessionID, state)
		}
	}
	emittedPayload := cloneSubagentPayload(payload)
	a.mu.Unlock()
	if idleReader != nil {
		_ = idleReader.Close()
	}
	if claudeOutputFinishID != "" && a.claudeShellOutput != nil {
		a.claudeShellOutput.finish(sessionID, claudeOutputFinishID)
	}
	earlyMonitorSettlement.sendBackgroundWork(a)
	taskStopMonitorSettlement.send(a)
	if copilotShellSettlement != nil {
		a.sendUpdate(*copilotShellSettlement)
	}
	a.trackToolCallLineage(emittedToolCallID, parentToolCallID)

	// ScheduleWakeup tracking: tool_call_update is where rawInput.prompt and
	// `_meta.claudeCode.toolResponse.scheduledFor` typically arrive. Once both
	// are known, schedule the synthetic prompt; on terminal status, clean up.
	a.handleWakeupEvent(sessionID, toolCallID, tcu.Meta, tcu.RawInput, isTerminal)

	// Todo tools from MCP-style runtimes report the final list in the completion
	// output rather than through ACP's native plan notification. Feed those
	// entries into the same plan stream Claude/Codex already use so the existing
	// above-input todo indicator updates without a separate UI path. Emitted
	// after the adapter lock is released because sendUpdate takes a read lock
	// and sync.RWMutex is not reentrant.
	if tcu.RawOutput != nil && !a.opencodeChildConversion.Load() {
		if entries, ok := planEntriesFromTodosResult(tcu.RawOutput); ok {
			a.sendUpdate(AgentEvent{
				Type:        streams.EventTypePlan,
				SessionID:   sessionID,
				PlanEntries: entries,
			})
		}
	}

	// When a switch_mode tool carries a plan (e.g. ExitPlanMode), emit it
	// as an agent_plan event so the orchestrator creates a visible plan message.
	if tcu.RawInput != nil && !a.opencodeChildConversion.Load() {
		if inputMap, ok := tcu.RawInput.(map[string]any); ok {
			if planContent, ok := inputMap["plan"].(string); ok && planContent != "" {
				a.sendUpdate(AgentEvent{
					Type:        streams.EventTypeAgentPlan,
					SessionID:   sessionID,
					ToolCallID:  emittedToolCallID,
					PlanContent: planContent,
				})
			}
		}
	}

	// Extract title from update if present
	var title string
	if tcu.Title != nil {
		title = *tcu.Title
	}

	return &AgentEvent{
		Type:              streams.EventTypeToolUpdate,
		SessionID:         sessionID,
		ToolCallID:        emittedToolCallID,
		ParentToolCallID:  parentToolCallID,
		ToolTitle:         title,
		ToolStatus:        status,
		ToolStatusMissing: statusMissing,
		SettledToolUpdate: retiredToolUpdate,
		NormalizedPayload: emittedPayload,
		ToolCallContents:  convertedContents,
		BackgroundWork:    selectWorkloadObservation(claudeTerminalObservation, claudeMonitorObservation),
	}
}

// registerClaudeShellOutputLocked registers a validated Claude output file and
// advertises streaming for its verified detached shell workload.
func (a *Adapter) registerClaudeShellOutputLocked(
	sessionID string,
	payload *streams.NormalizedPayload,
	outputPath string,
) bool {
	if outputPath == "" || payload == nil || a.claudeShellOutput == nil ||
		a.sessionID != sessionID || !payload.IsDetachedBackgroundLaunch() || !payload.IsVerifiedBackgroundWork() {
		return false
	}
	background := payload.BackgroundWork()
	if background == nil || background.WorkID == "" ||
		!a.claudeShellOutput.follow(sessionID, background.WorkID, outputPath) {
		return false
	}
	capabilities := streams.InspectionOnlyWorkloadCapabilities()
	if background.Capabilities != nil {
		capabilities = *background.Capabilities
	}
	capabilities.Output = "stream"
	payload.SetBackgroundWorkCapabilities(capabilities)
	return true
}

func (a *Adapter) enrichSubagentResultLocked(
	sessionID, emittedToolCallID string,
	promptGeneration uint64,
	payload *streams.NormalizedPayload,
	meta map[string]any,
	rawOutput any,
	isTerminal bool,
	status string,
) {
	resumedClaudeSubagent := a.isClaudeSubagentResumedLocked(sessionID, emittedToolCallID, promptGeneration)
	backgroundBeforeEnrichment := snapshotClaudeBackgroundWork(payload, resumedClaudeSubagent)
	a.normalizer.EnrichSubagentResult(payload, meta, rawOutput)
	restoreBackgroundWork(payload, backgroundBeforeEnrichment)
	if a.agentID == grokAgentID {
		applyGrokLaunchDetachedFallbackLocked(payload, rawOutput, isTerminal, status)
		a.reconcileGrokSubagentCardLocked(payload, emittedToolCallID)
	}
	a.updateCopilotSubagentCallLocked(sessionID, emittedToolCallID, payload, isTerminal)
	if isTerminal && a.agentID == codexAgentID && strings.TrimSpace(payload.SubagentTask().Status) == "" {
		fillCodexStatus(payload.SubagentTask(), status)
	}
	if isTerminal && status == toolStatusError {
		fillSubagentFailureReason(payload.SubagentTask(), rawOutput)
	}
	if payload.BackgroundWork() != nil && !resumedClaudeSubagent {
		stampSubagentBackgroundWork(payload, a.agentID)
	}
	a.stampClaudeSubagentWorkID(payload, emittedToolCallID)
	a.trackClaudeSubagentCallLocked(sessionID, emittedToolCallID, promptGeneration, payload)
	if isTerminal && a.agentID == codexAgentID && codexSubagentPayloadTerminal(payload) {
		a.markCodexSubagentTerminalLocked(sessionID, emittedToolCallID)
	}
}

// fillSubagentFailureReason keeps the error text of a failed launch as its
// result. The text is a plain string or an array of text blocks.
func fillSubagentFailureReason(subagent *streams.SubagentTaskPayload, rawOutput any) {
	if subagent.ResultText != "" {
		return
	}
	subagent.ResultText = toolErrorText(rawOutput, nil)
	if subagent.ResultText == "" {
		subagent.ResultText = contentBlocksText(rawOutput)
	}
}

// stampClaudeSubagentWorkID anchors a Claude/mock subagent's durable workload
// identity to the launch tool call. The normalizer creates the identity before
// the provider reports the child agent ID, so the tool call ID is the only
// stable key available at every frame.
func (a *Adapter) stampClaudeSubagentWorkID(payload *streams.NormalizedPayload, toolCallID string) {
	if !isClaudeSubagentLifecycleAgent(a.agentID) || payload == nil || toolCallID == "" {
		return
	}
	background := payload.BackgroundWork()
	if background == nil || background.Kind != streams.BackgroundWorkKindSubagent || background.WorkID != "" {
		return
	}
	payload.SetBackgroundWorkIdentity(background.Kind, toolCallID, background.Detached, background.Ended)
}

func snapshotClaudeBackgroundWork(
	payload *streams.NormalizedPayload,
	resumedClaudeSubagent bool,
) *streams.BackgroundWorkPayload {
	if payload == nil || !resumedClaudeSubagent || payload.BackgroundWork() == nil {
		return nil
	}
	backgroundCopy := *payload.BackgroundWork()
	if backgroundCopy.Capabilities != nil {
		capabilitiesCopy := *backgroundCopy.Capabilities
		backgroundCopy.Capabilities = &capabilitiesCopy
	}
	return &backgroundCopy
}

func restoreBackgroundWork(
	payload *streams.NormalizedPayload,
	background *streams.BackgroundWorkPayload,
) {
	if payload == nil || background == nil || payload.BackgroundWork() == nil {
		return
	}
	*payload.BackgroundWork() = *background
}

func (a *Adapter) markCodexSubagentTerminalLocked(sessionID, emittedToolCallID string) {
	if a.agentID != codexAgentID || emittedToolCallID == "" {
		return
	}
	for key, correlation := range a.codexSubagentCorrelations {
		if key.sessionID != sessionID || correlation.emittedToolCallID != emittedToolCallID {
			continue
		}
		correlation.terminalSeen = true
		a.codexSubagentSequence++
		correlation.lastSeen = a.codexSubagentSequence
		break
	}
	a.pruneCodexCompletedCorrelationsLocked()
}

// resolveToolCallIdentity keeps the programmatic tool name across updates that
// omit it, falling back to provider metadata before the ACP kind.
func resolveToolCallIdentity(agentID, kind string, name *string, meta map[string]any) string {
	if name != nil && strings.TrimSpace(*name) != "" {
		return strings.TrimSpace(*name)
	}
	if metaName := claudeMetaToolName(meta); metaName != "" {
		return metaName
	}
	if agentID == grokAgentID {
		if metaName := grokMetaToolName(meta); metaName != "" {
			return metaName
		}
	}
	return kind
}

func claudeMetaToolName(meta map[string]any) string {
	if meta == nil {
		return ""
	}
	cc, _ := meta["claudeCode"].(map[string]any)
	if cc == nil {
		return ""
	}
	name, _ := cc["toolName"].(string)
	return strings.TrimSpace(name)
}

func toolCallNameKey(sessionID, toolCallID string) string {
	return sessionID + "\x00" + toolCallID
}

func (a *Adapter) recordToolCallName(sessionID, toolCallID, name string) {
	if toolCallID == "" || name == "" {
		return
	}
	a.mu.Lock()
	if a.toolCallNames == nil {
		a.toolCallNames = make(map[string]string)
	}
	a.toolCallNames[toolCallNameKey(sessionID, toolCallID)] = name
	a.mu.Unlock()
}

func (a *Adapter) deleteToolCallNameLocked(sessionID, toolCallID string) {
	delete(a.toolCallNames, toolCallNameKey(sessionID, toolCallID))
}

func (a *Adapter) resolveUpdateToolNameLocked(
	sessionID, toolCallID string,
	payload *streams.NormalizedPayload,
	name *string,
	meta map[string]any,
) string {
	resolved := ""
	if name != nil && strings.TrimSpace(*name) != "" {
		resolved = strings.TrimSpace(*name)
	} else if metaName := claudeMetaToolName(meta); metaName != "" {
		resolved = metaName
	} else if a.agentID == grokAgentID {
		if metaName := grokMetaToolName(meta); metaName != "" {
			resolved = metaName
		}
	}
	if resolved == "" {
		resolved = a.toolCallNames[toolCallNameKey(sessionID, toolCallID)]
	}
	if resolved == "" && payload != nil {
		resolved = payload.ToolName()
	}
	if resolved != "" {
		if a.toolCallNames == nil {
			a.toolCallNames = make(map[string]string)
		}
		a.toolCallNames[toolCallNameKey(sessionID, toolCallID)] = resolved
	}
	return resolved
}

func statusFailed(status acp.ToolCallStatus) bool {
	switch string(status) {
	case toolStatusError, toolStatusErrored, "failed":
		return true
	default:
		return false
	}
}

func toolErrorText(rawOutput any, contents []streams.ToolCallContentItem) string {
	if rawOutput != nil {
		if resultMap, ok := rawOutput.(map[string]any); ok {
			if text, _ := resultMap["error"].(string); strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
		if text := strings.TrimSpace(extractRawOutput(rawOutput)); text != "" {
			return text
		}
	}
	for _, item := range contents {
		if item.Content != nil && item.Content.Type == contentTypeText && strings.TrimSpace(item.Content.Text) != "" {
			return strings.TrimSpace(item.Content.Text)
		}
	}
	return ""
}

func statusFailedStatus(status string) bool {
	switch status {
	case toolStatusError, toolStatusErrored, "failed", toolStatusCancelled, toolStatusInterrupted:
		return true
	default:
		return false
	}
}

func mergeToolCallFileContents(payload *streams.NormalizedPayload, contents []acp.ToolCallContent) {
	if payload == nil || payload.Kind() != streams.ToolKindModifyFile {
		return
	}
	if mf := payload.ModifyFile(); mf != nil {
		mergeModifyFileContents(mf, contents)
	}
}

// mergeModifyFileContents converts ACP content diffs into per-path mutation
// groups and replaces matching snapshot entries without cross-file ownership.
func mergeModifyFileContents(mf *streams.ModifyFilePayload, contents []acp.ToolCallContent) {
	if mf == nil {
		return
	}
	oldParent := mf.FilePath
	order := make([]string, 0)
	grouped := make(map[string][]streams.FileMutation)
	explicitPaths := make(map[string]bool)
	for _, content := range contents {
		if content.Diff != nil && content.Diff.Path != "" {
			explicitPaths[content.Diff.Path] = true
		}
	}
	ambiguous := false
	for _, content := range contents {
		if content.Diff == nil {
			continue
		}
		diff := content.Diff
		path := diff.Path
		if path == "" {
			path = resolveUnscopedContentPath(mf, oldParent, explicitPaths)
		}
		if path == "" {
			ambiguous = true
			continue
		}
		mutation := acpDiffMutation(path, diff)
		if _, seen := grouped[path]; !seen {
			order = append(order, path)
		}
		grouped[path] = append(grouped[path], mutation)
	}
	groups := make([]streams.FileMutationGroup, 0, len(order))
	for _, path := range order {
		mutations := grouped[path]
		if len(mutations) > 1 {
			for index := range mutations {
				mutations[index].WithholdTotals()
			}
		}
		groups = append(groups, streams.FileMutationGroup{Path: path, Mutations: mutations})
	}
	if ambiguous {
		mf.Omitted = true
	}
	if len(groups) > 0 {
		streams.ApplyModifyFileSnapshot(mf, groups)
	}
}

func resolveUnscopedContentPath(mf *streams.ModifyFilePayload, parent string, explicitPaths map[string]bool) string {
	var candidate string
	switch {
	case parent != "" && len(mf.Mutations) == 0:
		candidate = parent
	case parent != "":
		targets := make(map[string]bool)
		for _, mutation := range mf.Mutations {
			target := mutation.FilePath
			if target == "" {
				target = parent
			}
			if target != "" {
				targets[target] = true
			}
		}
		if len(targets) == 1 && targets[parent] {
			candidate = parent
		}
	case len(mf.Mutations) == 1 && mf.Mutations[0].FilePath != "":
		candidate = mf.Mutations[0].FilePath
	}
	if candidate == "" {
		return ""
	}
	if len(explicitPaths) == 0 {
		return candidate
	}
	if len(explicitPaths) == 1 && explicitPaths[candidate] {
		return candidate
	}
	return ""
}

func acpDiffMutation(path string, diff *acp.ToolCallContentDiff) streams.FileMutation {
	if diff.OldText == nil {
		return streams.FileMutation{
			Type:      streams.MutationCreate,
			FilePath:  path,
			Content:   diff.NewText,
			LineCount: lineCountPointer(diff.NewText),
		}
	}
	mutation := streams.FileMutation{Type: streams.MutationPatch, FilePath: path}
	unified, exact := shared.GenerateUnifiedDiffExact(*diff.OldText, diff.NewText, path, 1)
	if unified == "" {
		return mutation
	}
	quality := streams.DiffQualityGenerated
	if exact {
		quality = streams.DiffQualitySnippet
		if streams.DiffContextLines(unified) > 0 {
			quality = streams.DiffQualityConfirmed
		}
	}
	mutation.SetDiff(unified, quality)
	applyConfirmedACPCounts(&mutation, unified)
	return mutation
}

func applyConfirmedACPCounts(mutation *streams.FileMutation, diff string) {
	if mutation.DiffQuality() != streams.DiffQualityConfirmed {
		return
	}
	if additions, deletions, ok := streams.CountDiffLines(diff); ok {
		mutation.SetCounts(additions, deletions)
	}
}

// enrichModifyFileFromContents updates a ModifyFilePayload with data from
// tool_call_contents.
func enrichModifyFileFromContents(mf *streams.ModifyFilePayload, contents []acp.ToolCallContent) {
	mergeModifyFileContents(mf, contents)
}

func (a *Adapter) registerMonitorRegistrationLocked(
	sessionID string,
	monitorTaskID string,
	toolCallID string,
	payload *streams.NormalizedPayload,
	status string,
) (string, bool, string) {
	if status != toolStatusComplete {
		a.logger.Warn("ignoring non-terminal monitor registration",
			zap.String("session_id", sessionID),
			zap.String("task_id", monitorTaskID),
			zap.String("tool_call_id", toolCallID),
			zap.String("status", status))
		return "", false, status
	}

	cmd, ok := validMonitorCommandFromPayload(payload)
	if !ok {
		a.logger.Warn("ignoring malformed monitor registration",
			zap.String("session_id", sessionID),
			zap.String("task_id", monitorTaskID),
			zap.String("tool_call_id", toolCallID))
		return "", false, status
	}

	a.trackMonitorLocked(sessionID, monitorTaskID, toolCallID)
	a.logger.Info("monitor registered",
		zap.String("session_id", sessionID),
		zap.String("task_id", monitorTaskID),
		zap.String("tool_call_id", toolCallID))
	return cmd, true, toolStatusInProgress
}

func toolCallUpdateSupplemental(tcu *acp.SessionToolCallUpdate) map[string]any {
	return locationsArgsFromACP(tcu.Locations)
}

// locationsArgsFromACP builds the locations/path args map shared by initial tool_call
// frames and tool_call_update supplemental maps.
func locationsArgsFromACP(locations []acp.ToolCallLocation) map[string]any {
	if len(locations) == 0 {
		return nil
	}
	locMaps := make([]map[string]any, len(locations))
	for i, loc := range locations {
		locMap := map[string]any{keyPath: loc.Path}
		if loc.Line != nil {
			locMap["line"] = *loc.Line
		}
		locMaps[i] = locMap
	}
	return map[string]any{
		keyLocations: locMaps,
		keyPath:      locations[0].Path,
	}
}
