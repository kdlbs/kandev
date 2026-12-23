---
status: draft
system: agents
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-012
---

# OMP Background Work System Design

The ACP adapter tracks OMP jobs in `omp_jobs.go` and emits
`WorkloadRunObservation` events. Task persistence and the shared viewer consume
them through the [Background Work design](background-work.md). The tracker runs
only for `omp-acp` with the effective Background Work setting on.

The design follows OMP 19.0.0 observations and the OMP 19.8.11 source.
Recordings from 19.8.11 are pending.
[Protocol evidence](../../../plans/omp-background-work/protocol-evidence.md)

## Wire evidence

A `tool_call` starts each call. Its `tool_call_update` frames can carry
`rawOutput.details.async` with a `type`, an opaque `jobId`, and a `state`.

| `async` value | Adapter action |
| --- | --- |
| `type` is `bash` or `eval` | One `shell` workload |
| `type` is `task` | One `subagent` workload for the whole call |
| `state` is `running` | Create the workload, or return it from unknown |
| `state` is `completed`, `failed`, `cancelled` | Settle as completed, failed, interrupted |
| Any other shape | Ordinary tool update |

The outer tool status is not job evidence. OMP reports a call as `completed`
while its job is `running`. It can also send a bare `failed` for an open call
when a prompt is cancelled.

## Job identity

`Adapter.ompCalls` maps each live tool call ID to one record. OMP reports one
state for a call, so a call has at most one job. Its `jobId` can change between
a provisional and a registered value, and names can repeat, so `jobId` never
identifies a workload. One opaque ID serves as `WorkID` and `RunID`. The tool
call ID is `SourceCallID`, and the event carries the launch prompt generation.

- Only a `running` state creates a workload.
- A final state that arrives first is kept on its own call with its receive
  time. The later `running` state then publishes one settled workload. Calls do
  not share or evict this state.
- A second `tool_call` with a known ID marks the record as reused. The record
  then creates and settles nothing. An open workload ages to unknown.
- `session/load` replay returns before the tracker. A call seen only in replay
  has no record.

## Tool card and foreground activity

The card is open while the call is in `activeToolCalls`. An open card receives
every update as before. After it closes, `handleACPUpdate` stops job updates
before continuation tracking, tool conversion, and turn completion. This also
covers updates that carry only `_meta` display output.

A mixed task call can finish its background part before its inline children. The
background result then closes the card first. The call's own return is the only
later update with `details.results`, so the tracker lets that one through.

On a reused call ID, a final state with a job ID from the earlier launch does
not reach the new card.

Background Work events no longer cancel the clarification watchdog. A job can
report while the agent still waits for an answer. This applies to every agent.

## Lifecycle

| Event | Workload state |
| --- | --- |
| Prompt ends or is cancelled | Stays running for 10 seconds, then unknown |
| Later prompt reports the job | Running or settled |
| New session handle from a reset | Unknown |
| Adapter closes | Unknown is reported before the update channel closes |
| Stop, failed process, or idle reclaim | Ended by the shared settlement path |
| Backend restarts, agent process alive | Unchanged; agentctl keeps the tracker |
| Backend restarts, agent process gone | Ended by the shared startup settlement |
| Session deleted | Row deleted with the session |

One timer covers the grace period. The end of each prompt starts it, and running
evidence with no open prompt restarts it. Expiry runs behind queued updates and
does nothing while a prompt is open.

Retirement events carry the replacement session ID, because the context-reset
fence accepts only that session. The fence now accepts unknown shell workloads
as well as monitors and subagents. An unknown job is reported again at
retirement, since the fence can drop its earlier report.

## Content

Bash uses the full input command, with its first line as the title. Eval uses
the cell title, or the language and first code line. Task uses the OMP title,
or the agent name that all children share. Task results stay with the agent
reply because OMP supplies only a status line on the call.

Shell output is a snapshot of the final text. The adapter keeps the last 64 KiB.
It marks truncation for its own limit, `details.meta.truncation`, and
`details.meta.limits.columnTruncated`. Only a bash job uses `details.exitCode`.
Eval exit codes belong to cells, and a task has no single code.

## Limits

- OMP commands detached with `cmd &` (`details.backgroundJobs`), named services
  (`details.service`), and foreground jobs (`details.job`) have no workload.
- A child of a settled task can wake later and report `running` on the same
  call. The settled workload does not change.
- A task whose first report is already final has no workload.
- An update lost to a crash or disconnect is not recovered. The workload
  can stay unknown or show Ended. A reset that times out can drop its unknown
  report. The row then keeps its last state until the process ends.
- An agent that exits with code 0 while idle sends no exit event. Its running
  jobs become unknown after the grace period.
- Workload events are not shortened for delivery. A command near the 2 MiB
  delivery limit would exceed it.

## Implementation package

[Show OMP background jobs](../../../plans/omp-background-work/plan.md)
