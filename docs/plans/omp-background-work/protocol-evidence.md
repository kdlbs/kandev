# OMP background-work protocol evidence

This page lists only the behavior that the job tracker relies on.

| Source | Kind |
| --- | --- |
| OMP 19.0.0, `omp acp`, 2026-11-28 | Observed with a stdio JSON-RPC recorder. Bash jobs only. The recordings were not kept. |
| OMP 19.0.0 and 19.8.11 | Read from the tagged source. No 19.8.11 traffic is recorded. |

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
- A call that throws returns `failed` without an `async` value.
- Cell exit codes are under `details.cells[]` for eval.
- Shortened output is described by `details.meta.truncation` and
  `details.meta.limits.columnTruncated`.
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
