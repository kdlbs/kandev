package acp

import "github.com/kandev/kandev/internal/agentctl/types/streams"

func (a *Adapter) beginContinuationPermission(turn *promptTurnState, sessionID, toolCallID string, options []PermissionOption) func(*PermissionResponse, error) {
	a.mu.RLock()
	eligible := sessionID == a.sessionID && !a.isLoadingSession
	support := a.dialect.continuationSupport
	a.mu.RUnlock()
	if !eligible || turn == nil || turn.promptGeneration == 0 {
		return nil
	}
	turn.evidenceMu.Lock()
	opencodeSettled := support == streams.ContinuationOpenCodeLiveSessionSettledTools
	supported := support == streams.ContinuationNativeSavedHistoryV2 ||
		support == streams.ContinuationAgentManagedToolsV3 || opencodeSettled
	limitExceeded := turn.continuationPermissions >= continuationToolLimit ||
		(!opencodeSettled && len(turn.continuationPermissionTools) >= continuationToolLimit)
	if !supported || toolCallID == "" || limitExceeded {
		turn.continuationUnsafe = true
		turn.continuationPermissionUnsafe = true
		turn.evidenceMu.Unlock()
		return nil
	}
	if _, exists := turn.continuationPermissionTools[toolCallID]; exists {
		turn.continuationUnsafe = true
		turn.continuationPermissionUnsafe = true
		turn.evidenceMu.Unlock()
		return nil
	}
	turn.continuationPermissions++
	if turn.continuationPermissionTools == nil {
		turn.continuationPermissionTools = make(map[string]struct{})
	}
	turn.continuationPermissionTools[toolCallID] = struct{}{}
	turn.evidenceMu.Unlock()
	offered := append([]PermissionOption(nil), options...)
	// The captured turn owns resolution even after a successor starts.
	return func(response *PermissionResponse, err error) {
		turn.evidenceMu.Lock()
		defer turn.evidenceMu.Unlock()
		turn.continuationPermissions--
		if err != nil || !continuationPermissionAllowed(offered, response) {
			turn.continuationUnsafe = true
			turn.continuationPermissionUnsafe = true
		}
	}
}

func continuationPermissionAllowed(options []PermissionOption, response *PermissionResponse) bool {
	if response == nil || response.Cancelled || response.OptionID == "" {
		return false
	}
	matches, allowed := 0, false
	for _, option := range options {
		if option.OptionID == response.OptionID {
			matches++
			allowed = option.Kind == streams.PermissionOptionKindAllowOnce || option.Kind == streams.PermissionOptionKindAllowAlways
		}
	}
	return matches == 1 && allowed
}
