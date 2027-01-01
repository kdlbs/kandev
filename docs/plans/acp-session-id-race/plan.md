---
created: 2026-12-15
status: implemented
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
legacy_specs: []
---

# Fix the live ACP conversation ID race

## Overview

[Issue #5905](https://github.com/kdlbs/kandev/issues/5905) concerns a Go
string shared by lifecycle goroutines. The [resume requirements](../../specs/agents/requirements/agent-resume-runtime-recovery.md)
cover stored tokens in criteria 001.1 and 001.2. Criterion 001.11 adds the
live lookup guarantee. The [session identity design](../../specs/agents/system-design/agent-resume-runtime-recovery.md#live-conversation-identity)
keeps the two lifetimes separate.

## Diagnosis

At `cb3cb8119eaf`, restart keeps the execution registered.
`resetAgentRestartState` clears the ID under `ExecutionStore.WithLock`.
After the provider returns, `initializeACPSessionForRestart` writes
`result.SessionID` outside that lock (`manager_interaction.go:2207`).
`GetACPSessionIDForSession` reads the same string under `WithRLock`
(`manager_execution.go:755`). The writer can run during that read.
The orchestrator uses the result to reject stale session events.
The runtime facade also reads the shared execution without the store lock.

The successful in-place reset and restart clear already use the store lock.
Extending that lock to one more write would still leave direct readers
exposed. A temporary Go test overlay adapted the existing restart success
fixture as `TestManager_RestartAgentProcess_ConcurrentLookup`. The mock's
`onSessionNew` callback started a goroutine just before returning the new
ID. The goroutine signalled that it had started, then called the lookup.
The test collected its result only after restart returned. This leaves the
read and publication unordered. A general polling loop missed the race.
The controlled test detected it in four independent runs. No lost
conversation was observed.

## Scope and technical approach

Use one work order so the private field and all callers compile together.
Under `apps/backend/internal/agent/runtime/lifecycle`, follow the short
critical sections in `execution_metadata.go`. Give the ID its own mutex
and accessors in `types.go`. Keep existing store transactions and client
leases. Test the race first, then migrate every execution access, including
the two recovery literals, runtime projection and test fixtures.

Keep the current precedence of authenticated adoption, launch intent and
recovered generation data. Snapshot the ID once per provider request and
retain fresh checks when validating a returning result. The change applies
to the shared execution across providers. It changes no adapter capabilities,
wire formats, persistence, retry policy, ownership checks or UI.

## Tests

- `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.11` covers the concurrent
  restart lookup in `manager_interaction_test.go`, conditional recovery in
  `durable_adoption_test.go` and the snapshot in
  `../runtime_contract_test.go`. The [work order](task-01-synchronize-live-id.md)
  lists the test names and commands. The Go race detector observes the
  overlapping access directly.
- `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.1` and
  `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2` retain the existing
  orchestrator retry and reset checks for token preservation and replacement.
  No browser flow changes.

## Work orders

- [x] [Task 01. Synchronize the live conversation ID](task-01-synchronize-live-id.md)

## Verification results

Implemented and verified. The permanent restart lookup test reproduced the
conflicting accesses at `manager_interaction.go:2207` and
`manager_execution.go:755` before the fix, then passed with the race detector
for five runs after it. The full lifecycle suite, targeted runtime, adapter,
handler and orchestrator tests, Go lint, specification validation, and diff
checks passed. Review remediation made background MCP reconfiguration hold the
execution context-reset operation lease before its startup callback lease until
provider work and acceptance complete; prompt paths reuse their existing
admission. The blocked-resolver concurrent-reset regression in
`manager_mcp_reconfiguration_test.go` passed under the race detector for five
runs, and the affected MCP tests, full lifecycle suite and targeted checks were
rerun. PR review follow-up added a deterministic restart-gap lookup check,
direct `ForkSessionBySessionID` lifecycle coverage, and split helpers for the
reset regression; those lifecycle tests passed. The plan-package checks
`git diff --check -- docs/plans/acp-session-id-race` and
`git status --short -- docs/plans/acp-session-id-race` passed, with the status
check returning no output once the package was committed.

## Risks

A separate empty check and write can overwrite a concurrent publication.
Holding the new mutex across provider work risks deadlock. A search for
`ACPSessionID` also finds independent request, event and snapshot fields.
Migrate by receiver type. The lock protects one ID, without promising an
atomic snapshot of the rest of the execution.
