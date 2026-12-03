---
id: "01-owner-liveness-and-auto-acp-recovery"
title: "Owner liveness boundary and automatic ACP-first recovery"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003
acceptance_criteria:
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.1
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.2
system_design:
  - ../../specs/platform/system-design/acp-first-delivery-recovery.md
  - ../../specs/platform/system-design/durable-agent-record-recovery.md
---

# Task 01: Owner liveness boundary and automatic ACP-first recovery

## Summary

Separate **confirmed-live owner** checks from **incomplete or legacy local
bookkeeping** so Kandev automatically recovers resumable ACP sessions on
startup, boot readiness, prompt admission, and lazy resume (`message_task`)
whenever no historical owner is confirmed alive — including legacy pre-v0.106.0
Windows bindings that lack `WindowsJobName`.

## In scope

- **Process liveness (`apps/backend/internal/common/processidentity/`):**
  - Add a clean helper (`OriginalOwnerConfirmedAlive(identity)` or equivalent)
    shared across platforms (with `processidentity_windows.go` and POSIX
    implementations) that answers whether an original recorded owner is
    **confirmed alive**:
    - `StateAlive` => confirmed alive (`true`).
    - On Windows: when `WindowsJobName` is valid and present, query the Job
      Object (`ActiveProcesses > 0` => confirmed alive; `ERROR_FILE_NOT_FOUND`
      or `ActiveProcesses == 0` => not alive). When `WindowsJobName == ""`
      (legacy pre-v0.106.0 identity) and `Inspect` returns `StateExited` or
      `StateReused` => **not alive** (`false`).
    - On POSIX: `StateExited` / `StateReused` with no confirmed-live owned
      session/group members => **not alive** (`false`).
    - Keep `TerminateOwnedSession` strict so active process containment is not
      weakened.
  - Keep pure injectable helper functions so Windows logic runs in `go test` on
    Linux CI as well as `GOOS=windows` compile checks.
- **Lifecycle automatic loaded-native recovery
  (`apps/backend/internal/agent/runtime/lifecycle/`):**
  - Update `already_resumed_recovery.go` (`proveHistoricalDeliveryOwnerDead` /
    `ReconcileAlreadyResumedDelivery`) and `loaded_native_reconciliation.go`
    (`ReconcileLoadedNativeDelivery`):
    - Always refuse with `DeliveryRecoveryRefusalLiveWork` if the current
      execution holds `promptMu`, is not `AgentStatusReady`, has
      `dispatchedPromptPending == true`, owns the historical execution
      (`historical.ExecutionID == execution.ID`), or if any recorded historical
      owner is confirmed alive.
    - When no historical owner is confirmed alive (including legacy Windows
      identities without `WindowsJobName`, absent `delivery_prompt_turn_binding`,
      or incomplete SQL/journal linkage), allow the idle loaded ACP execution
      to proceed to native retirement and proof/settlement instead of returning
      `DeliveryRecoveryRefusalPeerRecordMissing` or
      `DeliveryRecoveryRefusalLiveWork`.
- **Orchestrator automatic recovery triggers
  (`apps/backend/internal/orchestrator/`):**
  - Update `silent_restart_recovery_inputs.go`,
    `restart_recovery_presentation.go`, `already_resumed_restart_recovery.go`,
    and `native_resume_readiness.go`:
    - Do not exclude an interrupted session with a resumable `NativeSessionID`
      and open `agent_delivery` block from startup automatic recovery merely
      because `agent_delivery_recovery` metadata is absent/incomplete
      (`processIdentityKnown: false` / `incompleteReconstructedRecovery`) or
      `OriginalRuntime` lacks `WindowsJobName`, as long as no historical owner
      is confirmed alive.
    - Keep archived, Office, automation-retry, and non-delivery block
      exclusions intact.
- **TDD tests:**
  - Red-green unit tests in `processidentity` (Windows legacy exited/reused vs
    `StateAlive` vs active named job), `lifecycle` (`loaded_native_reconciliation`,
    `already_resumed_recovery` with missing binding, legacy Windows identity,
    and confirmed-live owner), and `orchestrator` (startup silent restore, boot
    readiness, and `resolveDeliveryProtocol` / `message_task` auto-recovery
    with zero resent prompts).

## Out of scope

- Explicit `Resume` pre-launch/journal/SQL relaxation for broken/mismatched
  records (Task 02).
- Frontend UI changes and Playwright E2E (Task 03).

## Acceptance

- A legacy pre-v0.106.0 Windows identity (`WindowsJobName == ""`) with
  `StateExited` or `StateReused` is classified as recoverable (not live);
  `StateAlive` and named Job Object `ActiveProcesses > 0` remain blocked as
  `DeliveryRecoveryRefusalLiveWork`.
- `ReconcileLoadedNativeDelivery`, `ReconcileAlreadyResumedDelivery`, and
  startup `restoreSilentRestartCandidate` automatically recover an idle loaded
  ACP session when `delivery_prompt_turn_binding` or `processIdentityKnown` is
  missing and no owner is confirmed alive, without resending the interrupted
  prompt or clearing unrelated non-delivery blocks.
- Confirmed-live owners, Office tasks, automation-owned retries, and archived
  tasks remain protected.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/common/processidentity/... ./internal/agent/runtime/lifecycle/... ./internal/orchestrator/... -count=1)
(cd apps/backend && GOOS=windows GOARCH=amd64 go test -c -o /dev/null ./internal/common/processidentity)
```
