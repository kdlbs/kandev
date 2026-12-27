---
id: "02-not-ready-outcome"
specification_version: 1
title: "Workspace not-ready outcome"
status: done
wave: 2
depends_on:
  - "01-reconnect-scheduling"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-004
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-004.2
  - AC-TASKS-TERMINAL-TARGET-004.3
  - AC-TASKS-TERMINAL-TARGET-004.4
  - AC-TASKS-TERMINAL-TARGET-004.5
  - AC-TASKS-TERMINAL-TARGET-004.6
  - AC-TASKS-TERMINAL-TARGET-004.8
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
---

# Task 02: Workspace not-ready outcome

## Summary

The gateway completes the upgrade and closes with `1013/workspace_not_ready`. The
shell pane shows a stable "Starting workspace…" label and connects on the
existing readiness event. Desktop and phone browser tests prove the journey.

## In scope

- The gateway outcome for the two not-ready sources named in the design.
- The waiting state, its label in every locale, and the readiness wake.
- The shared desktop and phone E2E journey.

## Out of scope

- Other 503 responses, agent-mode terminals, and workspace restart behavior.

## Acceptance

- A not-ready environment closes with 1013 and starts no process. Plain HTTP and
  storage failures still return 503.
- The label stays visible through repeated attempts, then a usable shell replaces it.
- A readiness event for the same environment causes one immediate attempt. An
  event for another environment causes none.

## ASCII UI preview

