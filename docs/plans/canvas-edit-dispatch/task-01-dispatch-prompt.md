---
id: "01-dispatch-prompt"
title: "Return after canvas edit prompt dispatch"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-CANVASES-AGENT-WEB-APPS-004
acceptance_criteria:
  - AC-CANVASES-AGENT-WEB-APPS-004.1
system_design:
  - ../../specs/canvases/system-design/agent-authored-web-apps.md
---

# Return after canvas edit prompt dispatch

Dependencies are the existing canvas edit service and orchestrator dispatch
mode. Test the service with its existing launcher fake.

1. Record the dispatch mode in `canvas_edit_test.go`. Add
   `TestCanvasEditDispatchesPromptWithoutWaitingForTurn` in
   `canvas_edit_dispatch_test.go`. Observe failure on the old mode.
2. Select dispatch-only mode in `canvas_routes.go`. Keep the error path that
   deletes the new ephemeral task when dispatch fails.
3. Audit browser HTTP callers of `PromptTask` and `LaunchSession`. Report paths
   that can exceed the default write timeout.

The service test covers the HTTP handler's launch path. The live incident
supplies end-to-end evidence of the original failure. The change uses the
existing dispatch contract. Replay protection, recovery policy, session
ownership, and concurrent edit behavior are outside the repair.

## Verification

Run this command from the repository root.

```bash
bash scripts/lint-go-changed apps/backend/internal/backendapp/canvas_routes.go apps/backend/internal/backendapp/canvas_edit_test.go apps/backend/internal/backendapp/canvas_edit_dispatch_test.go
```

Run these commands from `apps/backend`.

```bash
go test -trimpath ./internal/backendapp/... -run '^TestCanvasEditDispatchesPromptWithoutWaitingForTurn$'
go test -trimpath ./internal/backendapp/... -run CanvasEdit
```

## Results

- The focused test failed on the dispatch mode before the fix. The full
  `CanvasEdit` selection passed after the fix.
- Go lint, documentation catalog validation, and specification lint passed.

The source audit found four other HTTP routes that can exceed the
30-second write timeout. `LaunchSession` has no `dispatchOnly` field. These
routes can wait for startup or cleanup before sending a response.

| POST route under `/api/v1` | Blocking path |
| --- | --- |
| `/workspaces/:id/config-chat` | The handler waits for launch with a prompt. A promptless passthrough profile starts during preparation. |
| `/workspaces/:id/config-chat/restart` | The handler waits for retirement, deletion, and replacement launch. |
| `/tasks` | A prepare-only passthrough request can start the agent during preparation. |
| `/tasks/:id/sessions/ensure` | A missing session can cause synchronous startup through workflow auto-start or passthrough preparation. |

Quick Chat with deferred startup sends its response before dispatching the
launch. The other full-turn `PromptTask` callers run in background message
delivery or coordinator jobs. The canvas route still waits for workspace
startup and source copy before dispatch. Slow startup or source copying can
still exceed the write deadline. A client retry can then create an extra
Quick Chat because the endpoint does not deduplicate requests.
