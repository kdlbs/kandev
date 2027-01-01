---
id: "01-focus"
specification_version: 1
title: "Align Git polling with visible workspace demand"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.1
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 01: Align Git polling with visible workspace demand

## Summary

Trace client focus, hub aggregation, pushes and tracker timers before changing cadence. Balance visibility changes in useTaskFocus and ensure one-shot access retries preserve the latest effective mode across rescan and replacement.

## In scope

Hide the first then last tab, issue a manual refresh, reconnect hidden, remount visible and replace the execution during a pending push.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- One visible reference keeps fast mode. After debounce and grace, runtime alone stays slow, idle timers produce zero scans, and returning focus observes a new file immediately. No stale push restores fast polling.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/domains/session/use-task-focus.ts",
    "apps/web/hooks/domains/session/use-task-focus.test.ts",
    "apps/web/lib/ws/client.ts",
    "apps/backend/internal/gateway/websocket/hub_session_mode.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_subscription.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_subscription_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status.go",
    "apps/backend/internal/agentctl/server/process/workspace_poll_mode.go",
    "apps/backend/internal/agentctl/server/process/manager_poll_mode_inherit_test.go",
    "apps/backend/internal/agentctl/server/process/manager_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_diagnostics.go",
    "apps/backend/internal/gateway/websocket/hub_session_mode_test.go"
  ],
  "scenarios": [
    {
      "id": "focus-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.1"
      ],
      "owner": "01-focus",
      "setup": "Two clients share a workspace with a sibling session and a replacement tracker.",
      "action": "Hide the first then last tab, issue a manual refresh, reconnect hidden, remount visible and replace the execution during a pending push.",
      "expected": "One visible reference keeps fast mode. After debounce and grace, runtime alone stays slow, idle timers produce zero scans, and returning focus observes a new file immediately. No stale push restores fast polling.",
      "check": "TestManagerRefreshPreservesDemand via Verification commands. A hidden tab may reacquire focus on reconnect. Record focus frames, actual scan counts and resulting modes using fake timers plus a real repository.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.1, use the scenario above. A hidden tab may reacquire focus on reconnect. Record focus frames, actual scan counts and resulting modes using fake timers plus a real repository. Run the new regression against the unoptimized path first. Confirm the named test actually runs in each affected package and retain failing and passing evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestManagerRefreshPreservesDemand|SetPollMode|ManagerRescan|SessionMode|WorkspacePoll|Aggregator_|AccessDenied|ManagerRefresh|TestHub_' ./internal/agentctl/server/process ./internal/agent/runtime/lifecycle ./internal/gateway/websocket)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test hooks/domains/session/use-task-focus.test.ts)
```

## Files likely touched

- `apps/web/hooks/domains/session/use-task-focus.ts`
- `apps/web/hooks/domains/session/use-task-focus.test.ts`
- `apps/web/lib/ws/client.ts`
- `apps/backend/internal/gateway/websocket/hub_session_mode.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_subscription.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_subscription_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/workspace_git_status.go`
- `apps/backend/internal/agentctl/server/process/workspace_poll_mode.go`
- `apps/backend/internal/agentctl/server/process/manager_poll_mode_inherit_test.go`

## Dependencies

None.

## Risks

A hidden tab may reacquire focus on reconnect. Record focus frames, actual scan counts and resulting modes using fake timers plus a real repository.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Focused checks from Verification ran in combined package groups with verbose output. Earlier red runs and fixture corrections are included in the evidence.

```json
[
  {
    "id": "focus-under-load",
    "attempt": 1,
    "revision": "8999931fd77f + working tree",
    "digest": "c86d4d81acdefb2f815a8d7843f5b95de083a174a3117106c199792cea179c4e",
    "observed": "The hidden-tab regression failed before the change. Six hook cases passed after isolating hook cleanup. Gateway multi-client focus and lifecycle ordering tests passed. Real repository refresh kept slow and paused demand. The previous manager test expected promotion, so its assertion now checks the reviewed one-shot behavior while retaining denial recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/web2",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g124",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/install",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/redweb",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red1",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/web",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/web2": "30310546c227729c297bb54c06cc6dda487ef9af4296b6dadd3cbd7244506a74",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g124": "7857acea29fc99d1f58c7d223eec040bc8e4e27460a2a7182450b7fec53bc1cb",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/install": "36b4a61b3dc990ce50cb3bb332fae9d71ebc0d807adf14947c820bde267773ae",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/redweb": "a968eac5d87c886398f03a32189f5533e9328dc3ffa85ab27e821b2ec761fc6a",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red1": "44993319a7ed49a8918dfb0911a1bf4b5e9454af082512353279c4f96af27eaf",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/web": "0bad7908a4a3837de0014afee91490a2c7e0728772acf15ca267cf0e91616e6d",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g2": "9b012882cad9f0bd07f62fb2184e6be87aeea64cba41f4634480f7d86fc74a91"
    },
    "verdict": "pass"
  }
]
```
