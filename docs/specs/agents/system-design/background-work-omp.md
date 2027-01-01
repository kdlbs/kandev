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
Frames recorded from 19.8.11, with a scripted model and with one real model,
agree with it.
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

`Adapter.ompCalls` maps the ID of each live call that can start a job to one
record. OMP names the tool on every launch, and only `bash`, `eval`, and `task`
start jobs. A launch with another name leaves no record. A launch without a name
is recorded, so that its job is not missed. Records stay until the native session
changes. Without its record, a late update could reopen a finished card, and a
reused ID would go unnoticed.

OMP reports one state for a call, so a call has at most one job. Its `jobId` can
change between a provisional and a registered value, and names can repeat, so
`jobId` never identifies a workload. One opaque ID serves as `WorkID` and
`RunID`. The tool call ID is `SourceCallID`, and the event carries the launch
prompt generation.

- Only a `running` state creates a workload.
- A final state that arrives first is kept on its own call with its receive
  time. The later `running` state then publishes one settled workload. Calls do
  not share or evict this state.
- OMP keeps call IDs unique within one prompt, but a provider can repeat an ID in
  a later prompt. A second `tool_call` with a recorded ID marks the record as
  reused, whatever its tool. The record then creates and settles nothing. An
  open workload ages to unknown.
- Launches and updates from a session that is not the bound one are dropped. The
  current session can use the same call ID.
- `session/load` replay returns before the tracker. A call seen only in replay
  has no record.

## Tool card and foreground activity

The card is open while the call is in `activeToolCalls`. An open card receives
every update as before. After it closes, `handleACPUpdate` stops job updates
before continuation tracking, tool conversion, and turn completion. This also
covers updates that carry only `_meta` display output.

The status of a job update always repeats its `async.state`. A `completed` or
`failed` update that contradicts its state, has `isError`, or has no `async`
value is the call's own result.

A mixed task call can finish its background part before its inline children. The
background result then closes the card first. The tracker still forwards these
updates as tool events, once each:

- A `completed` job update with `details.results`. It can be the call's return,
  because a job that has ended leaves both with the same state.
- The call's own return, if it has results or failed. It follows even after such
  a job update, which can carry only a status line instead of the result text.
  OMP builds the return in the step that adds the results. A report with results
  whose `details.totalDurationMs` is lower than that of the one already sent is
  therefore the return, delivered late.

The conversion needs the card's content to store an error, and closing the card
discards it. The tracker keeps that content until the call returns and restores it
for a failure. On a subagent card, the error text becomes `ResultText`. A generic
card stores the raw output. If that is over the card's size limit, a marker
replaces `details.results`, because the text usually contains those results and
the limit would otherwise remove the error. A successful inline result stays in
the event's `ToolCallContents`, which a subagent card does not show.

