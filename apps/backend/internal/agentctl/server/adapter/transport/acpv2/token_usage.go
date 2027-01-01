package acpv2

import (
	"encoding/json"
	"math"
	"strings"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// rootModel is the latest model the root conversation is known to have used.
type rootModel struct {
	name string
	// reported marks a name from a token report. State metadata can spell the
	// same model differently, so it does not replace one.
	reported bool
}

// tokenCounts holds one report, or the sum of several. incomplete marks a sum
// whose categories do not cover its total, so it must not be priced.
type tokenCounts struct {
	input, output, thought, cachedRead, cachedWrite uint64
	total                                           uint64
	outputPresent                                   bool
	incomplete                                      bool
}

// turnTokens accumulates the token reports settled by one completion, from the
// root session and its children.
type turnTokens struct {
	counts     tokenCounts
	reported   bool
	models     map[string]struct{}
	unlabelled bool
	// unlabelledChild marks counts that no state metadata can price.
	unlabelledChild bool

	quotaModel    string
	quotaConflict bool
	idleModel     string
}

const tokenUsageDisableEnv = "KANDEV_DISABLE_ACP_V2_TOKEN_USAGE"

// tokenUsageIntakeEnabled requires a qualified agent and adapter version.
// Unknown agents or versions retain legacy behavior. The caller must hold a.mu.
func (a *Adapter) tokenUsageIntakeEnabled() bool {
	return a.info != nil && shared.QualifiedAgentVersion(map[string]string{
		claudeShellAgentID: "0.120.1",
		codexACPAgentID:    "2.18.0",
	}, a.cfg.AgentID, a.info.Info.Version) && !shared.FeatureDisabled(tokenUsageDisableEnv, a.cfg.AgentID)
}

// parseTokenCounts validates one report. Null counts are equivalent to omitted
// ones. Cached tokens are part of input and thought tokens are part of output.
func parseTokenCounts(usage wire.TokenUsage) (tokenCounts, bool) {
	input, inputPresent := usage.InputTokens.Get()
	output, outputPresent := usage.OutputTokens.Get()
	thought, _ := usage.ThoughtTokens.Get()
	cachedRead, _ := usage.CachedReadTokens.Get()
	cachedWrite, _ := usage.CachedWriteTokens.Get()
	for _, value := range []uint64{input, output, thought, cachedRead, cachedWrite, usage.TotalTokens} {
		if value > math.MaxInt64 {
			return tokenCounts{}, false
		}
	}
	counts := tokenCounts{
		total: usage.TotalTokens, input: input, output: output, thought: thought,
		cachedRead: cachedRead, cachedWrite: cachedWrite,
		outputPresent: outputPresent, incomplete: !inputPresent || !outputPresent,
	}
	if !inputPresent {
		counts.cachedRead, counts.cachedWrite = 0, 0
	}
	if !outputPresent {
		counts.thought = 0
	}
	valid := counts.cachedRead+counts.cachedWrite <= input && counts.thought <= output &&
		input+output <= usage.TotalTokens && (counts.incomplete || input+output == usage.TotalTokens)
	return counts, valid
}

func (a *Adapter) recordTokenUsageLocked(session wire.SessionID, update *wire.TokenUsageUpdate) {
	if update == nil || shared.FeatureDisabled(tokenUsageDisableEnv, a.cfg.AgentID) {
		return
	}
	model, _ := update.Model.Get()
	model = strings.TrimSpace(model)
	// A model name needs no qualification, unlike the counts beside it.
	if session == a.session && model != "" {
		a.state.model = rootModel{name: model, reported: true}
	}
	if !a.tokenUsageIntakeEnabled() {
		return
	}
	tokens, child := a.tokenOwnerLocked(session)
	if tokens == nil {
		return
	}
	counts, ok := parseTokenCounts(update.Usage)
	if !ok {
		tokens.counts.incomplete = true
		return
	}
	tokens.add(counts, model, child)
}

// tokenOwnerLocked returns the accumulator of the work that produced a report
// from session, and whether session is a child. Reports without a proven owner,
// such as idle work or a child of an earlier turn, return nil so that no other
// turn is charged for them. The caller must hold a.mu.
func (a *Adapter) tokenOwnerLocked(session wire.SessionID) (*turnTokens, bool) {
	reference := a.state.children[session]
	child := session != a.session
	if child && reference.toolCallID == "" {
		return nil, child
	}
	if a.turn != nil && a.turn.active && !a.turn.terminal {
		if child && reference.origin.generation != a.turn.generation {
			return nil, child
		}
		return &a.turn.tokens, child
	}
	if !a.agentStartedWorkLocked() || child && reference.origin.available() {
		return nil, child
	}
	return &a.state.tokens, child
}

func (a *Adapter) agentStartedWorkLocked() bool {
	return a.state.unsolicitedRunning || a.state.unsolicitedActivity || a.state.unsolicitedOtherActivity
}

func (t *turnTokens) add(counts tokenCounts, model string, child bool) {
	t.reported = true
	t.counts.add(counts)
	if model == "" {
		t.unlabelled = true
		// State metadata names the root model, never a child's.
		t.unlabelledChild = t.unlabelledChild || child
		return
	}
	if t.models == nil {
		t.models = make(map[string]struct{})
	}
	t.models[model] = struct{}{}
}

// add sums other into c. A sum that would overflow keeps its previous value and
// becomes incomplete.
func (c *tokenCounts) add(other tokenCounts) {
	c.incomplete = c.incomplete || other.incomplete
	if other.total > math.MaxInt64-c.total {
		c.incomplete = true
		return
	}
	c.total += other.total
	c.input += other.input
	c.output += other.output
	c.thought += other.thought
	c.cachedRead += other.cachedRead
	c.cachedWrite += other.cachedWrite
	c.outputPresent = c.outputPresent || other.outputPresent
}

// observeState collects the Codex model named by state metadata. Evidence seen
// before the first report of a cycle does not describe its tokens.
func (t *turnTokens) observeState(update *wire.StateUpdate) {
	if liveRootState(update.State) && !t.reported {
		t.quotaModel, t.quotaConflict, t.idleModel = "", false, ""
	}
	model, hasQuota := codexQuotaModel(update.Meta)
	if !hasQuota {
		return
	}
	if model == "" || (t.quotaModel != "" && t.quotaModel != model) {
		t.quotaConflict = true
	}
	t.quotaModel = model
	if update.State == wire.StateIdle {
		t.idleModel = model
	}
}

// observeRootTokenStateLocked adds a root state update to tokens and remembers
// the model it names. It does so on arrival, so that a later model change is
// not undone when the turn settles. The caller must hold a.mu.
func (a *Adapter) observeRootTokenStateLocked(tokens *turnTokens, update *wire.StateUpdate) {
	tokens.observeState(update)
	model, _ := codexQuotaModel(update.Meta)
	if update.State != wire.StateIdle || model == "" || tokens.quotaConflict || a.state.model.reported {
		return
	}
	a.state.model = rootModel{name: model}
}

// codexQuotaModel returns the only model listed in _meta.quota. An ambiguous or
// malformed quota returns no model.
func codexQuotaModel(meta json.RawMessage) (model string, hasQuota bool) {
	var envelope struct {
		Quota json.RawMessage `json:"quota"`
	}
	if len(meta) == 0 || json.Unmarshal(meta, &envelope) != nil ||
		len(envelope.Quota) == 0 || string(envelope.Quota) == "null" {
		return "", false
	}
	var quota struct {
		ModelUsage []struct {
			Model string `json:"model"`
		} `json:"model_usage"`
	}
	if json.Unmarshal(envelope.Quota, &quota) != nil || len(quota.ModelUsage) != 1 {
		return "", true
	}
	return strings.TrimSpace(quota.ModelUsage[0].Model), true
}

// pricingModel returns the one model that produced every count, or "" when the
// evidence is missing or conflicting.
func (t *turnTokens) pricingModel(agentID string) string {
	if t.counts.incomplete || t.unlabelledChild || len(t.models) > 1 || (len(t.models) == 1 && t.unlabelled) {
		return ""
	}
	codex := agentID == codexACPAgentID
	for model := range t.models {
		if codex && t.idleModel != "" && t.idleModel != model {
			return ""
		}
		return model
	}
	if !codex || t.quotaConflict {
		return ""
	}
	return t.idleModel
}

// takeTokenUsageLocked returns the counts to settle with the current
// completion, and the model that prices them. turn is nil for an agent-started
// completion. The caller must hold a.mu.
func (a *Adapter) takeTokenUsageLocked(turn *promptTurn) (*streams.PromptUsage, string) {
	var tokens turnTokens
	if turn != nil {
		tokens, turn.tokens = turn.tokens, turnTokens{}
	} else {
		tokens, a.state.tokens = a.state.tokens, turnTokens{}
	}
	if !tokens.reported {
		return nil, ""
	}
	model := tokens.pricingModel(a.cfg.AgentID)
	return tokens.counts.promptUsage(model != ""), model
}

func (c tokenCounts) promptUsage(priced bool) *streams.PromptUsage {
	usage := &streams.PromptUsage{
		TotalTokens:         int64(c.total),
		InputTokens:         int64(c.input - c.cachedRead - c.cachedWrite),
		OutputTokens:        int64(c.output),
		OutputTokensPresent: c.outputPresent,
		CachedReadTokens:    int64(c.cachedRead),
		CachedWriteTokens:   int64(c.cachedWrite),
		Estimated:           true,
		PriceSuppressed:     !priced,
	}
	if c.thought > 0 {
		thought := int64(c.thought)
		usage.ReasoningOutputTokens = &thought
	}
	return usage
}
