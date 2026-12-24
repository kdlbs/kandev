---
status: current
system: platform
requirements:
  - REQ-PLATFORM-SPRITE-FOCUS-001
---

# Sprite focus recovery

## Ownership and mapping

Platform coordinates REQ-PLATFORM-SPRITE-FOCUS-001 through [remote continuity](remote-executor-continuity.md). The [runtime adapter](../../executors/system-design/sprite-runtime.md) owns private transport and provider identity.

## Observation and presentation (001.1)

Keep GetRemoteStatus read-only. Decode the named Sprite's authenticated response for each backend. Carry normalized provider state separately from verified session connectivity through the existing task status and remote-executor-status-resource.ts. Map warm to Standby and cold to Sleeping when confirmed by that backend. Cover additional idle states only with provider evidence. Unknown tokens, missing credentials and failed lookups yield Unknown. Preserve checked time and sanitized reason. Ignore stale generations. A running VM alone cannot prove session health.

Reuse remote-cloud-tooltip.tsx, remote-executor-task-status-summary.tsx and session-mobile-top-bar.tsx. Keep environment and session facts distinct. Manual stop wins over sleep. Show progress during recovery, hide transient progress on success and retain actionable failures in chat. Localize all labels with i18next. Support keyboard details, tap and polite progress announcements without moving focus.

## Focus and concurrency (001.2, 001.3)

Extend use-session-resumption.ts at performResumeAction before assuming a recorded running agent is reachable. Gate on active visible foreground selection, coalesce visibility and focus events and cancel obsolete subscriptions. Keep existing idle suspension handling separate. Send a promptless session_focus request through the existing authorized session path. Revalidate access, automatic resume policy, stop state, execution identity and current attachment server-side. Use the provider observation from the admission request. If capacity denies admission, a later focus may retry with fresh evidence. Never wake on ambiguous status. For running but disconnected sessions try existing private reattachment without requesting a wake.

Share in-flight wake work in the lifecycle manager by provider scope, backend and saved Sprite identity. Serialize attachment per execution using existing recovery ownership. Recheck after acquiring ownership and before publishing. Detaching one waiter must preserve another's work. On restart derive state again from persisted bindings. No new durable state.

Resolve readSpriteBackend and resolveSpriteBackendBinding before any wake. Use bounded private exec on the original Sprite to wake only on confirmed sleep, reusing the v2 exec preflight where available. Re-read readiness and use the v1 private proxy or v2 private exec relay in executor_sprites_network.go. Check the provider state before returning a cached execution to a passive workspace caller. Apply this check when read-only file and Git lookups reuse a sibling execution. Keep explicit Kubernetes Sandbox activation on its existing path. Keep cold out of passive discovery. In executor_sprites_recovery.go verify controller protocol, execution, task and session before binding streams and continuing journal delivery. Discard stale connections and close owned listeners. Keep prompt delivery outside this path.

## Failure and recovery (001.4)

Use the existing reconnect deadline across checks and attachment. Return scoped safe outcomes through the existing status path. A failed attachment offers Retry, which re-enters the same gates. An inconclusive lookup offers a status recheck. A missing controller follows the verified recovery path below. Retain explicit Resume when only manual recovery is eligible. A missing resource, changed backend, denied access or unverified owner blocks attachment. Preserve storage and history. Log outcome and execution ID without provider payloads or credentials.

## Managed recovery and competing readers (001.5)

In session_launch.go distinguish an authorized foreground request from inspection. Reuse the server-owned resume attempt and existing admission checks, including access, saved native identity, idle ownership, generation, replay safety and prior execution. Do not equate AgentStartAttemptID with recovery authority. Carry the recovery context through executor_resume.go including stale execution retry. Keep manual Resume behavior intact. Never grant authority from a client flag, workspace read or timer.

In manager_execution.go, coalescedExecutionKey currently distinguishes worktree claims. Test both arrival orders with a workspace-only leader. Serialize mutations per session and recheck attachment under ownership. Make passive callers observe or wait for the outcome. They cannot supply the launch context, retry a failed launch or inherit control privileges. Keep the existing per-Sprite controller lock and re-probe inside it for siblings.

Reuse executor_sprites_resume_guard.go checks and recoverSpriteControllerState only for a verified managed installation, matching retained workspace and absent process. Recheck health. In executor_sprites_journal.go require a live authorized attempt before reconciliation and verify the exact previous owner and subprocess. Protect active, foreign and uncertain owners. A foreground resume preserves the existing agent instance when credential refresh would otherwise replace it. Recover the saved native conversation only once when proven safe. Keep missing or ambiguous evidence blocked. Never send a new prompt.

Use a typed recoverable outcome in executor_resume.go before generic failed rollback. Restore pre-attempt state and credentials only if the attempt still owns STARTING. Preserve a newer stop, running successor or terminal failure. Suppress duplicate automatic retry on the same focus. Keep genuine launch errors unchanged. Show recovery in the active chat with a localized user action.

## Sibling checkpoint consistency (001.6)

In silent_restart_recovery_inputs.go a synthesized block can lack submission or stream identity. Two empty fields can compare equal in silentRestoreBlockMatches while SQLite validSilentRestoreCheckpointRecovery requires both nonempty. Check source completeness before persisting recovery or preparing an attempt. Load the canonical session, incarnation, generation, native session, open block, submission and stream together and revalidate before commit. Use only uniquely corroborated bindings. Never borrow another sibling's identity, fabricate a delivery for an idle session or loosen repository validation. Route idle sessions without an interrupted delivery through eligible native recovery. For unresolved interrupted work publish the existing pending notice once per unchanged source. Re-evaluate on corrected evidence and preserve existing compare-and-swap protection. Log a safe mismatch category without checkpoint contents.
