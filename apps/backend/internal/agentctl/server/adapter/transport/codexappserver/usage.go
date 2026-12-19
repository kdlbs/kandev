package codexappserver

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
)

const (
	nativeUsageSchemaVersion      = 1
	nativeUsageSourceTurnFallback = "turn_fallback"
)

func (a *Adapter) handleTokenUsageNotification(params map[string]any) {
	var notification protocol.ThreadTokenUsageUpdatedNotification
	encoded, err := json.Marshal(params)
	if err != nil || json.Unmarshal(encoded, &notification) != nil || notification.ThreadID == "" || notification.TurnID == "" {
		return
	}
	if !tokenUsageParamsPresent(params) || !validTokenUsageBreakdown(notification.TokenUsage.Total) {
		return
	}
	threadID := notification.ThreadID
	turnID := notification.TurnID
	key := nativeTurnKey(threadID, turnID)
	total := notification.TokenUsage.Total

	a.mu.Lock()
	if notification.TokenUsage.ModelContextWindow != nil && *notification.TokenUsage.ModelContextWindow > 0 {
		a.latestContextWindows[threadID] = *notification.TokenUsage.ModelContextWindow
	}
	activeTurn, hasActive := a.threadActiveTurn[threadID]
	if hasActive && activeTurn != turnID {
		// A late notification for an earlier known turn must not replace the
		// active turn's high-water snapshot, but its completed final total can
		// still settle the earlier turn and seed later unobserved baselines.
		known := false
		if _, begun := a.turnModels[key]; begun {
			known = true
		}
		if a.completedProviderTurns[key] {
			known = true
		}
		if !known || !a.storeTurnSnapshotLocked(key, total) {
			a.mu.Unlock()
			return
		}
		candidates := a.applyLateTurnBoundaryLocked(threadID, turnID, total)
		for _, candidate := range a.settledFallbackCandidatesLocked(threadID, candidates) {
			a.mu.Unlock()
			a.emitFallbackObservation(threadID, candidate.turnID, candidate.baseline, candidate.current)
			a.mu.Lock()
		}
		a.mu.Unlock()
		return
	}
	if _, begun := a.turnModels[key]; !begun && !hasActive {
		// Replayed pre-turn history seeds only the baseline cache, never an
		// observed spend event.
		a.latestTokenTotals[threadID] = total
		a.mu.Unlock()
		return
	}
	if !a.storeTurnSnapshotLocked(key, total) {
		a.mu.Unlock()
		return
	}
	a.latestTokenTotals[threadID] = total
	a.mu.Unlock()
	candidates := []string{turnID}
	// A previously completed successor may be waiting on this turn's final
	// boundary. Re-evaluate it now that the predecessor total is known.
	a.mu.Lock()
	candidates = append(candidates, a.successorsLocked(threadID, turnID)...)
	for _, candidate := range a.settledFallbackCandidatesLocked(threadID, candidates) {
		a.mu.Unlock()
		a.emitFallbackObservation(threadID, candidate.turnID, candidate.baseline, candidate.current)
		a.mu.Lock()
	}
	a.mu.Unlock()
}

type fallbackCandidate struct {
	turnID   string
	baseline protocol.TokenUsageBreakdown
	current  protocol.TokenUsageBreakdown
}

// applyLateTurnBoundaryLocked seeds baselines for successors that had no
// observed predecessor and returns every turn that can now settle.
func (a *Adapter) applyLateTurnBoundaryLocked(threadID, turnID string, total protocol.TokenUsageBreakdown) []string {
	order := a.threadTurnOrder[threadID]
	seen := false
	candidates := []string{turnID}
	for _, id := range order {
		if id == turnID {
			seen = true
			continue
		}
		if !seen {
			continue
		}
		key := nativeTurnKey(threadID, id)
		candidates = append(candidates, id)
		if a.turnResponseObserved[key] || a.turnFallbackSelected[key] {
			continue
		}
		// The predecessor's verified final total is the only eligible start
		// boundary for subsequent turns. A baseline seeded from the stale
		// thread cache is replaced once that final boundary arrives.
		a.turnTokenBaselines[key] = total
		a.turnHasTokenBaseline[key] = true
		a.turnBoundaryInvalid[key] = false
	}
	return candidates
}

func (a *Adapter) predecessorBoundaryFinalLocked(threadID, turnID string) bool {
	order := a.threadTurnOrder[threadID]
	index := -1
	for i, id := range order {
		if id == turnID {
			index = i
			break
		}
	}
	if index <= 0 {
		return true
	}
	previous := nativeTurnKey(threadID, order[index-1])
	if !a.completedProviderTurns[previous] {
		return false
	}
	if _, ok := a.turnSnapshots[previous]; ok {
		return true
	}
	return a.turnResponseObserved[previous] || a.turnFallbackSelected[previous]
}

