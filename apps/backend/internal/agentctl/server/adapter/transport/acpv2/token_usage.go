package acpv2

import (
	"encoding/json"
	"math"
	"os"
	"strings"

	wiresemver "github.com/Masterminds/semver/v3"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type tokenCounts struct {
	input, output, thought, cachedRead, cachedWrite uint64
	total                                           uint64
	inputPresent, outputPresent                     bool
	set                                             bool
}

type turnTokenUsage struct {
	direct map[string]*tokenCounts
	child  map[string]map[string]*tokenCounts
}

func newTurnTokenUsage() *turnTokenUsage {
	return &turnTokenUsage{direct: make(map[string]*tokenCounts)}
}

// tokenUsageIntakeEnabled requires a qualified agent and adapter version.
// Unknown agents or versions retain legacy behavior. The caller must hold a.mu.
func (a *Adapter) tokenUsageIntakeEnabled() bool {
	agent := ""
	if a.cfg != nil {
		agent = strings.ToLower(strings.TrimSpace(a.cfg.AgentID))
	}
	minimum := ""
	switch agent {
	case "claude-acp":
		minimum = "0.120.1"
	case "codex-acp":
		minimum = "2.18.0"
	default:
		return false
	}
	version := ""
	if a.info != nil {
		version = strings.TrimSpace(a.info.Info.Version)
	}
	parsed, err := wiresemver.StrictNewVersion(strings.TrimPrefix(version, "v"))
	if err != nil {
		return false
	}
	threshold, err := wiresemver.StrictNewVersion(minimum)
	if err != nil || parsed.LessThan(threshold) {
		return false
	}
	if envDisabled("KANDEV_DISABLE_ACP_V2_TOKEN_USAGE") ||
		envDisabled("KANDEV_DISABLE_ACP_V2_TOKEN_USAGE_"+envKey(agent)) {
		return false
	}
	if value, ok := os.LookupEnv("KANDEV_ACP_V2_TOKEN_USAGE"); ok {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "", "on", "1", "true", "enabled":
		default:
			return false
		}
	}
	return true
}

func envDisabled(name string) bool {
	value, ok := os.LookupEnv(name)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

func envKey(agent string) string {
	r := strings.NewReplacer("-", "_", ".", "_", "/", "_")
	return strings.ToUpper(r.Replace(agent))
}

func validTokenCounts(u wire.TokenUsageUpdate) (tokenCounts, bool) {
	if u.Usage.TotalTokens > math.MaxInt64 {
		return tokenCounts{}, false
	}
	c := tokenCounts{total: u.Usage.TotalTokens}
	if v, ok := u.Usage.InputTokens.Get(); ok {
		c.input, c.inputPresent = v, true
	} else if u.Usage.InputTokens.IsSet() {
		return c, false
	}
	if v, ok := u.Usage.OutputTokens.Get(); ok {
		c.output, c.outputPresent, c.set = v, true, true
	} else if u.Usage.OutputTokens.IsSet() {
		return c, false
	}
	if v, ok := u.Usage.ThoughtTokens.Get(); ok {
		c.thought = v
	} else if u.Usage.ThoughtTokens.IsSet() {
		return c, false
	}
	if c.outputPresent && c.thought > c.output {
		return c, false
	}
	if v, ok := u.Usage.CachedReadTokens.Get(); ok {
		c.cachedRead = v
	} else if u.Usage.CachedReadTokens.IsSet() {
		return c, false
	}
	if v, ok := u.Usage.CachedWriteTokens.Get(); ok {
		c.cachedWrite = v
	} else if u.Usage.CachedWriteTokens.IsSet() {
		return c, false
	}
	if c.inputPresent {
		if c.cachedRead > c.input || c.cachedWrite > c.input ||
			c.cachedRead > math.MaxUint64-c.cachedWrite ||
			c.cachedRead+c.cachedWrite > c.input {
			return c, false
		}
	} else if c.cachedRead > 0 || c.cachedWrite > 0 {
		return c, false
	}
	for _, value := range []uint64{c.input, c.output, c.thought, c.cachedRead, c.cachedWrite, c.total} {
		if value > math.MaxInt64 {
			return c, false
		}
	}
	if c.inputPresent && c.outputPresent {
		if c.input > math.MaxUint64-c.output || c.input+c.output != c.total {
			return c, false
		}
	}
	return c, true
}

func (a *Adapter) recordTokenUsageLocked(session wire.SessionID, update *wire.TokenUsageUpdate) {
	if update == nil || a.turn == nil || a.turn.terminal || !a.tokenUsageIntakeEnabled() {
		return
	}
	counts, ok := validTokenCounts(*update)
	if !ok {
		return
	}
	if a.turn.tokens == nil {
		a.turn.tokens = newTurnTokenUsage()
	}
	model := ""
	if value, ok := update.Model.Get(); ok {
		model = strings.TrimSpace(value)
	}
	if session != a.session {
		ref, known := a.state.children[session]
		if !known || ref.toolCallID == "" {
			return
		}
		if a.turn.tokens.child == nil {
			a.turn.tokens.child = make(map[string]map[string]*tokenCounts)
		}
		byModel := a.turn.tokens.child[string(session)]
		if byModel == nil {
			byModel = make(map[string]*tokenCounts)
			a.turn.tokens.child[string(session)] = byModel
		}
		bucket := byModel[model]
		if bucket == nil {
			bucket = &tokenCounts{}
			byModel[model] = bucket
		}
		if !bucket.add(counts) {
			delete(byModel, model)
		}
		return
	}
	bucket := a.turn.tokens.direct[model]
	if bucket == nil {
		bucket = &tokenCounts{}
		a.turn.tokens.direct[model] = bucket
	}
	if !bucket.add(counts) {
		delete(a.turn.tokens.direct, model)
	}
}

func addUint64(a, b uint64) (uint64, bool) {
	if a > math.MaxUint64-b {
		return 0, false
	}
	return a + b, true
}

func (c *tokenCounts) add(other tokenCounts) bool {
	values := []struct {
		dst *uint64
		src uint64
	}{
		{&c.input, other.input},
		{&c.output, other.output},
		{&c.thought, other.thought},
		{&c.cachedRead, other.cachedRead},
		{&c.cachedWrite, other.cachedWrite},
		{&c.total, other.total},
	}
	for _, value := range values {
		sum, ok := addUint64(*value.dst, value.src)
		if !ok || sum > math.MaxInt64 {
			return false
		}
		*value.dst = sum
	}
	c.inputPresent = c.inputPresent || other.inputPresent
	c.outputPresent = c.outputPresent || other.outputPresent
	c.set = c.set || other.set
	return true
}

func codexQuotaModel(meta json.RawMessage) (model string, hasQuota bool, ambiguous bool) {
	if len(meta) == 0 {
		return "", false, false
	}
	var obj map[string]any
	if err := json.Unmarshal(meta, &obj); err != nil {
		return "", false, false
	}
	rawQuota, present := obj["quota"]
	if !present || rawQuota == nil {
		return "", false, false
	}
	quota, ok := rawQuota.(map[string]any)
	if !ok {
		return "", true, true
	}
	entries, ok := quota["model_usage"].([]any)
	if !ok || len(entries) != 1 {
		return "", true, true
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return "", true, true
	}
	value, ok := entry["model"].(string)
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		return "", true, true
	}
	return value, true, false
}

