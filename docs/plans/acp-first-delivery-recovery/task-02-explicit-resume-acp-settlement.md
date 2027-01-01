---
id: "02-explicit-resume-acp-settlement"
title: "Explicit Resume universal escape hatch and ACP-first settlement"
status: done
wave: 2
depends_on:
  - "01-owner-liveness-and-auto-acp-recovery"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003
acceptance_criteria:
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.2
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.3
system_design:
  - ../../specs/platform/system-design/acp-first-delivery-recovery.md
  - ../../specs/platform/system-design/durable-agent-record-recovery.md
---

# Task 02: Explicit Resume universal escape hatch and ACP-first settlement

## Summary

Implement the unified ACP-first journal + SQL settlement path shared by
automatic loaded-native recovery and explicit user `Resume`, ensuring explicit
`Resume` always attempts native ACP `session/load` and clears broken,
incomplete, or mismatched Kandev delivery records whenever no confirmed-live
owner is running (and never resends the interrupted prompt).

## In scope

- **Orchestrator pre-launch gate (`apps/backend/internal/orchestrator/session_native_delivery_recovery.go`):**
  - Update `checkNativeResumeDeliveryBlock`:
    - Keep Office, automation, archive, and capability checks.
    - Stop rejecting explicit `Resume` for missing SQL rows
      (`DeliveryRecoveryRefusalEvidenceUnavailable`) or stale SQL
      `prepared`/`accepted`/`dispatching` rows when no historical owner is
      confirmed alive.
    - Refuse with `DeliveryRecoveryRefusalLiveWork` only when a recorded owner
      is confirmed alive or a current execution is actively dispatching.
- **Journal & agentctl idle-dispatcher retirement
  (`apps/backend/internal/agentctl/journal/journal_submissions.go`,
  `apps/backend/internal/agentctl/server/process/manager.go`):**
  - Allow `RetireDeliverySubmission` / `journal.RetireSubmission` to retire
    same-generation stale non-terminal submissions (`prepared`, `accepted`,
    `dispatching`) when `deliverySubmissionMu.TryLock()` confirms the
    dispatcher is idle (transitioning them to `interrupted_unknown` +
    `Retired = true` and sealing predecessor streams without ever re-dispatching
    the payload).
- **Lifecycle native settlement (`apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery.go`,
  `native_resume_proof.go`):**
  - When the execution is idle and `session/load` succeeded (`isSessionInitialized`
    and non-empty `ACPSessionID`) and no confirmed-live predecessor exists:
    - Retire every unretired journal submission for `sessionID` (generation
      `<= execution.DeliveryHarnessGeneration`) even when a journal submission
      lacks a matching SQL row or vice versa.
    - Produce valid `NativeResumeDeliveryEvidence` (or ACP-first settlement
      snapshot) so SQL resolution succeeds even when replay cursors,
      `agent_delivery_recovery` metadata, or SQL/journal pairing were
      incomplete or mismatched after a crash.
    - Preserve passthrough / legacy-peer handling so stale SQL delivery blocks
      settle after native load succeeds without a live owner.
- **Atomic SQL settlement (`apps/backend/internal/task/repository/sqlite/native_resume_binding.go`):**
  - Keep the strict fast path when complete evidence matches; add the guarded
    ACP-first settlement fallback within the same single SQL transaction
    (SQLite and PostgreSQL via `r.db.Rebind`):
    - Verify non-cancelled session, matching `(incarnation_id,
      harness_generation, native_session_id)` and active
      `executors_running.agent_execution_id`.
    - Transition stale non-terminal `agent_delivery_submissions` (`prepared`,
      `accepted`, `dispatching`) for that session/incarnation/generation to
      `interrupted_unknown` without altering payload hashes or inventing
      completion/cancellation.
    - Resolve all open `agent_delivery` `session_recovery_blocks` for that
      session/incarnation/generation with `authorized_action = "resume"`. Keep
      non-delivery blocks (`consumer_reference != "agent_delivery"`) open.
    - Persist `agent_delivery_recovery` with `phase = "restored"` (preserving
      known historical execution/submission/stream IDs when present), record
      one deduplicated `session_restored_after_interruption` notice, advance
      session revision, close obsolete `prepared` silent-restore attempts, and
      restore `FAILED` sessions to `WAITING_FOR_INPUT` (clearing
      `error_message`).
- **Native `session/load` failure fallback verification:**
  - Verify that if native `session/load` fails (`native_state_missing`,
    `native_resume_unsupported`, `workspace_incompatible`), explicit `Resume`
    does NOT clear delivery records and still returns the structured
    `session_restore_required` conflict for `Continue from saved history`.
- **TDD tests:**
  - Unit & integration tests across `journal`, `agentctl/server/process`,
    `lifecycle`, `sqlite`, and `orchestrator` covering:
    - Orphan journal submission (no SQL row) + explicit `Resume` / auto-recovery.
    - Stale SQL `prepared`/`accepted`/`dispatching` row (no journal row or
      stale journal row) + explicit `Resume` / auto-recovery.
    - Reconstructed `agent_delivery_recovery` with `processIdentityKnown: false`
      and bound `unresolved_durable_work` block + explicit `Resume`.
    - Concurrent / repeated recovery idempotency (exactly one
      `session_restored_after_interruption` notice, zero resent prompts).
    - Preserved non-delivery block alongside resolved `agent_delivery` block.
    - Confirmed-live owner refusal (`DeliveryRecoveryRefusalLiveWork`).
    - Native `session/load` failure still routing to `Continue from saved
      history`.
  - Update existing tests that previously asserted missing SQL rows or
    incomplete process identity permanently refuse native `Resume`.

## Out of scope

- Frontend banner visibility and Playwright E2E (Task 03).
- Schema migrations or runtime feature flags.

## Acceptance

- Explicit `session.recover` with `action: "resume"` succeeds on any
  non-archived, non-Office, non-automation `agent_delivery` block whose native
  ACP `session/load` succeeds and has no confirmed-live owner, regardless of
  missing/incomplete/mismatched Kandev delivery records.
- Interrupted prompts are never resent; stale SQL/journal rows settle to
  `interrupted_unknown` + retired; unrelated non-delivery blocks remain open;
  repeated recovery emits at most one interruption notice.
- When `session/load` itself fails, `session_restore_required` still surfaces
  `Continue from saved history`.

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/journal/... ./internal/agentctl/server/process/... ./internal/agent/runtime/lifecycle/... ./internal/task/repository/sqlite/... ./internal/orchestrator/... -count=1
```
