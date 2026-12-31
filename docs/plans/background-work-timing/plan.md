---
created: 2026-12-28
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-TIMING-001
system_design:
  - ../../specs/agents/system-design/background-work-timing.md
legacy_specs: []
---

# Implementation Plan: Background work timing

## Overview

Show each background job's start date and time in the overview and detail view,
plus elapsed time or duration in the detail view. Task 01 makes the stored start
belong to the current run and drops finish times that Kandev only inferred.
Task 02 renders the result and closes after Task 01, so wrong times never ship.

## Scope

### In scope

- Run-scoped `started_at` in the task service, SQL upsert and browser store.
- Recorded event times for jobs replayed after a backend restart.
- No recorded finish for an outcome that Kandev learned after the fact, or for
  async Claude subagents settled at prompt end, or for a Copilot exit found by a
  later shell read.
- Start time in Active and History rows on desktop and phone.
- Start time and elapsed time or duration in desktop and phone details.
- Locale catalogs, public help, and optional times in the E2E seed route.

### Out of scope

- Finish timestamps, time-based sorting, and duration in job rows.
- Layout changes to the running summary, which already shows elapsed time.
- New API fields, columns, migrations, or repair of stored start times.
- Lifecycle or timing corrections in the disabled native Codex adapter.
- Publication is deferred to the assigned PR step.

## Technical approach

The browser already receives `started_at` and `finished_at`, so the UI needs no
new contract.

1. **Run-scoped start.** In
   `apps/backend/internal/task/service/background_work.go`, detect replacement
   of a known open run and stop `applyWorkloadObservationPrecedence` from
   restoring the older start. Carry that decision to
   `upsertBackgroundWorkloadTx` with a transient field beside `ClearCommand`.
   In `session-runtime-background-work.ts`, clear omitted times when a known
   `run_id` changes, next to `mergeWorkloadCommand`.
2. **Trusted finish.** A finish is recorded only from a provider timestamp or
   an event sent as the job ends. Four paths break that rule today.
   `applyReplayShellExit` stamps the resume time.
   `applyWorkloadObservationPrecedence` keeps the settlement time when a late
   outcome refines an `ended` job. `claudeSubagentSettlementObservation` stamps
   the prompt end on every async Claude subagent, because Claude reports no
   finish for each one. A Copilot shell-result read that finds an exit code
   stamps the read, which can be long after the exit. Record no finish in these
   cases, so AC TIMING-001.4 omits the duration. Foreground Claude subagents,
   Copilot stop results and Copilot native completion reports keep their
   observed finish. This changes `AC-AGENTS-SUBAGENT-LIFECYCLE-003.7`, which
   requires a completion timestamp for async subagents. Task 01 amends that
   criterion, its system design and the tests that assert it. Once a job has
   such an outcome, a repeated terminal observation must not add a finish.
   Other terminal replays keep the recorded finish, as today. Run rows keep
   their current finish handling. In the browser store, an applied update that
   omits `finished_at` clears the stored value, because updates carry the
   committed row.
3. **Recovered events.** After a backend restart, a remote execution replays its
   recorded events. `recordBackgroundWorkObservation` and
   `buildObservationFromNormalized` then fill a missing start or finish with the
   replay time. Pass the existing `RecoveredActivityAt` through
   `buildAgentStreamEventData` on an optional serialized field of the internal
   stream event, and use it instead of the current time for recovered events. The
   watcher re-encodes every event as JSON, so a `json:"-"` field would be lost.
   The field does not reach the browser or the journal payload. Times supplied by
   the provider do not change.
4. **Timing helper.** Add `apps/web/lib/background-work/timing.ts` with the
   state rules from the design.
5. **Rendering.** Add `workload-timing.tsx` beside the existing viewer
   components. Use it in `WorkloadCard`, `WorkloadStatusActions` and
   `MobileWorkloadDetailHeader`.
6. **Test seed.** Accept optional `started_at` and `finished_at` in
   `recordBackgroundWorkRequest` and `recordBackgroundWorkload`.

### Mobile design contract

- **Entry point:** Views > Background Work, or the composer chip then a job.
- **Exemplar:** the shipped `BackgroundWorkMobileSurface`. Its surfaces,
  navigation, scroll owner and safe-area handling do not change.
- **Hierarchy:** timing is secondary text after status. Stop and Interrupt keep
  their 44px targets.
- **Shared logic:** the timing helper and component. Only placement differs.
- **Phone proof:** `mobile-background-work-viewer.spec.ts`.

## ASCII UI preview

Order and grouping are structural. Spacing, dates and wording are illustrative.

**UI-01: Overview rows.** Open from View all, the desktop **+** menu, or phone
**Views > Background Work**. Desktop and phone share this row.
TIMING-001.1, 001.4, 001.6.

```text
Current
[>_] npm run build                            [Completed]  >
     Shell  No output

Planned
[>_] npm run build                            [Completed]  >
     Shell  Started Dec 28, 2026, 4:17 PM  No output
[>_] Job without a start time                 [Unknown]    >
     Shell  Output unavailable
```

**UI-02: Desktop detail toolbar.** Open a job. TIMING-001.2 to 001.4, 001.6.

```text
Running
[Shell] [Running]  Started Dec 28, 2026, 4:17 PM  Elapsed 2m 14s
[Stop]  [Search output]  [Auto-scroll on] [Clear]

Completed
[Shell] [Completed] [Exit 0]  Started Dec 28, 2026, 4:17 PM  Duration 3m 5s

Ended or unknown
[Shell] [Ended]  Started Dec 28, 2026, 4:17 PM
```

The toolbar is one wrapping row. Line breaks depend on the panel width.

**UI-03: Phone detail header.** Tap a job row. TIMING-001.2, 001.6.