func codexIdleModel(meta json.RawMessage) (string, bool) {
	model, hasQuota, ambiguous := codexQuotaModel(meta)
	return model, hasQuota && !ambiguous
}

func (a *Adapter) turnTokenUsageLocked(turn *promptTurn) (*streams.PromptUsage, string, bool) {
	if turn == nil || turn.tokens == nil || (len(turn.tokens.direct) == 0 && len(turn.tokens.child) == 0) {
		return nil, "", false
	}
	models := make(map[string]struct{})
	var total tokenCounts
	mergeBuckets := func(buckets map[string]*tokenCounts) bool {
		for model, counts := range buckets {
			if counts == nil {
				continue
			}
			if model != "" {
				models[model] = struct{}{}
			}
			if !total.add(*counts) {
				return false
			}
		}
		return true
	}
	if !mergeBuckets(turn.tokens.direct) {
		return nil, "", false
	}
	for _, byModel := range turn.tokens.child {
		if !mergeBuckets(byModel) {
			return nil, "", false
		}
	}
	if len(models) > 1 || (len(models) == 1 && hasEmptyModel(turn.tokens.direct, turn.tokens.child)) {
		// Multiple models or mixed model-less/attributed calls remain unpriced.
		return buildTokenPromptUsage(total, "", false), "", false
	}
	model := ""
	for key := range models {
		model = key
	}
	if model == "" {
		if a.cfg != nil && a.cfg.AgentID == "codex-acp" && !turn.codexModelConflict {
			if resolved, ok := codexIdleModel(turn.idleMeta); ok {
				model = resolved
			} else {
				return buildTokenPromptUsage(total, "", false), "", false
			}
		} else {
			return buildTokenPromptUsage(total, "", false), "", false
		}
	} else if a.cfg != nil && a.cfg.AgentID == "codex-acp" {
		if idleModel, ok := codexIdleModel(turn.idleMeta); ok && idleModel != model {
			return buildTokenPromptUsage(total, "", false), "", false
		}
	}
	breakdownComplete := total.inputPresent && total.outputPresent
	if !breakdownComplete {
		return buildTokenPromptUsage(total, model, false), "", false
	}
	return buildTokenPromptUsage(total, model, true), model, true
}

func hasEmptyModel(direct map[string]*tokenCounts, child map[string]map[string]*tokenCounts) bool {
	if _, ok := direct[""]; ok {
		return true
	}
	for _, byModel := range child {
		if _, ok := byModel[""]; ok {
			return true
		}
	}
	return false
}

func buildTokenPromptUsage(total tokenCounts, model string, priced bool) *streams.PromptUsage {
	usage := &streams.PromptUsage{
		TotalTokens:     int64(total.total),
		Estimated:       true,
		PriceSuppressed: !priced,
	}
	if priced {
		uncached := total.input - total.cachedRead - total.cachedWrite
		usage.InputTokens = int64(uncached)
		usage.OutputTokens = int64(total.output)
		usage.OutputTokensPresent = true
		usage.CachedReadTokens = int64(total.cachedRead)
		usage.CachedWriteTokens = int64(total.cachedWrite)
		if total.thought > 0 {
			thought := int64(total.thought)
			usage.ReasoningOutputTokens = &thought
		}
	} else if total.inputPresent || total.outputPresent {
		// Preserve whatever breakdown was observed without inventing missing fields.
		uncached := uint64(0)
		if total.inputPresent {
			uncached = total.input - total.cachedRead - total.cachedWrite
		}
		usage.InputTokens = int64(uncached)
		if total.outputPresent {
			usage.OutputTokens = int64(total.output)
			usage.OutputTokensPresent = true
		}
		usage.CachedReadTokens = int64(total.cachedRead)
		usage.CachedWriteTokens = int64(total.cachedWrite)
		if total.thought > 0 {
			thought := int64(total.thought)
			usage.ReasoningOutputTokens = &thought
		}
	}
	return usage
}
