---
created: 2026-12-29
status: in_progress
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-001
  - REQ-PLATFORM-BACKLOG-RESUME-002
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002
system_design:
  - ../../specs/platform/system-design/delivery-backlog-resume.md
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
legacy_specs: []
---

# Implementation Plan: Resume sessions with a delivery backlog

## Overview

Restore the original session when retained output makes the delivery status
request expensive. Platform owns this shared transport behavior across providers.
See the [requirements](../../specs/platform/requirements/delivery-backlog-resume.md)
and [design](../../specs/platform/system-design/delivery-backlog-resume.md).

The incident's stream connected 17.28 seconds after initialization began.
The startup wait expired at ten seconds. An isolated full descriptor read took
9.37 seconds. Both preflight and the three-second acknowledgment worker request
that report. Repeated timeouts and the retained prefix support a feedback loop.
Retained logs show 8,243 timeout deferrals on the affected stream from
18:24 UTC on December 28 through 09:30 UTC on December 29. The first
trigger and the precise breakdown of the live delay remain unknown.

A second attempt hit a different limit. A workspace-only instance created
after the failed launch took 78.34 seconds to stop. The control client timed
out after 30 seconds. The logs do not identify which teardown stage consumed
the remaining time. A separate offline release reportedly took 0.13 seconds
on the affected journal and 0.26 seconds on a copy. Neither measurement
covers concurrent readers or establishes whether payloads were prunable.

A sibling investigation reported that four expired reads on a copy held
close for 10.5 seconds, falling to 2.5 ms with cancellation checks. Its
index shortcut reduced one full read to about 0.12 ms. These are exploratory
observations, not acceptance results. The actual slow stop has no stage trace.
The shared read lock and uncancelled scan explain a reproducible shutdown
delay but cannot establish what occupied all 78 seconds.

## Scope

### In scope

Cover cancellable journal reads, full discovery, quiet retries, stall reporting, startup
and restart timing, cancellation, typed timeout feedback
and automatic retry of slow interactive restores.

### Out of scope

No live data changes, automatic prompt replay, disabled durability checks,
provider-specific workaround, full scheduled-operation index, or new settings.

## Technical approach

1. Make retained scans cancellable and avoid reconstruction for covered
   operations in both full status and open work. Prove coverage across
   reopen, downgrade and eviction. Preserve full status by default. Keep
   a cursor-only option for two callers where unproven coverage must not
   prevent progress. Correct empty successes and validate client ownership.
2. Use that option in `deliveryAckSender`. Retain one atomic release, the
   three-second budget and the durability barrier. Verify quiet convergence
   with the index saturated. Emit one error after five minutes without
   progress on an owning worker. Keep rollback and lost-response checks.