```text
[Back]  npm run build                      [x]   fixed header
[Running]  Shell
Started Dec 28, 2026, 4:17 PM  Elapsed 2m 14s
[Stop]
-----------------------------------------------
Command and output                               scrolls
```

## Tests

`TIMING` abbreviates `AC-AGENTS-BACKGROUND-WORK-TIMING`.

| Criteria | Evidence |
| --- | --- |
| TIMING-001.5 | New `TestBackgroundWorkReplacementRunOwnsStartTime` in `apps/backend/internal/task/service/background_work_timing_test.go` |
| TIMING-001.3, 001.4 | Updated `claude_subagent_settlement_test.go`, `prompt_handoff_test.go` and `claude_subagent_background_accounting_test.go`: async settlement has no finish, foreground completion has one |
| TIMING-001.3, 001.4 | Updated `copilot_background_shell_test.go` and `copilot_native_completion_test.go`: a read exit has no finish, a stop and a native report have one |
| TIMING-001.1 to 001.3 | New `TestBackgroundWorkRecoveredEventsKeepRecordedTimes` in `apps/backend/internal/orchestrator/background_work_projection_test.go`, and an extended durable replay case in `apps/backend/internal/agent/runtime/lifecycle/idle_activity_replay_test.go` |
| TIMING-001.5 | New cases in `apps/web/lib/state/slices/session-runtime/background-work-state.test.ts` |
| TIMING-001.3, 001.4 | New `TestBackgroundWorkLateOutcomeHasNoFinishTime` in the same Go file, and a new case in `background-work-state.test.ts` |
| TIMING-001.2 to 001.4 | New `apps/web/lib/background-work/timing.test.ts`: states, future start, reversed or missing finish, malformed values |
| TIMING-001.2, 001.3 | New cases in `background-work-panel.test.tsx`: a ticking clock and a fixed duration |

## E2E tests

| Project and file | Proof |
| --- | --- |
| `chromium`, `tests/task/background-work-viewer.spec.ts` | Row start, detail duration, reload, and omitted values. TIMING-001.1 to 001.4 |
| `chromium`, `tests/task/background-work-narrow-toolbar.spec.ts` | Portuguese timing wraps at 180 and 200 CSS px and controls stay reachable. TIMING-001.6 |
| `mobile-chrome`, `tests/task/mobile-background-work-viewer.spec.ts` | Same values on a phone, no horizontal overflow, 44px actions. TIMING-001.1 to 001.3, 001.6 |
| `chromium`, `tests/chat/subagent.spec.ts` and `mobile-chrome`, `tests/chat/mobile-subagent.spec.ts` | An async subagent completes once and stays complete after reload, without a finish. TIMING-001.4 |

## Work orders

- [x] [Task 01: Keep the start time with its run](task-01-run-scoped-start.md)
- [x] [Task 02: Show start time and duration](task-02-show-timing.md)

## Decisions

- 2026-12-28. Assumption: "list" means the Background Work overview. The
  composer summary keeps its elapsed time and gains no date.
- 2026-12-28. Assumption: ended jobs show no duration. Their finish can be the
  time Kandev noticed the end, which could overstate the duration by hours.
- 2026-12-28. Implementation waits for maintainer direction on
  [#6380](https://github.com/kdlbs/kandev/issues/6380), which asks about the
  backend correction and the ended-job rule.
- 2026-12-28. A maintainer approved the direction on #6380 without commenting on
  the ended-job rule, so the proposed rule stands.
- 2026-12-29. Review correction: an inferred finish is dropped in the backend.
  The browser cannot tell it from an observed one, and no field or migration is
  added. Rows already stored with a late finish are not repaired.
- 2026-12-29. Review correction: async Claude subagents record no finish. This
  amends an active criterion, so it needs the user's agreement with this plan.
- 2026-12-29. Finish producers checked against the rule: Claude shells, Monitors
  and subagents, Copilot, Cursor, OpenCode and its plugin, Oh My Pi, Codex ACP,
  normalized tool updates, settlement and replay. Only the four
  paths above break it.
- 2026-12-29. Review correction: replayed remote events use their recorded time.
  The time already reaches the lifecycle manager, so the change stays internal.
- 2026-12-29. The native Codex adapter is excluded. Its feature flag,
  `KANDEV_FEATURES_CODEX_APP_SERVER`, is off in every profile. It already marks a
  child completed when the spawn call ends, so its state is wrong before timing is
  added. Fix that lifecycle before the flag is enabled. Its shells keep the finish
  from the two-second terminal poll. Codex ACP, the default, is not affected.
- 2026-12-30. The user agreed that async Claude subagents record no finish time,
  including the amendment of `AC-AGENTS-SUBAGENT-LIFECYCLE-003.7`, and authorized
  implementation. Previously that criterion required a completion timestamp. The
  `async-subagent-finish` scenario checks the new expectation.
- 2026-12-31. Rebased on `main` after #6498, which moved subagents from the
  Background Work overview to the Agents views and rebuilt the running summary.
  The summary keeps its version from `main`, without the shared helper. The Agents
  views read the same finish, so async Claude subagents show no final time there.

## Verification results

2026-12-31, after the rebase. The Go, unit, locale, typecheck and web lint checks
passed. Desktop browser cases: 6 subagent and 16 viewer. Phone browser cases: 6
subagent and 7 viewer. The subagent runs include the navigation specs from `main`.
First failures and evidence are in the work orders.

Left to CI: Go lint, which timed out locally, PostgreSQL at the PR head, and the
pinned Playwright browser.

## Risks

- Treating the first run ID of an already observed job as a replacement would
  move its start forward. Task 01 tests that case.
- Extra toolbar text can push controls out of a narrow dock in longer locales.
  Task 02 measures the existing 180px boundary.
