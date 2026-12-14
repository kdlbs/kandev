package agents

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
)

// defaultBillingType returns BillingTypeAPIKey. Used by agents that do not
// override BillingType().
func defaultBillingType() usage.BillingType {
	return usage.BillingTypeAPIKey
}

// claudeBillingType detects whether the Claude agent is using OAuth
// subscription credentials. Computed on every call (the adapter reads a small
// local file) so logging in after the backend started is picked up without a
// restart.
func claudeBillingType() usage.BillingType {
	host := hostusage.FromEnvironment()
	if host != nil && host.HasClaudeSubscription() {
		return usage.BillingTypeSubscription
	}
	return usage.BillingTypeAPIKey
}

// codexBillingType detects whether the Codex agent is using subscription
// credentials. It reads ~/.codex/auth.json — that path matches the SourceFiles
// / Runtime mounts in codex_acp.go, where the real Codex CLI persists OAuth
// tokens. An auth.json holding only OPENAI_API_KEY (no ChatGPT OAuth tokens)
// is API-key billing. Computed on every call so `codex login` after backend
// start flips billing without a restart.
func codexBillingType() usage.BillingType {
	host := hostusage.FromEnvironment()
	if host != nil && host.HasCodexSubscription() {
		return usage.BillingTypeSubscription
	}
	return usage.BillingTypeAPIKey
}
