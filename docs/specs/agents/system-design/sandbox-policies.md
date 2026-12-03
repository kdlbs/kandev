---
status: draft
system: agents
created: 2026-10-22
requirements:
  - REQ-AGENTS-SANDBOX-002
  - REQ-AGENTS-SANDBOX-003
  - REQ-AGENTS-SANDBOX-004
  - REQ-AGENTS-SANDBOX-010
  - REQ-AGENTS-SANDBOX-012
  - REQ-AGENTS-SANDBOX-008
  - REQ-AGENTS-SANDBOX-009
  - REQ-AGENTS-SANDBOX-005
---

# Sandbox policy system design

## Policy authority

The policy store records immutable revisions and their operator, source, and
digest. Operators publish against an expected revision. A stale revision or
revoked policy fails the transaction. Defaults and selected revisions are
separate bindings.

Resolve explicit task, workflow, agent, and executor selections in that order.
An invalid higher-priority selection fails admission. The selected grants must
fit the executor ceiling. Agent-originated updates cannot broaden access or
replace operator authority.

## Schema and migration

Schema 1 retains its existing grants. Schema 2 separates static grants from
permissions eligible for a later approval. The approval envelope is checked
separately and cannot be inferred from unused ceiling capacity. Operators
review and publish migration as a new revision. Migration preserves the
previous revision and all existing selections.

## Delivery boundary

This layer provides the store, policy evaluation, and management handlers.
Production startup wires those handlers only with managed launch enforcement.
Ordinary wrapping stays available through the existing core path.

## Agentctl process ownership

The authenticated helper receives a compiled launch with a verified private
artifact set. It checks the required capability and launch identity before
starting the supervisor. ACP keeps its pipe transport. Native sessions keep
the Kandev PTY. Cancellation verifies descendant ownership before cleanup.

On Linux, process admission uses an attempt-specific delegated cgroup and
records the supervisor birth identity. Unsupported containment fails launch.
Startup receipts are attempt-scoped. Public output omits private launch
arguments and callback addresses. The helper keeps its existing credential
policy checks and generic wrapper path.

## Attempt records

Capture the effective policy and its ceiling, provider package and runtime
digests, working directory, generation, and owned environment before dispatch.
Recheck revision and binding authority during insertion. Later transitions
change only lifecycle evidence. A restart either retains the captured
configuration or records an explicit operator review of the new selection.

Grant a private child state directory only when the captured policy allows it.
Scope state and cleanup to the session, profile, and provider. Preserve
sibling state. Refuse cleanup when a live or unverifiable attempt still owns
the state.

## Filesystem approvals

An approval channel belongs to one admitted attempt. On Linux, a supported
provider uses a private Unix socket. Core checks the caller's kernel peer
identity and the supervisor's recorded birth identity before reading the
request. The existing private HTTP transport retains its compatibility path.

Core binds the request to the child, policy, and execution attempt before the
operator can make a decision. A decision grants one eligible operation.
Malformed, expired, concurrent, revoked, or unavailable requests cannot grant
access. Ordinary agent permission settings cannot decide these requests.

## Reports and policy learning

Bind every report to the captured attempt, policy, and provider. Preserve the
last successful report when refresh fails. Keep coverage, integrity, and
finalization separate. Public event projections omit private paths and raw
provider output.

An operator can select exact eligible denials and review a proposed policy
diff. Publication rechecks the selected source, revision, full grant shape,
and executor ceiling. It records provenance in a new revision. Selections
and already running attempts retain their captured policy.

## Audit artifacts and trust

Freeze bounded final audit bytes in private owned storage. Bind the artifact
set to the captured attempt and use digests to detect changes before
verification. Keep append-only event history separate from final metadata.

Operators can choose an existing trust key revision and request a bounded
verification job. Persist the requested artifact and trust revision and the
final result. Revocation changes current trust without rewriting the history.
Audit verification does not establish current process confinement.

## Runtime coordinator

Resolve the admitted revision, compile it through the selected provider,
verify the pinned package, and materialize an owned attempt. Bind the
supervisor, callback, and cleanup operations to that attempt. Process
liveness, launch checks, runtime observations, and audit results remain
independent.

Allocate runtime endpoints dynamically. The scoped Kandev MCP relay preserves
the captured route set. Static TCP egress permits only the captured
destinations. An unavailable route or unsupported permission refuses launch.
The package permits no automatic downgrade to an unwrapped execution.

## Launch adapters

The task and utility lifecycles consult the same selected policy before
launch. Preserve unwrapped and generic-wrapper behavior when no sandbox policy
applies. Launch adapters capture public execution metadata without disclosing
private launch arguments or credentials. Policy-aware reset and resume keep
their attempt identity and scoped MCP configuration. Unsupported runtime or
configuration combinations fail before dispatch.
