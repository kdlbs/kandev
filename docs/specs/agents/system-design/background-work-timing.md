---
status: current
system: agents
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-TIMING-001
---

# Background Work Timing System Design

## Purpose and boundaries

This design covers the start time and duration of a workload run. It extends
the [background work design](background-work.md), which owns workload identity,
persistence, transport and the shared viewer. No endpoint, event, column or
migration is added: `started_at` and `finished_at` already reach the browser on
`WorkloadRunObservation`.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-AGENTS-BACKGROUND-WORK-TIMING-001` | [Run-scoped start](#run-scoped-start), [Trusted finish](#trusted-finish), [Recovered events](#recovered-events), [Timing rules](#timing-rules), [Presentation](#presentation) |

## Run-scoped start

`applyWorkloadObservationPrecedence` and the workload upsert both keep the first
stored `started_at`. That is correct within a run and wrong when a new run
replaces an open one.

A replacement requires a known current run ID and a different, previously unseen
incoming run ID. `backgroundWorkRunContext.isNewRun` alone is not enough: it is
also true when the first run ID arrives for a job recorded without one. That
case keeps the stored start.

On replacement of a non-terminal workload, the service takes the incoming start,
including an absent one. It signals the store with a transient model field that
follows the existing `ClearCommand` pattern. The upsert then writes
`excluded.started_at` instead of the `COALESCE` result. Every other write keeps
the current expression. Terminal workloads still cannot be reopened, and stale
runs still return the stored projection. The alias merge continues to select the
earlier start of two records of one execution.

The browser store applies the same rule in `applyWorkloadUpdateToRow`. When an
update changes a known `run_id` and omits `started_at` or `finished_at`, the
previous value is cleared. List snapshots already replace both fields.

## Trusted finish

A finish is recorded only from a provider timestamp or from an event sent as the
job ends. An outcome that Kandev learned later is stored without one, so the
browser needs no extra field to tell the two apart. These paths record no finish:

| Path | Why its time is not the finish |
| --- | --- |
| `applyReplayShellExit` | Session replay reports an exit but not when it happened. |
| A completed, failed or interrupted outcome for an `ended` job | The stored finish is the settlement time, and the late report does not date the exit. |
| `claudeSubagentSettlementObservation` | The launching prompt ended. Claude does not date each async subagent. |
| A Copilot shell-result read that finds an exit code | The shell can have exited long before the read. |

Foreground Claude subagents, Copilot stop results and Copilot native completion
reports keep their observed finish. Once a job is completed, failed or
interrupted, later terminal observations keep its recorded finish, including an
absent one. An `ended` job without such an outcome keeps its settlement time.
Run rows keep their own finish handling. Rows stored earlier are not repaired.

Workload updates carry the committed row, so in the browser store an applied
update that omits `finished_at` clears the stored value.

The native Codex adapter is behind a feature flag that is off in every profile.
It does not follow this rule yet.

## Recovered events

The orchestrator fills a missing start, and the finish of a normalized terminal
update, with the event time. For a live event that is the current time. After a
backend restart, a remote execution replays the events in its delivery journal.
`buildAgentStreamEventData` then forwards the journal time as
`recovered_activity_at` on the internal stream event, and the orchestrator uses
it instead of the current time. The watcher re-encodes each event as JSON, so the
field is serialized. It is not part of the journal payload and does not reach the
browser. Times supplied by the provider are never replaced.

## Timing rules

Pure functions in `lib/background-work/timing.ts` derive the start instant, the
elapsed seconds at a given time, and the final duration in seconds. They parse
with `parseStrictRfc3339Timestamp` and return null for a value that cannot be
established.

| State | Start | Second value |
| --- | --- | --- |
| `running`, `waiting` | Shown | Elapsed, when start is not in the future |
| `completed`, `failed`, `interrupted` | Shown | Duration, when finish is not before start |
| `ended`, `unknown` | Shown | None |

`SettleBackgroundWorkloads` stamps `ended` rows with the settlement time. After a
backend restart that can be hours after the process exited. The projection does
not distinguish those rows from an `ended` row with an observed exit, so neither
shows a duration.

## Presentation

A shared timing component renders the start in a `<time>` element with a
machine-readable `dateTime`. It uses `formatDateTime` for the date and
`formatPromptDuration` with the existing unit keys for the duration. Labels come
from the `task` locale catalogs.

- **Overview row:** the start joins the existing secondary line in
  `WorkloadCard`, which already wraps. Rows do not run a timer.
- **Desktop detail:** timing follows the status badges in
  `WorkloadStatusActions` and wraps with the toolbar.
- **Phone detail:** timing follows the badges in `MobileWorkloadDetailHeader`,
  outside the output scroller.

Only the detail timing component holds the one-second interval, and only for
active states, so output and activity do not re-render each second. It is not a
live region. `RunningWorkSummary` keeps its own clock and elapsed value.

## Failure and recovery

Absent or malformed times remove only the affected text. Status, output and
controls do not depend on timing. After reload, values derive from the stored
row.
