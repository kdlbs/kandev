package codexappserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	"go.uber.org/zap"
)

const (
	nativeUsageSchemaVersion      = 1
	nativeUsageSourceTurnFallback = "turn_fallback"
)

func (a *Adapter) handleUsageNotification(method string, raw json.RawMessage) {
	var params map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&params); err != nil {
		return
	}
	if method == protocol.NotificationTokenUsage {
		a.handleTokenUsageNotification(params)
		return
	}
	a.handleRawResponseCompleted(params)
}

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
	start, hasStart := reportedSnapshotStart(params, total, notification.TokenUsage.Last)

	a.mu.Lock()
	if notification.TokenUsage.ModelContextWindow != nil && *notification.TokenUsage.ModelContextWindow > 0 {
		a.latestContextWindows[threadID] = *notification.TokenUsage.ModelContextWindow
	}
	_, begun := a.turnModels[key]
	completed := a.completedProviderTurns[key]
	if !begun && !completed {
		activeTurn, hasActive := a.threadActiveTurn[threadID]
		if !hasActive || activeTurn == "" {
			// Pre-turn / resume history seeds only the first eligible baseline
			// and never emits spend.
			a.latestTokenTotals[threadID] = total
			a.mu.Unlock()
			return
		}
		// An unknown turn while another turn is active is a stale frame.
		a.mu.Unlock()
		return
	}
	if !a.storeTurnSnapshotLocked(key, total, start, hasStart) {
		a.mu.Unlock()
		return
	}
	if a.threadActiveTurn[threadID] == turnID {
		a.latestTokenTotals[threadID] = total
	}
	candidates := a.settledFallbackCandidatesLocked(threadID)
	a.mu.Unlock()
	a.emitFallbackCandidates(threadID, candidates)
}

type fallbackCandidate struct {
	turnID     string
	model      string
	generation uint64
	baseline   protocol.TokenUsageBreakdown
	current    protocol.TokenUsageBreakdown
}

// settledFallbackCandidatesLocked settles completed turns in native order.
// Only a turn's own verified cursor snapshot can prove its endpoint; an
// intermediate thread cache, raw response, or intermediate snapshot is never
// substituted. Baselines are derived from the immediate predecessor's
// verified boundary, never by overwriting every successor.
//
//nolint:gocognit,cyclop // Ordered settlement validates presence, predecessor finality, and monotonic boundaries in one pass.
func (a *Adapter) settledFallbackCandidatesLocked(threadID string) []fallbackCandidate {
	order := a.threadTurnOrder[threadID]
	out := make([]fallbackCandidate, 0)
	for i, turnID := range order {
		key := nativeTurnKey(threadID, turnID)
		if a.turnResponseObserved[key] || a.turnFallbackSelected[key] || a.turnBoundaryInvalid[key] {
			continue
		}
		if !a.completedProviderTurns[key] {
			continue
		}
		baseline, hasBaseline := a.turnBaselineLocked(threadID, order, i)
		if !hasBaseline {
			continue
		}
		current, ok := a.turnSnapshots[key]
		if !ok {
			continue
		}
		delta, ok := subtractTokenUsage(current, baseline)
		if !ok || !validTokenUsageBreakdown(delta) {
			a.turnBoundaryInvalid[key] = true
			continue
		}
		a.turnFallbackSelected[key] = true
		out = append(out, fallbackCandidate{
			turnID: turnID, model: a.turnModels[key], generation: a.turnGenerations[key],
			baseline: baseline, current: current,
		})
	}
	return out
}

func (a *Adapter) turnBaselineLocked(threadID string, order []string, index int) (protocol.TokenUsageBreakdown, bool) {
	if index < 0 || index >= len(order) {
		return protocol.TokenUsageBreakdown{}, false
	}
	if index == 0 {
		key := nativeTurnKey(threadID, order[0])
		if !a.turnHasTokenBaseline[key] {
			return protocol.TokenUsageBreakdown{}, false
		}
		return a.turnTokenBaselines[key], true
	}
	predecessor, ok := a.verifiedTurnBoundaryLocked(threadID, order, index-1)
	start, hasStart := a.turnReportedStarts[nativeTurnKey(threadID, order[index])]
	// The first increment in this turn corroborates the predecessor boundary.
	// An unobserved part of either turn must not be added to the successor.
	return predecessor, ok && hasStart && start == predecessor
}

func (a *Adapter) verifiedTurnBoundaryLocked(threadID string, order []string, index int) (protocol.TokenUsageBreakdown, bool) {
	if index < 0 || index >= len(order) {
		return protocol.TokenUsageBreakdown{}, false
	}
	// A predecessor boundary requires every earlier turn completed in order,
	// its own final cursor snapshot, and no response-only substitute.
	key := ""
	for i := 0; i <= index; i++ {
		key = nativeTurnKey(threadID, order[i])
		if !a.completedProviderTurns[key] {
			return protocol.TokenUsageBreakdown{}, false
		}
	}
	if a.turnBoundaryInvalid[key] {
		return protocol.TokenUsageBreakdown{}, false
	}
	snapshot, ok := a.turnSnapshots[key]
	if !ok {
		return protocol.TokenUsageBreakdown{}, false
	}
	return snapshot, true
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
	// The protocol defaults the optional cache-write count to zero.
	for _, key := range []string{
		"inputTokens", "cachedInputTokens", "outputTokens", "reasoningOutputTokens", "totalTokens",
	} {
		if raw[key] == nil {
			return false
		}
	}
	if cacheWrite, present := raw["cacheWriteInputTokens"]; present && cacheWrite == nil {
		return false
	}
	return true
}

