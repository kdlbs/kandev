package acpv2

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const usageCurrencyUSD = "USD"

type usageProjection struct {
	usedSet  bool
	used     uint64
	sizeSet  bool
	size     uint64
	observed bool

	costValid    bool
	costSubcents int64
	costPatched  bool
	costNeedsGap bool
}

func (u *usageProjection) apply(update *wire.UsageUpdate) bool {
	if update == nil {
		return false
	}
	changed := false
	if update.Used.IsSet() {
		changed = true
		if update.Used.IsNull() {
			u.usedSet, u.used = false, 0
		} else if value, ok := update.Used.Get(); ok {
			u.usedSet, u.used = true, value
		}
	}
	if update.Size.IsSet() {
		changed = true
		if update.Size.IsNull() {
			u.sizeSet, u.size = false, 0
		} else if value, ok := update.Size.Get(); ok {
			u.sizeSet, u.size = true, value
		}
	}
	if update.Cost.IsSet() {
		if update.Cost.IsNull() {
			u.clearCost()
		} else if cost, ok := update.Cost.Get(); ok {
			u.applyCost(cost)
		}
	} else if update.CostInvalid {
		u.clearCost()
	}
	if changed {
		u.observed = true
	}
	return changed
}

// clearCost drops an unusable reading and marks the spend since the last
// valid one as unknown.
func (u *usageProjection) clearCost() {
	u.costValid, u.costSubcents, u.costPatched = false, 0, false
	u.costNeedsGap = true
}

func (u *usageProjection) applyCost(cost wire.Cost) {
	subcents, ok := quantizeACPUSDNumber(cost.Amount)
	if !ok || !strings.EqualFold(cost.Currency, usageCurrencyUSD) {
		u.clearCost()
		return
	}
	u.costValid = true
	u.costSubcents = subcents
	u.costPatched = true
	u.costNeedsGap = false
}

func (u *usageProjection) state() string {
	if u == nil || !u.sizeSet || u.size == 0 {
		return streams.ContextWindowStateSizeUnknown
	}
	if !u.usedSet {
		return streams.ContextWindowStateUsedUnknown
	}
	return streams.ContextWindowStateKnown
}

func (a *Adapter) mergeUsage(state *projection, session wire.SessionID, update *wire.UsageUpdate) bool {
	if state == nil || update == nil || session == "" {
		return false
	}
	if state.usage == nil {
		state.usage = make(map[wire.SessionID]*usageProjection)
	}
	current := state.usage[session]
	if current == nil {
		current = &usageProjection{}
		state.usage[session] = current
	}
	return current.apply(update)
}

func (a *Adapter) projectUsage(update *wire.UsageUpdate, batch *eventBatch) {
	countChanged := a.mergeUsage(&a.state, a.session, update)
	if a.genuinelyIdleForUsageLocked() {
		a.raiseCostBaselineLocked(a.state.usage[a.session])
	}
	if countChanged {
		a.emitUsageMeasurement(&a.state, a.session, batch)
	}
}

// raiseCostBaselineLocked counts cost reported outside any turn as already
// spent, so the next turn does not claim it.
func (a *Adapter) raiseCostBaselineLocked(usage *usageProjection) {
	if usage == nil || !usage.costPatched || !usage.costValid {
		return
	}
	counter := a.sessionUsage[a.session]
	if counter == nil {
		counter = &sessionUsageCounter{startMode: "fresh"}
		a.sessionUsage[a.session] = counter
	}
	counter.baselinePresent = true
	counter.baselineSubcents = max(counter.baselineSubcents, usage.costSubcents)
	usage.costPatched = false
}

// genuinelyIdleForUsageLocked distinguishes an idle session from an
// unsolicited agent-started turn, which also has no foreground promptTurn.
func (a *Adapter) genuinelyIdleForUsageLocked() bool {
	if a.turn != nil || a.scope != nil {
		return false
	}
	return !a.state.unsolicitedRunning && !a.state.unsolicitedActivity && !a.state.unsolicitedOtherActivity
}