`UI-01: Shell pane, workspace not ready`. See the
[full preview](plan.md#ascii-ui-preview), AC-TASKS-TERMINAL-TARGET-004.3.

```text
Desktop                          Phone
+-----------------------------+  +---------------------+
| Terminal 1  +               |  | Task header         |
+-----------------------------+  +---------------------+
|                             |  | (o) Starting        |
|  (o) Starting workspace…    |  |     workspace…      |
|                             |  +---------------------+
+-----------------------------+  | key row, bottom nav |
                                 +---------------------+
```

The label reuses `PanelLoadingState` and covers the full pane. It adds no
controls and leaves the phone composition unchanged.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/gateway/websocket/terminal_handler.go","apps/backend/internal/gateway/websocket/terminal_remote_start.go","apps/backend/internal/gateway/websocket/terminal_not_ready_test.go","apps/backend/internal/gateway/websocket/terminal_missing_environment_test.go","apps/web/components/task/ws-reconnect.ts","apps/web/components/task/use-passthrough-terminal.ts","apps/web/components/task/passthrough-terminal.tsx","apps/web/components/task/use-terminal-waiting-state.ts","apps/web/components/task/terminal-waiting-state.test.tsx","apps/web/components/task/use-passthrough-terminal.test.ts","apps/web/components/task/terminal-output-navigation.test.tsx","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/e2e/tests/terminal/workspace-not-ready-helpers.ts","apps/web/e2e/tests/terminal/terminal-workspace-not-ready.spec.ts","apps/web/e2e/tests/terminal/mobile-terminal-workspace-not-ready.spec.ts"],"scenarios":[{"id":"gateway-close","ac":["AC-TASKS-TERMINAL-TARGET-004.2","AC-TASKS-TERMINAL-TARGET-004.8"],"owner":"02-not-ready-outcome","setup":"real handler with an execution that has no workspace path, and a storage failure control","action":"open a WebSocket, a foreign-origin WebSocket, and a plain HTTP request","expected":"1013/workspace_not_ready with no process, a rejected foreign origin, and 503 for plain HTTP and the storage failure","check":"go test TestNotReadyTerminalClosesWithReason","surfaces":[]},{"id":"readiness-wake","ac":["AC-TASKS-TERMINAL-TARGET-004.6"],"owner":"02-not-ready-outcome","setup":"waiting shell pane bound to one environment","action":"record a ready observation for another environment, then for its own","expected":"no attempt, then exactly one immediate attempt; an open connection is not torn down","check":"vitest terminal-waiting-state.test.tsx","surfaces":[]},{"id":"waiting-journey","ac":["AC-TASKS-TERMINAL-TARGET-004.3","AC-TASKS-TERMINAL-TARGET-004.4","AC-TASKS-TERMINAL-TARGET-004.5"],"owner":"02-not-ready-outcome","cadence":"integrated","setup":"real task whose terminal sockets first receive 1013/workspace_not_ready","action":"observe three attempts, hide the page for 6 seconds, allow connections, then show the page","expected":"the label never leaves the pane while waiting, no attempt starts while hidden, and the shell accepts a command after return","check":"managed Playwright chromium and mobile-chrome with zero retries","surfaces":["desktop/waiting","desktop/connected","phone/waiting","phone/connected"]}]}
```

## Verification

Write each regression first and record its failure. The highest-risk journey is
`waiting-journey`. A plausible failure is a blank terminal that flashes on each
attempt, because the socket opens before it closes. Record label visibility with
a `MutationObserver` instead of polling it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^(TestNotReadyTerminalClosesWithReason|TestMissingEnvironmentTerminalStopsReconnect)$' ./internal/gateway/websocket)
corepack pnpm --dir apps/web exec vitest run components/task/terminal-waiting-state.test.tsx components/task/use-passthrough-terminal.test.ts components/task/terminal-output-navigation.test.tsx components/task/terminal-panel.test.tsx
corepack pnpm --dir apps/web run i18n:zh-hant
corepack pnpm --dir apps/web run i18n:pseudo
corepack pnpm --dir apps/web run i18n:check
corepack pnpm --dir apps/web run typecheck
corepack pnpm --dir apps/web run lint
corepack pnpm --dir apps/web run e2e:run --host --shards 1 --project chromium tests/terminal/terminal-workspace-not-ready.spec.ts -- --workers=1 --retries=0
corepack pnpm --dir apps/web run e2e:run --host --shards 1 --project mobile-chrome tests/terminal/mobile-terminal-workspace-not-ready.spec.ts -- --workers=1 --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/terminal_handler.go`
- `apps/backend/internal/gateway/websocket/terminal_remote_start.go`
- `apps/backend/internal/gateway/websocket/terminal_not_ready_test.go`
- `apps/web/components/task/passthrough-terminal.tsx`
- `apps/web/components/task/use-passthrough-terminal.ts`
- `apps/web/components/task/use-terminal-waiting-state.ts`
- `apps/web/components/task/terminal-waiting-state.test.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/terminal/` (one helper, two specs)

## Dependencies

Task 01 supplies the `wake` handle.

## Risks

- The sibling idle-workspace task can change the same handler.
- `startUserShellProcess` marks a failed one-shot launch. The new outcome must
  not change that.

## Parallelism

`sequential`

## Inputs

- Design sections "Not-ready outcome", "Reconnect scheduling" and "Browser state".
- `terminal_missing_environment_test.go` and `missing-environment-helpers.ts`.

## Results

```json
[{"id": "gateway-close", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "d71f83b886003e9e830fc2f61401e4296bfe4a28bd086677353ad54fca56bfea", "observed": "Not-ready sockets closed with 1013/workspace_not_ready and started no process. A foreign origin was rejected. Plain HTTP and the storage failure returned 503.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/gateway.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/gateway.txt": "7c08272457c309657ab5aff454c089bdaca6dc3da87562ba7860f1d776922d46"}}, {"id": "readiness-wake", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "d71f83b886003e9e830fc2f61401e4296bfe4a28bd086677353ad54fca56bfea", "observed": "Another environment caused no attempt. The matching environment caused one. An open connection was kept.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt": "f31c7f5ddbcadb56e79ec731d5655033630d9187f48ec1e21cf5e22c510ba52d"}}, {"id": "waiting-journey", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "d71f83b886003e9e830fc2f61401e4296bfe4a28bd086677353ad54fca56bfea", "observed": "On chromium and mobile-chrome with zero retries, the label stayed while waiting, no attempt started while hidden, and the shell ran a command after return.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/e2e-desktop.txt", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/e2e-phone.txt", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/manifest-desktop.json", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/manifest-phone.json", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--desktop-workspace-connected.png", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--mobile-workspace-connected.png"], "verdict": "pass", "review": {"desktop/waiting": {"capture": "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--desktop-workspace-starting.png", "simplicity_verdict": "pass", "simplicity": "One indicator and one label; no new controls.", "visual_verdict": "pass", "visual": "Centered in the terminal pane, readable and unclipped. Matches UI-01."}, "desktop/connected": {"capture": "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--desktop-workspace-connected.png", "simplicity_verdict": "pass", "simplicity": "The label is gone and only the shell remains.", "visual_verdict": "pass", "visual": "Prompt and command output are readable in the pane."}, "phone/waiting": {"capture": "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--mobile-workspace-starting.png", "simplicity_verdict": "pass", "simplicity": "The same single label; the phone composition is unchanged.", "visual_verdict": "pass", "visual": "Horizontally centered on one line. The key row stays visible and nothing overlaps."}, "phone/connected": {"capture": "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--mobile-workspace-connected.png", "simplicity_verdict": "pass", "simplicity": "The label is gone and only the shell remains.", "visual_verdict": "pass", "visual": "Prompt and output fit the width; the key row stays visible."}}, "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/e2e-desktop.txt": "4c6ea2cb3965f2df343880a514be6a01fc8dbf5fe580396173048c7ffc6006e6", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/e2e-phone.txt": "41db1cad8addd57fb82cb8c74f2fd7d90b4375a61045b172c243cfe6ab63c9db", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/manifest-desktop.json": "bb9432a87140c3b61d3b62f716d6d27d82d9d96e719f5635824e1ecee3e2713b", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/manifest-phone.json": "f0a121099e093c91ed319b303855373d0bf71a1a67f46cf5bb3eb3f79486bba2", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--desktop-workspace-connected.png": "f0431903884f9d64cefe0a1f74bdbad052f36ca99c7016bd8791430c1233d1e7", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--mobile-workspace-connected.png": "5ffbc30f0005a5802458ea0644f10d2320f7b4c0363a0a48adb62572a4f766c5", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--desktop-workspace-starting.png": "d5475753b9f5996165c7c3724e47b4775315ca762b8ba27c73a21cc73e214082", "/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/shots/workspace-not-ready-helpers--mobile-workspace-starting.png": "0a0d0017b9685e6bd047a205f23fc9025b0274f3d472bf6bc297cb82e90995da"}}]
```
