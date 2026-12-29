package acpv2

import (
	"encoding/json"
	"math"
	"os"
	"strings"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type tokenCounts struct {
	input, output, thought, cachedRead, cachedWrite uint64
	set                                             bool
}

type turnTokenUsage struct {
	direct map[string]*tokenCounts
	child  map[string]map[string]*tokenCounts
}

func newTurnTokenUsage() *turnTokenUsage {
	return &turnTokenUsage{direct: make(map[string]*tokenCounts)}
}

func (a *Adapter) tokenUsageIntakeEnabled() bool {
	agent := ""
	if a.cfg != nil {
		agent = strings.ToLower(strings.TrimSpace(a.cfg.AgentID))
	}
	switch agent {
	case "claude-acp", "codex-acp", "opencode-acp":
	default:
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
	var c tokenCounts
	c.input = u.Usage.TotalTokens
	if v, ok := u.Usage.InputTokens.Get(); ok {
		c.input = v
	} else if u.Usage.InputTokens.IsSet() {
		return c, false
	} else {
		c.input = 0
	}
	if v, ok := u.Usage.OutputTokens.Get(); ok {
		c.output = v
		c.set = true
	} else if u.Usage.OutputTokens.IsSet() {
		return c, false
	}
	if v, ok := u.Usage.ThoughtTokens.Get(); ok {
		c.thought = v
	} else if u.Usage.ThoughtTokens.IsSet() {
		return c, false
	}
	if v, ok := u.Usage.ThoughtTokens.Get(); ok && v > c.output && u.Usage.OutputTokens.IsSet() {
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
	if c.cachedRead > c.input || c.cachedWrite > c.input || c.cachedRead+c.cachedWrite > c.input {
		return c, false
	}
	if u.Usage.InputTokens.IsSet() && u.Usage.OutputTokens.IsSet() {
		if c.input > math.MaxUint64-c.output || c.input+c.output != u.Usage.TotalTokens {
			return c, false
		}
	}
	if c.input == 0 && c.output == 0 && c.thought == 0 && c.cachedRead == 0 && c.cachedWrite == 0 && !c.set {
		// totalTokens zero is a valid empty observation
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
		bucket.add(counts)
		return
	}
	bucket := a.turn.tokens.direct[model]
	if bucket == nil {
		bucket = &tokenCounts{}
		a.turn.tokens.direct[model] = bucket
	}
	bucket.add(counts)
}

func (c *tokenCounts) add(other tokenCounts) {
	c.input += other.input
	c.output += other.output
	c.thought += other.thought
	c.cachedRead += other.cachedRead
	c.cachedWrite += other.cachedWrite
	c.set = c.set || other.set
}

func codexIdleModel(meta json.RawMessage) (string, bool) {
	if len(meta) == 0 {
		return "", false
	}
	var obj map[string]any
	if err := json.Unmarshal(meta, &obj); err != nil {
		return "", false
	}
	quota, ok := obj["quota"].(map[string]any)
	if !ok {
		return "", false
	}
	entries, ok := quota["model_usage"].([]any)
	if !ok || len(entries) != 1 {
		return "", false
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return "", false
	}
	model, ok := entry["model"].(string)
	model = strings.TrimSpace(model)
	if !ok || model == "" {
		return "", false
	}
	return model, true
}

func (a *Adapter) turnTokenUsageLocked(turn *promptTurn) (*streams.PromptUsage, string, bool) {
	if turn == nil || turn.tokens == nil || len(turn.tokens.direct) == 0 {
		return nil, "", false
	}
	var total tokenCounts
	model := ""
	priced := true
	if len(turn.tokens.direct) == 1 {
		for key, counts := range turn.tokens.direct {
			model = key
			total.add(*counts)
		}
	} else {
		priced = false
		for _, counts := range turn.tokens.direct {
			total.add(*counts)
		}
	}
	if model == "" {
		if a.cfg != nil && a.cfg.AgentID == "codex-acp" && priced {
			if resolved, ok := codexIdleModel(turn.idleMeta); ok {
				model = resolved
			} else {
				priced = false
			}
		} else {
			priced = false
		}
	}
	uncached := total.input - total.cachedRead - total.cachedWrite
	usage := &streams.PromptUsage{
		InputTokens:         int64(uncached),
		OutputTokens:        int64(total.output),
		OutputTokensPresent: total.set || total.output > 0,
		CachedReadTokens:    int64(total.cachedRead),
		CachedWriteTokens:   int64(total.cachedWrite),
		TotalTokens:         int64(uncached + total.cachedRead + total.cachedWrite + total.output),
		Estimated:           true,
		PriceSuppressed:     !priced,
	}
	if total.thought > 0 {
		thought := int64(total.thought)
		usage.ReasoningOutputTokens = &thought
	}
	return usage, model, priced
}
