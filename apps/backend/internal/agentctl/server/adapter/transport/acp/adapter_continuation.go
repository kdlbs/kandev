package acp

import (
	"strings"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const continuationToolLimit = 256

func (a *Adapter) continuationSafetySnapshot(turn *promptTurnState) *streams.ContinuationSafetySnapshot {
	a.mu.RLock()
	support := a.dialect.continuationSupport
	sessionID := a.sessionID
	supported := support != "" &&
		(a.capabilities.LoadSession || a.capabilities.SessionCapabilities.Resume != nil) && sessionID != ""
	unresolvedBackground := support == streams.ContinuationOpenCodeLiveSessionSettledTools &&
		supported && a.sessionHasUnresolvedBackgroundWorkLocked(sessionID)
	a.mu.RUnlock()
	if !supported || turn == nil || turn.promptGeneration == 0 {
		return nil
	}
	turn.evidenceMu.Lock()
	defer turn.evidenceMu.Unlock()
	if turn.continuationSupportOverride != "" {
		support = turn.continuationSupportOverride
	} else if support == streams.ContinuationOpenCodeLiveSessionSettledTools {
		// OpenCode continuation is eligible only for its recognized storage
		// failure envelope; ordinary failures keep the evidence observation
		// active without publishing a snapshot.
		return nil
	}
	opencodeSettledTools := support == streams.ContinuationOpenCodeLiveSessionSettledTools
	snapshot := &streams.ContinuationSafetySnapshot{
		Support:          support,
		PromptGeneration: turn.promptGeneration,
		Known:            true,
		Unsafe:           turn.continuationUnsafe || (opencodeSettledTools && unresolvedBackground),
		Pending:          turn.continuationPermissions != 0,
		PermissionsResolved: support == streams.ContinuationAgentManagedToolsV3 &&
			turn.continuationPermissions == 0 && !turn.continuationPermissionUnsafe,
	}
	for _, settled := range turn.continuationTools {
		if settled {
			if support == streams.ContinuationNativeSavedHistoryV1 {
				snapshot.CompletedReads++
			} else if !opencodeSettledTools {
				snapshot.CompletedTools++
			}
		} else {
			snapshot.Pending = true
		}
	}
	for id := range turn.continuationPermissionTools {
		if _, observed := turn.continuationTools[id]; !observed {
			snapshot.Pending = true
			if support == streams.ContinuationAgentManagedToolsV3 {
				snapshot.PermissionsResolved = false
			}
		}
	}
	return snapshot
}

func (a *Adapter) observeContinuationSafety(n acpsdk.SessionNotification, generation uint64) {
	a.mu.RLock()
	supported := a.dialect.continuationSupport != "" &&
		string(n.SessionId) == a.sessionID && !a.isLoadingSession
	support := a.dialect.continuationSupport
	a.mu.RUnlock()
	turn := a.currentPromptTurn()
	if !supported || turn == nil || generation == 0 || turn.promptGeneration != generation {
		return
	}
	turn.evidenceMu.Lock()
	defer turn.evidenceMu.Unlock()
	if turn.continuationUnsafe {
		return
	}
	u := n.Update
	turn.observeContinuationCall(u.ToolCall, support)
	turn.observeContinuationUpdate(u.ToolCallUpdate, support)
}

func (t *promptTurnState) observeContinuationCall(call *acpsdk.SessionUpdateToolCall, support streams.ContinuationSupport) {
	if call == nil {
		return
	}
	id := string(call.ToolCallId)
	_, duplicate := t.continuationTools[id]
	settled := continuationToolSettled(support, call.Status)
	if id == "" || duplicate || !continuationStatusValidFor(support, call.Status) ||
		continuationToolLimitExceeded(t.continuationTools, support, settled) {
		t.continuationUnsafe = true
		return
	}
	if continuationHasUnownedWork(support, call.Meta, call.Name, call.Title, call.RawInput, call.RawOutput) {
		t.continuationUnsafe = true
		return
	}
	if support == streams.ContinuationNativeSavedHistoryV1 {
		if call.Kind != acpsdk.ToolKindRead || !continuationReadPayload(call.Meta, call.RawInput) {
			t.continuationUnsafe = true
			return
		}
	}
	if t.continuationTools == nil {
		t.continuationTools = make(map[string]bool)
	}
	t.continuationTools[id] = settled
}

func (t *promptTurnState) observeContinuationUpdate(update *acpsdk.SessionToolCallUpdate, support streams.ContinuationSupport) {
	if update == nil {
		return
	}
	id := string(update.ToolCallId)
	settled, exists := t.continuationTools[id]
	if !exists {
		t.continuationUnsafe = true
		return
	}
	title := ""
	if update.Title != nil {
		title = *update.Title
	}
	if continuationHasUnownedWork(support, update.Meta, update.Name, title, update.RawInput, update.RawOutput) {
		t.continuationUnsafe = true
		return
	}
	if support == streams.ContinuationNativeSavedHistoryV1 {
		if !continuationReadPayload(update.Meta, update.RawInput) ||
			(update.Kind != nil && *update.Kind != acpsdk.ToolKindRead) {
			t.continuationUnsafe = true
			return
		}
	}
	if update.Status != nil {
		nextSettled := continuationToolSettled(support, *update.Status)
		if !continuationStatusValidFor(support, *update.Status) || (settled && !nextSettled) {
			t.continuationUnsafe = true
			return
		}
		t.continuationTools[id] = nextSettled
	}
}

func continuationStatusValidFor(support streams.ContinuationSupport, status acpsdk.ToolCallStatus) bool {
	switch status {
	case acpsdk.ToolCallStatusPending, acpsdk.ToolCallStatusInProgress, acpsdk.ToolCallStatusCompleted:
		return true
	case acpsdk.ToolCallStatusFailed:
		return support == streams.ContinuationOpenCodeLiveSessionSettledTools
	default:
		return false
	}
}

func continuationToolSettled(support streams.ContinuationSupport, status acpsdk.ToolCallStatus) bool {
	if status == acpsdk.ToolCallStatusCompleted {
		return true
	}
	return support == streams.ContinuationOpenCodeLiveSessionSettledTools && status == acpsdk.ToolCallStatusFailed
}

func continuationToolLimitExceeded(tools map[string]bool, support streams.ContinuationSupport, newSettled bool) bool {
	if support != streams.ContinuationOpenCodeLiveSessionSettledTools {
		return len(tools) >= continuationToolLimit
	}
	if newSettled {
		return false
	}
	unsettled := 0
	for _, settled := range tools {
		if !settled {
			unsettled++
		}
	}
	return unsettled >= continuationToolLimit
}

func continuationHasUnownedWork(
	support streams.ContinuationSupport,
	meta map[string]any,
	name *string,
	title string,
	input, output any,
) bool {
	if strings.EqualFold(strings.TrimSpace(title), "Task: Subagent task") || isSubagentOrBackgroundMeta(meta) ||
		parentToolUseID(meta) != "" || isSubagentSignal(meta, title, input) ||
		(support == streams.ContinuationOpenCodeLiveSessionSettledTools &&
			isOpenCodeSubagentToolCall(name, title, input)) {
		return true
	}
	if rawInput, ok := input.(map[string]any); ok && isBackgroundExecInput(rawInput) {
		return true
	}
	if rawOutput, ok := output.(map[string]any); ok {
		var result SubagentTaskResult
		return cursorSubagentResult(rawOutput, &result) && result.IsAsync
	}
	return false
}

func isSubagentOrBackgroundMeta(meta map[string]any) bool {
	if meta == nil {
		return false
	}
	if isBg, ok := meta["isBackground"].(bool); ok && isBg {
		return true
	}
	if parentID, ok := meta["parentToolUseId"].(string); ok && parentID != "" {
		return true
	}
	if parentID, ok := meta["parentToolCallId"].(string); ok && parentID != "" {
		return true
	}
	return false
}

// Only metadata fields verified on the Cursor read wire are accepted.
func continuationReadPayload(meta map[string]any, input any) bool {
	for key := range meta {
		if key != "durationMs" {
			return false
		}
	}
	if input == nil {
		return true
	}
	raw, ok := input.(map[string]any)
	if !ok {
		return false
	}
	for key := range raw {
		if key != "path" && key != "offset" && key != "limit" {
			return false
		}
	}
	return true
}

func (a *Adapter) storageContinuationForError(turn *promptTurnState, err error) *streams.ContinuationSafetySnapshot {
	if a.dialect.promptErrorKind == nil || a.dialect.continuationSupportForError == nil ||
		a.dialect.promptErrorKind(err) == "" {
		return nil
	}
	support := a.dialect.continuationSupportForError(err)
	if support == "" {
		return nil
	}
	turn.evidenceMu.Lock()
	turn.continuationSupportOverride = support
	turn.evidenceMu.Unlock()
	return a.continuationSafetySnapshot(turn)
}

func (a *Adapter) poisonContinuationSafety() {
	turn := a.currentPromptTurn()
	if turn == nil {
		return
	}
	turn.evidenceMu.Lock()
	turn.continuationUnsafe = true
	turn.evidenceMu.Unlock()
}
