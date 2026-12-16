---
id: "05-actionable-kanban-overview"
title: "Actionable Kanban overview"
status: done
specification_version: 1
wave: 5
depends_on:
  - "04-default-kanban-overview"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.8
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.9
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Actionable Kanban overview

Status: done

Depends on [Task 04](task-04-default-kanban-overview.md). Delivers
AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7 through .9.

1. Lead with **Needs your attention**. Combine the existing bounded waiting-task
   lists for eligible boards. Show each task title, board, recorded reason and
   link to the original task. Keep the existing way to reach additional tasks
   when a board has more matches than its preview can display.
2. Follow with an expandable running-task summary. Reuse the navigation count
   snapshot for eligible boards. Load the matching task titles and links on
   expansion, using the same task visibility and running-session rules.
3. Collapse idle boards by default. Keep the existing Office-enabled activity
   feed below attention and running work. Localize the headings, plural forms,
   empty states and unavailable states in all supported locales.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-5949.json",
    "apps/backend/internal/office/dashboard/handler_inbox.go",
    "apps/backend/internal/office/dashboard/workspace_activity.go",
    "apps/backend/internal/office/dashboard/workspace_activity_test.go",
    "apps/backend/internal/office/repository/sqlite/workspace_activity.go",
    "apps/backend/internal/office/repository/sqlite/workspace_activity_test.go",
    "apps/backend/internal/task/handlers/workspace_handlers.go",
    "apps/web/components/integrated-control/workspace-overview-attention.tsx",
    "apps/web/components/integrated-control/workspace-overview-running.tsx",
    "apps/web/components/integrated-control/workspace-overview.test.tsx",
    "apps/web/components/integrated-control/workspace-overview.tsx",
    "apps/web/components/integrated-control/workspace-recent-activity.test.tsx",
    "apps/web/components/integrated-control/workspace-recent-activity.tsx",
    "apps/web/e2e/tests/coordinator/integrated-control.spec.ts",
    "apps/web/e2e/tests/coordinator/kanban-overview-helpers.ts",
    "apps/web/e2e/tests/coordinator/mobile-integrated-control.spec.ts",
    "apps/web/hooks/domains/coordinator/use-workspace-activity.ts",
    "apps/web/hooks/domains/coordinator/use-workspace-running-tasks.test.tsx",
    "apps/web/hooks/domains/coordinator/use-workspace-running-tasks.ts",
    "apps/web/hooks/domains/workspace/use-workspace-running-task-counts.test.tsx",
    "apps/web/hooks/domains/workspace/use-workspace-running-task-counts.ts",
    "apps/web/lib/api/domains/workspace-activity-api.test.ts",
    "apps/web/lib/api/domains/workspace-activity-api.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/slices/workspace/workspace-running-counts.ts",
    "apps/web/lib/state/store-overrides.ts",
    "apps/web/lib/workspace-overview-summary.test.ts",
    "apps/web/lib/workspace-overview-summary.ts",
    "apps/web/src/locales/en/sidebar.json",
    "apps/web/src/locales/fr/sidebar.json",
    "apps/web/src/locales/ja/sidebar.json",
    "apps/web/src/locales/ko/sidebar.json",
    "apps/web/src/locales/pseudo/sidebar.json",
    "apps/web/src/locales/pt-pt/sidebar.json",
    "apps/web/src/locales/zh-cn/sidebar.json",
    "apps/web/src/locales/zh-hk/sidebar.json",
    "apps/web/src/locales/zh-tw/sidebar.json",
    "docs/public/use-kandev.md",
    "docs/specs/tasks/requirements/workspace-overview-counts.md",
    "docs/specs/tasks/system-design/workspace-overview-counts.md"
  ],
  "scenarios": [
    {
      "id": "attention-running-and-activity",
      "owner": "kandev",
      "setup": "Seed blocked, waiting, running and idle boards and a recent activity history.",
      "action": "Open and retry task details and change the running task set and activity board. Check keyboard focus after Retry and tab to a recovered task. Verify a long workspace name at 320 CSS pixels.",
      "expected": "Pending boards show their state, confirmed idle boards collapse, running details recover with focus in the section, long board names stay inside the phone viewport, and the activity read stays scoped.",
      "check": "(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1) && (cd apps/backend && go test -trimpath ./internal/office/dashboard ./internal/office/repository/sqlite -run '^TestWorkspaceActivity' -count=1) && (cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts) && (cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0) && (cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)",
      "ac": [
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.8",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.9"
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
(cd apps/backend && go test -trimpath ./internal/office/dashboard ./internal/office/repository/sqlite -run '^TestWorkspaceActivity' -count=1)
(cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

- Seed a blocked task with zero input waits, a task awaiting approval on a
  second board, and an idle board. Check that the first section shows both
  tasks with their own board and reason, and opens their original URLs.
- Give one task two running sessions and another only a running secondary
  session. The summary and expanded list must agree on two distinct tasks.
- Verify zero attention with running work, all boards idle, and one failed
  board read. Only a complete successful read can report that nothing needs
  attention. Retry must restore the missing board's results.
- Capture the busy and quiet views on desktop and phone in an isolated
  instance. Check keyboard and touch expansion, original task navigation,
  and that changing organizations clears prior results.

## Results

```json
[
  {
    "id": "attention-running-and-activity",
    "attempt": 1,
    "observed": "Pending boards show their state, confirmed idle boards collapse, running details recover in place, and the activity read stays scoped.",
    "revision": "98505ddbfc91832ac2fce91e5bd41d2f8ec93619 with PR fixup working-tree changes captured in the input digest",
    "digest": "3abd392ffad7a36243e1cba478b24c8e519e1fa9edf3fdaa0efd02f0fb4aa877",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-office-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-busy.png",
        "simplicity": "The task groups and board controls can be found from the picker without leaving the overview.",
        "visual": "The task and board labels remain legible and the attention and running sections have distinct headings.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-busy.png",
        "simplicity": "The overview is reachable from the phone picker and controls can be tapped in reading order.",
        "visual": "The board rows fit the narrow viewport and the attention and running sections use a single column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log": "5a08e3a938f70b2a9c1b945837ba916d9e10d7fc7a54321ed7af60d92a219ea4",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-office-go.log": "bca04a865cb1c300958c686ca33e0cdd2f058bef94fcbccd3691005d9cab26df",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log": "72d90cc77c87d7b4b25cb12815c42d67b62b25fc4740b207bd2e1f0f6935824e",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log": "e20e3aceac16d8f0c1bc896031a8faf49c1e8366cba6c7d4762c040b60475898",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log": "bb91619ea541d71439c9961b8a66792c18cf6f8ea1a26b2e7752f45899131708",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-busy.png": "496634c35f8f1b19edb98c468c78600059b6670d39552fb79b8c948b12aa6cab",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-busy.png": "a1cc506217fee422d49d0e3346c6438ff5d678b5791bb9d23f37df885c248b74"
    }
  },
  {
    "id": "attention-running-and-activity",
    "attempt": 2,
    "resolution": "The exact-head review exercised long board names and keyboard Retry recovery with distinct browser probes.",
    "observed": "At 320 CSS pixels a long workspace name made the overview 388 pixels wide. Retry left focus on the document body and the next Tab skipped the recovered task.",
    "revision": "c20b942061fd6ab6edfe18e11fccb61aebc08074",
    "digest": "3abd392ffad7a36243e1cba478b24c8e519e1fa9edf3fdaa0efd02f0fb4aa877",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/red-desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/red-phone.log",
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/focus.log",
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/phone-independent.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/red-desktop.log": "2eac98fa40f3c4c335451eb25db035a062b4c0a16bba71ab5b727e7f3d467b08",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/red-phone.log": "61509450f45f78f0975b2b85faf7b3d4d793486641c48b7fb9a2a5d707152463",
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/focus.log": "272de450f3993a9cfe7e28e2b4eefbf0c746f349c3bcfa57472668bc60a8272c",
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/phone-independent.log": "f8c9babbd00f9f1e32b369841192bb932b74555eaebee7c33a487de8f8c42029"
    }
  },
  {
    "id": "attention-running-and-activity",
    "attempt": 3,
    "resolution": "Constrained the task metadata and wrapped long workspace names. Retry returns keyboard focus to the Running disclosure before the Retry button is removed.",
    "observed": "Attention and Running stayed within the 320 CSS pixel viewport. Retry preserved expansion, and the first Tab reached a recovered task. The adjacent desktop and phone overview suites passed.",
    "revision": "c20b942061fd6ab6edfe18e11fccb61aebc08074 with the review corrections captured in the input digest",
    "digest": "b95eb0169f9469e7a8fc0e258604f14f8d3ad51cfe249382c64a5351749b2d4e",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/backend-focused.log",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/web.log",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/typecheck.log",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/phone.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/desktop-retry-focus.png",
        "simplicity": "Retry restores the list in place and the next Tab reaches a recovered task.",
        "visual": "The recovered task link has a visible keyboard focus indicator in the expanded Running section.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/phone-long-board-name.png",
        "simplicity": "Both board labels stay within the same vertical flow, and the task links remain reachable.",
        "visual": "Long names wrap inside both sections in Chrome phone emulation at 320 CSS pixels.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-review.PoOCY/backend-focused.log": "e384da4e419e864e81cfefffe139dcb42e0ad090aafa87c6524ac4d1e7c5f420",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/web.log": "f72bb882cece5037f653aea66918ba51c9230d43ff5ac8e2839ad280d2d9f73f",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/typecheck.log": "0c9406aa0375ffb469d562fdd53babfe37eae534c78ce09f078750b22b592b31",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/desktop.log": "587094da9fe4cc801e9a31d680cb207a8fb11cddf1d9847c367c14cae26a1ae7",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/phone.log": "9303ff681c7e5f190dcd1ab31e7cf8712dd7657c8966d0076206875add8b19ca",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/desktop-retry-focus.png": "f37f5892b45156e1406decacaaaa41d1f45473df98cbcdd28571373240373559",
      "/root/.cache/kdev-control/runs/kanban-overview-corrections.tAqBX/phone-long-board-name.png": "27f2e4b774081fdbb5abf2f87dce0e6d9e860157eb4f34a6a59eb34f2a6fff2f"
    }
  }
]
```

- Needs your attention lists each board's waiting preview with task title, board, recorded reason, and original task link, keeping the existing bounded per-board reads and more link. Idle board rows start collapsed. A single quiet-state message appears only after every eligible board read succeeds with no matching tasks; incomplete reads keep available tasks and expose Retry.
- Running follows attention using the shared running-task snapshot intersected with eligible Kanban boards. The summary reports distinct task and board counts; expansion loads matching task links with bounded concurrency, canonical task destinations, board identity, and cancellation on scope changes.
- The existing Office recent activity feed follows attention and running and its selector lists only eligible Kanban boards. All new headings, plural forms, empty states, partial states, and unavailable states are localized in every shipped locale.
- Desktop and phone browser scenarios cover blocked tasks without input waits, approval-stage tasks on a second board, idle-board collapse, two and secondary running sessions, running expansion by keyboard and touch, original task navigation, partial recovery, and quiet states with running work. Captures: `qa-evidence/kanban-overview/desktop-busy.png`, `desktop-quiet.png`, `phone-busy.png`, `phone-quiet.png`, and `phone-partial.png`.
- Verification: the same focused backend, web unit, lint, typecheck, i18n, documentation, and managed desktop/mobile browser runs recorded in Task 04 passed after the final changes. Unit coverage also verifies bounded running-detail concurrency, cancellation and clearing on scope changes, quiet/partial state distinctions, and the running snapshot summary. Desktop and phone captures were inspected for hierarchy, touch sizing, overflow, and recovery states.
- Follow-up review found that an open overview deferred off-board updates and its expanded list retained outdated task links. The shared running-count reader now observes the overview while open. The final desktop and phone scenarios archive tasks on two boards while expanded and verify the counts and task links update without refreshing. Five focused web suites passed (65 tests).

- Review follow-up: expanded running details refresh after an accepted count read, even when the totals stay the same. Detail Retry keeps the section open. Boards show pending and failed reads until a successful empty result can establish that they are idle. Keyboard tests navigate to the disclosure with Tab.

- The narrow-phone regression reproduces the overflow with a valid unbroken board name. The desktop regression uses Tab and Enter to retry a failed Running read, then verifies focus on the disclosure and the recovered task. Both checks failed on the reviewed commit and passed after the corrections.