func (a *Adapter) emitUsageMeasurement(state *projection, session wire.SessionID, batch *eventBatch) {
	if state == nil || batch == nil {
		return
	}
	usage := state.usage[session]
	if usage == nil || !usage.observed {
		return
	}
	if a.turn != nil && session == a.session {
		a.markNativeContextWindow(string(a.session), a.turn.generation)
	}
	stateName := usage.state()
	event := streams.AgentEvent{
		Type:               streams.EventTypeContextWindow,
		SessionID:          string(session),
		ContextWindowState: stateName,
	}
	switch stateName {
	case streams.ContextWindowStateKnown:
		used := min(usage.used, usage.size)
		event.ContextWindowUsed = int64(used)
		event.ContextWindowSize = int64(usage.size)
		event.ContextWindowRemaining = int64(usage.size - used)
		event.ContextEfficiency = float64(used) / float64(usage.size) * 100
	case streams.ContextWindowStateUsedUnknown:
		event.ContextWindowSize = int64(usage.size)
	default:
		event.ContextWindowState = streams.ContextWindowStateSizeUnknown
	}
	batch.add(event)
}

// quantizeACPUSDNumber converts a decimal USD json number into subcents,
// truncating once. The arithmetic is exact, so 0.0003 stays 3 subcents.
func quantizeACPUSDNumber(amount json.Number) (int64, bool) {
	const scale = 10000
	// The float check bounds the exponent before the exact conversion.
	approximate, err := strconv.ParseFloat(amount.String(), 64)
	if err != nil || math.IsNaN(approximate) || approximate < 0 || approximate >= float64(math.MaxInt64)/scale {
		return 0, false
	}
	if approximate*scale < 0.5 {
		return 0, true
	}
	exact, ok := new(big.Rat).SetString(amount.String())
	if !ok {
		return 0, false
	}
	exact.Mul(exact, big.NewRat(scale, 1))
	subcents := new(big.Int).Quo(exact.Num(), exact.Denom())
	return subcents.Int64(), subcents.IsInt64()
}

func (a *Adapter) usageCounterIdentity(sessionID, currency string) (string, string, bool) {
	if a == nil || a.cfg == nil || strings.TrimSpace(sessionID) == "" {
		return "", "", false
	}
	account := strings.TrimSpace(a.cfg.UsageAccountID)
	epoch := strings.TrimSpace(a.cfg.UsageCounterEpoch)
	if account == "" || epoch == "" {
		return "", "", false
	}
	if strings.TrimSpace(currency) == "" {
		currency = usageCurrencyUSD
	}
	return fmt.Sprintf("%s:acct:%s:acp:%s:epoch:%s:usd_cost:%s",
		a.cfg.AgentID, account, sessionID, epoch, currency), epoch, true
}

type sessionUsageCounter struct {
	startMode        string
	baselinePresent  bool
	baselineSubcents int64
}

// turnCost returns the part of the cumulative amount that this turn added. It
// is unknown for a restored session that replayed no earlier amount.
func (c *sessionUsageCounter) turnCost(cumulative int64) (int64, bool) {
	if !c.baselinePresent && c.startMode != "fresh" {
		return 0, false
	}
	return max(cumulative-c.baselineSubcents, 0), true
}

// reportsCostLocked reports whether the agent's cumulative amount will also
// cover a turn that arrived without one. Estimating such a turn would count it
// twice. The caller must hold a.mu.
func (a *Adapter) reportsCostLocked(session wire.SessionID) bool {
	counter := a.sessionUsage[session]
	return a.cfg.AgentID == claudeShellAgentID || counter != nil && counter.baselinePresent
}

