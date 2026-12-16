---
id: "03-picker-overview"
title: "Show Workspace overview from the workspace picker"
status: done
specification_version: 1
wave: 3
depends_on:
  - "01-task-owned-counts"
  - "02-split-control-ui"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 03: Show Workspace overview from the workspace picker

The original rollout below describes #5682. Current verification uses the picker threshold and feature availability established in Task 04.

## Summary

Deliver UI-02 from the [plan](plan.md#ascii-ui-preview) in #5682, the first
version agreed in [#5683](https://github.com/kdlbs/kandev/issues/5683#issuecomment-7390165726).
The page reads the merged count route from #4628 and the waiting-task read from
#5636. It adds no backend route.

## Scope

- Add a **Workspace overview** entry to the existing desktop and phone workspace picker. Show it when Integrated Control is on and the account can access at least two workspaces.
- Read `GET /api/v1/workspaces/overview/counts` once per refresh. Show one row per workspace and label each count as tasks waiting for input.
- For each ready row, read up to five tasks needing attention from `GET /api/v1/workspaces/:id/overview/tasks?filter=waiting&limit=5` with a fixed concurrency of four. Show a loading state while the read is pending, then show the recorded reason and a direct task link.
- Mark the total **Partial** when a count row is unavailable or a task read fails. Show **Unknown** when no count is available.
- Link the total to the Needs-you Inbox only when `features.needsYouInbox` is on. Otherwise show it as plain text, because the inbox route is unavailable.

## Acceptance

1. The picker entry opens `/control/workspace-overview` on desktop and phone, and is absent when Integrated Control is off.
2. One count request feeds each refresh. The input-wait count label stays distinct from the broader attention-task list. Rows, reasons, and task links match the reads.
3. A failed task read keeps the other rows and marks the total Partial.
4. With Needs-you Inbox off, the total is not a link.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/workspace_overview_tasks_routes_test.go",
    "apps/backend/internal/task/handlers/workspace_overview_tasks.go",
    "apps/backend/internal/task/repository/sqlite/workspace_overview_tasks.go",
    "apps/backend/internal/task/repository/sqlite/workspace_overview_tasks_test.go",
    "apps/backend/internal/task/service/workspace_overview_tasks.go",
    "apps/web/e2e/tests/coordinator/integrated-control-helpers.ts",
    "apps/web/hooks/domains/coordinator/use-workspace-overview.test.tsx",
    "apps/web/hooks/domains/coordinator/use-workspace-overview.ts",
    "apps/web/lib/api/domains/workspace-overview-api.ts"
  ],
  "scenarios": [
    {
      "id": "picker-and-partial-data",
      "owner": "kandev",
      "setup": "Seed two readable boards and force one board request to fail.",
      "action": "Open Kanban overview through the picker, inspect the task links and count statuses, and retry.",
      "expected": "The picker works on desktop and phone. The preview keeps successful rows and reports the incomplete total.",
      "check": "(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1) && (cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts) && (cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0) && (cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)",
      "ac": [
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6"
      ],
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1)
(cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

```bash
(cd apps/web && pnpm exec vitest run components/integrated-control/workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/coordinator/integrated-control.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

## Results

```json
[
  {
    "id": "picker-and-partial-data",
    "attempt": 1,
    "observed": "The picker works on desktop and phone. The preview keeps successful rows and reports the incomplete total.",
    "revision": "98505ddbfc91832ac2fce91e5bd41d2f8ec93619 with PR fixup working-tree changes captured in the input digest",
    "digest": "e0b11a041da59cccea1cd2dca9e086d4ab773aaa8672764bb9aac7f82e0268b5",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-picker.png",
        "simplicity": "Kanban overview is the first action in the open picker.",
        "visual": "The overview action and workspace rows have distinct spacing and readable labels.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-picker.png",
        "simplicity": "The navigation sheet exposes the workspace picker and its overview action.",
        "visual": "The dropdown stays inside the phone viewport and its actions have room for touch.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log": "5a08e3a938f70b2a9c1b945837ba916d9e10d7fc7a54321ed7af60d92a219ea4",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log": "72d90cc77c87d7b4b25cb12815c42d67b62b25fc4740b207bd2e1f0f6935824e",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log": "e20e3aceac16d8f0c1bc896031a8faf49c1e8366cba6c7d4762c040b60475898",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log": "bb91619ea541d71439c9961b8a66792c18cf6f8ea1a26b2e7752f45899131708",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-picker.png": "e84378079501de0d64fc7781aa8011da60b2c6163bab11913ee8995e58656245",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-picker.png": "691bc13fc97ab99356c4e12bc30bfb6897e069e8815ddaff7083e3e1184bde0b"
    }
  }
]
```

- `pnpm exec vitest run hooks/domains/coordinator/use-workspace-overview.test.tsx components/integrated-control/workspace-overview.test.tsx` passed (9 tests).
- The hook tests cover an account change with a late task response and workspace deletion. The component test covers a blocked task while the input-wait count is zero and the task read is loading.
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/coordinator/integrated-control.spec.ts --grep 'Workspace overview opens from the picker'` passed (1 test).
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts --grep 'Workspace overview opens from the picker'` passed (1 test).
- `pnpm --filter @kandev/web i18n:check` passed after adding the French workspace overview strings.
- `pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/plugins/mobile-file-viewer.spec.ts e2e/tests/task/mobile-list-preview-conformance.spec.ts --retries=0` passed (4 tests). The file-viewer flow now removes its installed fixture plugin, so the following test can install the same package.

## Likely files

- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/integrated-control/workspace-overview.tsx`
- `apps/web/hooks/domains/coordinator/use-workspace-overview.ts`
- `apps/web/lib/api/domains/workspace-overview-api.ts`
- `apps/web/e2e/tests/coordinator/integrated-control-helpers.ts`

## Dependencies and risks

Tasks 01 and 02 supply the count route. #5636 supplies the waiting-task read.
Both are merged on `main`.