func reportedSnapshotStart(params map[string]any, total, last protocol.TokenUsageBreakdown) (protocol.TokenUsageBreakdown, bool) {
	rawUsage, _ := params["tokenUsage"].(map[string]any)
	rawLast, _ := rawUsage["last"].(map[string]any)
	if !usageBreakdownFieldsPresent(rawLast) || !validTokenUsageBreakdown(last) {
		return protocol.TokenUsageBreakdown{}, false
	}
	start, ok := subtractTokenUsage(total, last)
	return start, ok && validTokenUsageBreakdown(start)
}

func (a *Adapter) storeTurnSnapshotLocked(key string, total, start protocol.TokenUsageBreakdown, hasStart bool) bool {
	previous, seen := a.turnSnapshots[key]
	if seen && !tokenUsageBreakdownMonotonic(previous, total) {
		return false
	}
	if seen && a.completedProviderTurns[key] {
		// A higher same-turn sample contradicts the previously settled
		// endpoint. Keep it out of subsequent turn accounting.
		if previous == total || a.turnBoundaryInvalid[key] {
			return false
		}
		a.turnBoundaryInvalid[key] = true
		if a.log != nil {
			a.log.Warn("Codex usage boundary unavailable",
				zap.String("stage", "adapter"), zap.String("reason", "late_counter_increase"))
		}
		return false
	}
	if !seen && hasStart {
		a.turnReportedStarts[key] = start
	}
	a.turnSnapshots[key] = total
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
	firstTurn := len(a.threadTurnOrder[threadID]) == 0
	a.threadTurnOrder[threadID] = append(a.threadTurnOrder[threadID], turnID)
	if firstTurn {
		if total, ok := a.latestTokenTotals[threadID]; ok {
			a.turnTokenBaselines[key] = total
			a.turnHasTokenBaseline[key] = true
		}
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
	// Unknown turns can be resolved by their durable provider binding after
	// a restart. Supply the model and generation only for a locally known turn.
	model := a.turnModels[key]
	generation := a.turnGenerations[key]
	seenKey := key + "\x00" + notification.ResponseID
	if a.responseSeen[seenKey] {
		a.mu.Unlock()
		return
	}
	accountID, epoch := a.usageScopeIdentity()
	usage, observation, ok := normalizeRawResponseUsage(*notification.Usage, notification.ThreadID, notification.TurnID, notification.ResponseID, isChild, model, accountID, epoch)
	if !ok {
		// Invalid candidates never latch response mode.
		a.mu.Unlock()
		return
	}
	a.responseSeen[seenKey] = true
	a.turnResponseObserved[key] = true
	a.mu.Unlock()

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
	candidates := a.settledFallbackCandidatesLocked(threadID)
	a.mu.Unlock()
	a.emitFallbackCandidates(threadID, candidates)
}

func (a *Adapter) emitFallbackCandidates(threadID string, candidates []fallbackCandidate) {
	for _, candidate := range candidates {
		delta, ok := subtractTokenUsage(candidate.current, candidate.baseline)
		if !ok {
			continue
		}
		rootThreadID, parentToolCallID, isChild := a.eventScope(threadID)
		if threadID != rootThreadID && !isChild {
			continue
		}
		accountID, epoch := a.usageScopeIdentity()
		usage, observation, ok := normalizeRawResponseUsage(delta, threadID, candidate.turnID, "", isChild, candidate.model, accountID, epoch)
		if !ok {
			continue
		}
		usage.Estimated = true
		observation.Source = nativeUsageSourceTurnFallback
		observation.Completeness = "estimated"
		a.emit(streams.AgentEvent{
			Type:             streams.EventTypeUsageObservation,
			SessionID:        rootThreadID,
			OperationID:      candidate.turnID,
			PromptGeneration: candidate.generation,
			ParentToolCallID: parentToolCallID,
			Usage:            usage,
			UsageObservation: observation,
		})
	}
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

func (a *Adapter) usageScopeIdentity() (string, string) {
	if a == nil || a.cfg == nil {
		return "", ""
	}
	return strings.TrimSpace(a.cfg.UsageAccountID), strings.TrimSpace(a.cfg.UsageCounterEpoch)
}

func normalizeRawResponseUsage(raw protocol.TokenUsageBreakdown, threadID, turnID, responseID string, child bool, model, accountID, epoch string) (*streams.PromptUsage, *streams.NativeUsageObservation, bool) {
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
		ProviderAccountID:        accountID,
		ProviderEpoch:            epoch,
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