3. Use it in `initialDeliveryReplayCursor`. Split preflight and dial timing
   across all seven [startup entries](../../specs/platform/system-design/delivery-backlog-resume.md#startup),
   bind failures to the initiating generation, and
   reuse the typed timeout cause. This order owns the combined restart proof
   because a successful connection can otherwise hide stalled acknowledgments.

4. Measure workspace teardown and reconcile a late standalone stop on the
   next Resume using the existing [Agents cleanup contract](../../specs/agents/requirements/agent-resume-runtime-recovery.md).
   Never admit a replacement from timeout alone. Task 04 owns this separate
   journey and its terminal refusal control.

5. Coordinate [automatic startup retry](../../specs/platform/system-design/delivery-backlog-resume.md#automatic-startup-retry)
   in the backend before failure publication. Limit the round to three
   attempts including the first within 180 seconds, with waits of five
   and fifteen seconds. Join concurrent opens and fence cancelled attempts.
   Keep the same native ID and send no prompts. Task 05 owns the integrated
   recovery journey and the selected Slim bar inside the composer.

| Runtime | Evidence and transport | Behavior and check |
| --- | --- | --- |
| Codex and other durable ACP sessions | Authenticated agentctl HTTP and WebSocket, matching generation and cursor | Cursor view, real stream and mock native resume in 03 |
| OpenCode scheduled operations | Full descriptor, including retained-only evidence | Preserve uncertainty and completion in 01 |
| Older durable agentctl | Ignores view, returns full descriptor | Validate full response in 01, bound preflight in 03. Upgrade peer for reduced work |
| Non-durable or conflicting peer | Existing capability and owner evidence | Existing positive legacy checks only. Refuse mismatches in 02 and 03 |

### Recovery boundaries

Keep discovery of surviving instances under the executor's configured
two-second reads and two retries by default. Slow full discovery can still
block adoption. Native proof retains full scheduled evidence and its
independent projection wait. The incident involved a newly started process
restoring an existing conversation. Verify that path separately from
fresh restart and adoption. Follow the [consumer table](../../specs/platform/system-design/delivery-backlog-resume.md#consumer-selection)
for each read. A deadline-free startup gets the derived launch cap (15
minutes by default), with shorter parent and stage limits preserved.

### Surviving standalone agents

Include the common case under the existing [executor survival policy](../../specs/executors/requirements/agent-survival-across-restart.md).
Exercise real full discovery on a reopened, covered journal below 64
operation records. Require success on the first default two-second read.
The full merge remains necessary at the cap, with unproven coverage or
on an older helper. A large backlog in these cases can still exhaust
discovery. Preserve refusal and never take over a potentially live agent.
The two cursor consumers can still make progress on an upgraded peer with
a saturated index. Adoption and proof must retain scheduled evidence.

## Tests

Numbered suffixes refer to REQ-PLATFORM-BACKLOG-RESUME-001 unless marked Agents or 002. Work orders
contain exact commands, paths and required observations. The first two orders
are nonvisual. Use local checks for all mandatory scenarios. Broad backend
race, static and browser suites remain normal CI coverage when available.

Names marked outstanding are planned checks that are not written. They are not
evidence; the Results of the owning work order list them.

| Criterion | Test file and method |
| --- | --- |
| .1 | `journal_recovery_scheduled_test.go` TestRecoveryDescriptorCursorCost (outstanding), `durable_delivery_stream_test.go` TestDeliveryAPIStatusCursorView and `client_delivery_test.go` TestDeliveryClientCursorView |
| .2 | `durable_delivery_ack_replacement_test.go` TestDeliveryAckBacklogConverges and TestDeliveryAckBacklogOwnership (outstanding) |
| .3, .4 | `delivery_startup_stream_test.go` TestBacklogStartupDeadline (outstanding) |
| .5 | TestRetainedScanCancellation and TestCloseAfterCancelledScans in `operation_read_test.go` |
| .6 | `operation_coverage_test.go` TestOperationCoverageParity and `durable_adoption_test.go` TestBacklogStandaloneDiscovery |
| .7 | `durable_delivery_ack_test.go` TestDeliveryAckStallSignal |
| .1 through .3 | `delivery_stream_preflight_test.go` TestBacklogResumeAfterRestart (outstanding) |

| Additional criterion coverage | Focused regression |
| --- | --- |
| .1 | TestDeliveryAPIStatusErrors, TestDeliveryClientStatusErrors and TestBacklogManagerReplacement (outstanding) in the API, client and bootstrap replay suites |
| .2 | TestJournalBacklogReleaseRollback and TestJournalBacklogCompaction in `backlog_release_test.go`, TestDeliveryAckBacklogReleaseTimeout (outstanding) in the worker replacement suite |
| .1, .3 | TestBacklogStatusConsumers (outstanding) and TestBacklogNativeProof (outstanding) in adoption and proof status suites |
| .3, .4 | TestBacklogStreamCallers (outstanding) in the startup stream suite for all seven paths |

| Agents cleanup coverage | Focused regression |
| --- | --- |
| 001.1, 002.10 and 002.11 | TestBacklogTeardownStages (outstanding), TestStandaloneResumeStopConfirmation and TestResumeAfterSlowWorkspaceStop in task 04 |

| Automatic startup retry | Focused regression |
| --- | --- |
| 002.1, 002.2 | TestStartupRetryBudget, TestStartupRetryDisposition and TestStartupRetrySucceedsOnSecondAttempt in `startup_recovery_round_test.go` |
| 002.3, 002.5 | TestStartupRetryOwnership and TestStartupRetryRestart in `task_operations_resume_cancellation_test.go` |
| 002.4 | TestStartupRetryAdmission and TestStartupRetryStop in `launch_retry_test.go` |
| 002.1 through .8 | Shared desktop and phone recovery specs and navigation, manual recovery, composer and recovery tests in 05 |

### Scale protocol

Use disposable generated data only. Reproduce the incident shape with
49,400 acknowledged, 57,680 projected and 8,280 retained events totaling
about 551 MiB encoded. Use a valid sequence base and keep submissions constant.
Include tool output and text. Build outside timed sections in bounded batches.
For integrated replay add one valid event beyond projection. Compare a small
control and the same large fixture on the same host, before and after the
change. Report encoded bytes, event visits, allocations, stage durations and
final watermarks. Use an opt-in large case and a small default regression.
Orders 01 through 04 enable the large fixture. Compare cold open, first and repeated
full reads, forced merge and close with zero, one and four abandoned readers.
Require no operation payload reconstruction for covered full reads. Require zero retained
event visits for cursor reads. In 02 include a prunable terminal submission,
measure with concurrent readers, cancel during pruning and time the transaction and compaction separately. Keep the atomic release. A healthy miss requires fresh analysis.
Require quiet convergence through atomic release within three seconds per
healthy attempt after removing faults. Reopen to check the final cursor and
unprojected suffix. In 03 require successful native reload within the
applicable deadlines. A skipped
large case or an empty test selection gives no evidence. Retain failure output
and sanitized evidence outside the package. Remove temporary journals.

## E2E tests

For .3 and .4 extend the shared native resume helper in
`tests/session/durable-stream-recovery.spec.ts` (chromium) and
`tests/session/mobile-durable-stream-recovery.spec.ts` (mobile-chrome).
In 03 check cause persistence, Resume and one explicit follow-up after
readiness using stable action semantics. Leave layout and copy to 05.
Check native identity and dispatch independently in Go.
No real provider account or access to the affected session is required.

For 002 use those same projects and a controlled startup fault. Observe
two views through every UI-01 state, the menu, Cancel, reload and deliberate
reentry. Check draft continuity, focus and disabled sending on both layouts. Count zero dispatches through the entire retry journey.
Keep the separate authorized submission in 03 outside that assertion.

## ASCII UI preview

**UI-01. Design A, Slim bar, desktop and phone**
(AC-PLATFORM-BACKLOG-RESUME-001.4 and AC-PLATFORM-BACKLOG-RESUME-002.2, .5 through .8).

Show one of the following rows at the top of the same composer. The
timeout example assumes a retained native identity. Brackets indicate
controls or icons. The editor below stays mounted in every state.

```text
Resuming
[spinner] Resuming session

Trying again
[spinner] Still resuming, this is taking longer than usual   Try 2 of 3   [Cancel]

Failed
[amber warning] Couldn't resume the session                       [Resume] […]
                Startup took too long. Your conversation is safe.

Details open (below the failed row on request)
Step    Connecting to the agent
Cause   Startup timed out
Tries   3 of 3

Needs you
[key] Sign in to continue                                        [Sign in] […]
      The agent's login has expired.

Phone, cancelled
+--------------------------------------+
| [!] Couldn't resume the session      |
|     You cancelled the resume.        |
|                       [Resume] […]   |
|--------------------------------------|
| My editable draft                    |
|                      [Send disabled] |
+--------------------------------------+

Restored
+--------------------------------------+
| My editable draft                    |
|                               [Send] |
+--------------------------------------+
```

The **…** menu offers eligible actions with their descriptions.

- **Start fresh session** — Same workspace, without the earlier conversation
- **Open workspace read-only** — Look at the files without the agent
- **Technical details** toggles the inline disclosure.

On phones wrap failure and sign-in text above the primary action and menu.
Keep Cancel inline and targets at least 44 px square, around 36 px faces
sized to their labels, without horizontal scrolling. Keep Send disabled until ready. Preserve the editable draft
and focus throughout. Nothing sends automatically. Follow the
[Slim bar design](../../specs/platform/system-design/delivery-backlog-resume.md#slim-bar)
for safe copy, special cases and keyboard behavior.

## Work orders

- [ ] [Task 01: Cancel abandoned reads and avoid redundant journal scans](task-01-cursor-status.md)
- [ ] [Task 02: Drain quiet backlogs through verified acknowledgments](task-02-quiet-ack.md)
- [ ] [Task 03: Restore the original session within the launch budget](task-03-resume.md)
- [ ] [Task 04: Confirm workspace shutdown before retry](task-04-workspace-stop.md)
- [x] [Task 05: Retry slow session startups automatically](task-05-startup-retry.md)

## Verification results

Focused verification is recorded under Results in each work order. The
desktop and phone Slim bar journeys, existing native-resume checks and
affected Go checks passed across focused and full runs. The implementation
gate remains open for the outstanding scenario receipts, including
incident-scale standalone discovery and integrated slow workspace cleanup.

## Risks

A partial descriptor could suppress scheduled recovery, a stale owner could
prune real output, and a late socket could replace a healthy one. The early
checks isolate each failure. Older peers may still scan retained data. If a
timing failure persists with the cursor view, isolate the slow stage and
retain the failed evidence before changing any deadline.
