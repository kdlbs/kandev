---
id: "07-chat-created-task-environment"
specification_version: 1
title: "Environment of chat-created tasks"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-005
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-005.1
  - AC-TASKS-QUICK-CHAT-SETUP-005.2
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 07: Environment of chat-created tasks

## Summary

Return the effective launch binding with display names from `create_task` and show it on the create-task result card in chats.

## In scope

- `launch` on `mcpCreateTaskResult` (start requested, not deduplicated) with `inherited` from an explicit flag returned by `resolveMCPInheritedExecutors` and `deferred` for blocked/queued starts.
- `CreateTaskRenderer` shows it in the always-visible summary; copy "inherited from the creating session"; "Will run on" when deferred.

## Out of scope

- Choosing the environment from the chat.

## Acceptance

- A started task shows agent and environment; inherited is flagged.
- Workflow-overridden profiles show the overriding profile.
- Tasks not started show no environment.

## ASCII UI preview

UI-04 (AC-TASKS-QUICK-CHAT-SETUP-005.1)

```text
[✓ Created task "Fix login" ]
  + Create task  "Fix login" · #a1b2 · Copilot · Runs on K8s · Dev (inherited from the creating session)
deferred:  ... · Copilot · Will run on K8s · Dev
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/create_task_launch_test.go",
    "apps/web/components/task/chat/messages/kandev/task-renderers.tsx",
    "apps/web/components/task/chat/messages/kandev/shared.tsx",
    "apps/web/components/task/chat/messages/kandev/task-renderers.test.tsx",
    "apps/web/components/task/chat/messages/kandev/parse.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/backend/internal/agent/settings/controller/profile_crud.go",
    "apps/backend/internal/mcp/handlers/create_task_initial_prompt_workflow_test.go",
    "apps/web/e2e/tests/chat/mobile-quick-chat-created-task-environment.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-created-task-environment-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat-created-task-environment.spec.ts",
    "apps/web/e2e/tests/docker/quick-chat-environment.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/lib/environment-label.ts"
  ],
  "scenarios": [
    {
      "id": "inherited-launch",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-005.1"
      ],
      "setup": "Quick Chat on Docker; agent calls create_task start",
      "action": "tool result renders",
      "expected": "Runs on Docker · default, inherited",
      "check": "go test ./internal/mcp/handlers -run CreateTaskLaunch + vitest task-renderers.test.tsx + managed Playwright quick-chat-created-task-environment.spec.ts and mobile-quick-chat-created-task-environment.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "07-chat-created-task-environment"
    },
    {
      "id": "workflow-override",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-005.2"
      ],
      "setup": "workflow step pins agent profile",
      "action": "create_task start",
      "expected": "launch shows the pinned profile",
      "check": "go test ./internal/mcp/handlers -run CreateTaskLaunch",
      "surfaces": [],
      "owner": "07-chat-created-task-environment"
    },
    {
      "id": "no-start",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-005.2"
      ],
      "setup": "start_agent false, or deduplicated result",
      "action": "create_task",
      "expected": "no launch object; card unchanged",
      "check": "go test ./internal/mcp/handlers -run CreateTaskLaunch + vitest task-renderers.test.tsx",
      "surfaces": [],
      "owner": "07-chat-created-task-environment"
    },
    {
      "id": "deferred",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-005.2"
      ],
      "setup": "start_agent with blocked_by",
      "action": "create_task",
      "expected": "launch.deferred true; card says Will run on",
      "check": "go test ./internal/mcp/handlers -run CreateTaskLaunch + vitest task-renderers.test.tsx",
      "surfaces": [],
      "owner": "07-chat-created-task-environment"
    }
  ]
}
```

## Verification

Compare the displayed binding with the launched session's recorded binding. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run CreateTask -count=1)
(cd apps && pnpm --filter @kandev/web test -- --run components/task/chat/messages/kandev)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-created-task-environment.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-created-task-environment.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --project containers tests/docker/quick-chat-environment.spec.ts)
```

## Files likely touched

- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/create_task_launch_test.go`
- `apps/web/components/task/chat/messages/kandev/task-renderers.tsx`
- `apps/web/components/task/chat/messages/kandev/task-renderers.test.tsx`
- `apps/web/components/task/chat/messages/kandev/parse.ts`
- `apps/web/src/locales/*`