func (a *Adapter) successorsLocked(threadID, turnID string) []string {
	order := a.threadTurnOrder[threadID]
	out := []string{}
	seen := false
	for _, id := range order {
		if id == turnID {
			seen = true
			continue
		}
		if seen {
			out = append(out, id)
		}
	}
	return out
}

func (a *Adapter) settledFallbackCandidatesLocked(threadID string, turnIDs []string) []fallbackCandidate {
	out := make([]fallbackCandidate, 0, len(turnIDs))
	for _, turnID := range turnIDs {
		key := nativeTurnKey(threadID, turnID)
		if !a.completedProviderTurns[key] || a.turnResponseObserved[key] ||
			a.turnFallbackSelected[key] || a.turnBoundaryInvalid[key] ||
			!a.predecessorBoundaryFinalLocked(threadID, turnID) {
			continue
		}
		baseline, hasBaseline := a.turnTokenBaselines[key], a.turnHasTokenBaseline[key]
		current, hasCurrent := a.resolveFinalTurnSnapshotLocked(threadID, key, baseline, hasBaseline)
		if !hasBaseline || !hasCurrent {
			continue
		}
		out = append(out, fallbackCandidate{turnID: turnID, baseline: baseline, current: current})
	}
	return out
}

func tokenUsageParamsPresent(params map[string]any) bool {
	raw, ok := params["tokenUsage"].(map[string]any)
	if !ok {
		return false
	}
	total, ok := raw["total"].(map[string]any)
	if !ok {
		return false
	}
	return usageBreakdownFieldsPresent(total)
}

func usageBreakdownFieldsPresent(raw map[string]any) bool {
	for _, key := range []string{"inputTokens", "totalTokens"} {
		if _, ok := raw[key]; !ok {
			return false
		}
	}
	return true
}

func (a *Adapter) storeTurnSnapshotLocked(key string, total protocol.TokenUsageBreakdown) bool {
	if previous, ok := a.turnSnapshots[key]; ok && !tokenUsageBreakdownMonotonic(previous, total) {
		return false
	}
	a.turnSnapshotSeq++
	a.turnSnapshots[key] = total
	a.turnSnapshotOrder[key] = a.turnSnapshotSeq
	return true
}

func tokenUsageBreakdownMonotonic(previous, current protocol.TokenUsageBreakdown) bool {
	return current.InputTokens >= previous.InputTokens &&
		current.CachedInputTokens >= previous.CachedInputTokens &&
		current.CacheWriteInputTokens >= previous.CacheWriteInputTokens &&
		current.OutputTokens >= previous.OutputTokens &&
		current.ReasoningOutputTokens >= previous.ReasoningOutputTokens &&
		current.TotalTokens >= previous.TotalTokens
}

func (a *Adapter) beginProviderTurn(threadID, turnID string) {
	if threadID == "" || turnID == "" {
		return
	}
	key := nativeTurnKey(threadID, turnID)
	a.mu.Lock()
	if _, exists := a.turnModels[key]; exists {
		a.mu.Unlock()
		return
	}
	model := a.modelID
	generation := a.activeGeneration
	if child, ok := a.children[threadID]; ok {
		model = child.model
		generation = child.generation
	}
	a.turnModels[key] = model
	a.turnGenerations[key] = generation
	a.threadActiveTurn[threadID] = turnID
	a.threadTurnOrder[threadID] = append(a.threadTurnOrder[threadID], turnID)
	if snapshot, ok := a.turnSnapshots[key]; ok {
		// A snapshot that arrived before begin is the turn's own observation;
		// it is not an eligible predecessor baseline.
		_ = snapshot
	}
	if a.predecessorBoundaryFinalLocked(threadID, turnID) {
		if total, ok := a.latestTokenTotals[threadID]; ok {
			a.turnTokenBaselines[key] = total
			a.turnHasTokenBaseline[key] = true
		} else {
			a.turnHasTokenBaseline[key] = false
		}
	} else {
		a.turnHasTokenBaseline[key] = false
	}
	a.mu.Unlock()
}

