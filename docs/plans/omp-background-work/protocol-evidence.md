# OMP background-work protocol evidence

This page lists only the behavior that the job tracker relies on.

| Source | Kind |
| --- | --- |
| OMP 19.0.0, `omp acp`, 2026-11-28 | Observed with a stdio JSON-RPC recorder. Bash jobs only. The recordings were not kept. |
| OMP 19.0.0 and 19.8.11 | Read from the tagged source. |
| OMP 19.8.11 through Kandev, 2026-12-23 | Recorded from the real OMP binary. A script replaced the model. |
| OMP 19.8.11 through Kandev, 2026-12-24 | Recorded from the real OMP binary with `anthropic/claude-sonnet-5-5`. Each case ran once, with exact instructions. |
| OMP 19.8.11 through Kandev, 2026-12-25 | Four cancelled prompts, recorded from the real OMP binary. A script replaced the model. |

Tests use synthetic frames with these shapes.

## Observed with OMP 19.0.0

A bash job in one prompt:

| Time (s) | Frame |
| --- | --- |
| 7.0 | `tool_call` `pending`, kind `execute` |
| 7.0 | `tool_call_update` `completed`, `rawOutput.details.async = {state: running, jobId: bg_1, type: bash}` |
| 7.2 | `tool_call_update` `in_progress`, same `async` value |
| 15.2 | Two `in_progress` updates, then `completed` with `async.state: completed` |
| 16.4 | Agent reply from the wake, then prompt result `end_turn` |

- With a 75 second job, the prompt stayed open for 82.4 seconds.
- `session/cancel` during the wait returned `cancelled`. The job continued. No
  frame arrived for it while no prompt was open.
- After a cancel and a new prompt, the job reported under the new prompt with
  its original tool call ID: `in_progress` twice, then `completed`.
- Job IDs restarted at `bg_1` in each process.

## Recorded with OMP 19.8.11 and a scripted model

The cases were a successful bash job, a failed bash job, an eval job, a task with
one inline and one background child, and a bash job whose prompt was cancelled.

- Bash and eval jobs reported `running` after about 60 seconds in the foreground.
  Every call set `timeout: 300`, so this does not test the default for eval.
- Most updates of a running bash job were `in_progress` with only a terminal
  reference in `content`. They had no `rawOutput` and no `_meta`.
- A bash job also sent one update with only `_meta.terminal_output` or
  `_meta.terminal_exit`, and no status.
- Task updates carried an empty `results` list until the inline child finished.
  The call then returned `completed` with `async.state: running` and the inline
  result. Later updates, including the final one, repeated that result.
- After a cancel, no job report arrived until the next prompt. Updates there
  carried `rawOutput.details.async` on the original call: `running`, then
  `completed`.
- Job IDs were `sh-1`, `kandev-omp`, and `Background`.
- Output ended with OMP's own lines, such as `[exit code 3]`.

No recorded case has a task call that fails after its background part finishes,
or a job that finishes before its launch result. Those shapes come from the
source.

## Cancelled prompts with OMP 19.8.11 and a scripted model

The run used Kandev at `209a2b1737`. In three cases the call was still open at the
cancel: a bash call, a task call, and a task call that OMP titled with its intent.

- OMP reported each open call as `failed`, without `rawOutput`, within 0.2 seconds of
  the cancel. A cancelled call therefore ends as failed in the chat.
- No card stayed open, and no next prompt was blocked.

In the fourth case, a bash job was in the background when its prompt was cancelled.
The workload became unknown after 10 seconds. The job ended, and then the next prompt
was sent.

- That prompt brought the reply, a `usage_update`, and a `session_info_update`. There
  was no tool update and no `user_message_chunk` summary for the job.
- The workload stayed unknown. The model received the result, according to the report
  of the run. The recorded messages do not show this.

## Recorded with OMP 19.8.11 and a real model

The run used Kandev at `871fd6fdee` and the same five cases. The order of tool
updates and job summaries, and the shape of each job report, were the same as with
the scripted model.

- Bash and eval jobs reported `running` after about 60 seconds in the foreground,
  again with `timeout: 300`.
- The mixed task returned `completed` with `async.state: running` and the inline
  result. Its final report came about five seconds later.
- After the cancel, the job reported `running` and then `completed` in the next
  prompt, on its original call.
- OMP sent one `user_message_chunk` summary for each of the five jobs. Kandev
  showed none of them as a message.

The run does not cover a result that arrives during a cancellation or a context
reset, a failed task call, a launch without a name, other models, or other OMP
versions.

## Read from source

Both versions:

- A bash or eval job can send its final frame before the launch result.
- A task call reports one state for all its background children. Its job ID can
  change from a provisional to a registered value. It has no cancelled state.
- Inline children appear in `details.results` only after all of them finish. The
  background part can finish before that.
- A failed inline child can leave `details.results` empty. The call then returns
  outer status `failed` and `rawOutput.isError: true`, while `async.state`
  describes only the background children. Job reports have no `isError`.
- Each `tool_call` has the registered tool name in `name`. Only the `bash`,
  `eval`, and `task` tools write `details.async`.
- A call that throws returns `failed` without an `async` value.
- The status of a job update is derived from `async.state` alone: `in_progress`
  for `running`, `completed` for `completed`, and `failed` otherwise.
- Tool call IDs are made unique within one prompt. A provider can repeat an ID in
  a later prompt.
- Cell exit codes are under `details.cells[]` for eval.
- Shortened output is described by `details.meta.truncation`,
  `details.meta.limits.columnTruncated`, and `details.meta.minimized` with its
  byte counts. `details.outputIncomplete` marks a lost tail.
- The optional Spotlight experiment, off by default, records a cut in
  `details.spotlight` as `inChars` and `outChars`. With `holdout`, the text is
  complete and the sizes describe a cut that was not applied.
- A job that ends just before its mixed task call returns can send an update that
  lists the inline results with only a status line as text. The call's return
  follows with `async.state: running` and the result text.
- `session/load` replays earlier tool calls and their stored job state.

Changed in 19.8.11:

- Bash has no `async` input. Bash and eval start in the foreground and move to
  the background after 60 and 29 seconds with default timeouts.
- Job IDs are words from the command, and a name can repeat.
- With the `_meta.terminal_output` capability, which Kandev advertises, bash
  updates can carry only `_meta` display output.
- On cancel, OMP can send a bare `failed` for a call that is still open.
- A child of a settled task can wake and report on the same call.
- Commands started with `cmd &` appear in `details.backgroundJobs`, not in
  `details.async`.
- Each finished job adds a `user_message_chunk` summary. Kandev drops user-role
  chunks, so the summary does not appear in the transcript.