// terminalUsageLocked consumes the session's patched reported cost and returns
// the terminal usage observation. The caller must hold a.mu.
func (a *Adapter) terminalUsageLocked(session wire.SessionID) *streams.PromptUsage {
	usage := a.state.usage[session]
	if usage == nil || !usage.costPatched && !usage.costNeedsGap {
		return nil
	}
	result := &streams.PromptUsage{}
	counter := a.sessionUsage[session]
	startMode := "fresh"
	if counter != nil && counter.startMode != "" {
		startMode = counter.startMode
	}
	counterKey, epoch, verified := a.usageCounterIdentity(string(session), usageCurrencyUSD)
	if usage.costNeedsGap {
		usage.costNeedsGap = false
		usage.costPatched = false
		if verified {
			result.CounterGapReason = "missing_counter_endpoint"
			result.CounterKey, result.CounterMode = counterKey, "cumulative"
			result.CostCurrency, result.CounterEpoch = usageCurrencyUSD, epoch
		} else {
			result.CounterGapReason = "missing_counter_identity"
		}
		return result
	}
	if !usage.costPatched {
		return nil
	}
	usage.costPatched = false
	if !usage.costValid {
		return nil
	}
	if !verified {
		result.CounterGapReason = "missing_counter_identity"
		return result
	}
	if counter == nil {
		counter = &sessionUsageCounter{startMode: startMode}
		a.sessionUsage[session] = counter
	}
	result.ProviderReportedCostSubcents, result.ProviderReportedCostPresent = counter.turnCost(usage.costSubcents)
	result.ProviderReportedCostCumulativeSubcents = usage.costSubcents
	result.ProviderReportedCostCumulativePresent = true
	result.CostCurrency = usageCurrencyUSD
	result.CounterKey = counterKey
	result.CounterMode = "cumulative"
	result.CounterEpoch = epoch
	result.CounterStartMode = startMode
	result.CounterBaselinePresent = counter.baselinePresent
	result.CounterBaselineSubcents = counter.baselineSubcents
	counter.baselinePresent = true
	counter.baselineSubcents = max(counter.baselineSubcents, usage.costSubcents)
	result.UsageTransport = "acp"
	result.UsageLifecycle = "live"
	sum := sha256.Sum256([]byte("acp-usage-session:" + string(session)))
	result.CorrelationID = "acp-" + hex.EncodeToString(sum[:8])
	return result
}

// costOnlyModelLocked labels cost that arrives without token reports, such as
// a context compaction. A record without a cost, such as a counter gap, stays
// unlabelled. The caller must hold a.mu.
func (a *Adapter) costOnlyModelLocked(session wire.SessionID, usage *streams.PromptUsage) string {
	if usage == nil || session != a.session {
		return ""
	}
	if !usage.ProviderReportedCostPresent && !usage.ProviderReportedCostCumulativePresent {
		return ""
	}
	return a.state.model.name
}

// terminalObservationLocked combines the reported cost and the token counts
// settled by one completion. turn is nil for an agent-started completion. The
// returned model prices every count, or labels a cost that has none. The caller
// must hold a.mu.
func (a *Adapter) terminalObservationLocked(session wire.SessionID, turn *promptTurn) (*streams.PromptUsage, string) {
	usage := a.terminalUsageLocked(session)
	counts, model := a.takeTokenUsageLocked(turn)
	if counts == nil {
		return usage, a.costOnlyModelLocked(session, usage)
	}
	if (usage == nil || !usage.ProviderReportedCostCumulativePresent) && a.reportsCostLocked(session) {
		counts.PriceSuppressed = true
	}
	if usage == nil {
		return counts, model
	}
	usage.InputTokens = counts.InputTokens
	usage.OutputTokens = counts.OutputTokens
	usage.OutputTokensPresent = counts.OutputTokensPresent
	usage.CachedReadTokens = counts.CachedReadTokens
	usage.CachedWriteTokens = counts.CachedWriteTokens
	usage.ReasoningOutputTokens = counts.ReasoningOutputTokens
	usage.TotalTokens = counts.TotalTokens
	usage.PriceSuppressed = counts.PriceSuppressed
	usage.Estimated = !usage.ProviderReportedCostCumulativePresent
	return usage, model
}
