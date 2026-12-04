---
status: current
system: platform
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003
---

# ACP-first delivery recovery

## Boundary and requirement mapping

Platform owns durable delivery reconciliation, owner-liveness checks, and
`agent_delivery` recovery-block settlement. Agents retains native ACP
`session/load` and the `session_restore_required` / `continue_from_history`
fallback when native resume fails. This design implements
[ADR-2026-12-02-acp-first-delivery-recovery](../../../decisions/2026-12-02-acp-first-delivery-recovery.md)
and extends [durable agent record recovery](durable-agent-record-recovery.md)
and [session recovery convergence](session-recovery-convergence.md).

| Acceptance criteria | Design section |
| --- | --- |
| AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.1 | Owner-liveness boundary |
| AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.2 | Automatic ACP-first convergence |
| AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.3 | Explicit Resume settlement and UI surface |

## Owner-liveness boundary

Separate **confirmed-live ownership** from **incomplete or legacy local
bookkeeping**:

1. **Confirmed-live owner (must block takeover):**
   - `processidentity.Inspect(identity)` returns `StateAlive`.
   - On Windows, a valid `WindowsJobName` opens a Job Object with
     `ActiveProcesses > 0`.
   - On POSIX, `OwnedSessionTerminated` / `OwnedGroupTerminated` finds live
     members in the recorded owned session/group when birth identity verifies.
   - The current in-memory `AgentExecution` still owns the historical execution
     (`historical.ExecutionID == execution.ID`), holds `promptMu`, is not
     `AgentStatusReady`, or has `dispatchedPromptPending == true`.
   - `agentctl`'s `deliverySubmissionMu` is busy (a prompt is actively being
     dispatched on the current runtime).
   - A remote executor reports the recorded container/runtime as running or
     actively attached.
2. **Recoverable non-live owner (may proceed to ACP-first settlement):**
   - On Windows, `Inspect(identity)` proves `StateExited` or `StateReused` for
     a legacy identity with `WindowsJobName == ""`. Add a dedicated helper
     (for example `processidentity.OriginalOwnerAlive(identity)` or
     `processidentity.CanTakeOverLocalOwner(identity)`) rather than weakening
     strict containment helpers (`TerminateOwnedSession` stays strict). When
     `WindowsJobName != ""`, keep Job Object inspection authoritative:
     `ActiveProcesses > 0` blocks; `ERROR_FILE_NOT_FOUND` or `ActiveProcesses == 0`
     permits takeover.
   - On POSIX, `Inspect(identity)` proving `StateExited` / `StateReused` with
     no confirmed-live owned session/group members permits takeover.
   - Missing, legacy, or partial local bookkeeping (absent
     `delivery_prompt_turn_binding`, `processIdentityKnown: false`, missing SQL
     row, or `OriginalRuntime` empty on a dead/replaced local execution) does
     not block takeover when no active local execution/dispatcher is running.

## Automatic ACP-first convergence

All automatic entry points — startup `restoreSilentRestartCandidate`,
`repairRestartRecoveryPresentation`, `prepareBootDeliveryReadiness`,
`resolveDeliveryProtocol` / `reconcileUnresolvedDeliveryProtocol`, and
`checkSessionRecoveryBlock` (including lazy resume and `message_task`) — share
the same ACP-first disposition for non-archived, non-Office, non-automation
sessions:

1. **Already-loaded idle replacement (`ReconcileLoadedNativeDelivery` and
   `ReconcileAlreadyResumedDelivery`):**
   - Require the replacement execution to be idle, initialized, and holding a
     non-empty `ACPSessionID` (`Status == AgentStatusReady`,
     `!dispatchedPromptPending`, `promptMu.TryLock()`).
   - Inspect any recorded historical owner (`persistedDeliveryRecordControlIdentity`
     or `agent_delivery_recovery.OriginalRuntime`). If a historical owner is
     confirmed alive, return `DeliveryRecoveryRefusalLiveWork` without mutating
     journal or SQL state.
   - Otherwise, run the shared ACP-first settlement path (journal retirement +
     atomic SQL resolution) even when `delivery_prompt_turn_binding` is absent,
     SQL rows are missing or still `dispatching`/`prepared`/`accepted`, or
     `agent_delivery_recovery` metadata is absent/incomplete.
