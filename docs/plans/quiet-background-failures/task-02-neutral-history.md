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

## UI mocks

`UI-02: Background job history` shows one neutral badge per row and separate
Failed and exit-code badges in details (AC-AGENTS-BACKGROUND-WORK-005.12).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/background-work/presentation.ts",
    "apps/web/components/task/chat/background-work/presentation.test.ts",
    "apps/web/components/task/chat/background-work/workload-state-badge.tsx",
    "apps/web/components/task/chat/background-work/background-work-overview.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
    "apps/web/e2e/tests/task/omp-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "neutral-exit-history",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-005.12"],
      "owner": "02-neutral-history",
      "setup": "a job that failed with exit code 2 and has output, and a completed job",
      "action": "open History, reload, then open the failed job",
      "expected": "the row shows neutral Exit 2, and details show Failed, Exit 2 and the output",
      "check": "Vitest and managed Playwright, OMP desktop and OpenCode phone specs",
      "surfaces": [
        "desktop/history",
        "desktop/detail",
        "phone/history",
        "phone/detail"
      ]
    }
  ]
}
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
  },
  {
    "id": "neutral-exit-history",
    "attempt": 3,
    "revision": "f6e8a47bfa2248c74756ca6ea1416cf0bcaf04f3",
    "digest": "90d4bac4dc82c94cc6977d94b40ca1f8ffa0303a75ed799ffca3b9d71c15bd7d",
    "observed": "History rows showed neutral Exit 2 before and after reload. Details showed Failed, Exit 2 and the output, on desktop and phone. The desktop journey also passed in the dark theme.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log": "d99c86d0d89b2a9f9480d4a736c340f7c9d5b88d3fb049ed4a0c512bfa091375",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png": "fbe7127d29a99884e21b648e435c55d0d8936227e89ccb6360a6565f29cf0a23",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png": "571abb03918979e947fd0207cb04f619d807a123c2a5637aa79361986dd49647",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png": "615c691dcc15ab9bd5492584f28c49e0ee7723dfb0a3ba5eec5e997a9af42ca0",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png": "86f0ad34486069444ac1c840f86bacc70a6bad1fdd4cf6364b7aa670e4f62a05"
    },
    "verdict": "pass",
    "resolution": "Rechecked after the QA changes to shared documents. History code is unchanged.",
    "review": {
      "desktop/history": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each row has one label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 has the same neutral badge as Completed. It matches UI-02."
      },
      "desktop/detail": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code and output are visible together.",
        "visual_verdict": "pass",
        "visual": "The three badges align and stay neutral. It matches UI-02."
      },
      "phone/history": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each row has one label and one action.",
        "visual_verdict": "pass",
        "visual": "The badge fits beside the title without wrapping."
      },
      "phone/detail": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code, command and output are on one screen.",
        "visual_verdict": "pass",
        "visual": "Badges are neutral and nothing is clipped."
      }
    }
  },
  {
    "id": "neutral-exit-history",
    "attempt": 4,
    "revision": "83f0b9e012af876e39d1a579c7c14873cf63285f-dirty",
    "digest": "ac6a77e6a0aed26d1134a5e5d308fce1d3758e479b6231014e27acb2676a4dea",
    "observed": "The only scenario-input change removes the mock source and its links. Existing unit and browser evidence still matches the preserved UI-02 description; production code and UI expectations did not change.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log": "d99c86d0d89b2a9f9480d4a736c340f7c9d5b88d3fb049ed4a0c512bfa091375",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png": "fbe7127d29a99884e21b648e435c55d0d8936227e89ccb6360a6565f29cf0a23",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png": "571abb03918979e947fd0207cb04f619d807a123c2a5637aa79361986dd49647",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png": "615c691dcc15ab9bd5492584f28c49e0ee7723dfb0a3ba5eec5e997a9af42ca0",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png": "86f0ad34486069444ac1c840f86bacc70a6bad1fdd4cf6364b7aa670e4f62a05"
    },
    "verdict": "pass",
    "resolution": "Removed the mock source from the PR and scenario inputs. Reused the passing code and viewport evidence because production behavior and UI expectations are unchanged.",
    "review": {
      "desktop/history": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each row has one label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 has the same neutral badge as Completed. It matches UI-02."
      },
      "desktop/detail": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-omp-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code and output are visible together.",
        "visual_verdict": "pass",
        "visual": "The three badges align and stay neutral. It matches UI-02."
      },
      "phone/history": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each row has one label and one action.",
        "visual_verdict": "pass",
        "visual": "The badge fits beside the title without wrapping."
      },
      "phone/detail": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code, command and output are on one screen.",
        "visual_verdict": "pass",
        "visual": "Badges are neutral and nothing is clipped."
      }
    }
  },
  {
    "id": "neutral-exit-history",
    "attempt": 5,
    "revision": "7a42c3ad8353a2c9136f65de44a8faffa423886d",
    "digest": "ac6a77e6a0aed26d1134a5e5d308fce1d3758e479b6231014e27acb2676a4dea",
    "observed": "Focused background-work unit suites and web typecheck pass; 9 desktop and 6 phone journeys pass, including neutral Exit 2 rows and retained failed details.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png": "681b11fec3b921c4832dffbb3edb993cfc61f3abbf7aeb34d0afc8c26b53653a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png": "67efb1c3d216c1945c1be6da35e07cae5af9dc3a45f4739536c6be0281d5c9a6",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png": "615c691dcc15ab9bd5492584f28c49e0ee7723dfb0a3ba5eec5e997a9af42ca0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png": "86f0ad34486069444ac1c840f86bacc70a6bad1fdd4cf6364b7aa670e4f62a05"
    },
    "verdict": "pass",
    "resolution": "Attempts 1-4 are preserved. Attempt 4 proof was deleted by an unrelated disk cleanup; reran these checks on the current head.",
    "review": {
      "desktop/history": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each history row has one outcome label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 uses the neutral badge style."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code and output are visible together.",
        "visual_verdict": "pass",
        "visual": "Failed and Exit 2 badges remain neutral above the retained output."
      },
      "phone/history": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each history row has one outcome label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 fits beside the job title in a neutral badge."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code, command and output are visible together.",
        "visual_verdict": "pass",
        "visual": "Failed and Exit 2 remain neutral and the output is readable."
      }
    }
  },
  {
    "id": "neutral-exit-history",
    "attempt": 6,
    "revision": "dae6a1d0e541faea57a26b2c9584be8d9d27cc04-dirty",
    "digest": "7de5ef3beb6f7b55de69ebff3c95ecbc2b4017e89ceae1d6a3256be6c6bc64a1",
    "observed": "Reused the passing focused unit, typecheck, and desktop/phone journey evidence from attempt 5 at 7a42c3ad. The product code and scenario-specific inputs are unchanged; the current package adds a separate mobile shrink-drawer test order.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png": "681b11fec3b921c4832dffbb3edb993cfc61f3abbf7aeb34d0afc8c26b53653a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png": "67efb1c3d216c1945c1be6da35e07cae5af9dc3a45f4739536c6be0281d5c9a6",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png": "615c691dcc15ab9bd5492584f28c49e0ee7723dfb0a3ba5eec5e997a9af42ca0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png": "86f0ad34486069444ac1c840f86bacc70a6bad1fdd4cf6364b7aa670e4f62a05"
    },
    "verdict": "pass",
    "resolution": "The shared plan metadata changed to document the approved CI-only test fix. Reused attempt 5 evidence because none of this scenario’s source inputs or expected UI behavior changed.",
    "review": {
      "desktop/history": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each history row has one outcome label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 uses the neutral badge style."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/omp-background-work-eval-failed-and-task-jobs-keep-their-own-title-and-outcome--omp-failed-job-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code and output are visible together.",
        "visual_verdict": "pass",
        "visual": "Failed and Exit 2 badges remain neutral above the retained output."
      },
      "phone/history": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-history-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each history row has one outcome label.",
        "visual_verdict": "pass",
        "visual": "Exit 2 fits beside the job title in a neutral badge."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--failed-job-detail-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, code, command and output are visible together.",
        "visual_verdict": "pass",
        "visual": "Failed and Exit 2 remain neutral and the output is readable."
      }
    }
  }
]
```
