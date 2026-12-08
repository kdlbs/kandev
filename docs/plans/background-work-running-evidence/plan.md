---
created: 2026-12-07
status: done
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-007
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-BACKGROUND-WORK-009
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/background-work-opencode.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
legacy_specs: []
---

# Fix plan for stale background job counts

## Overview

Require current, owned job evidence for the running count. First correct the
shared projection for new and replayed launches. Then repair existing rows
with matching launch evidence.

The Agents system owns the meaning of workload observations. The active
criteria already cover identity, uncertain liveness, and the running count.
The [proposed decision](../../decisions/2026-12-07-background-work-running-evidence.md)
records where Kandev enforces them. The
[background-work requirements](../../specs/agents/requirements/background-work.md)
remain the source of the behavior.

## Incident and reproduction

OpenCode 2.4.2 and Kandev `17cba5371f82` reproduced this on 2026-12-07. Three
automatic turns launched detached PR pollers. Two pollers reached their
45-minute deadlines at 13:48:02 and 14:20:11 UTC. The third still logged polls
at 14:41 UTC. Kandev stored all three as Running. OpenCode recorded the first
two exits in its native state. The retained ACP notifications for both shell
IDs ended at launch.

Each captured launch pairs `rawInput.background=true` with a completed
tool update. Its result has a shell ID and a nested `status=running`.
The normalizer correctly marks that evidence `Unverified`.
`buildObservationFromNormalized` currently writes `running` anyway.
That state becomes the chip count. The three delivery-journal completions
carry `async_turn_idle`. The user-prompt response path calls
`settleUnverifiedOpenCodeBackgroundWork`. The automatic completion path
emits the root completion and leaves the workload records open. The skipped
cleanup also leaves the launch in `activeToolCalls`. That entry can affect a
later prompt's handoff or capacity evidence. Separately, the orchestrator
registers these launches in `ta.background` despite excluding them from
parked attestation. That registration can feed the background activity and
idle suspension guards after the launch tool completes.

The smallest reproduction is an unverified, completed launch update with no
active user prompt. Project it through the ordinary tool-update path before
any turn completion. It creates a Running row on the incident code. The
regression expects one Unknown history record linked to the original launch.
The desktop and phone replay add the automatic completion and a reload to
cover the user-visible sequence.

### Why earlier fixes left this gap

| Earlier work | What it established | Gap exposed here |
| --- | --- | --- |
| OpenCode launch inspection, #4873 | Retains a shell ID and moves unverified launches to Unknown when a user prompt ends | Agent-initiated turns bypass that completion path |
| OpenCode outcome plugin, #4948 | Commits correlated exits when the configured plugin delivers them | An unavailable callback leaves no running proof |
| Process-end reconciliation, #4495 | Settles rows after confirmed termination of their owning agent process | Individual pollers can exit while the agent process stays live |
| Running summary and History, #5039 | Counts persisted `running` rows and renders Unknown in History | Its input already has the wrong state |
| ACP v2 projection, #5524 | Uses the provider's root background list where the transport supplies it | This OpenCode session produced ACP launch updates without that list |

These are separate evidence and delivery paths. Keep them behind one
projection rule so the absence of a particular completion path cannot turn
an unverified launch into active work.

## Scope

- Correct the shared normalized-tool projection for explicitly unverified
  detached launches, including automatic turns and replay.
- Retire completed automatic launch bookkeeping in the adapter and require
  verified evidence for orchestrator background registration.
- Repair matched legacy workload and run rows at projection startup. Preserve
  the launch, output, and outcome history.
- Exercise the running count and History in the existing desktop and phone
  surfaces through the normal projection.

Upstream OpenCode lifecycle and live snapshot support belong to the
[producer proof work order](../opencode-background-continuity/task-02-opencode-producer.md).
The local repair can ship independently. It covers job projection, launch
tracking, and the existing viewer. Prompt admission, workflow completion,
terminal controls, and feature flag lifecycle belong to their existing owners.

## Technical approach

### Project evidence when it arrives

Use the adapter's existing `BackgroundWorkPayload.Unverified` marker in
`buildObservationFromNormalized`. Set `State: unknown` and the in-process
`WorkloadRunObservation.LaunchOnly` field for an unverified detached launch.
Replay derives that field from the persisted marker. Resolve an empty title
from the normalized shell description or command. Keep the provider work ID,
run ID, source call, and origin.