2. **Startup automatic recovery (`silent_restart_recovery_inputs.go` and
   `restart_recovery_presentation.go`):**
   - Do not exclude an interrupted session with a resumable `NativeSessionID`
     and open `agent_delivery` recovery block merely because
     `agent_delivery_recovery` is missing, `incompleteReconstructedRecovery` is
     true (`processIdentityKnown: false`), or `OriginalRuntime` is a legacy
     Windows identity without `WindowsJobName`.
   - Confirm no historical owner is alive before launching native resume.
   - Once native `session/load` succeeds, reuse the same settlement path so
     startup clears the block, sets `agent_delivery_recovery.phase = "restored"`,
     moves `FAILED` sessions to `WAITING_FOR_INPUT`, and publishes one
     `session_restored_after_interruption` chat notice.
   - If native `session/load` fails (`native_state_missing`,
     `native_resume_unsupported`, `workspace_incompatible`), leave the session
     blocked with its native-restore failure so the user can choose
     **Continue from saved history**.

## Explicit Resume settlement and UI surface

### Backend pre-launch and settlement

1. **`checkNativeResumeDeliveryBlock` (`session_native_delivery_recovery.go`):**
   - Keep Office, automation, archive, and capability availability checks.
   - Stop refusing explicit `Resume` solely because SQL has no matching
     `interrupted_unknown` row (`DeliveryRecoveryRefusalEvidenceUnavailable`) or
     because a stale SQL row is still `prepared`, `accepted`, or `dispatching`
     when no historical owner is confirmed alive.
   - Refuse with `DeliveryRecoveryRefusalLiveWork` only when a recorded owner
     is confirmed alive or a current execution is actively dispatching.
2. **Idle-dispatcher journal retirement (`agentctl/journal`,
   `agentctl/server/process`, `lifecycle/native_resume_delivery.go`):**
   - `AcknowledgeNativeResumeDelivery` (and its shared ACP-first settlement
     helper) retires every unretired non-proven-terminal journal submission
     owned by `sessionID` whose harness generation is
     `<= execution.DeliveryHarnessGeneration` once the execution is idle and
     `session/load` has succeeded. The SQL settlement transitions stale
     non-terminal rows for the current `(session, incarnation, generation)`; it
     does not rewrite settled historical rows or rows from newer generations.
   - In `agentctl/server/process/manager.go` (`RetireDeliverySubmission`) and
     `journal.RetireSubmission`, permit same-generation retirement of stale
     non-terminal states (`prepared`, `accepted`, `dispatching`) when the
     process dispatcher lock (`deliverySubmissionMu.TryLock()`) proves no prompt
     is in flight on that runtime. Retirement transitions those states to
     `interrupted_unknown` with `Retired = true` and seals the predecessor
     stream without ever dispatching the payload.
   - Orphan journal submissions without a SQL row (and SQL rows without a
     journal submission) are retired/settled cleanly without failing closed.
   - Passthrough / legacy peers without durable journal storage still settle
     stale SQL delivery rows and `agent_delivery` blocks once native load
     succeeds and no live owner exists.
