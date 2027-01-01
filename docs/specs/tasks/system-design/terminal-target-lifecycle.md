---
status: current
system: tasks
requirements:
  - REQ-TASKS-TERMINAL-TARGET-001
  - REQ-TASKS-TERMINAL-TARGET-002
  - REQ-TASKS-TERMINAL-TARGET-003
---

# Terminal target lifecycle design

## Purpose and boundaries

Task environments own ordinary shell destinations. Lifecycle resolves the
authorized environment; the terminal gateway translates a missing destination
into a terminal transport outcome; the shared browser terminal owns retries
and visible connection state.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-TASKS-TERMINAL-TARGET-001 | [Connection outcome](#connection-outcome), [Browser state](#browser-state) |
| REQ-TASKS-TERMINAL-TARGET-002 | [Plugin executor terminals](#plugin-executor-terminals) |
| REQ-TASKS-TERMINAL-TARGET-003 | [Remote shell lifecycle](#remote-shell-lifecycle) |

## Connection outcome

`GetOrEnsureExecutionForEnvironment` preserves the wrapped
`ErrTaskEnvironmentNotFound` sentinel. On that error, the gateway returns HTTP
404 for ordinary HTTP requests. For a WebSocket request it performs the normal
origin-checked upgrade and sends close code 1000 with reason
`environment_not_found`, then closes without creating a process.

Browsers conceal the HTTP status of failed WebSocket handshakes. Returning 404
alone would remain indistinguishable from temporary connection failure to the
existing browser retry loop. An explicit close reason reuses the existing
completed-initial-command transport pattern and exposes no shell data.

Other lookup and readiness failures keep their existing 503 and retry behavior.
Authentication and environment access checks still precede this path. No
persistence schema, environment identity, or recovery-block policy changes.

For a managed ordinary terminal, the gateway reads its persisted task owner
before selecting an execution. Lifecycle validates access to that task and
environment, and selects a session of that task bound to the requested
environment. It prefers a matching primary session when one exists. It checks
the binding before restoring or creating that session's own workspace
execution and checks the selection again afterwards. Reading the owner does
not consume a one-shot shell command. The unmanaged remote path uses the
environment scope described below.

## Plugin executor terminals

Plugin executors run the agent and its workspace in a provider runtime that
the host cannot reach with a local shell. Their executions carry the
`is_remote` metadata flag, which lifecycle sets when it clones plugin
executor metadata for launch and recovery. `IsRemoteSession` and
`ShouldUseContainerShell` also recognize the plugin remote runtime name, and
the stored executor type when the execution is not in memory. The gateway
then uses the existing remote shell path through the execution's agentctl
client.

The inventory checkpoint keeps the other top-level metadata of a stored row
and copies `is_remote` from the checkpoint, so a row written before the flag
existed gains it on its next checkpoint. The remote shell path itself
(initial commands, teardown, liveness, and working directory) is shared with
other remote executors and is described in [Remote shell lifecycle](#remote-shell-lifecycle).

## Remote shell lifecycle

### Shell ownership

The [terminal persistence design](task-terminal-persistence.md#terminal-ownership)
defines two scopes. An ordinary terminal takes its task and environment from
its saved row. A script or fixed bottom-panel terminal uses its environment
scope and has no row. For a task-qualified request, the gateway validates task
access to the environment before it uses either scope. A taskless unmanaged
request uses the existing environment permission checks. List uses read
permission. Start and stop require execution permission.

The lifecycle manager resolves a verified current execution for each scope.
For normal attachment it can start the owner execution. For list and stop it
only returns existing clients. Remote script launch metadata comes from its
server registration. The fixed ID and registered script IDs use the same
environment owner for start, list, and stop. Record the scope in memory on
agentctl, and use the owning instance and scope together to match an ID. A raw
ID or an arbitrary sibling execution does not prove ownership. If the
environment has multiple candidate instances, use the canonical environment
binding from `GetWorkspaceInfoForEnvironment` to verify its owning session.
If that binding cannot be verified, report no owner. Keep the existing browser
namespaces and local runner path.

### Start and reconnect

The gateway sends an authenticated start request with the terminal ID, verified
scope, geometry, saved directory, and authorized initial command. Agentctl
uses the process manager's live `WorkDir` and `WorkspaceSourceRoots`. It
resolves symlinks and checks that the requested directory exists inside one
of these roots. It uses the current workspace default if the request supplies
no valid directory. The request does not extend the allowlist.

The shell manager serializes creation for an ID within its scope. It writes
the initial command when it creates the shell. If that write fails, it
disposes of the new shell and reports a start failure. Successful starts
return a creation result and whether the shell received its initial command.
Keep the delivery result on the shell so a retry after a lost response can
confirm delivery without writing the command again. An attachment to an
existing shell does not change its working directory or replay its command.
An already consumed login command and a script whose registration disappeared
on backend restart use attach-only requests. If the matching shell is gone,
the gateway ends that attachment before it opens a new shell.

For one-shot commands, the gateway checks owner access and remote capability
before it claims the command. The claim stays atomic. Retries within the start
call reuse the claimed payload. If delivery cannot be confirmed after the
retry budget, the claim remains consumed. This preserves the existing
at-most-once policy on ambiguous failures. A new explicit login attempt can
use a new terminal ID. The gateway marks a Cursor MCP authentication attempt
started only if agentctl confirms delivery for that terminal. It clears the
pending marker on confirmed failure. The recovery handler uses the existing
pending marker or the live remote PTY status to decide whether to reuse the
login terminal. A failed or expired pending attempt with no live shell can
start a new terminal.

A retained plugin execution can reuse its installed agentctl.
`newRecoveredPluginExecutorInstance` verifies identity and waits for
readiness, without replacing the binary. Follow the existing
`RequireCapability` pattern before sending extended start settings. An older
instance can accept the legacy start for a plain shell when its ownership is
verified and it needs only the default directory. If a command or saved
directory requires the extension, decline the start. Use HTTP 409 for a
plain HTTP request or a normal WebSocket close with reason
`terminal_runtime_upgrade_required` after the standard origin check. The
browser ends automatic reconnect for that outcome. A failed capability probe
is a temporary failure and keeps the existing retry behavior.

### Status and stop

Use one owner-aware remote terminal adapter for the terminal service and the
unmanaged operations in the WebSocket shell handler. The adapter takes an
explicit scope with environment ID and, for ordinary terminals, task ID.
Keep `PTYBackend` for host-local PTYs. Route WebSocket and HTTP list reads,
including the Cursor MCP recovery read, through the same status lookup. The
WebSocket list also merges the remote environment's script and fixed entries.

Read IDs and running state with one authenticated batch request per verified
execution. Filter results to the authorized scopes. Use at most four
concurrent requests and a one-second shared budget per list. Omit unverified
live entries. If the execution is absent, its endpoint is unsupported, or the
request fails, keep the known descriptors and report their remote state as
`stopped`. Do not fail the entire list or disclose command text.

For explicit destroy, verify ownership and call the existing
`StopShellTerminal` endpoint on the owning instance. Serialize destroy with
shell admission for the same scope and ID so a concurrent attach cannot
recreate the shell after stop. An absent shell is success. A failed request
to a known owner leaves the terminal entry available for retry. Remove the
entry after stop succeeds or its owner is confirmed gone. Preserve the
existing cleanup of local runner entries. A disconnect, reconnect, or park
does not call the stop endpoint.

### Task and instance cleanup

Stop owned ordinary shells before releasing the task's live execution client.
Stop environment-scoped shells when their owning environment or instance is
retired. Removing a sibling task from a shared environment does not stop
those environment shells. Put the remote stop on the synchronous cleanup path
that still has the owner binding. Keep the task event subscriber for row and
local cleanup because it can run after execution teardown.

Full instance teardown can use its existing stop instead of separate deletes
after it closes admission. For example, `PluginRemoteExecutor.StopInstance`
calls agentctl stop before closing the client on task teardown. Agentctl's
process manager calls `stopShellAndProcesses`, which calls
`ShellManager.StopAll`. If teardown only detaches a transport and leaves the
instance alive, send the targeted stops before detach. If neither targeted stop
nor full teardown succeeds, report the failure through the existing cleanup
path. A later event finding no client does not prove a stop. Cleanup never
restores an instance to carry out terminal operations.

## Browser state

`ws-reconnect` stops on the exact missing-environment,
completed-initial-command, or terminal-runtime-upgrade-required close outcome.
It passes the close event to the terminal connection state. The browser uses
the existing ended state for the runtime upgrade outcome. Abnormal closes and
other normal-close reasons retain exponential backoff.

`PassthroughTerminal` tracks the unavailable environment identity separately
from the connected identity. A confirmed missing destination disables its
connection effect and uses the existing localized ended overlay, including
when cached workspace readiness says ready. A different environment starts
with ordinary connection behavior. Existing socket-identity guards reject
late callbacks from a replaced connection.

Desktop and phone reuse this state and overlay. Existing panel composition,
scrolling, keyboard controls, and touch targets are unchanged.

## Verification and observability

Gateway tests exercise the real WebSocket handshake and close frame, HTTP 404,
and transient 503 behavior. Fake-timer browser tests prove retries stop only
for permanent outcomes. Desktop and phone E2E tests retain stale browser state,
delete the real task, and assert ended feedback and no repeated connections.

Remote-shell tests exercise start retries, capability negotiation, workspace
path resolution, Cursor MCP recovery, scoped batch status, explicit stop,
park, disconnect, and cleanup before detach. A backend integration test uses
an agentctl test server for remote liveness and stop. The terminal persistence
E2E uses the default local executor and checks status after park and reload.
The separate `containers` E2E project can exercise real remote targets through
its SSH fixture when a container runtime is available.

A handled missing-environment WebSocket closes normally instead of emitting
the repeated execution-not-ready warning and 503 request log. Genuine readiness
failures retain the existing diagnostics. No new metrics are needed.