## Dependencies

None

## Risks

- Name lookups add reads to create_task; do them once after resolution and tolerate missing names.

## Parallelism

`parallel-safe` within wave 1 except shared locale catalogs; merge catalogs sequentially.

## Inputs

- [System design](../../specs/tasks/system-design/quick-chat-setup-environment.md)
- [Plan](plan.md)

## Results

CI fixup for PR #6016: the host Git rewrite is scoped to the Docker Quick Chat scenario. Other container specs can install their own Git configuration without conflicting with the worker fixture.

```json
[
  {
    "id": "inherited-launch",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "1121d1bb3ab1b7ae74be989eb462d0341044e2d7d28f353c53a57cf0ff0f7654",
    "observed": "Docker Quick Chat started the MCP-created child task. API readback confirmed the parent Docker profile, container, and child `executor_profile_id`; the result row shows `Runs on Local Docker · E2E Docker (inherited from the creating session)`. phone: Worktree rendering; Docker inheritance verified on desktop.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-created-task-environment-final.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-created-task-environment-flow--quick-chat-created-task-desktop.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log": "a3e5c1d79f0f60cdae31868cb269227084c14819f5f2c3eecea81ad304213507",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-created-task-environment-final.log": "3a26698c7907a7c8088d715986df51db1f0973cc0e8783e3171a98433910198e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log": "9961ccd3e16cdecb94ed9da283dc72ed4fe43758df8e101d566669eae2eafdbd",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-created-task-environment-flow--quick-chat-created-task-desktop.png": "62b67273ad8159c56306bf27f5c22cc762f8d815824424f027cdabb4778f5aa3",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-inherited-created-task.png": "5a25a574cef6ff524a36d128a3a99395f112a758e8cb4b31994912a012960586",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-created-task-environment-flow--quick-chat-created-task-phone.png": "3c31e99262d1d6a9f8641fe2365be5b6b5fffe13d40c09b9eb238bafe19a44ae"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-inherited-created-task.png",
        "simplicity_verdict": "pass",
        "simplicity": "The inherited Docker profile is stated in the task result; the phrase wraps onto a second visible line and the created-task reply is clear.",
        "visual_verdict": "pass",
        "visual": "The rendered text fragments stay within the tool row, and the composer remains available."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-created-task-environment-flow--quick-chat-created-task-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The inherited Worktree label is visible below the create-task result and the conversation remains ready for the next message.",
        "visual_verdict": "pass",
        "visual": "The long inherited label wraps within the phone transcript; the task result and composer controls stay reachable."
      }
    }
  },
  {
    "id": "workflow-override",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "1121d1bb3ab1b7ae74be989eb462d0341044e2d7d28f353c53a57cf0ff0f7654",
    "observed": "MCP handler tests passed for a workflow-pinned profile; the returned launch information reports the overriding profile.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log": "9961ccd3e16cdecb94ed9da283dc72ed4fe43758df8e101d566669eae2eafdbd"
    },
    "verdict": "pass"
  },
  {
    "id": "no-start",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "1121d1bb3ab1b7ae74be989eb462d0341044e2d7d28f353c53a57cf0ff0f7654",
    "observed": "MCP handler and renderer tests passed; a task not started or a deduplicated result omits launch metadata and leaves the card unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log": "9961ccd3e16cdecb94ed9da283dc72ed4fe43758df8e101d566669eae2eafdbd"
    },
    "verdict": "pass"
  },
  {
    "id": "deferred",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "1121d1bb3ab1b7ae74be989eb462d0341044e2d7d28f353c53a57cf0ff0f7654",
    "observed": "MCP handler and renderer tests passed for a blocked start; the result records a deferred launch and renders the “Will run on” state.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo07-mcp-create-task.log": "9961ccd3e16cdecb94ed9da283dc72ed4fe43758df8e101d566669eae2eafdbd"
    },
    "verdict": "pass"
  }
]
```