3. **Atomic SQL settlement (`task/repository/sqlite/native_resume_binding.go`):**
   - Within one SQL transaction (SQLite and PostgreSQL via `r.db.Rebind`),
     verify the session is non-cancelled, matches `(incarnation_id,
     harness_generation, native_session_id)` and active
     `executors_running.agent_execution_id`:
     - Transition stale non-terminal `agent_delivery_submissions`
       (`prepared`, `accepted`, `dispatching`) for that session, incarnation,
       and generation to `interrupted_unknown`, preserving immutable payloads
       and hashes and never fabricating `completed` or `cancelled`.
     - Resolve all open `agent_delivery` `session_recovery_blocks` for that
       session, incarnation, and generation with `authorized_action = "resume"`.
       Leave non-delivery blocks (`consumer_reference != "agent_delivery"`)
       untouched.
     - Upsert `agent_delivery_recovery` session metadata to `phase = "restored"`
       (preserving historical execution/submission/stream identity when present,
       incrementing revision, and clearing pending reconstruction flags) and
       record one deduplicated `session_restored_after_interruption` notice.
     - Advance session revision and transition `FAILED` sessions to
       `WAITING_FOR_INPUT` (clearing `error_message`).
     - Finish any stale `prepared` silent-restore attempts for that incident.
   - Existing strict proof verification stays on the fast path when complete
     evidence is present; the ACP-first settlement path handles incomplete,
     legacy, or mismatched bookkeeping without dropping any of the hard
     invariants above.

### Frontend recovery surface and mobile parity

1. **`canResumeDeliveryBlock` (`apps/web/hooks/domains/session/session-delivery-recovery-view.ts`):**
   - Return `false` only when `recovery?.phase === "reconnecting"` (live
     reconnection in progress), `block?.consumer_reference !== "agent_delivery"`,
     or the session's agent profile no longer exists.
   - Return `true` for open `agent_delivery` blocks (`unknown_prompt_outcome`,
     `unresolved_durable_work`, `recovery_identity_incomplete`, including when
     `recovery.phase === "uncertain"` or `block.delivery_submission_id` is set).
2. **`SessionStoppedBanner` and `persistedDeliveryRecoveryNotice`:**
   - Surface **Resume** as the primary action on non-reconnecting
     `agent_delivery` blocks so users can immediately restore their ACP session
     if automatic recovery has not already cleared the banner.
   - Keep **Retry connection** and **Stop** available when live/reconnecting or
     when secondary state inspection is needed.
   - Only show **Continue from saved history** when explicit `Resume` returns a
     typed `session_restore_required` conflict proving native `session/load`
     failed.
   - Reuse existing localized keys (`task:resume`,
     `task:deliveryRecoveryLegacyResume`, existing recovery status copy) across
     all supported locales without adding em dashes. When a `Resume` action is
     available, its guidance takes precedence over the missing-record cause;
     the cause remains available through the existing recovery diagnostics.
   - **Mobile parity:** Reuse the existing `RecoveryActions` /
     `SessionStoppedBanner` inline composer surface (`apps/web/components/task/recovery-actions.tsx`),
     keeping desktop's horizontal action row and phone's full-width stacked
     buttons (`>= 44px` touch targets), single chat scroll owner, safe-area
     clearance, and keyboard usability.

## Compatibility and verification

- Zero database migrations, zero wire-schema breaking changes, and zero runtime
  feature flags.
- Unit and integration tests cover:
  - Windows `processidentity` logic with injected `inspect` and
    `activeProcesses` functions (runs on Linux CI): legacy `WindowsJobName == ""`
    with `StateExited`/`StateReused` permits takeover; `StateAlive` and named
    job `ActiveProcesses > 0` refuse takeover.
  - Lifecycle & orchestrator automatic recovery and explicit `Resume` with
    missing `delivery_prompt_turn_binding`, missing SQL row, stale
    `dispatching`/`prepared`/`accepted` rows, reconstructed
    `processIdentityKnown: false`, and confirmed-live refusal.
  - Zero prompt resends, preserved `interrupted_unknown` outcome, preserved
    non-delivery blocks, and intact Office/automation/archive exclusions.
  - Frontend unit tests (`session-delivery-recovery-view.test.ts`) and desktop +
    phone Playwright E2E (`durable-record-recovery.spec.ts`,
    `mobile-durable-record-recovery.spec.ts`) exercising real backend recovery.
- Work package: [ACP-first delivery recovery plan](../../../plans/acp-first-delivery-recovery/plan.md).