A cancel and the end of a prompt treat OMP cards as those of any other agent. The
tracker takes no part in it, so its jobs do not depend on when a card closes.
[Limits](#limits) lists what a card can then show. When a new session is bound,
the open cards of the old session's calls are forgotten with their records.

On a reused call ID, a job report can belong to the earlier launch. Job names do
not help, because they repeat and change. The new card therefore takes only the
call's own result, or `completed` results of inline children, and only from the
tool that was launched last. It shows no job progress.

Background Work events no longer cancel the clarification watchdog. A job can
report while the agent still waits for an answer. This applies to every agent.

## Delivery

The OMP adapter reports each final state once, so no later gate may drop it. Two
shared gates treat Background Work events separately, for every agent:

- While a prompt is being cancelled, the orchestrator admits a stream event only
  from the same execution and prompt generation. A Background Work event needs
  only the same execution, because its generation is that of its launch prompt.
  The generation still determines the origin turn.
- The context-reset fence drops events from the replaced session. It keeps final
  states sent as standalone `background_work_updated` events, for every agent and
  kind of work. It delivers them when the new session is bound, again after the
  session settings are restored, and when the reset completes. A reset that fails
  drops what is still waiting, as described under [Limits](#limits). The fence does
  not keep final states sent as `tool_update`, such as those of Claude subagents
  and shells.

Some providers can repeat a final state. ACP v2 does so when output arrives after
the exit. The fence therefore keeps only the newest final state for each session,
work ID, and run ID, in the position of the first one. The number of jobs limits
these events. There is no fixed cap, because a cap could drop a result.

Events from a previous execution or resume attempt are still rejected.

A background event also carries the delivery submission of its launch prompt, which
shows where the report came from. `prepareAgentEventWithReceipt` takes the submission
that is recovered after a connection loss from live events. It must not take it from a
background event. Otherwise a report during a later prompt would make the backend
recover the earlier prompt, find it settled, and not attach to the running one. The
same rule applies to connections without durable delivery and to every agent.

## Lifecycle

| Event | Workload state |
| --- | --- |
| Prompt ends or is cancelled | Stays running for 10 seconds, then unknown |
| Later prompt reports the job | Running or settled |
| Job ends while no prompt is open | Stays unknown, because OMP sends no report for it, also not in a later prompt |
| New session handle from a reset | Unknown, reported when the new session is bound. Until then, the old session can still settle its jobs |
| Adapter closes | Unknown is reported if the update channel has room. Otherwise the shared settlement path ends the job with its process |
| Stop, failed process, or idle reclaim | Ended by the shared settlement path, with one exception under [Limits](#limits) |
| Backend restarts, agent process alive | Unchanged; agentctl keeps the tracker |
| Backend restarts, agent process gone | Ended by the shared startup settlement |
| Session deleted | Row deleted with the session |

One timer covers the grace period. It starts in the same locked step in which a
prompt gives up its turn, because it ended or because its session was replaced. A
prompt that no longer owns the turn does not start it again. Running evidence
without an open prompt restarts it. Expiry runs behind queued updates. Under the
same lock, it does nothing if a prompt is open or a newer period has started.

Applying a task's MCP packages restarts the provider process, and OMP jobs can run
inside it without a child process. The adapter therefore reports unresolved
background work while such work may run, which defers the restart under
[task MCP application](../requirements/task-mcp-application.md). Updates that are
received but not yet processed defer it as well. Each call keeps this state apart
from its workload, because work can run without one:

- `async.state` covers all jobs of a launch, including later runs of a settled
  task. The newest report decides. OMP can deliver the call's return after newer
  reports, with an older state. Its `running` does not count after a final state.
  Neither does other `running` progress, unless a task can have woken: its
  `details.totalDurationMs`, the time since the launch, is missing or not lower
  than that of the final state. A final state does not count if its time is lower
  than that of a `running` report.
- On a reused call ID, reports count as well. If work of an earlier launch was
  running, or its task can wake again, a final state does not show whose work
  ended. Work reported as running then counts until the session handle changes or
  the process ends.

Start and finish times are taken when the adapter receives an update, before it
waits in the queue.

Retirement events carry the replacement session ID, because the context-reset
fence accepts only that session. The fence now accepts unknown shell workloads
as well as monitors and subagents. An unknown job is reported again at
retirement, since the fence can drop its earlier report.

## Content

Bash uses the full input command, with its first line as the title. Eval uses
the cell title, or the language and first code line. Task uses the OMP title,
or the agent name that all children share. A task workload has no result text,
because OMP supplies only a status line on the call. The agent may summarize the
results in its reply.

Shell output is a snapshot of the final text. The adapter keeps the last 64 KiB.
It marks truncation for its own limit, `details.meta.truncation`,
`details.meta.limits.columnTruncated`, `details.outputIncomplete`, and a
`details.meta.minimized` or an applied `details.spotlight` cut that made the text
shorter. Only a bash job uses `details.exitCode`.
Eval exit codes belong to cells, and a task has no single code.

## Limits

- OMP commands detached with `cmd &` (`details.backgroundJobs`), named services
  (`details.service`), and foreground jobs (`details.job`) have no workload.
- A child of a settled task can wake later and report `running` on the same
  call. The settled workload does not change.
- A task whose first report is already final has no workload.
- When a task reuses the call ID of an earlier mixed task, a late final report of
  the earlier job can carry its inline results and finish the new card early.
- The message store finds a tool card by session and call ID and takes the oldest
  one. When a provider repeats a call ID in a later prompt, updates reach the
  earlier stored card and the new one stays open. This affects every tool and
  agent, with or without the tracker.
- A subagent card does not show a successful inline result, in either finishing
  order. The card shows only `ResultText`, and the conversion does not copy the
  result there. OMP can also title a task call with its intent. The conversion
  then makes a generic card, whose raw output can include the result. Both also
  happen without the tracker.
- A generic card stores at most 64 KiB of output and shows the first 4 KiB of
  anything larger. The error text of a failed task can then be missing. JSON
  escaping counts toward the limit. Output with more than 256 values, or nested
  deeper than 16 levels, is shortened in the same way, whatever its size. A task
  with many children can reach that number through its progress records alone.
- When the output of a failed task is over one of these limits, the card does not
  show an inline result that OMP listed only in `details.results`.
- An update lost to a crash or disconnect is not recovered. The workload
  can stay unknown or show Ended.
- While a reset runs, a report that a job is running is dropped, for every agent.
  A job that starts then appears with its next kept state.
- When a reset completes, the fence opens before it delivers the last final states
  it kept, so that no live report is dropped in between. If a provider repeats a
  final state at that moment, the older kept one can be stored last, and the end of
  the output is lost. This is an effect of keeping final states: without it, the
  older state would be dropped, and so would a result that is sent only once. OMP
  sends each final state once.
- When a reset fails, the states that still wait for delivery are dropped, for every
  agent. This includes final states. States delivered before the failure stay. If
  the session then needs a restart, later states are dropped too. The row keeps its
  last state until the provider reports the job again or the process ends. An OMP
  job whose grace period ends during a failing reset can therefore keep showing
  Running.
- An agent that exits with code 0 while idle sends no exit event. Its running
  jobs become unknown after the grace period.
- A repeated call ID can defer changes to the task's MCP packages after all jobs
  have ended, as described under [Lifecycle](#lifecycle). Restarting the session
  applies them.
- A job that ends while no prompt is open stays unknown, and its output is not shown.
  This is ordinary use: the user cancels a turn, and the job ends before the next
  message. OMP sends neither a tool update nor a summary for it in the next prompt,
  so the adapter has nothing to settle the workload from. The model can still get
  the result.
- A job that stays unknown defers changes to the task's MCP packages until OMP
  reports its final state, the session handle changes, or the process ends. The
  user can restart the session, which resumes with the saved selection.
- When the adapter's update queue has reached its size limit, an update that waits
  to enter it can be processed after a cancel or a check for an MCP restart that
  came later. OMP jobs share this queue with every other agent update.
- After a cancel or a failed prompt, a card can show the wrong state or miss its
  error text. A cancel closes open cards at once, also when their result has been
  received but not processed. A generic card then shows a later failure without its
  text. A subagent card stays open until OMP reports the result of its call, and a
  failed prompt closes no cards. This is shared behavior, not specific to OMP. The
  state of the job is not affected.
- A subagent card that stays open defers changes to the task's MCP packages, because
  the task can still be running. Restarting the session applies them. OMP reports
  each open call as failed when it answers a cancel. The card therefore stays open
  only if OMP does not answer, if the prompt fails, or if a reused call ID hides the
  report.
- Idle reclaim does not end the jobs of a session whose execution is no longer
  tracked and whose process is already dead. It repairs the runtime row without
  settling the workloads. This shared behavior applies to every agent.
- OMP can shorten text without a marker field: its last inline size limit, and
  the `log()` lines of an eval cell. Only the notice in the text shows this. The
  `statusEventsElided` count of a cell is not a marker, because it also counts
  events that never appear in the text.
- Workload events are not shortened for delivery. A command near the 2 MiB
  delivery limit would exceed it.

## Implementation package

[Show OMP background jobs](../../../plans/omp-background-work/plan.md)
