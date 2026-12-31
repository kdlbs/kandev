package acp

import "github.com/coder/acp-go-sdk"

// promptQueueingMetaKey is the vendor `_meta` key an agent sets on its ACP
// initialize response to advertise that it accepts a `session/prompt` while
// another prompt for the same session is still in flight.
//
// Observed on `@agentclientprotocol/claude-agent-acp` as
// `agentCapabilities._meta.claudeCode.promptQueueing: true`.
const promptQueueingMetaKey = "promptQueueing"

// agentAdvertisesPromptQueueing reports the connected agent's negotiated
// prompt-queueing capability advertisement. It is retained as capability
// evidence only and grants no concurrent prompt admission; every prompt uses
// the ordinary serialized path.
//
// It is keyed off the advertisement rather than the agent's identity. Every
// malformed shape fails closed to false: absent `_meta`, absent namespace, a
// namespace that is not an object, a missing key, or a value that is not a
// bool.
func agentAdvertisesPromptQueueing(caps acp.AgentCapabilities) bool {
	cc := claudeCodeMeta(caps.Meta)
	if cc == nil {
		return false
	}
	queueing, ok := cc[promptQueueingMetaKey].(bool)
	return ok && queueing
}
