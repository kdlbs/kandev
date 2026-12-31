---
id: "02-neutral-history"
specification_version: 1
title: "Show failed jobs neutrally in history"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-005.12
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Task 02: Show failed jobs neutrally in history

## Summary

History rows show "Exit 1" in a neutral badge instead of a red "Failed". Details
keep the state, exit code, command and output.

## In scope

- Neutral badge styling for failed jobs on desktop and phone.
- The exit code as the row label when it is nonzero.
- Public guidance for the row and detail labels.

## Out of scope

- Stored state, exit codes, output and retention.
- Agent states and rows in the command-wait popover.

## Acceptance

- A failed job with exit code 2 shows a neutral "Exit 2" row, and its accessible
  name still contains "Failed".
- A failed job without an exit code, or with exit code 0, shows a neutral "Failed".
- Details show neutral "Failed" and "Exit 2" badges, and the retained output.

## UI structure

Rows have one neutral badge and details have two
(AC-AGENTS-BACKGROUND-WORK-005.12).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/background-work/presentation.ts","apps/web/components/task/chat/background-work/presentation.test.ts","apps/web/components/task/chat/background-work/workload-state-badge.tsx","apps/web/components/task/chat/background-work/background-work-overview.tsx","apps/web/components/task/chat/background-work/background-work-panel.test.tsx","apps/web/e2e/tests/task/omp-background-work.spec.ts","apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts","docs/public/tasks-and-workflows.md"],"scenarios":[{"id":"neutral-exit-history","ac":["AC-AGENTS-BACKGROUND-WORK-005.12"],"owner":"02-neutral-history","setup":"a job that failed with exit code 2 and has output, and a completed job","action":"open History, reload, then open the failed job","expected":"the row shows neutral Exit 2, and details show Failed, Exit 2 and the output","check":"Vitest and managed Playwright, OMP desktop and OpenCode phone specs","surfaces":["desktop/history","desktop/detail","phone/history","phone/detail"]}]}
```

## Verification

The likely consequential failure is hiding a failure that has no exit code. The
unit test for a missing and a zero code exposes it. The commands run from the
repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/task/chat/background-work/background-work-panel.test.tsx components/task/chat/background-work/presentation.test.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/task/omp-background-work.spec.ts --project=chromium)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/task/mobile-opencode-background-work.spec.ts --project=mobile-chrome)
```

Run the shared phone spec once for both orders when they are done together.

## Files likely touched

- `apps/web/components/task/chat/background-work/presentation.ts`
- `apps/web/components/task/chat/background-work/workload-state-badge.tsx`
- `apps/web/components/task/chat/background-work/background-work-overview.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel.test.tsx`
- `apps/web/components/task/chat/background-work/presentation.test.ts`
- `apps/web/e2e/tests/task/omp-background-work.spec.ts`
- `apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

None.

## Risks

- `WorkloadStateBadge` is shared by rows and details. Only rows replace the
  label, otherwise details would show the exit code twice.

## Parallelism

`sequential`

## Inputs

- [Overview tabs and details](../../specs/agents/system-design/background-work.md#overview-tabs-and-details)
- `presentation.ts`: `workloadStateBadgeVariant` and `workloadExitStatusKey`.
- `workload-state-badge.tsx`: `WorkloadStateBadge`, also used by
  `background-work-panel.tsx` and `background-work-mobile-surface.tsx`.
- `background-work-overview.tsx`: `WorkloadCard`. Put the hidden "Failed" text
  outside the badge so that the badge text stays "Exit 2".
- `background-work-panel.test.tsx`: extend "shows the retained exit status for a
  failed job".
- `omp-background-work.spec.ts` and `mobile-opencode-background-work.spec.ts`
  expect "Failed" in the row. Change to "Exit 2".
- The command-wait fixture reports no exit code, so
  `apps/web/e2e/helpers/command-wait.ts` keeps "Failed" in its row check.

## Results

```json
[
  {
    "id": "neutral-exit-history",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "67238d8be4826f02c84ac16b00740389aa48cfae2b55e556013d0bfa2610cf9a",
    "observed": "The initial focused run found three expected regressions: failed states used destructive styling and nonzero exit rows still read Failed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md": "8161951164e134f63e4d3cf2b5f703168523df0fdb9c0a2157b36a996233fe3d"
    },
    "verdict": "fail"
  },
  {
    "id": "neutral-exit-history",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "67238d8be4826f02c84ac16b00740389aa48cfae2b55e556013d0bfa2610cf9a",
    "observed": "Five focused unit suites passed (86 tests). Desktop OMP and phone OpenCode journeys passed; both history rows show neutral Exit 2 and details preserve Failed, Exit 2, and output.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log": "5dc53135660402e911c4dc7bbf74a76ea84b54706c2e3a669fcf2aad464bc5d9",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md": "055ed7fa65dfe969506d685d50cac90330efcde2d7549c850cd9c85fd80cb780",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log": "c772035e39f40c1051da5ea6b1edda91b4a93c460c996c5ea194b243eddbac68",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log": "821936c0fbb1c0108e86cb35fcd12f17d635963ff1df0f3878b4fb22a1260227",
      "apps/web/.pr-assets/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png": "fabcc0318514f2a59a3d339427a06a6cb90168cc14ad246155d4192fef69e34f",
      "apps/web/.pr-assets/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png": "768002d87afba9c61903034fb96f96bfb42584e541d933658b53405159cbec62",
      "apps/web/.pr-assets/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png": "4ba1fa8a6e3296e5c4026e83878b34e747a65ebb09afe8057e23a99f60a53b35",
      "apps/web/.pr-assets/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png": "8190ff3f1b3778c8428c598cff30f4ea1ac10ca864c6709360910c2ffa719e2c"
    },
    "verdict": "pass",
    "resolution": "Made failed badges neutral, used the existing exit label in rows with nonzero codes, retained Failed in accessible names and kept separate state/code badges in details; reran both journeys.",
    "review": {
      "desktop/history": {
        "capture": "apps/web/.pr-assets/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each history row uses a single state or exit label.",
        "visual_verdict": "pass",
        "visual": "The neutral Exit 2 badge aligns with the completed row without red failure styling."
      },
      "desktop/detail": {
        "capture": "apps/web/.pr-assets/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "Details retain separate Failed and Exit 2 badges above the output.",
        "visual_verdict": "pass",
        "visual": "Both neutral badges and the retained output are readable in the detail surface."
      },
      "phone/history": {
        "capture": "apps/web/.pr-assets/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed row communicates the exit code in one badge and retains its row action.",
        "visual_verdict": "pass",
        "visual": "The neutral Exit 2 badge fits the phone row with clear title and kind labels."
      },
      "phone/detail": {
        "capture": "apps/web/.pr-assets/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail header keeps Failed and Exit 2 distinct and shows retained output.",
        "visual_verdict": "pass",
        "visual": "The phone detail has readable controls, badges, command, and output without clipping."
      }
    }
  }
]
```
