---
id: "01-group-activity"
specification_version: 1
title: "Show group activity on the parent"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002
acceptance_criteria:
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.2
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.3
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.4
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.5
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.6
system_design:
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
---

# Task 01: Show group activity on the parent

## Summary

Add the running-subtask count to sidebar rows and use it to show a slow ring around a resting parent's check.

## In scope

- The count on the server, in the boot payload and in the local evaluator.
- The icon, tooltip, accessible label and translations.

## Out of scope

- A visible count, other task surfaces and new refresh events.

## Acceptance

- A collapsed parent shows the ring exactly while an included descendant is running.
- Failed and cancelled parents, which show a check today, get the ring and keep their own label.
- The ring turns once every 3 seconds, and states that need attention are unchanged.
- The sidebar query's timing on a large tree is recorded before and after, without a material regression.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01: Resting parent with running subtasks (002.1, 002.3, 002.4)

```text
Before, collapsed   (green ring + check)         Pi Roam   5m  > 16
After, collapsed    (yellow slow ring + check)   Pi Roam   5m  > 16
After, expanded     (yellow slow ring + check)   Pi Roam       v 16
                      -> (yellow 1s spinner)     Child, running
Not started         (yellow slow ring)           Parent    5m  > 3
Needs input         (question, no ring)          Parent    5m  > 3
```

Phone uses the same row and icon in the task switcher sheet.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/ui/requirements/sidebar-task-completion-icons.md",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_sql.go",
    "apps/backend/internal/task/handlers/task_http_lifecycle_test.go",
    "apps/web/lib/sidebar/task-tree-running.ts",
    "apps/web/components/task/group-working-task-icon.tsx",
    "apps/web/components/task/task-item-group-activity.test.tsx",
    "apps/web/e2e/tests/task/sidebar-group-activity-helpers.ts",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_base.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_window.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_conformance_test.go",
    "apps/backend/internal/task/repository/testdata/sidebar-local-conformance.json",
    "apps/backend/internal/task/models/sidebar_task_view.go",
    "apps/backend/internal/task/handlers/sidebar_task_http.go",
    "apps/backend/internal/backendapp/boot_state_task_detail.go",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/sidebar/sidebar-local-tree.ts",
    "apps/web/lib/sidebar/sidebar-local-view.ts",
    "apps/web/lib/sidebar/sidebar-local-conformance.test.ts",
    "apps/web/components/task/task-switcher-types.ts",
    "apps/web/components/task/task-session-sidebar-grouped-view.ts",
    "apps/web/components/task/mobile/mobile-task-list-facets.ts",
    "apps/web/components/task/mobile/mobile-task-list-facets.test.ts",
    "apps/web/components/task/task-switcher-row.tsx",
    "apps/web/components/task/task-item.tsx",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/e2e/tests/task/sidebar-group-activity.spec.ts",
    "apps/web/e2e/tests/task/mobile-sidebar-group-activity.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "running-count",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.4"
      ],
      "owner": "01-group-activity",
      "setup": "Trees with nested, filtered, collapsed and off-page running descendants",
      "action": "Evaluate the page on the server and locally",
      "expected": "Both return the same count, excluding the parent and filtered tasks",
      "check": "Go and web conformance tests",
      "surfaces": []
    },
    {
      "id": "icon-rules",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.2",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.3",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.5"
      ],
      "owner": "01-group-activity",
      "setup": "Each parent state with running subtasks, including failed and cancelled parents",
      "action": "Render the row",
      "expected": "Resting, failed and cancelled parents show the 3-second ring and combined label; other states keep their icon",
      "check": "task-item-group-activity unit test",
      "surfaces": []
    },
    {
      "id": "live-group",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.2",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.4",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.6"
      ],
      "owner": "01-group-activity",
      "setup": "A finished parent with one idle and one running subtask",
      "action": "Collapse, reload, expand, then let the running subtask finish; repeat with reduced motion",
      "expected": "The ring persists through each view, stays still with reduced motion, and returns to the plain check without a reload",
      "check": "Managed Playwright sidebar-group-activity on both projects",
      "surfaces": [
        "desktop/light",
        "desktop/dark",
        "phone"
      ]
    }
  ]
}
```

## Verification

Write each regression first and confirm that it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/task/repository/sqlite ./internal/task/handlers ./internal/backendapp -run 'Sidebar')
(cd apps/web && pnpm test components/task/task-item-group-activity.test.tsx components/task/mobile/mobile-task-list-facets.test.ts lib/sidebar/sidebar-local-conformance.test.ts)
(cd apps/web && pnpm typecheck && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --host e2e/tests/task/sidebar-group-activity.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/task/mobile-sidebar-group-activity.spec.ts -- --retries=0)
```

