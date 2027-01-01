---
created: 2026-12-12
status: completed
requirements:
  - REQ-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002
system_design:
  - ../../specs/platform/system-design/shutdown-turn-failure-suppression.md
legacy_specs: []
---

# Implementation plan for resume after interrupted startup

## Overview

[Issue #5855](https://github.com/kdlbs/kandev/issues/5855) concerns replacement
of backend services in one process. Platform owns the
[shutdown contract](../../specs/platform/requirements/shutdown-turn-failure-suppression.md)
because the old service loses authority when its manager stops. One work order
covers both ways that service can end the session. Fixing either alone still
leaves recovery vulnerable.

## Reproduction and root cause

In v0.108.0, `TestWorkspaceProfileSlotsBackgroundNativeDispatch` stopped the
orchestrator and manager once an instance existed. Commit `4f2e0673088c`
waits for `RUNNING` first. Keep that test for credential continuity. The
earlier timing exercises a different state, with the session still starting.

1. In `apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go`,
   `Manager.Stop` closes `stopCh`. In `manager_execution.go`, that cancels
   the shared startup context. The process start waits in `client.WaitForReady`
   in `manager_startup.go`. The parallel `waitForAgentctlReady` workspace
   probe has a separate result.
2. The detached executor goroutine can outlive both services. Before resume
   persists its new start attempt, the old execution and attempt can still match.
   `handleAgentProcessStartFailure` logs cancellation as teardown but can
   commit `FAILED` and a bootstrap error.
3. Already-authorized cleanup can finish after the new attempt is persisted.
   `StopAgentWithReason` releases the old execution and publishes
   `agent.stopped`. The new watcher shares the bus. The initial launch has no
   resume tag and the new manager has no execution to compare yet.
   `handleAgentStoppedLocked` in `orchestrator/event_handlers_agent.go` can
   complete the turn and write `CANCELLED`.
4. Either terminal state can block registration in `manager_launch.go` through
   `validateLaunchSessionState` or invalidate a guarded resume write in
   `executor_resume.go`. Keep both protections.

### Diagnostic replay

Run from the repository root with the v0.108.0 tag available. Run the replay in
a worktree of the recorded pre-fix revision `d38f0fb8f7f3`. The current branch
adds a variadic argument used by the new regression, and Go compiles every test
file in the package even under `-run`, so the v0.108.0 overlay cannot compile
against the current helper. The replay replaces only the test for the second
command. The reproduction is timing sensitive.

```bash
(
  set -eu
  repo_root=$(git rev-parse --show-toplevel)
  tmp=$(mktemp -d)
  replay="$tmp/replay"
  trap 'cd "$repo_root"; git worktree remove --force "$replay" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT
  git -C "$repo_root" worktree add --detach "$replay" d38f0fb8f7f3 >/dev/null
  path=apps/backend/internal/backendapp/workspace_profile_slots_background_test.go
  git -C "$repo_root" show "v0.108.0:$path" > "$tmp/test.go"
  grep -q 'f.backend.CreateCount() == 1' "$tmp/test.go"
  python3 -c 'import json,sys; print(json.dumps({"Replace": {sys.argv[1]: sys.argv[2]}}))' "$replay/$path" "$tmp/test.go" > "$tmp/overlay.json"
  cd "$replay/apps/backend"
  go test -trimpath -tags fts5 ./internal/backendapp -run '^TestWorkspaceProfileSlotsBackgroundNativeDispatch$' -count=30 -v
  go test -trimpath -tags fts5 -overlay="$tmp/overlay.json" ./internal/backendapp -run '^TestWorkspaceProfileSlotsBackgroundNativeDispatch$' -count=30 -v
)
```

## Scope and technical approach

Follow the [shutdown design](../../specs/platform/system-design/shutdown-turn-failure-suppression.md).
Capture shutdown cancellation at the shared startup result, skip the stale
failure callbacks, and keep cleanup local to the old execution. Suppress only
the stop notification caused by this cleanup. This covers the gap before an
attempt exists as well as the gap before it has an execution ID. A blanket
filter for untagged stops would also discard legitimate events.

| Path | Identity and transport | Expected result | Evidence |
| --- | --- | --- | --- |
| Native background dispatch | Same session, shared database and memory bus, new manager | Resume registers once | Backend integration regression |
| Shared agent startup | Wrapped cancellation from the stopped owner | Return cancellation, clean exact execution | Lifecycle and executor tests |
| Unmarked or incompatible result | Ordinary adapter error, live manager, deadline or missing ownership evidence | Preserve failure policy and existing cleanup fences | Executor controls |
| Normal stop | Unmarked stop on the existing event bus | Subscribers still receive the event | Lifecycle control |

Exclude cross-process survival, new shutdown waits, provider-specific changes,
event schema changes, UI work and [#5854](https://github.com/kdlbs/kandev/issues/5854)
(plugin workspace attachment on a workflow switch).

## Tests

Paths below are relative to `apps/backend/internal/`. Criteria refer to
`AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002`.

- .1 and .2 — `backendapp/workspace_profile_slots_background_test.go`,
  `TestResumeAfterInterruptedBackgroundStartup`. Release the old result before
  resume and finish its cleanup during replacement creation. A browser
  cannot replace services and retain the same in-process bus.
- .1 and .3 — `orchestrator/executor/executor_shutdown_start_test.go`,
  `TestInterruptedStartupProjection`. Contrast shutdown with real faults and
  verify the result channel, callbacks and exact cleanup target.
- .2 and .3 — `agent/runtime/lifecycle/manager_stop_persistence_test.go`,
  `TestInterruptedStartupStopPublication`. Verify inventory and event delivery
  with and without shutdown evidence. Retain the existing coalescing, terminal
  admission and cancellation controls in the work order.

## Work orders

- [x] [Task 01 — Protect resume from a retired launch](task-01-protect-resume.md)

## Verification results

At `d38f0fb8f7f3`, the current test passed 30 of 30 runs. The v0.108.0 test
against the same production code failed 10 of 30 runs at line 90. Eight
reported `CANCELLED` and two reported `FAILED`. These counts describe the
local run only.

Delaying the old start result until replacement creation missed the race.
`persistResumeStateWithOptions` claims a new start attempt before
`LaunchAgent`, so the old failure can already fail its ownership check.
Gate the cleanup separately from the result.

A temporary adapter trace released the old result just before recovery and
held its stop until the second `CreateInstance`. The real process start
returned `agentctl not ready: context canceled`. The session read `FAILED`
with `last_agent_error` before the stop and `CANCELLED` after the stop.
Registration then returned `session is terminal`. No error or session state
was injected. The work order uses the same ordering with test-local barriers.

Implementation completed on 2026-12-12. The shared `agent-start:` result now
carries a shutdown-cancellation sentinel when the manager's stop channel is
closed. The executor handles that evidence before the ordinary failure path,
keeps the session resumable, and marks only the authorized bootstrap cleanup so
`StopAgentWithReason` omits the stale `AgentStopped` publication. Reverting the
executor correction fails the regression at the FAILED-session checkpoint;
reverting only the stop-event suppression fails the replacement resume with a
`CANCELLED` session. The focused lifecycle, executor, backend integration, race
and lint commands pass.
See the [work order results](task-01-protect-resume.md#results).

## Risks

A generic cancellation check can hide a real startup error. A session-wide
stop can kill the replacement. A stop-event filter in the new service cannot
prevent the direct database write. Retain the original execution and attempt
through cleanup and leave terminal admission intact.
