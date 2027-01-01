---
status: draft
system: agents
created: 2026-12-23
owners:
  - kandev
---

# OMP Background Work Requirements

An Oh My Pi (`omp-acp`) agent can run `bash`, `eval`, and `task` work in the
background. OMP keeps its turn open while that work runs and wakes the agent
when it finishes. Users need to see those jobs in Background Work. The agents
system owns OMP job identity and state. The
[shared Background Work requirements](background-work.md) own the viewer.

## Terms

- **Job:** the background work of one OMP tool call. OMP reports its state on
  that call.
- **Launch card:** the transcript entry of the tool call that started the job.

## Requirements

### REQ-AGENTS-BACKGROUND-WORK-012: OMP background job visibility

**Intent:** Show the jobs that an OMP agent runs while its turn waits for them.

- **AC-AGENTS-BACKGROUND-WORK-012.1:** When Background Work is enabled and OMP
  reports a bash or eval job as running on an unambiguous live call, the viewer
  shall show one shell workload for that call. The workload shall keep its
  launch call, and its origin turn when that turn is known. A launch seen only in
  replayed history shall create no workload. Neither shall a launch that reuses
  the tool call ID of an earlier call that could have started a job.
- **AC-AGENTS-BACKGROUND-WORK-012.2:** When OMP reports the background part of an
  unambiguous task call as running, the viewer shall show one subagent workload
  for that call, including when it starts several children. Children that the
  call runs inline shall not become workloads. The call's tool event shall carry
  their results once, and job updates shall not remove or repeat them. When the
  call itself fails, the launch card shall show the failure and its error text,
  even when the background part succeeded or finished first. The shared display
  size limits apply to that text, and [Known limits](#known-limits) lists the
  exceptions after a cancel. The workload shall keep its own outcome.
- **AC-AGENTS-BACKGROUND-WORK-012.3:** After the launch card finishes, updates for
  its job shall change only the workload. They shall not change the card or
  count as foreground activity. The call's own result is not a job update.
- **AC-AGENTS-BACKGROUND-WORK-012.4:** When OMP reports a final job state, the
  workload shall settle once as completed, failed, or interrupted. A shell
  workload shall keep the result text OMP supplied. A subagent workload has no
  result text, and the agent may summarize task results in its reply. The finish
  time shall be when the final state was received. This includes a state received
  before the launch result, during a later prompt, or while any prompt is being
  cancelled. A failed or closed tool card shall not settle the job. Later reports
  shall not change a settled workload. Reports on a reused call ID shall not
  settle the earlier job.
- **AC-AGENTS-BACKGROUND-WORK-012.5:** When a job is still running and no prompt has
  been open for 10 seconds, the workload shall become unknown. A cancelled
  prompt alone shall not end a job. Later live evidence from the same process
  and session can return the workload to running or settle it.
  [Known limits](#known-limits) lists the exception for a failed context reset.
- **AC-AGENTS-BACKGROUND-WORK-012.6:** When the OMP process ends or a context reset
  replaces the session handle, unfinished workloads shall not stay running, and
  earlier jobs shall not match later calls. A final state received while a
  successful reset replaces the handle shall still settle its workload. Replayed
  history shall not create or change workloads. A session that resumes the same
  handle in the same process shall keep its workloads.
- **AC-AGENTS-BACKGROUND-WORK-012.7:** OMP workloads shall offer inspection only,
  without stop, input, or live output. They shall not change prompt admission or
  message queueing. A shell workload's final output shall be marked as truncated
  when Kandev shortened it or an OMP result field says that OMP did. A missing
  exit code shall stay unavailable.
- **AC-AGENTS-BACKGROUND-WORK-012.8:** A bash workload shall show the full command.
  An eval workload shall show its cell title, or its language and first code
  line when it has no title.
- **AC-AGENTS-BACKGROUND-WORK-012.11:** A report about work of an earlier prompt shall
  not change which prompt Kandev recovers after a connection loss. When the connection
  supports recovery, the current prompt shall keep running and finish once.

## Known limits

- A subagent card does not show a successful inline result. A task call that OMP
  titles with its intent gets a generic card, whose raw output can include the
  result. This is existing behavior and does not depend on background work.
- OMP does not report a job that ends while no prompt is open, for example after a
  cancel. The workload then stays unknown without its result, also in later prompts,
  and defers changes to the task's MCP packages until the session is restarted. The
  agent can still get the result.
- After a cancel or a failed prompt, a launch card can show the wrong state or miss
  its error text, as for any other agent. Its workload is not affected. A task card
  that stays open defers changes to the task's MCP packages until the session is
  restarted.
- When a context reset fails, a job state received while it ran can be lost, as for
  any other agent. The workload can miss its result, or keep showing running after
  the 10 seconds, until OMP reports the job again or its process ends.

## Out of scope

- Showing successful inline results on the launch card.
- Commands that OMP detaches with `cmd &`, named services, and foreground jobs.
- Job controls, live output, and delivery of messages during a background wait.

## Related contracts

- [OMP background work design](../system-design/background-work-omp.md)
- [Shared Background Work lifecycle and viewer](background-work.md)
- [Queue admission](../../tasks/requirements/queue-admission.md)
- [Task MCP application](task-mcp-application.md)
