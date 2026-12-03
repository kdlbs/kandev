---
created: 2026-12-02
status: in_progress
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003
system_design:
  - ../../specs/platform/system-design/acp-first-delivery-recovery.md
  - ../../specs/platform/system-design/durable-agent-record-recovery.md
legacy_specs: []
---

# Implementation plan: ACP-first delivery recovery

## Overview

Fix [issue #4405](https://github.com/kdlbs/kandev/issues/4405) by making
Kandev's durable delivery recovery **ACP-first**: when the provider's native
ACP session still exists and can be loaded (`session/load`), Kandev should
recover that real conversation automatically whenever no historical owner is
confirmed alive, and always keep explicit **Resume** available as a universal
escape hatch to clear broken or incomplete Kandev delivery records.

Platform owns this fix because it owns process-liveness verification, durable
delivery retirement, and `agent_delivery` recovery-block settlement. Agents
keeps ownership of native ACP `session/load` and its `Continue from saved
history` fallback when `session/load` itself fails.

## Confirmed root cause (#4405)

Diagnostic logs from `#4405#issuecomment-7340512412` (Windows 11 x64,
`v0.101.0`, `claude-acp`) show:

1. `claude-acp` successfully resumed the real ACP session (`ACP session
   restored successfully`, `execution ready`).
2. `runPromptTurn` → `resolveDeliveryProtocol` →
   `reconcileUnresolvedDeliveryProtocol` → `ReconcileLoadedNativeDelivery` →
   `proveHistoricalDeliveryOwnerDead` → `processidentity.OriginalOwnerTerminated`
   failed because `OwnedSessionTerminated` unconditionally returned
   `ErrUnverifiableIdentity` on `v0.101.0` Windows.
3. While `#4644` (`v0.106.0`) added named Windows Job Objects for **new**
   spawns, four stranding gates remain on `main`:
   - **Legacy Windows identities (`WindowsJobName == ""`):**
     `windowsOwnedSessionTerminated` still returns `ErrUnverifiableIdentity`
     even when `processidentity.Inspect` proves `StateExited` / `StateReused`.
   - **Automatic recovery gates (`ReconcileLoadedNativeDelivery`,
     `ReconcileAlreadyResumedDelivery`, `silent_restart_recovery_inputs.go`,
     `restart_recovery_presentation.go`):** fail closed whenever
     `delivery_prompt_turn_binding`, SQL submission rows, or
     `agent_delivery_recovery` metadata are missing, incomplete
     (`processIdentityKnown: false`), or stale (`dispatching`/`prepared`).
   - **Explicit `Resume` backend gates (`checkNativeResumeDeliveryBlock`,
     `AcknowledgeNativeResumeDelivery`, `RetireDeliverySubmission`,
     `ResolveSessionRecoveryBlockWithNativeEvidence`):** refuse explicit
     `Resume` whenever SQL/journal/binding bookkeeping is incomplete or
     mismatched, even after `session/load` succeeds on an idle replacement.
   - **Frontend UI gate (`canResumeDeliveryBlock`):** hides **Resume** whenever
     `recovery.phase === "uncertain"` or a bound `unresolved_durable_work`
     block exists.

## Architecture and hard invariants

Per [ADR-2026-12-02-acp-first-delivery-recovery](../../decisions/2026-12-02-acp-first-delivery-recovery.md)
and [ACP-first delivery recovery design](../../specs/platform/system-design/acp-first-delivery-recovery.md):

- **Never resend an interrupted prompt / never invent completion or
  cancellation:** all unsettled submissions retired during recovery become
  `interrupted_unknown` + retired (non-replayable), preserving immutable
  payload hashes and leaving queued prompts un-dispatched.
- **Never take over a confirmed-live owner:** `processidentity.StateAlive`,
  Windows named Job Object `ActiveProcesses > 0`, active in-process
  `execution.ID` / `dispatchedPromptPending` / busy `deliverySubmissionMu`, and
  confirmed-live remote owners still refuse takeover with
  `DeliveryRecoveryRefusalLiveWork` and preserve attachment / Stop.
- **Preserve independent boundaries:** never clear non-delivery recovery blocks
  (branch, workspace, profile) and never bypass Office, automation retry, or
  archive restrictions.
- **Reserve `Continue from saved history` for ACP load failure:** only when
  native `session/load` fails (`native_state_missing`,
  `native_resume_unsupported`, `workspace_incompatible`).

## UI presentation preview (desktop and phone)

When automatic recovery succeeds (the default path when no old process is
confirmed live), the interruption banner disappears automatically and both
desktop and phone show the ordinary composer with one informational chat
message. When a non-reconnecting `agent_delivery` block remains visible (for
example after a transient error or before user action), **Resume** is offered
directly alongside existing recovery controls:

```text
Desktop (>= 768px) — Inline recovery card above composer (single scroll owner):
+------------------------------------------------------------------------+
| [!] Previous prompt outcome is unknown after interruption              |
|     Resume your existing agent conversation without resending it.      |
|                                                                        |
|  [ Resume ]   [ Retry connection ]   [ Stop ]                          |
+------------------------------------------------------------------------+

Phone (390px) — Full-width stacked actions (>= 44px targets, safe-area):
+------------------------------------+
| [!] Previous prompt outcome is     |
|     unknown after interruption     |
|     Resume your existing agent     |
|     conversation without resending.|
|                                    |
| [            Resume              ] |  (>= 44px height)
| [       Retry connection         ] |  (>= 44px height)
| [             Stop               ] |  (>= 44px height)
+------------------------------------+

After automatic recovery or explicit Resume succeeds (desktop & phone):
+------------------------------------------------------------------------+
| (i) Session restored after interruption. The previous prompt's         |
|     outcome could not be confirmed and was not resent.                 |
|------------------------------------------------------------------------|
| [ Type a message...                                           ] [Send] |
+------------------------------------------------------------------------+
```

## Work orders

| Order | Wave | Depends on | Scope |
| --- | --- | --- | --- |
| [task-01-owner-liveness-and-auto-acp-recovery.md](task-01-owner-liveness-and-auto-acp-recovery.md) | 1 | none | Owner-liveness boundary (including legacy Windows `StateExited`/`StateReused`) and automatic ACP-first recovery across startup, boot readiness, prompt admission, and lazy resume |
| [task-02-explicit-resume-acp-settlement.md](task-02-explicit-resume-acp-settlement.md) | 2 | `01-owner-liveness-and-auto-acp-recovery` | Explicit `Resume` universal escape hatch and unified journal + atomic SQL ACP-first settlement across `agentctl`, `lifecycle`, `sqlite`, and `orchestrator` |
| [task-03-frontend-resume-availability-and-e2e.md](task-03-frontend-resume-availability-and-e2e.md) | 3 | `02-explicit-resume-acp-settlement` | Frontend `canResumeDeliveryBlock` update, unit tests, and desktop + phone real-backend Playwright E2E coverage |

## Verification plan

- **Backend (Tasks 01 and 02):**
  - `cd apps/backend && go test -trimpath -tags fts5 ./internal/common/processidentity/... ./internal/agentctl/journal/... ./internal/agentctl/server/process/... ./internal/agent/runtime/lifecycle/... ./internal/task/repository/sqlite/... ./internal/orchestrator/...`
  - `GOOS=windows GOARCH=amd64 go test -c ./internal/common/processidentity` (compile-check Windows build tags from Linux)
- **Frontend unit tests (Task 03):**
  - `(cd apps/web && pnpm test -- hooks/domains/session/session-delivery-recovery-view.test.ts components/task/chat/session-stopped-banner-legacy.test.tsx components/task/chat/session-stopped-banner-continuation.test.tsx)`
- **Desktop and phone E2E (Task 03):**
  - `(cd apps/web && pnpm e2e:run --project chromium tests/session/durable-record-recovery.spec.ts)`
  - `(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-durable-record-recovery.spec.ts)`
- **Doc & spec validation:**
  - `python3 scripts/list-docs.py validate`
  - `python3 scripts/lint-spec-files.py --all`

## Verification results

- Backend lifecycle, orchestrator, SQLite, processidentity, and journal suites pass.
- Frontend unit tests, typecheck, oxlint, and Go lint pass.
- Desktop and phone Playwright suites remain the open closure gate for Task 03.
- Doc and spec validation commands pass.

## Risks and exclusions

- **Exclusions:** No database schema migrations, no runtime feature flags, no
  automatic resending of interrupted prompts, no changes to Office/automation
  retry ownership, and no live-instance manual database edits.
- **Risks & mitigations:**
  - *Existing fail-closed tests:* Several unit/E2E tests intentionally asserted
    the old rule (e.g., hiding `Resume` when `processIdentityKnown: false` or
    refusing missing SQL rows). Each work order updates those tests explicitly
    while retaining strict assertions for confirmed-live owners, zero prompt
    resends, and non-delivery block preservation.
  - *Cross-platform Windows verification:* Extract/share pure liveness helper
    logic testable on Linux CI with mocked `inspect`/`activeProcesses`, plus
    `GOOS=windows` compile verification.
