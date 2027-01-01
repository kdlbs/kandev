## Mock-agent scenarios

Use `/e2e:<name>` for a registered scenario. `scenarioRegistry` in `scenarios.go` owns the names.
Add a registry entry and a scenario function that uses `emitter.go`.
Use `e2e:<directive>(...)` for an inline script. `script.go` and `script_test.go` define its syntax.
Keep scenario delays short. The aliases and their arguments are in `handler.go`.

`/bulk[:N]` emits separate message rows for pagination tests. `/slow [duration]` accepts Go duration units;
positive bare numbers mean seconds. Use a short explicit duration for handler tests.
The background and async-subagent aliases exercise foreground-yield and detached-work events.

`/e2e:clarification-posted-context` calls `post_message_kandev` and then asks a question. Only Claude ACP
sessions are offered that tool, so start the backend with `KANDEV_MOCK_PROVIDERS=claude-acp` and run the task
on a `claude-acp` profile whose model is `mock-fast`. `apps/web/e2e/helpers/posted-context.ts` shows the setup.

`/omp-background-fixture` imitates Oh My Pi (OMP) background jobs. The frames are synthetic. Their shapes follow
the OMP 19.8.11 source and the recorded frames in `docs/plans/omp-background-work/protocol-evidence.md`. The launch
call finishes while its job runs, and the prompt stays open. The job's final update and the wake text then arrive
in the same prompt.

- The default starts one bash job. Add `kinds` to start an eval cell, a failing bash command, and a task batch.
- Set `E2E_MOCK_AGENT_OMP_RELEASE_FILE` in the profile environment. The jobs finish when the test creates that file.
  If the prompt is cancelled first, the fixture reports no outcome.
- Kandev tracks the jobs only for the `omp-acp` agent. Start the backend with `KANDEV_E2E_MOCK_OMP=true` and use an
  `omp-acp` profile whose model is `mock-fast`. The identity also needs the `e2e` runtime profile.
  `apps/web/e2e/tests/task/omp-background-work.helpers.ts` shows the setup.

## Errors and recovery fixtures

A registered scenario emits updates; it cannot fail the prompt. To return a real JSON-RPC error,
handle the prompt and return an `acp.RequestError`. `/overloaded[:N]` is the example.
Its counter uses a session-keyed temporary file so it survives process restart.

Capacity scenarios in `capacity_continuity.go` model a failed turn with a retained ACP runtime.
The OpenCode variants in `opencode_capacity.go` use the real provider dialect and error shape.
They exercise retry, cancellation, completed effects, and unresolved tools. Continuation does not replay tools.
See those files for the scenario names and defaults. `CloseSession` clears their temporary state.

`/transport-lost[:N]` returns a remote error on a live connection; it does not simulate transport death.
Use `/crash` or close the pipe or subprocess for actual transport loss.
The `/prompt-error*` fixtures return generic retained-turn errors. Their optional `:N` suffix controls failures.

Set `E2E_MOCK_AGENT_ACP_TRACE_FILE` to record opt-in ACP traces. They include process, connection,
and session IDs and request types. Prompt blocks record lengths and digests, not raw image or audio bytes.
Set `E2E_MOCK_AGENT_FAIL_INITIALIZE=true` to fail before a native session exists; remove it before recovery.
Set `E2E_MOCK_AGENT_INITIALIZE_DELAY` to a positive Go duration to hold a new ACP handshake in
progress for deterministic startup UI checks. The delay is context-cancellable.
For a browser-controlled handshake, set `E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE` to a new file path.
The mock waits for the test to create the file or for the request to be cancelled. This takes precedence over the delay.
For dynamic fallback delivery, set `E2E_MOCK_AGENT_DYNAMIC_FALLBACK_RELEASE_FILE` to hold the successful successor after its first answer line. The test can inspect delivery state while the turn is still active, then create the file to let the turn finish.
The mock refreshes MCP endpoints on a live conversation with `session/resume`. A new process falls back to `session/load` for saved history.
Set `E2E_MOCK_AGENT_LOAD_ONLY=true` to exercise providers that require a fresh process for reattachment.
`E2E_MOCK_AGENT_REQUIRE_PROMPTED_LOAD=true` refuses `session/load` for a conversation that never received a prompt, as Codex does.
`E2E_MOCK_AGENT_CONNECT_DURING_LOAD=false` disables the mock's synchronous Kandev MCP connection during `session/load`; it defaults to enabled. Use it when testing an unattached endpoint that should connect only after a prompt is delivered.
`E2E_MOCK_AGENT_DISABLE_SESSION_LOAD=true` makes the mock advertise no native restore method. `e2e:provider_workload()` starts a child mock process that stays alive until the profile's `E2E_MOCK_AGENT_PROVIDER_WORKLOAD_RELEASE_FILE` exists; the child writes its PID to the same path with `.pid` appended. `e2e:process_id()` emits the current agent process ID for reuse checks.

The ACP v2 fixture accepts `/e2e:acp-v2-hold` to send an answer and hold
foreground work until cancellation. Other prompts complete with a fixed
answer. The fixture stores its replay history in the task workspace.

The ACP v2 prompt `/e2e:acp-v2-late-turn-end` ignores `session/cancel`. Set `E2E_MOCK_AGENT_LATE_TURN_END_FILE` in the
agent environment. Write `output` to that file to stream one more tool call. Write `end` to end the turn.

## Emitter helpers

Use `emitter.go` for text, thoughts, plans, tool calls, permissions, monitor events, and subagent events.
The `git-commit-permission` scenario creates a commit only after permission is granted.
For Claude `_meta` tool calls, use `startMonitorTool` or `startSubagentTool` as the pattern.
They set `tc.Meta` through a local option closure.
