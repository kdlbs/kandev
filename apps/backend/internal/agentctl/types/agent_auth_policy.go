package types

// AgentAuthPolicyCapability is advertised by an agentctl helper that can
// apply the authenticated agent authentication policy on create and
// configure. A helper without it may silently keep the previous policy, so a
// launch that depends on a policy change must fail closed instead.
const AgentAuthPolicyCapability = "agent-auth-policy-v1"