func (a *Adapter) handleRawResponseCompleted(params map[string]any) {
	var notification protocol.RawResponseCompleted
	encoded, err := json.Marshal(params)
	if err != nil || json.Unmarshal(encoded, &notification) != nil || notification.ThreadID == "" || notification.TurnID == "" || notification.ResponseID == "" || notification.Usage == nil {
		return
	}
	rawUsage, ok := params["usage"].(map[string]any)
	if !ok || !usageBreakdownFieldsPresent(rawUsage) {
		return
	}
	rootThreadID, parentToolCallID, isChild := a.eventScope(notification.ThreadID)
	if notification.ThreadID != rootThreadID && !isChild {
		// A provider thread without a known parent must not be attributed to the
		// root conversation by guessing from its arrival time.
		return
	}
	key := nativeTurnKey(notification.ThreadID, notification.TurnID)
	a.mu.Lock()
	if a.turnFallbackSelected[key] {
		a.mu.Unlock()
		return
	}
	model := a.turnModels[key]
	generation := a.turnGenerations[key]
	if _, begun := a.turnModels[key]; !begun {
		model = a.modelID
		generation = a.activeGeneration
	}
	seenKey := key + "\x00" + notification.ResponseID
	if a.responseSeen[seenKey] {
		a.mu.Unlock()
		return
	}
	usage, observation, ok := normalizeRawResponseUsage(*notification.Usage, notification.ThreadID, notification.TurnID, notification.ResponseID, isChild, model)
	if !ok {
		// Invalid candidates never latch response mode.
		a.mu.Unlock()
		return
	}
	a.responseSeen[seenKey] = true
	a.turnResponseObserved[key] = true
	a.mu.Unlock()

	_ = generation
	a.emit(streams.AgentEvent{
		Type:             streams.EventTypeUsageObservation,
		SessionID:        rootThreadID,
		OperationID:      notification.TurnID,
		PromptGeneration: generation,
		ParentToolCallID: parentToolCallID,
		Usage:            usage,
		UsageObservation: observation,
	})
}

func (a *Adapter) finalizeProviderTurn(threadID, turnID string) {
	if threadID == "" || turnID == "" {
		return
	}
	key := nativeTurnKey(threadID, turnID)
	a.mu.Lock()
	a.completedProviderTurns[key] = true
	if a.turnResponseObserved[key] || a.turnFallbackSelected[key] || a.turnBoundaryInvalid[key] {
		a.mu.Unlock()
		return
	}
	if !a.predecessorBoundaryFinalLocked(threadID, turnID) {
		a.mu.Unlock()
		return
	}
	baseline, hasBaseline := a.turnTokenBaselines[key], a.turnHasTokenBaseline[key]
	current, hasCurrent := a.resolveFinalTurnSnapshotLocked(threadID, key, baseline, hasBaseline)
	a.mu.Unlock()
	if hasBaseline && hasCurrent {
		a.emitFallbackObservation(threadID, turnID, baseline, current)
	}
}

func (a *Adapter) resolveFinalTurnSnapshotLocked(threadID, key string, baseline protocol.TokenUsageBreakdown, hasBaseline bool) (protocol.TokenUsageBreakdown, bool) {
	if current, ok := a.turnSnapshots[key]; ok {
		return current, true
	}
	// Package-level tests and older embedders can seed the thread cache
	// directly before finalization. Accept that value only when it differs
	// from the baseline, so finalizing before a new-turn snapshot arrives
	// cannot emit a zero event.
	if total, ok := a.latestTokenTotals[threadID]; ok && hasBaseline && !tokenUsageBreakdownEqual(total, baseline) {
		return total, true
	}
	return protocol.TokenUsageBreakdown{}, false
}

func tokenUsageBreakdownEqual(a, b protocol.TokenUsageBreakdown) bool {
	return a.InputTokens == b.InputTokens && a.CachedInputTokens == b.CachedInputTokens &&
		a.CacheWriteInputTokens == b.CacheWriteInputTokens && a.OutputTokens == b.OutputTokens &&
		a.ReasoningOutputTokens == b.ReasoningOutputTokens && a.TotalTokens == b.TotalTokens
}

func (a *Adapter) emitFallbackObservation(threadID, turnID string, baseline, current protocol.TokenUsageBreakdown) {
	delta, ok := subtractTokenUsage(current, baseline)
	if !ok {
		return
	}
	rootThreadID, parentToolCallID, isChild := a.eventScope(threadID)
	if threadID != rootThreadID && !isChild {
		return
	}
	a.mu.Lock()
	key := nativeTurnKey(threadID, turnID)
	if a.turnResponseObserved[key] || a.turnFallbackSelected[key] {
		a.mu.Unlock()
		return
	}
	a.turnFallbackSelected[key] = true
	model := a.turnModels[key]
	generation := a.turnGenerations[key]
	a.mu.Unlock()
	usage, observation, ok := normalizeRawResponseUsage(delta, threadID, turnID, "", isChild, model)
	if !ok {
		return
	}
	usage.Estimated = true
	observation.Source = nativeUsageSourceTurnFallback
	observation.Completeness = "estimated"
	a.emit(streams.AgentEvent{
		Type:             streams.EventTypeUsageObservation,
		SessionID:        rootThreadID,
		OperationID:      turnID,
		PromptGeneration: generation,
		ParentToolCallID: parentToolCallID,
		Usage:            usage,
		UsageObservation: observation,
	})
}

