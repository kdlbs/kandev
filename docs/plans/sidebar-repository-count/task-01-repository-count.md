---
id: "01-repository-count"
specification_version: 1
title: "Count and list the repositories of a task row"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SIDEBAR-TASK-ROW-PRESENTATION-001
acceptance_criteria:
  - AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18
  - AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19
  - AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20
  - AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.21
system_design:
  - ../../specs/ui/system-design/sidebar-task-row-presentation.md
---

# Task 01: Count and list the repositories of a task row

## Summary

A row of a task with several repositories shows one name and the number of the others.
Hover and focus list all names, and the task actions menu does so where there is no hover.

## In scope

- The repository detail of the shared row and the list in its menu.
- The repository badge of the recent task switcher.
- Requirement, design and a paragraph in `docs/public/tasks-and-workflows.md`.

## Out of scope

- The board card, the task list page, the task top bar, filters and grouping.
- API, stored data and new texts.

## Acceptance

- A task with three repositories shows `cloud-app +2`, and a long name shortens before the count.
- All names are reachable by mouse, keyboard, touch and screen reader.
- A task with one repository and a list grouped by repository look as before.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers
AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18 and AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19.
UI-02 covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20.

```text
UI-01, desktop and phone
  Add the export button      +-----------+
  5m ago  cloud-app +2  <--  | cloud-app |
                             | cloud-api |
                             | cloud-web |
                             +-----------+

UI-02, phone and tablet
  Task actions                    [x]
  Add the export button
  -----------------------------------
  Repositories
  cloud-app
  cloud-api
  cloud-web
  -----------------------------------
  Pin
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/recent-task-switcher-model.test.ts",
    "apps/web/components/task/recent-task-switcher-model.ts",
    "apps/web/components/task/recent-task-switcher.tsx",
    "apps/web/components/task/task-item-content.tsx",
    "apps/web/components/task/task-item-repository.test.tsx",
    "apps/web/components/task/task-item-stats-row.tsx",
    "apps/web/components/task/task-item.tsx",
    "apps/web/components/task/task-menu-repositories.test.tsx",
    "apps/web/components/task/task-repository-names.tsx",
    "apps/web/components/task/task-switcher-context-menu.tsx",
    "apps/web/components/task/task-switcher-row.tsx",
    "apps/web/e2e/tests/task/mobile-sidebar-repository-count.spec.ts",
    "apps/web/e2e/tests/task/sidebar-repository-count-helpers.ts",
    "apps/web/e2e/tests/task/sidebar-repository-count.spec.ts",
    "apps/web/lib/recent-tasks.test.ts",
    "apps/web/lib/recent-tasks.ts",
    "apps/web/lib/sidebar/sidebar-task-repositories.ts",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "label-and-menu",
      "ac": [
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.21"
      ],
      "owner": "01-repository-count",
      "setup": "Rows of tasks with one and with three repositories, a pull request in a listed and in an unlisted repository, a list grouped by repository, a view that hides the repository, and visits of loaded and unloaded tasks.",
      "action": "Render the row, focus its label, open its menu with a mouse, on a phone and on a tablet, and build the recent task entries.",
      "expected": "Several repositories show a listed name, the count and all names. The menu lists them only without hover and only when the row shows the count. One repository and a grouped list are unchanged.",
      "check": "Run the web tests of the row, the menu, the recent task switcher and the stored visits.",
      "surfaces": []
    },
    {
      "id": "count-in-the-app",
      "ac": [
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20",
        "AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.21"
      ],
      "owner": "01-repository-count",
      "setup": "Tasks with one repository, with three, and with two of which the first has a long name, in a list that is not grouped.",
      "action": "Hover, focus and click the label on desktop, open the recent task switcher and group by repository. On the emulated phone open the task actions of each task and tap the count.",
      "expected": "UI-01 and UI-02 are shown. The count stays inside the row beside the shortened name, and a click or tap on it opens the task.",
      "check": "Run sidebar-repository-count.spec.ts and mobile-sidebar-repository-count.spec.ts, with the existing sidebar tests as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/sidebar",
        "phone/task-switcher",
        "phone/task-menu"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && for part in 1 2 3 4; do pnpm exec vitest run --shard=$part/4 || exit $?; done)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-repository-count.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-repository-count.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/task/sidebar-layout.spec.ts e2e/tests/task/sidebar-action-keyboard.spec.ts e2e/tests/task/sidebar-title-width.spec.ts e2e/tests/task/recent-task-switcher.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/task/mobile-sidebar-task-actions.spec.ts e2e/tests/task/mobile-sidebar-views.spec.ts e2e/tests/task/mobile-task-listing-display.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- Rows are memoized. The list of names keeps its identity as long as the task model is
  unchanged, so other updates do not render the row again.

## Parallelism

`sequential`

## Inputs

- [Task row requirement](../../specs/ui/requirements/sidebar-task-row-presentation.md#req-ui-sidebar-task-row-presentation-001-configurable-task-row-presentation)
  and [design](../../specs/ui/system-design/sidebar-task-row-presentation.md#several-repositories).
- `apps/web/components/kanban-card-status-strip.tsx`: how the board card counts and lists repositories.

## Results

```json
[
  {
    "id": "label-and-menu",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "c7706b66210593c948659af057a221ce86f4be0bb86e95c96286a75879efb0c1",
    "command": "cd apps/web && for part in 1 2 3 4; do pnpm exec vitest run --shard=$part/4; done\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "Rows of tasks with three repositories showed a listed name, +2 and all names on focus and in the accessible name. The menu listed them on phone and tablet, also for an archived task, and stayed as before with a mouse, with one repository, in a list grouped by repository and with the detail hidden. Recent tasks kept every name for loaded and stored visits. 37,751 web tests passed. 24 more failed on this machine the same way as on the base commit and do not touch this change.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web1.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web2.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web3.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web4.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web1.log": "d11184ef53f6f155af49e5926073213c34c154d816545f7ff065694f5a1cacd8",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web2.log": "bd940a40173df664e633a71f09f80a7a94e071f38a3f3937d534a1dd4fb4d6a7",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web3.log": "9d4e088ef80ee7c6237f4135ea3066604cdf66e0f9e8ebfa9e22df478ee42ece",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/web4.log": "2ffb2ea2de33e3dc030a9c21baf32efe671e632ff6949e4578164378242cb1dd",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/checks.log": "cd1fd27ed3a609dde5a29d82154ed138948ee6a2ab4fd5e4dc126c347c9dc4f3"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "count-in-the-app",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "c7706b66210593c948659af057a221ce86f4be0bb86e95c96286a75879efb0c1",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-repository-count.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-repository-count.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/task/sidebar-layout.spec.ts e2e/tests/task/sidebar-action-keyboard.spec.ts e2e/tests/task/sidebar-title-width.spec.ts e2e/tests/task/recent-task-switcher.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/task/mobile-sidebar-task-actions.spec.ts e2e/tests/task/mobile-sidebar-views.spec.ts e2e/tests/task/mobile-task-listing-display.spec.ts -- --retries=0",
    "observed": "The count stayed inside the row beside the shortened name. Hover and focus listed all names, and a click or tap on the label opened the task. The recent task switcher showed the same label, and grouping by repository showed none. On the phone the menu named every repository. The control files passed: 19 tests on desktop and 33 on the emulated phone. An earlier run of the desktop test stopped at the recent task switcher, because the test pressed the shortcut while a task row had the focus. The test now loads the page first.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/e2e-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/e2e-phone.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/controls-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/controls-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/e2e-desktop.log": "b6ed056fc1b750e9914ef41970fabbbddfcbe3be020ce57ad73ac4c06b6f635d",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/e2e-phone.log": "a355035dc328895fdb8b1579ab145ef327f5d4876be0c5ebeba64b085b506d56",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/controls-desktop.log": "9e5b8dbdeff784b93426c9c0168ec59acb4edc0e329b06b954dcc7111ab1f722",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/controls-phone.log": "2cb379a21c87b5db628c4bbf282a0951385c3b96cd29b4df0b6f25cba4daa0f3",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/desktop-sidebar.png": "ccaff60cb9ea1379b906df9a23e33dc8195f0bf464afa1f48ab08f381327c09a",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/phone-switcher.png": "87f0f89b9c3e44ef41d0960d51e30d9d62f17a8117330aec6ea19b59d9c39a1a",
      "~/.cache/kdev-control/runs/sidebar-repository-count/a1/phone-menu.png": "6ff84ec0434f027097ccf2fbdb311e57ae76b0b39c860e0633782a7fab76f7a7"
    },
    "verdict": "pass",
    "review": {
      "desktop/sidebar": {
        "capture": "~/.cache/kdev-control/runs/sidebar-repository-count/a1/desktop-sidebar.png",
        "simplicity_verdict": "pass",
        "simplicity": "One number behind the name. The other rows look as before.",
        "visual_verdict": "pass",
        "visual": "The list opens below the label and leaves the title of the task readable. The count stays visible beside the cut name."
      },
      "phone/task-switcher": {
        "capture": "~/.cache/kdev-control/runs/sidebar-repository-count/a1/phone-switcher.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same row with one number. No new control.",
        "visual_verdict": "pass",
        "visual": "The count stays beside the name, also when a long name moves to its own line as before."
      },
      "phone/task-menu": {
        "capture": "~/.cache/kdev-control/runs/sidebar-repository-count/a1/phone-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "A heading and one line per name above the actions. Nothing to tap.",
        "visual_verdict": "pass",
        "visual": "The names line up with the actions and a line separates them. The text is smaller and quieter than the actions."
      }
    }
  }
]
```
