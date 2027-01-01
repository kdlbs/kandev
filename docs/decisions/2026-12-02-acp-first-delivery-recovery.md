# ADR-2026-12-02-acp-first-delivery-recovery: Prefer resumable ACP sessions over incomplete delivery records

**Status:** accepted
**Date:** 2026-12-02
**Area:** backend, protocol, frontend

## Context

Issue #4405 demonstrated that after a backend crash or host restart, an agent
provider (such as `claude-acp`) can successfully load and resume the user's
real ACP conversation (`session/load` succeeds and the agent is idle and ready),
yet Kandev permanently blocks the session because Kandev's own delivery or
process-identity records are incomplete, legacy, or inconsistent across stores:

- On Windows, legacy pre-v0.106.0 process-identity bindings lack a launcher
  Job Object name (`WindowsJobName == ""`), so `OwnedSessionTerminated` returns
  `ErrUnverifiableIdentity` even when `processidentity.Inspect` proves the
  recorded PID exited or was reused (`StateExited` / `StateReused`).
- Missing `delivery_prompt_turn_binding` metadata, missing or stale SQL
  submission rows, reconstructed metadata with `processIdentityKnown: false`,
  or mismatched journal/SQL bookkeeping cause automatic loaded-native recovery
  and explicit `Resume` to fail closed.
- The frontend hides **Resume** whenever `agent_delivery_recovery.phase` is
  `uncertain` or a bound `unresolved_durable_work` block exists, leaving users
  with no path to recover their resumable ACP session other than discarding it
  via `Continue from saved history` (which starts a brand-new ACP session from
  a transcript summary) or manual SQLite edits.

Users expect Kandev to fail in favor of conversation continuity: the provider's
resumable ACP session is the source of truth for user context, whereas Kandev's
delivery records are auxiliary crash-recovery bookkeeping.

## Decision

Adopt an **ACP-first delivery recovery** policy for non-archived, non-Office,
non-automation sessions:

1. **Preserve the two hard safety invariants:**
   - Never resend an interrupted prompt or invent a terminal outcome. Retired
     unsettled submissions stay `interrupted_unknown` (non-replayable) with
     immutable payload hashes, and queued prompts are never auto-released by
     recovery.
   - Never take over while a historical owner process or execution is
     **confirmed alive** (`processidentity.StateAlive`, a tracked Windows Job
     Object with `activeProcesses > 0`, an active in-process dispatcher /
     pending prompt on the current execution, or a confirmed-live remote owner).
2. **Separate confirmed-live refusal from incomplete/legacy bookkeeping:**
   - On Windows, when `WindowsJobName` is absent (legacy pre-v0.106.0 binding),
     `Inspect(identity)` returning `StateExited` or `StateReused` is sufficient
     proof that the original local owner exited for recovery takeover. When a
     valid `WindowsJobName` is present, active job processes (`> 0`) still
     block takeover.
   - Missing or incomplete local delivery bookkeeping (absent
     `delivery_prompt_turn_binding`, missing SQL row, `processIdentityKnown:
     false`, or stale `prepared`/`accepted`/`dispatching` records without a
     confirmed-live owner) does not strand a resumable ACP conversation.
3. **Auto-recover whenever the ACP session can safely recover:**
   - Startup silent-restart recovery, boot delivery readiness, prompt admission
     (`resolveDeliveryProtocol`, `checkSessionRecoveryBlock`), and lazy resume
     automatically load/reuse the idle ACP session and settle incomplete
     Kandev delivery records whenever no historical owner is confirmed alive,
     returning the normal composer and one informational interruption notice
     without requiring the user to click a button.
4. **Make explicit user `Resume` a universal ACP-first escape hatch:**
   - Explicit `Resume` on an `agent_delivery` recovery block (including
     `uncertain`, `unknown_prompt_outcome`, `unresolved_durable_work`, and
     `recovery_identity_incomplete`) always attempts native ACP `session/load`
     and settles broken/incomplete Kandev delivery records through the same
     no-resend, live-owner-protected settlement transaction.
   - Keep **Resume** available in desktop and phone UI on `agent_delivery`
     blocks whenever the session is not confirmed actively live/reconnecting.
   - Reserve `Continue from saved history` strictly for when native ACP
     `session/load` itself fails (`native_state_missing`,
     `native_resume_unsupported`, `workspace_incompatible`).
5. **Preserve independent boundaries:**
   - Never clear unrelated non-delivery recovery blocks (branch, workspace,
     profile, archive) or bypass Office and automation retry ownership.

## Relationship to prior decisions

This decision amends the strict missing-process-evidence and incomplete-record
fail-closed restrictions in
[ADR-2026-10-09-retained-delivery-record-reconstruction](2026-10-09-retained-delivery-record-reconstruction.md)
and [ADR-2026-10-12-total-session-recovery](2026-10-12-total-session-recovery.md)
while retaining their no-resend, immutable-payload, outcome-preservation,
single-notice, and confirmed-live-owner invariants.

## Consequences

- Existing stranded sessions (including pre-v0.106.0 Windows sessions and
  sessions with broken/partial SQL or journal bookkeeping) recover their real
  ACP context automatically on startup or next prompt, or via explicit `Resume`.
- On legacy Windows bindings lacking a Job Object, an orphaned grandchild
  process whose parent `agentctl` PID already exited is no longer treated as a
  permanent recovery blocker; post-v0.106.0 spawns continue to get full Job
  Object containment. This accepts a bounded dual-writer risk for legacy
  bindings that cannot name descendants: the ACP load is reused only after the
  recorded owner process is proven exited or reused, and named Job Objects
  remain authoritative whenever present.
- Existing tests that asserted missing process identity or missing SQL rows
  permanently block native Resume must be updated to assert the new ACP-first
  contract while keeping confirmed-live-owner refusal tests strict.

## Alternatives considered

- **Expose `Continue from saved history` from `Retry connection` while keeping
  native `Resume` blocked:** unblocks users only by discarding their live,
  resumable ACP session and summarizing history into a fresh session, degrading
  context quality when the provider already resumed the real conversation.
- **Keep automatic recovery strict and only relax explicit `Resume`:** forces
  users to manually click Resume after crashes or upgrades even when Kandev can
  confirm the old local PID exited and safely restore the ACP session.
- **Allow takeover even when the old process is confirmed alive:** risks
  concurrent dual writers and duplicate provider/tool side effects.

## Related contracts

- [Durable restart reconciliation requirements](../specs/platform/requirements/durable-restart-reconciliation.md)
- [ACP-first delivery recovery design](../specs/platform/system-design/acp-first-delivery-recovery.md)
- [Durable agent record recovery design](../specs/platform/system-design/durable-agent-record-recovery.md)