func validTokenUsageBreakdown(raw protocol.TokenUsageBreakdown) bool {
	if raw.InputTokens < 0 || raw.CachedInputTokens < 0 || raw.CacheWriteInputTokens < 0 ||
		raw.OutputTokens < 0 || raw.ReasoningOutputTokens < 0 || raw.TotalTokens < 0 {
		return false
	}
	if raw.CachedInputTokens > raw.InputTokens || raw.ReasoningOutputTokens > raw.OutputTokens {
		return false
	}
	if raw.CacheWriteInputTokens > 0 && raw.CachedInputTokens+raw.CacheWriteInputTokens > raw.InputTokens {
		return false
	}
	if raw.TotalTokens > 0 {
		sum, ok := sumNativeTokens(raw.InputTokens, raw.OutputTokens)
		if !ok || raw.TotalTokens != sum {
			return false
		}
	}
	return true
}

func normalizeRawResponseUsage(raw protocol.TokenUsageBreakdown, threadID, turnID, responseID string, child bool, model string) (*streams.PromptUsage, *streams.NativeUsageObservation, bool) {
	if !validTokenUsageBreakdown(raw) {
		return nil, nil, false
	}
	input := raw.InputTokens - raw.CachedInputTokens
	total, ok := sumNativeTokens(input, raw.CachedInputTokens, raw.OutputTokens)
	if !ok {
		return nil, nil, false
	}
	reasoning := raw.ReasoningOutputTokens
	cacheWrite := raw.CacheWriteInputTokens
	reportedTotal := raw.TotalTokens
	scope := "direct"
	if child {
		scope = "child"
	}
	usage := &streams.PromptUsage{
		InputTokens:         input,
		CachedReadTokens:    raw.CachedInputTokens,
		OutputTokens:        raw.OutputTokens,
		OutputTokensPresent: true,
		TotalTokens:         total,
		PriceSuppressed:     raw.CacheWriteInputTokens > 0,
	}
	observation := &streams.NativeUsageObservation{
		SchemaVersion:            nativeUsageSchemaVersion,
		Source:                   "response",
		ProviderThreadID:         threadID,
		ProviderTurnID:           turnID,
		ProviderResponseID:       responseID,
		Scope:                    scope,
		Completeness:             "exact",
		Model:                    model,
		ReasoningOutputTokens:    &reasoning,
		ReportedCacheWriteTokens: &cacheWrite,
		ReportedTotalTokens:      &reportedTotal,
		PriceSuppressed:          cacheWrite > 0,
	}
	return usage, observation, true
}

func subtractTokenUsage(current, baseline protocol.TokenUsageBreakdown) (protocol.TokenUsageBreakdown, bool) {
	values := []struct {
		current int64
		base    int64
	}{
		{current.InputTokens, baseline.InputTokens},
		{current.CachedInputTokens, baseline.CachedInputTokens},
		{current.CacheWriteInputTokens, baseline.CacheWriteInputTokens},
		{current.OutputTokens, baseline.OutputTokens},
		{current.ReasoningOutputTokens, baseline.ReasoningOutputTokens},
		{current.TotalTokens, baseline.TotalTokens},
	}
	deltas := make([]int64, len(values))
	for i, value := range values {
		if value.current < value.base {
			return protocol.TokenUsageBreakdown{}, false
		}
		deltas[i] = value.current - value.base
	}
	return protocol.TokenUsageBreakdown{
		InputTokens:           deltas[0],
		CachedInputTokens:     deltas[1],
		CacheWriteInputTokens: deltas[2],
		OutputTokens:          deltas[3],
		ReasoningOutputTokens: deltas[4],
		TotalTokens:           deltas[5],
	}, true
}

func sumNativeTokens(values ...int64) (int64, bool) {
	var total int64
	for _, value := range values {
		if value < 0 || total > math.MaxInt64-value {
			return 0, false
		}
		total += value
	}
	return total, true
}

func nativeTurnKey(threadID, turnID string) string {
	return fmt.Sprintf("%s\x00%s", threadID, turnID)
}
