---
created: 2026-12-22
status: in_progress
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-007
system_design:
  - ../../specs/costs/system-design/interrupted-turn-usage.md
legacy_specs: []
---

# Implementation Plan: Interrupted turn usage

## Overview

Fix [#6027](https://github.com/kdlbs/kandev/issues/6027). First keep the usage
that a failed turn already reported. Then recover lost cost from the restored
provider balance. Finally show remaining gaps. This order fixes the source of
most losses before the ledger needs to infer an owner.

## Root cause

Main at 8a3cf6295 includes [#6031](https://github.com/kdlbs/kandev/pull/6031),
which fixed #6007. Three defects remain:

1. `sendPrompt` in `adapter_prompt.go` builds usage only on its success path. The
   error exits discard the sample that OpenCode sent just before the error.
   Lifecycle also settles a raw `error` without publishing it, so attached
   usage would not reach the ledger.
2. `advanceExistingUsageCounterTx` raises the start to a restored baseline and
   discards the difference from the high water. No row or receipt records it.
   Without a baseline, the resumed turn is charged for both turns.
3. Totals aggregate ledger rows only. A turn without a row leaves no trace.

The reported incident fits defects 2 and 3. With `disk_space_low` the terminal
could not commit to the journal, so its usage was lost with it. The deployed
build is unverified. The exact lost layer in that incident is an inference.

### Reproduction

Temporary Go overlay tests ran on 2026-12-22 and left no repository files.

| Probe                                                                   | Observed                                             |
| ----------------------------------------------------------------------- | ---------------------------------------------------- |
| Update of $0.50, then RPC error (generic and capacity)                  | Error terminal without usage. Sample left unconsumed |
| Update of $0.50, then cancelled response                                | Complete event with usage. Already correct           |
| High water 1000, lost turn to 5000, resume with baseline 5000, end 6000 | Ledger 2000 of 6000. No gap receipt                  |
| The same without a baseline                                             | Resumed turn charged 5000 instead of 1000            |

Units are 1/10000 USD. OpenCode source at tags v1.18.18 and v1.19.6
(`packages/opencode/src/acp/service.ts`) shows usage only after a prompt settles
and after load.

## Scope

### In scope

- Usage on failed ACP prompt terminals.
- Cost recovery or an explicit gap from a restored balance.
- A coverage flag in task and session totals and one note in the Usage disclosure.

### Out of scope

- Checkpoints during a turn. OpenCode sends no data for them.
- Token recovery from the OpenCode database or transcripts. Kandev has no
  contract for that store.
- Codex native accounting, which has its own recovery path.
- Repair of old rows. `usage-reconcile` owns reviewed corrections.
- Journal capacity behavior.
- The data in the "Last recorded turn" section (formerly "This turn"), which
  continues to show the latest turn with usage.

Publication is deferred to the assigned PR step.

## Technical approach

Follow the [system design](../../specs/costs/system-design/interrupted-turn-usage.md).

- **Agentctl:** extract the usage block of `sendPrompt` into a helper. Use it on
  each owned error exit and in `SendErrorEventWithProviderError`.
- **Lifecycle and orchestrator:** publish one `prompt_usage` event before error
  settlement and route it to `publishPromptUsage`.
- **Ledger:** add the restored-balance step to `usage_events_acceptance.go`, in a
  new sibling file to respect file limits.
- **Reads and web:** add `coverage_complete` to totals and render the note.

This is the simplest sufficient approach. It reuses the existing counter,
receipt and turn tables, so it needs no migration, marker or background job.

| Provider                                | Failed terminal                         | Restored balance | Unsupported case  |
| --------------------------------------- | --------------------------------------- | ---------------- | ----------------- |
| OpenCode ACP, verified identity         | Cumulative cost                         | Recovered or gap | Tokens unknown    |
| OpenCode ACP, no verified identity      | `missing_counter_identity` gap          | None             | Gap               |
| Claude ACP and other ACP cost reporters | Pending sample, existing identity rules | Same ledger rule | No sample, no row |
| codex-acp                               | None. Estimates need a success response | None             | Coverage gap      |
| Codex app-server                        | Unchanged native path                   | None             | Unchanged         |

## ASCII UI preview

```text
UI-01: Usage disclosure, session total, coverage incomplete

Desktop popover                    Phone drawer
+------------------------------+   +--------------------------------+
| Usage                    [x] |   | Usage                      [x] |
| Last recorded turn           |   | Last recorded turn             |
|  Total tokens           12   |   |  Total tokens             12   |
|  ...                         |   |  ...                           |
|------------------------------|   |--------------------------------|
| Session total                |   | Session total                  |
|  Total tokens           24   |   |  Total tokens             24   |
|  Recorded cost       $0.60   |   |  Recorded cost         $0.60   |
|  Some usage was not          |   |  Some usage was not recorded.  |
|  recorded. Actual use may    |   |  Actual use may be higher.     |
|  be higher.             NEW  |   |                           NEW  |
|  [Close]                     |   |  [Close]                       |
+------------------------------+   +--------------------------------+
```

The note is required under the session total in both layouts (AC-COSTS-CONVERSATION-USAGE-007.4).
It uses the existing muted note style. Spacing and amounts are illustrative.
The existing single scroll body and 44px touch targets do not change.
Without a gap the disclosure is identical to today.

## Tests

| Criterion    | Evidence                                                                                                                                                                                                                                                    |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 007.1        | `TestPromptFailureCarriesUsage` in `transport/acp/adapter_prompt_failure_usage_test.go`, `TestErrorEventPublishesPromptUsage` in `lifecycle/manager_events_usage_test.go`, `TestFailedPromptUsageAttribution` in `orchestrator/failed_prompt_usage_test.go` |
| 007.2, 007.3 | `TestInterruptedUsageRecovery` in `task/repository/sqlite/usage_interrupted_recovery_test.go`, with a PostgreSQL variant                                                                                                                                    |
| 007.4        | `TestUsageCoverage` in `task/repository/sqlite/usage_coverage_test.go`, `conversation-usage-display.test.tsx`                                                                                                                                               |

## E2E tests

`tests/chat/interrupted-usage.spec.ts` (chromium) and
`tests/chat/mobile-interrupted-usage.spec.ts` (mobile-chrome) cover
AC-COSTS-CONVERSATION-USAGE-007.4. They use the real host and mock agent.

## Work orders

- [ ] [Task 01: Record usage from failed turns](task-01-failed-terminal.md)
- [ ] [Task 02: Recover cost from the restored balance](task-02-restored-balance.md)
- [ ] [Task 03: Show incomplete coverage](task-03-coverage.md)

## Verification results

- The capped ACP focused suite passed, including
  `TestPromptFailureCarriesUsage`, `TestFailedPromptUsagePreservesTypedResponseTokens`,
  `TestOpenCodeCounterRecovery`, `TestUsageTracker`, and `TestConsumeUsageDelta`.
  The recovery fixture preserves its first six costs and verifies two later
  post-load prompt deltas.
- The capped SQLite focused suite passed `TestInterruptedUsageRecovery`,
  `TestInterruptedUsageGapReceiptIsCounterPredecessor`,
  `TestInterruptedUsageUnchangedReceiptIsNotCounterPredecessor`, and
  `TestUsageCoverage`, including the zero-candidate restored start, gap
  predecessors, and ambiguous ownership after a no-op receipt. Earlier task
  usage DTO checks also passed.
- The focused conversation usage component suite passed all 10 tests, including
  the gap-only unavailable state without a numeric zero. `go run
./cmd/sqlguard ./internal` passed after the query changes.
- PR review follow-up: the focused SQLite coverage test passed after covering
  token-bearing cost-gap receipts:
  ```text
  GOMAXPROCS=1 GOGC=20 GOMEMLIMIT=1536MiB go test -p=1 -vet=off -trimpath -tags fts5 -count=1 ./internal/task/repository/sqlite -run '^TestUsageCoverage$'
  ```
  The conversation usage display suite passed all 10 tests after adding
  refresh-on-open coverage for the desktop disclosure and phone menu action.
  Focused Oxlint passes with the web config. The initial PR PostgreSQL coverage
  run failed because its fixture omitted the task workspace; the test now seeds
  that workspace. The recovery concurrency case now uses multiple connections
  and checks for an actual row-lock wait. Fresh CI must rerun both PostgreSQL
  cases. Prettier, Go formatting, `git diff --check`, specification validation
  and specification lint passed after the earlier review edits; rerun changed
  file checks after this fixup.
- The implementation handoff gate remains blocked by the pending lifecycle,
  orchestrator, fresh PostgreSQL and managed E2E checks listed below.
- The focused lifecycle test compile was stopped at about 2.8 GiB RSS with no
  swap, despite a 1.5 GiB Go memory target. The orchestrator package and managed
  desktop/phone E2E were not started. Their tests are present; run them in CI
  or a larger VM before marking this plan done.

## Risks

- Usage of the same OpenCode session outside Kandev during the gap is charged to
  the interrupted turn. The row is labelled partial.
- Existing sessions with old unrecorded turns show the note after upgrade. This
  is accurate but new to users.
- Turns that never reached the provider also count as unrecorded.
- Recovery changes past budget periods, because the row uses the interrupted
  turn's completion time.
- Acceptance runs under the counter lock. The candidate query must use the
  session and start-time index.