Task service applies the
[workload observation precedence](../../specs/agents/system-design/background-work-opencode.md#workload-observation-precedence).
A launch can fill missing history and preserves stronger live and terminal
state. An explicit `BackgroundWorkUpdated` Unknown can withdraw current
liveness. The writer returns the committed result and a change flag. Equal
state and data preserve the workload revision and produce no publication.
Persist the workload and run together. Publish changed committed results to
the existing API and WebSocket consumers.

### Retire launch activity at its owner boundary

Keep the existing prompted and cancel cleanup in
`settleUnverifiedOpenCodeBackgroundWork`. Extend it to the completed
generation-zero launches in the current automatic finalizer. Use exact call,
workload, session, and native generation identity. The accepted synthetic
completion and prompt takeover retire only those calls. Preserve plugin
claims, verified sibling calls, and current-prompt retry evidence. A redundant
Unknown notice preserves state and revision on the updated backend.

Gate `ta.background` registration on adapter verification in the tool-call
and tool-update paths. Keep the unverified launch's transcript ownership.
After the automatic turn completes, that launch contributes no background
hold, parked state, or known-work guard for idle suspension. A verified
sibling can still contribute its own guard.

### Repair rows already saved

Reuse open-work discovery after executor and end-of-process reconciliation.
Read shell candidates for retained runtimes with a running workload or run.
Resolve their retained launch by source message or indexed source call. Require
typed `Unverified` provenance and the same session, call, workload, and run.
Repair the matched open pair in one transaction on either store. Compare
the current revision and identity under the existing transaction fence.
If a stronger concurrent observation wins, preserve its state.

Advance the committed workload revision when a pair changes. Keep terminal
outcomes, timestamps, output, and origins. Use the source command only to fill
an empty title. Startup replays can rerun the repair. Non-retained runtimes
use existing end-of-process reconciliation. An absent marker or ambiguous
launch link leaves the row to normal provider reconciliation.

### Provider compatibility

| Source | Accepted evidence and behavior | Verification |
| --- | --- | --- |
| OpenCode ACP with legacy launch updates | A confirmed launch with `Unverified` enters History as Unknown. The exact outcome can arrive later. | Captured launch shape with a deterministic automatic turn and no exit update |
| OpenCode v2 with supported outcome plugin | An authenticated claim and same-shell terminal callback settle the original run. The plugin supplies exit evidence only. | Real receiver and journal tests for a callback during a successor prompt and duplicate delivery |
| ACP v2 and native Codex | The current owner's supported snapshot or lifecycle event establishes live activity. Incomplete evidence follows the adapter's existing recovery policy. | Existing wire and workload-projection regressions |
| Qualified Claude lifecycle | Existing shell, Monitor, and child identity and settlement rules continue to govern evidence. | Existing bridge compatibility and positive running cases |
| Future OpenCode continuous producer | A recorded, scoped lifecycle feed or complete snapshot can provide verified live activity and keep exactly one verified job counted. | Existing external producer proof work order before enablement |

For the incident shape, Kandev can report the exact live count when the
runtime supplies per-shell evidence. With launch evidence alone, all three
remain inspectable as Unknown. A trusted exit then moves its matching row to
the reported outcome. Process and native SQLite checks were diagnostic
evidence for the incident. Runtime observation belongs to the provider.

Qualify future running sources at the provider boundary. Record a live
observation, a matching exit, and a disconnect with an incomplete snapshot.
Verify that reconnect requires evidence from the current owner. The same
projection then serves each qualified source. The OpenCode producer work order
owns that proof for an exact live count on supported OpenCode runtimes.

## ASCII UI preview

### UI-01 Desktop composer and History

```text
Observed          [3 Background Jobs]   [Chat composer]
After repair                             [Chat composer]
Add panel > Background Work > History
  PR poller A   Unknown   Open
  PR poller B   Unknown   Open
  PR poller C   Unknown   Open
```

### UI-02 Phone composer and History

```text
Chat composer
Panels > Background Work
  [Active (0)] [History (3)]
  PR poller A   Unknown
  PR poller B   Unknown
  PR poller C   Unknown
Tap a row > Full-height detail > Back to History
```

These views cover launch-only evidence. When one sibling has verified live
evidence, the existing chip shows `1 Background Job` and its summary shows that
sibling alone. The fixed composer and the History list keep their current
scroll owners. On phones, the existing Panels entry opens the focused
inspection surface. The phone smoke test verifies Back, tap, and draft
retention. The labels above illustrate data states using the existing locale
strings. Applies to AC-AGENTS-BACKGROUND-WORK-005.1 and criteria 005.6,
005.8, and 005.9.

## Tests

| Criteria | Regression and location |
| --- | --- |
| 007.1, 007.2, 007.4, 008.2 | `TestUnverifiedDetachedLaunchIsInspectionOnly` in `internal/orchestrator/background_work_compatibility_test.go`. Verify the first committed observation, no background hold or parked activity, and return to input after automatic completion. |
| 002.1, 008.2, 008.3 | `TestOpenCodeAsyncTurnRetiresUnverifiedLaunches` in `internal/agentctl/server/adapter/transport/acp/opencode_background_test.go`. Cover scoped retirement, a successor prompt, and surviving plugin claims. |
| 002.2, 002.5, 007.3, 007.6, 007.7, 009.1 | `TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence` in new `internal/task/service/background_work_evidence_test.go`. Exercise launch replay and explicit evidence loss. Verify late outcomes, stable revisions on duplicate cleanup, and a verified live sibling. Extend the existing publication and plugin outcome tests. |
| 002.3, 007.4, 007.5 | `TestStartupReconcilesUnverifiedBackgroundLaunches` in `internal/orchestrator/background_work_settlement_paths_test.go`. Cover a retained runtime, a missing marker, a verified live sibling, and the existing process-end path. |
| 002.2, 002.3, 007.8 | `TestRepairUnverifiedBackgroundLaunches` in new `internal/task/repository/sqlite/background_work_evidence_test.go` and `TestPostgresRepairUnverifiedBackgroundLaunches` in `internal/task/repository/sqlite/background_work_settlement_postgres_test.go`. Check exact match, concurrent outcome, rollback, and a second repair. |

## E2E tests

Extend the existing OpenCode specs on Chromium and Mobile Chrome. Drive the
replay through the mock OpenCode ACP profile and the production workload path.
Assert that the three identities reach History without a running count.
Reload and verify the same result. Use the existing test-only
`recordBackgroundWorkload` helper to add a verified running sibling for the
mixed-state count. That case checks the shared viewer. Provider capability
proof comes from the provider's recorded lifecycle.

| Flow | Spec and project | Criteria |
| --- | --- | --- |
| Automatic launches, no running claim, independent History, reload | `tests/task/opencode-background-work.spec.ts`, `chromium` | 005.1, 005.6, 005.9, 007.4 |
| Same three launches, Panels entry, detail, and draft retention | `tests/task/mobile-opencode-background-work.spec.ts`, `mobile-chrome` | 005.2, 005.3, 005.8, 009.4 |

## Work orders

- [x] [Require evidence for running state](task-01-require-running-evidence.md)
- [x] [Reconcile retained unverified launches](task-02-reconcile-retained-launches.md)

Run them in order. Task 01 prevents replay or new launches from restoring the
bad state once Task 02 repairs historical rows.

## Verification results

The live incident confirmed the mismatch between the running rows and the
matching processes. A temporary Go overlay ran
`TestUnverifiedDetachedLaunchIsInspectionOnly` against the orchestrator
and failed as expected. The first projection returned `running` for explicitly
unverified evidence. The implementation now projects launch-only evidence as
Unknown, retires completed automatic launches at their turn boundary, gates
orchestrator background registration on verification, and repairs retained
legacy rows on startup.

- `python3 scripts/list-docs.py validate` passed for 486 decisions and 2242
  specifications.
- `python3 scripts/lint-spec-files.test.py` passed 36 tests.
- `python3 scripts/lint-spec-files.py --all` passed.
- The local PR documentation coverage evaluator accepted both work orders
  against the planned implementation paths. Link and whitespace checks passed.
- After implementation, the focused Go suites, full affected-package tests,
  desktop and phone browser specs, backend build, Go lint on changed packages,
  public-doc validation, and specification lint passed. See both work orders
  for exact commands and results.
- Review remediation tightened automatic launch retirement to exact captured
  ownership, made run precedence run-specific, moved the merge/write decision
  behind an optimistic revision fence with retry, preserved accepted launch
  metadata and capabilities, suppressed publication after failed persistence,
  paginated startup repair with a keyset cursor, and deferred retained remote
  repair until the exact owner reattaches, keeping the pending entry across a
  transient write failure so a later lifecycle event retries it. The affected
  Go suites, backend build, changed-package lint, and both desktop and phone
  browser specs passed again after these changes.

## Documentation

Update the OpenCode entry in [Inspect agent background work](../../public/agents-and-profiles.md#inspect-agent-background-work)
with Task 01. Explain the immediate Unknown state for launch-only evidence and
the terminal outcome the optional plugin can supply.

## Risks

- Restored records can lack retained launch evidence. Use the exact binding
  when it survives. All three incident rows carry the marker. Older or pruned
  rows without it can keep their previous Running status until normal provider
  or process-end reconciliation. This trade-off preserves verified live rows
  when their stored shape is ambiguous. Record bounded skip diagnostics.
- Unverified launches lose the known-work guard after their foreground tool
  finishes. A verified live sibling still protects the session. Idle suspension
  follows the existing workspace policy for work whose activity is unknown.
- A terminal callback can race the legacy repair. Recheck state and revision
  in the transaction and publish the committed result.
- OpenCode's exit callback does not establish current liveness. Carry the
  provider's limits into the History state and the capability matrix.