PostgreSQL uses a separate flag expression; confirm its existing CI coverage includes the changed query.

## Files likely touched

- `docs/specs/ui/requirements/sidebar-task-completion-icons.md`
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_sql.go`
- `apps/backend/internal/task/handlers/task_http_lifecycle_test.go`
- `apps/web/lib/sidebar/task-tree-running.ts`
- `apps/web/components/task/group-working-task-icon.tsx`
- `apps/web/components/task/task-item-group-activity.test.tsx`
- `apps/web/e2e/tests/task/sidebar-group-activity-helpers.ts`
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query.go`
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query_base.go`
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_window.go`
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query_conformance_test.go`
- `apps/backend/internal/task/repository/testdata/sidebar-local-conformance.json`
- `apps/backend/internal/task/models/sidebar_task_view.go`
- `apps/backend/internal/task/handlers/sidebar_task_http.go`
- `apps/backend/internal/backendapp/boot_state_task_detail.go`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/sidebar/sidebar-local-tree.ts`
- `apps/web/lib/sidebar/sidebar-local-view.ts`
- `apps/web/lib/sidebar/sidebar-local-conformance.test.ts`
- `apps/web/components/task/task-switcher-types.ts`
- `apps/web/components/task/task-session-sidebar-grouped-view.ts`
- `apps/web/components/task/mobile/mobile-task-list-facets.ts`
- `apps/web/components/task/mobile/mobile-task-list-facets.test.ts`
- `apps/web/components/task/task-switcher-row.tsx`
- `apps/web/components/task/task-item.tsx`
- `apps/web/components/task/task-state-icon.tsx`
- `apps/web/e2e/tests/task/sidebar-group-activity.spec.ts`
- `apps/web/e2e/tests/task/mobile-sidebar-group-activity.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

None.

## Risks

- A partial page must never be used to derive the count.
- The page query is shared by every sidebar view.

## Parallelism

`sequential`

## Inputs

- The [system design](../../specs/ui/system-design/sidebar-effective-task-tree-state.md) and the existing tests listed above.

## Results

Before the change, four Go conformance cases returned 0 instead of 1 or 2, the page response had no `running_subtask_count`, and 11 web tests failed. All pass now. The PostgreSQL form of the query was not run locally.

All checks ran again after shared translation files changed.

```json
[
  {
    "id": "running-count",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "5f57bc5b5fad059b991ad7aad4361c382a29d1aa038e1128f68f44532736aeeb",
    "observed": "The server and local evaluator returned the same counts for nested, filtered, collapsed and off-page subtasks. The parent and filtered tasks were not counted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/go.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/go.log": "f60da83c4c52fcd109ea4923bcdfa6f7dbbefc8bfe3ee5499d1865ccd1a58dce",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/unit.log": "d6e7e9ca131b8d87d43fe0e3d140340e07a410c084a349151c3df8c859489821"
    },
    "verdict": "pass"
  },
  {
    "id": "icon-rules",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "5f57bc5b5fad059b991ad7aad4361c382a29d1aa038e1128f68f44532736aeeb",
    "observed": "Finished, ready, completed, failed and cancelled parents kept their check and label inside the 3-second ring. A parent that had not started showed the ring alone. Running, waiting, permission, interrupted and removal states kept their icons.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/unit.log": "d6e7e9ca131b8d87d43fe0e3d140340e07a410c084a349151c3df8c859489821"
    },
    "verdict": "pass"
  },
  {
    "id": "live-group",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "5f57bc5b5fad059b991ad7aad4361c382a29d1aa038e1128f68f44532736aeeb",
    "observed": "The ring appeared for a subtask started while hidden, survived a reload and expansion, stayed still with reduced motion, and returned to the plain check without a reload. Row height did not change.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/desktop.log": "90a566d277e07d7862d2285106d87626f0308f2f43277690156e1d67c2419c7b",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/phone.log": "561c4a13c9fb3c680bf75a91cdba782edae63adc94762e744b01bfa832c5d90d",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/expanded.png": "6b3896e86e9b1d69c912ac4fdaec503c5d479ba3aae322e57d86d84d6e84b03f",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/dark.png": "1c85d1db5ee9e62c720e8418cb7ffab853f8275aa7dfd7015094f15e842f1e32",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/phone.png": "5215087083415453ff7fcd08d029729fd9f8f40af211b939c76914ca00d86580"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent shows group work without a new control or text.",
        "visual_verdict": "pass",
        "visual": "The green check stays readable inside the yellow ring."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent and the running subtask are easy to tell apart.",
        "visual_verdict": "pass",
        "visual": "The ring and check keep clear contrast on the dark row."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A collapsed group shows its activity in the task list.",
        "visual_verdict": "pass",
        "visual": "The ring and check are sharp and aligned with the title."
      }
    }
  },
  {
    "id": "running-count",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "1faa2742e6973913def50f599746ba6920f3b685c1d1607b634d0a6ade3c0b22",
    "observed": "The server and local evaluator returned the same counts for nested, filtered, collapsed and off-page subtasks. The parent and filtered tasks were not counted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/go.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/go.log": "5604533bfbd69164610e0240e269b17fc064ba3102ef44f6f43ea50514b7d58d",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/unit.log": "33f3afb6410183e7b51b36d4b75a33ca589c939eb0cce7dd034580ac9d624fc3"
    },
    "verdict": "pass",
    "resolution": "Shared translation files changed, so every check ran again."
  },
  {
    "id": "icon-rules",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "1faa2742e6973913def50f599746ba6920f3b685c1d1607b634d0a6ade3c0b22",
    "observed": "Finished, ready, completed, failed and cancelled parents kept their check and label inside the 3-second ring. A parent that had not started showed the ring alone. Running, waiting, permission, interrupted and removal states kept their icons.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/unit.log": "33f3afb6410183e7b51b36d4b75a33ca589c939eb0cce7dd034580ac9d624fc3"
    },
    "verdict": "pass",
    "resolution": "Shared translation files changed, so every check ran again."
  },
  {
    "id": "live-group",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "1faa2742e6973913def50f599746ba6920f3b685c1d1607b634d0a6ade3c0b22",
    "observed": "The ring appeared for a subtask started while hidden, survived a reload and expansion, stayed still with reduced motion, and returned to the plain check without a reload. Row height did not change.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/desktop.log": "9aa3ec425322627beea318219211c6b55d2d1ec88ac0df760f21663023c3669e",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/phone.log": "e8cdfc2bc332ec530f58d54ab4253f7d2a6dc10756736691c9e4961454c3a1dd",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/expanded.png": "7b546ff49945d06098b2b2919f668b60cc91474423c6fa9c444855af76a6f4a1",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/dark.png": "332fe3925b9e1f8d5dc2341e18d907be57c6c3720707bdef4707ebcaeab2932f",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/phone.png": "198bdbaaf1d1fdfad7bd5ca496b12e1cc8142a21b2a445e70bba48589d2ea0ba"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent shows group work without a new control or text.",
        "visual_verdict": "pass",
        "visual": "The green check stays readable inside the yellow ring."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent and the running subtask are easy to tell apart.",
        "visual_verdict": "pass",
        "visual": "The ring and check keep clear contrast on the dark row."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r2/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A collapsed group shows its activity in the task list.",
        "visual_verdict": "pass",
        "visual": "The ring and check are sharp and aligned with the title."
      }
    },
    "resolution": "Shared translation files changed, so every check ran again."
  },
  {
    "id": "running-count",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9544c2387015ff168c99d541cd1ef2958afe03a4dfe12303ab78c441e7622b7f",
    "observed": "The server and local evaluator returned the same counts for nested, filtered, collapsed and off-page subtasks. The parent and filtered tasks were not counted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/go.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/go.log": "6d21f1c7a39e3da8c9ff66ea04bbdec42671386a7c43e5c606edeba056e71ee9",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/unit.log": "27fde0a822baa849fd2a3bb154c997699739660d350dc079b37ab3e52fe47703"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "icon-rules",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9544c2387015ff168c99d541cd1ef2958afe03a4dfe12303ab78c441e7622b7f",
    "observed": "Finished, ready, completed, failed and cancelled parents kept their check and label inside the 3-second ring. A parent that had not started showed the ring alone. Running, waiting, permission, interrupted and removal states kept their icons.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/unit.log": "27fde0a822baa849fd2a3bb154c997699739660d350dc079b37ab3e52fe47703"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "live-group",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9544c2387015ff168c99d541cd1ef2958afe03a4dfe12303ab78c441e7622b7f",
    "observed": "The ring appeared for a subtask started while hidden, survived a reload and expansion, stayed still with reduced motion, and returned to the plain check without a reload. Row height did not change.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/desktop.log": "9bb1228bc390dd021734bb4d614835ba7209ed6ac8f5afd44c67e5e4f2101d84",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/phone.log": "3ec380bc22d0c2db20704f5fe37fa957fa902fa842e04930b7e75eab501e2ed1",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/expanded.png": "04155d23fd20c82f3fc400a6052fcfb855f5f1a7d22e19e429c63670dc09e670",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/dark.png": "5d5c7860c83e10747bc7d6713174049e584176711d571f8db1be13fc3b591a05",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/phone.png": "e5c3a5224f5d7828b48fe369a32d3ec7545578998c38f135d1152c3dc982f3c5"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent shows group work without a new control or text.",
        "visual_verdict": "pass",
        "visual": "The green check stays readable inside the yellow ring."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent and the running subtask are easy to tell apart.",
        "visual_verdict": "pass",
        "visual": "The ring and check keep clear contrast on the dark row."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r3/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A collapsed group shows its activity in the task list.",
        "visual_verdict": "pass",
        "visual": "The ring and check are sharp and aligned with the title."
      }
    },
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "running-count",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "8e009d9597391446b7f83c94a91cb4f0345d5d434d0dc1a40dad8411e8e23836",
    "observed": "The server and local evaluator returned the same counts for nested, filtered, collapsed and off-page subtasks. The parent and filtered tasks were not counted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/go.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/go.log": "6e0985ced77fee780caae3965f3b0217185bdab3e49f5c15513d192b2d82c8a4",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/unit.log": "6949871c7a890bd41e75ee0cde70d9df3c96d19e086bd9a9775fdefa4c907804"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again. A first Go run failed only because its PostgreSQL test container had been stopped; it passed with the container running."
  },
  {
    "id": "icon-rules",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "8e009d9597391446b7f83c94a91cb4f0345d5d434d0dc1a40dad8411e8e23836",
    "observed": "Finished, ready, completed, failed and cancelled parents kept their check and label inside the 3-second ring. A parent that had not started showed the ring alone. Running, waiting, permission, interrupted and removal states kept their icons.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/unit.log": "6949871c7a890bd41e75ee0cde70d9df3c96d19e086bd9a9775fdefa4c907804"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "live-group",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "8e009d9597391446b7f83c94a91cb4f0345d5d434d0dc1a40dad8411e8e23836",
    "observed": "The ring appeared for a subtask started while hidden, survived a reload and expansion, stayed still with reduced motion, and returned to the plain check without a reload. Row height did not change.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/desktop.log": "b0a0a7d2daf629e719c3ce3857040e96b80994e66558d9cca0d912ae0c47ff20",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/phone.log": "f386e7dd8e605ddd822bfe3bce6320995d7dd8436f6f44daea6b700a100fc089",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/expanded.png": "b7323e582df1c28ced48b65001c36822152e5ede14badfb109a6cf2991305341",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/dark.png": "518801043dd3e531369d2bb9fa7d945d582836b5e48fc4b25474be3c771bff60",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/phone.png": "ae060fb9a3bb2a3baaef2a95404a3d689b9abcbd9e6a8bdbc6a184d081d90e5f"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent shows group work without a new control or text.",
        "visual_verdict": "pass",
        "visual": "The green check stays readable inside the yellow ring."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent and the running subtask are easy to tell apart.",
        "visual_verdict": "pass",
        "visual": "The ring and check keep clear contrast on the dark row."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r4/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A collapsed group shows its activity in the task list.",
        "visual_verdict": "pass",
        "visual": "The ring and check are sharp and aligned with the title."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "running-count",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "7b545cf48d52199e8066d70ed40c9e253564e717f1d518a120b8bd848b89699e",
    "observed": "The server and local evaluator returned the same counts for nested, filtered, collapsed and off-page subtasks. The parent and filtered tasks were not counted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/go.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/go.log": "b532560a6b2257af04cacf598be1dacd5bff009bad9059e5a1ca8ee1650eda82",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/unit.log": "be27ef8e55713b1acfe4a67b9a02882ce26304b2d8604f1518bc8597d1dcae70"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again. A first Go run did not start because the script ran outside the Go module; it passed from apps/backend."
  },
  {
    "id": "icon-rules",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "7b545cf48d52199e8066d70ed40c9e253564e717f1d518a120b8bd848b89699e",
    "observed": "Finished, ready, completed, failed and cancelled parents kept their check and label inside the 3-second ring. A parent that had not started showed the ring alone. Running, waiting, permission, interrupted and removal states kept their icons.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/unit.log": "be27ef8e55713b1acfe4a67b9a02882ce26304b2d8604f1518bc8597d1dcae70"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "live-group",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "7b545cf48d52199e8066d70ed40c9e253564e717f1d518a120b8bd848b89699e",
    "observed": "The ring appeared for a subtask started while hidden, survived a reload and expansion, stayed still with reduced motion, and returned to the plain check without a reload. Row height did not change.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/desktop.log": "2d79842c3ec1dbfd75aebabaef1f2288341cf306d7ee520c0932207d20e7c039",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/phone.log": "61d8e6df58a0f875cc4d37c11d8ede90774e72c0977e4667146cf64e520f8722",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/expanded.png": "579dd56689085dec210852a852f82a5bcf5250033b8e2301eb8a004fae671ee3",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/dark.png": "07399edfa561270426d7f59ecaa547c15f844553e33379a6de34ae006d51bd13",
      "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/phone.png": "1b8b1e4b2af48de4a3d561edb9ce74595bbf5f4ae60c3454d2c2b00e126403bc"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent shows group work without a new control or text.",
        "visual_verdict": "pass",
        "visual": "The green check stays readable inside the yellow ring."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The parent and the running subtask are easy to tell apart.",
        "visual_verdict": "pass",
        "visual": "The ring and check keep clear contrast on the dark row."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sidebar-group-activity-r5/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A collapsed group shows its activity in the task list.",
        "visual_verdict": "pass",
        "visual": "The ring and check are sharp and aligned with the title."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  }
]
```
