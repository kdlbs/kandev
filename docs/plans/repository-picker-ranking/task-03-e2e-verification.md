---
id: "03-e2e-verification"
specification_version: 1
title: "Desktop and mobile Playwright verification"
status: done
wave: 3
depends_on:
  - "02-frontend-ranking-and-picker-ui"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-REPO-PICKER-RANKING-001
  - REQ-TASKS-REPO-PICKER-RANKING-002
  - REQ-TASKS-REPO-PICKER-RANKING-003
  - REQ-TASKS-REPO-PICKER-RANKING-004
acceptance_criteria:
  - AC-TASKS-REPO-PICKER-RANKING-001.1
  - AC-TASKS-REPO-PICKER-RANKING-001.2
  - AC-TASKS-REPO-PICKER-RANKING-001.3
  - AC-TASKS-REPO-PICKER-RANKING-001.5
  - AC-TASKS-REPO-PICKER-RANKING-002.1
  - AC-TASKS-REPO-PICKER-RANKING-002.2
  - AC-TASKS-REPO-PICKER-RANKING-002.3
  - AC-TASKS-REPO-PICKER-RANKING-002.4
  - AC-TASKS-REPO-PICKER-RANKING-003.1
  - AC-TASKS-REPO-PICKER-RANKING-003.2
  - AC-TASKS-REPO-PICKER-RANKING-003.3
  - AC-TASKS-REPO-PICKER-RANKING-003.4
  - AC-TASKS-REPO-PICKER-RANKING-004.3
  - AC-TASKS-REPO-PICKER-RANKING-004.4
system_design:
  - ../../specs/tasks/system-design/repository-picker-ranking.md
---

# Task 03: Desktop and mobile Playwright verification

## Summary

Extend the desktop mixed-repository, Add Workspace Sources, and mobile
mixed-repository Playwright E2E suites to verify end-to-end recency recording,
reload persistence, unified local+remote interleaving, managed-clone exclusion
from `Local`, relevance-ranked search, and phone bottom-sheet ergonomics.

## In scope

- Extend `apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts` to
  verify:
  - Creating a task with a remote repository promotes it above unused local
    repositories in `All sources`, does not duplicate its managed clone as a
    `Local` row (using the E2E harness's real temp `homeDir` / clone basepath),
    and survives a full page reload.
  - Cancelled task creation does not promote a selected draft repository.
  - Searching `kandev` ranks exact/prefix repository names ahead of path-only
    matches without leaking managed clones or Kandev task worktrees.
  - Filtering to `Local` or a remote provider preserves ranked order and
    existing URL paste / error states.
- Extend `apps/web/e2e/tests/task/add-workspace-sources.spec.ts` to verify that
  attaching a repository to an existing task through Add Workspace Sources
  promotes that repository in subsequent picker opens, with all ranked rows
  and footer actions visible inside the dialog (`AC-001.5`, `AC-003.1`).
- Extend `apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts` to
  verify the repository popover remains unclipped in New Subtask (`AC-001.5`).
- Extend `apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts` and
  `mobile-create-subtask-mixed-repositories.spec.ts` to verify the phone picker
  sheets remain inside the viewport and do not break drawer scrolling.
- Extend `apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts`
  (`mobile-chrome`) to verify the same unified ranked list and managed-clone
  hygiene inside the phone `MobilePickerSheet`, asserting `>= 44px` option hit
  targets, internal scroll containment, and zero document horizontal overflow.

## Out of scope

- Changing production backend or frontend code outside defect fixes revealed by
  E2E runs.
- Adding unrelated non-picker E2E flows.

## Acceptance

- Desktop Playwright proves unified cross-source recency promotion across both
  New Task creation and Add Workspace Sources attachment, reload persistence,
  non-recording on cancel, exclusion of managed clones from `Local`, and
  relevance-first search. Add Workspace Sources and New Subtask also expose the
  full repository popover without clipping it against their dialogs.
- Mobile Playwright (`mobile-chrome`) proves identical ranking order inside the
  bottom sheet with `>= 44px` touch targets and zero horizontal overflow.

## ASCII UI preview

See `UI-01` (desktop popover) and `UI-02` (phone bottom sheet) in
[plan.md](plan.md#ascii-ui-preview) (`AC-TASKS-REPO-PICKER-RANKING-001.1`,
`001.5`, `002.1`, `002.3`, `002.4`, `004.3`).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/add-workspace-sources.spec.ts",
    "apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts",
    "apps/web/e2e/helpers/repository-picker-recency.ts",
    "apps/web/e2e/helpers/workspace-source-picker.ts",
    "apps/web/components/task/add-workspace-sources/add-workspace-sources-dialog.tsx",
    "apps/web/components/task/new-subtask-dialog.tsx",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-repository-picker-results.tsx",
    "apps/web/components/task-create-dialog-repository-picker-ranking.ts"
  ],
  "scenarios": [
    {
      "id": "desktop-unified-recency-and-search",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.1",
        "AC-TASKS-REPO-PICKER-RANKING-001.2",
        "AC-TASKS-REPO-PICKER-RANKING-001.3",
        "AC-TASKS-REPO-PICKER-RANKING-002.1",
        "AC-TASKS-REPO-PICKER-RANKING-002.2",
        "AC-TASKS-REPO-PICKER-RANKING-002.3",
        "AC-TASKS-REPO-PICKER-RANKING-003.1",
        "AC-TASKS-REPO-PICKER-RANKING-003.2",
        "AC-TASKS-REPO-PICKER-RANKING-003.3",
        "AC-TASKS-REPO-PICKER-RANKING-003.4",
        "AC-TASKS-REPO-PICKER-RANKING-004.3",
        "AC-TASKS-REPO-PICKER-RANKING-004.4"
      ],
      "owner": "03-e2e-verification",
      "setup": "Build web and backend binaries and seed real local repositories, a provider-backed managed clone inside the harness clone basepath, and eligible remote repositories.",
      "action": "Create a task using a remote repository, cancel a second draft picking another repo, reload the page, open + Add Repository/Folder in All sources, inspect initial order, then type 'kandev'.",
      "expected": "The used remote repository ranks ahead of unused local repositories after reload without duplicating as a Local managed-clone row; the cancelled draft repo is not promoted; searching 'kandev' puts exact/prefix matches first without managed-clone path noise.",
      "check": "Run Playwright desktop chromium project on create-task-mixed-repositories.spec.ts and inspect captured desktop screenshot.",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "desktop-attach-workspace-sources-recency",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.5",
        "AC-TASKS-REPO-PICKER-RANKING-003.1"
      ],
      "owner": "03-e2e-verification",
      "setup": "Open an existing idle task with Add Workspace Sources available and multiple local/remote repositories.",
      "action": "Attach an unranked repository via Add Workspace Sources, reopen the repository picker, and open the New Subtask repository popover.",
      "expected": "The newly attached repository moves to the top of the repository picker in that workspace; Add Workspace Sources and New Subtask show the complete popover without clipping ranked rows or footer actions against their dialogs.",
      "check": "Run Playwright desktop chromium project on add-workspace-sources.spec.ts and create-subtask-mixed-repositories.spec.ts; inspect the picker captures.",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "phone-unified-picker-parity",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.1",
        "AC-TASKS-REPO-PICKER-RANKING-001.5",
        "AC-TASKS-REPO-PICKER-RANKING-002.1",
        "AC-TASKS-REPO-PICKER-RANKING-002.3",
        "AC-TASKS-REPO-PICKER-RANKING-002.4",
        "AC-TASKS-REPO-PICKER-RANKING-004.3"
      ],
      "owner": "03-e2e-verification",
      "setup": "Use mobile-chrome Pixel 5 viewport with mixed local and remote repositories and prior usage history.",
      "action": "Open the New Task picker bottom sheet, verify ranked order and search, then open the New Subtask repository sheet and Add Workspace Sources picker on phone.",
      "expected": "Phone sheets fit within the viewport without clipping, preserve their inner scroll regions, show the same ranked New Task list without managed-clone duplicates, keep every option >= 44px high, and have zero document horizontal overflow.",
      "check": "Run Playwright mobile-chrome project on mobile-create-task-mixed-repositories.spec.ts, mobile-create-subtask-mixed-repositories.spec.ts, and mobile-add-workspace-sources.spec.ts; inspect the phone picker captures.",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

Highest-risk end-to-end failure: stale production web build hiding frontend
ranking changes, or boot hydration race overwriting live WS recency after
reload. Always rebuild web and backend before running Playwright, and inspect
both desktop and phone captures per the UI review guide.

```bash
set -euo pipefail
make build-web
make build-backend
(cd apps/web/e2e && pnpm exec playwright test --project=chromium tests/task/create-task-mixed-repositories.spec.ts tests/task/add-workspace-sources.spec.ts)
(cd apps/web/e2e && pnpm exec playwright test --project=chromium tests/task/create-subtask-mixed-repositories.spec.ts)
(cd apps/web/e2e && pnpm exec playwright test --project=mobile-chrome tests/task/mobile-create-task-mixed-repositories.spec.ts tests/task/mobile-create-subtask-mixed-repositories.spec.ts tests/task/mobile-add-workspace-sources.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/add-workspace-sources.spec.ts`
- `apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts`
- `apps/web/e2e/helpers/repository-picker-recency.ts`
- `apps/web/e2e/helpers/workspace-source-picker.ts`

## Dependencies

- `02-frontend-ranking-and-picker-ui`

## Risks

- Rebuilding both web and backend is mandatory before running Playwright against
  the production Go-served bundle.
- Mobile E2E must let the `mobile-chrome` project supply the Pixel 5 device
  configuration without per-test overrides.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/repository-picker-ranking.md`
- `docs/specs/tasks/system-design/repository-picker-ranking.md`
- `apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/add-workspace-sources.spec.ts`
- `apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts`
- `apps/web/e2e/helpers/workspace-source-picker.ts`

## Results

Attempt 2 reruns the production web/backend build and desktop plus Pixel 5 Playwright flows against the corrected implementation. Build, desktop Chromium (6 passed), mobile-chrome (1 passed), full web lint, direct TypeScript, E2E sleep lint, docs validation, spec lint, formatting, and diff checks pass. Reviewed desktop and phone captures show the expected ranked list, usable controls, fixed actions, internal scrolling, and no phone horizontal overflow.



Round 3 reproduces and fixes the Add Workspace Sources desktop clipping, retaining the inner scroll container. The production web/backend build passes; the rebuilt desktop Chromium run passes 7 cases, and the current Pixel 5 run passes all 3 New Task, New Subtask, and Add Workspace Sources cases. A failed phone attempt caused by an existing native-option visibility assertion is preserved as attempt 3; the corrected phone run is attempt 4. Desktop and phone captures are visually reviewed. Specification and diff gates ran as `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check`; all passed.

```json
[
  {
    "id": "desktop-unified-recency-and-search",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "854b0c0eb5687f176dbc54982ba60d7b09c891e602db63fcf741f58f29ca8053",
    "observed": "The desktop flow creates a task from local and remote rows, records remote repository use, survives reload, keeps managed clones and task worktrees out of Local, leaves cancelled drafts unrecorded, orders exact/prefix kandev matches ahead of path matches, and preserves local/provider filters. A Chromium run covering the mixed picker, workspace-source attachment, and adjacent remote repository suite also passes URL paste and provider-error recovery in 15 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-after-fixture-refactor.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-captured.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-build-and-e2e.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-lint-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-typecheck-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-e2e-format-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-docs-handoff-check.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The picker keeps one search field, one source filter, and one ranked results list.",
        "visual_verdict": "pass",
        "visual": "The recently used remote sits between the selected workspace repo and unused local repos; exact and prefix search matches appear first without internal paths."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-after-fixture-refactor.log": "32921253e4d349a2a7ce3acfbb405f16f3b2854a4df236788a32f86b2bd50514",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png": "ce8849293a80a3dd9ef0e456d055dba90eb0f8342c4695051c3442aa9c953599",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png": "2a525500a853163e8419b2586d65c697ba2bc7952f9034be811db3acf6357290",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-captured.log": "ca0c2079b70010f742243d6b7045fc4d1fab8cdfcbe25129d62e9cc471bebd84",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-build-and-e2e.log": "9c53a3e02fd6bc7192e9fa6a3a04919320913a58fec9bd0ccd9b06375f48eaa5",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-lint-final.log": "7e2a9da03e2ab50993ad0eba15915d4c91d98fbca32aa9d0d7eb5857c57164fd",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-typecheck-final.log": "8eef21c312a43b70a05193d92411c9e343033dbfb3299c0f65c7b01867b2fe82",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-web-e2e-format-final.log": "e059229a0b7b3130496cd03e6be68bb592e8630d96ce5d5887732bfc973d82ea",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-docs-handoff-check.log": "b4aca430052020496af27ed5fd06428ac53be05716d90bd4a6999c74b89f2d8c"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-attach-workspace-sources-recency",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "854b0c0eb5687f176dbc54982ba60d7b09c891e602db63fcf741f58f29ca8053",
    "observed": "Attaching a repository through Add Workspace Sources records its ID in user/workspace recent-use history, and the next picker open places that repository first.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-after-fixture-refactor.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/add-workspace-sources--workspace-source-repository-picker-recent.png"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/add-workspace-sources--workspace-source-repository-picker-recent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The source picker keeps the existing attachment actions and a compact ranked repository list.",
        "visual_verdict": "pass",
        "visual": "The repository just attached appears first in the next Add Workspace Sources picker."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-after-fixture-refactor.log": "32921253e4d349a2a7ce3acfbb405f16f3b2854a4df236788a32f86b2bd50514",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-desktop-final-captures/add-workspace-sources--workspace-source-repository-picker-recent.png": "31262418075e909f64a8f0dfff5610497371c5be46572313d1719eb35b73d421"
    },
    "verdict": "pass"
  },
  {
    "id": "phone-unified-picker-parity",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "854b0c0eb5687f176dbc54982ba60d7b09c891e602db63fcf741f58f29ca8053",
    "observed": "The Pixel 5 bottom sheet shows the same ranked local/remote order after reload, hides managed clone and task worktree paths, keeps all picker rows at least 44px high, scrolls inside the results pane, and has no document horizontal overflow during search.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-mobile-final-after-fixture-refactor.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-mobile-final-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png"
    ],
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-mobile-final-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom sheet keeps the repository tabs, search/filter controls, scrollable results, and create action visible as distinct controls.",
        "visual_verdict": "pass",
        "visual": "The recent remote is interleaved with local repositories; rows meet the touch-height check and scroll within the sheet without horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-mobile-final-after-fixture-refactor.log": "63ed689a6b62854f992dc47d18170f16a5e16bcad0f8cf209a79cff158e2e8d2",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-03-mobile-final-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png": "7b8db0a4058c8abad87cafc74208b6ab1481931201d3ac828ab65ec60cab9474"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-unified-recency-and-search",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "bb717e05f121000e59573e73db90de40b12cd36057545ec3a8e882968aa1aaad",
    "observed": "After rebuilding web and backend, desktop Chromium passes all 6 selected cases for mixed repository selection, task creation/recency, reload persistence, managed-clone/worktree filtering, relevance ordering, and workspace-source flows. The inspected capture shows the ranked picker and search results with no internal paths exposed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.build.qhayrSOO.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.eoR4tXjk.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.76aiACVr.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.docs-check.t2uDDGL8.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.docs-check.zO85pRni.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.format-check.CD9i9dVt.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/review-correction-final-checks.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.build.qhayrSOO.log": "ce1b922a452ee9e4ba2314f5cad1e7b59128bcf6304753e2e7e1c55eacfba227",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.eoR4tXjk.log": "90edb868460ae317ba63dcbc471230af8ae522ff91b74583b1879c20880f90bf",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png": "b34c2473196a68f2086e1e827155d1ed5d5a4e4fdac8a92433efc7550d951610",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png": "6b961460155aba962f1a361754b58aa0839f6aa44b5bbe9fa56de76e01d6e871",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log": "ea9e3d3d3796241d654c2215ba77ef596182fb4372617d356eec7c97ec42b115",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log": "755342169a786c7e4abb3ddbe97474b48888fd8e5f853b394f0a8c5c60d55d22",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.76aiACVr.log": "57a58a5bab580a412bbcfc45d0410103cb9d46f5d236c86ce66506c31ec916e7",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.docs-check.t2uDDGL8.log": "7bf127a1dc9e28e7f43cec7784a2fae44b4d62b655be4eac2189bb73d06d693c",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.docs-check.zO85pRni.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.format-check.CD9i9dVt.log": "5d4086443a5261759d699af10b93c391279f995025a62e7616a17340b5f108f7",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/review-correction-final-checks.txt": "3d23a73752ca8d49dba2ad13a5d57ec2dbd816490b8b898d5fd89cbd5f6a8e12"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The picker keeps one search field, one source filter, and one ranked results list.",
        "visual_verdict": "pass",
        "visual": "The ranked list is readable, recent remote and local sources are interleaved, and exact/prefix search matches are easy to scan."
      }
    }
  },
  {
    "id": "desktop-attach-workspace-sources-recency",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "bb717e05f121000e59573e73db90de40b12cd36057545ec3a8e882968aa1aaad",
    "observed": "The desktop Add Workspace Sources flow passes in the 6-case Chromium run. Attaching a repository records its recent use and the next picker open places it first.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.eoR4tXjk.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/add-workspace-sources--workspace-source-repository-picker-recent.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.eoR4tXjk.log": "90edb868460ae317ba63dcbc471230af8ae522ff91b74583b1879c20880f90bf",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/add-workspace-sources--workspace-source-repository-picker-recent.png": "cf1341e27525e4bf3e80e4212835f559f5a2bd0e399cfc66d8f5ed19a2306611"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-desktop-captures/add-workspace-sources--workspace-source-repository-picker-recent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The source picker retains its attachment actions with a compact ranked repository list.",
        "visual_verdict": "pass",
        "visual": "The repository just attached appears first in the next Add Workspace Sources picker."
      }
    }
  },
  {
    "id": "phone-unified-picker-parity",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "bb717e05f121000e59573e73db90de40b12cd36057545ec3a8e882968aa1aaad",
    "observed": "The Pixel 5 mobile-chrome run passes (1 case). The inspected bottom sheet retains the tabs, search/source controls and create action, scrolls inside results, keeps row targets at least 44 px, and has no document horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.build.qhayrSOO.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.rlCS4FYd.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-mobile-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.76aiACVr.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.build.qhayrSOO.log": "ce1b922a452ee9e4ba2314f5cad1e7b59128bcf6304753e2e7e1c55eacfba227",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.e2e.rlCS4FYd.log": "a45002ad7bcbbf426477a7a805b0f5e66e2d1a4e5245efbf211103a1cfdde149",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-mobile-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png": "4d41d9b352652c31345d12308e213e616853fa754e228d21a4aa98f2ab5ef2fc",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log": "ea9e3d3d3796241d654c2215ba77ef596182fb4372617d356eec7c97ec42b115",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log": "755342169a786c7e4abb3ddbe97474b48888fd8e5f853b394f0a8c5c60d55d22",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.76aiACVr.log": "57a58a5bab580a412bbcfc45d0410103cb9d46f5d236c86ce66506c31ec916e7"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/task-03-mobile-captures/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom sheet keeps tabs, search/filter controls, scrollable results, and the create action as distinct controls.",
        "visual_verdict": "pass",
        "visual": "The unified list fits the phone sheet; rows remain touchable and results scroll without horizontal overflow."
      }
    }
  },
  {
    "id": "desktop-unified-recency-and-search",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "00ccfed85642f9cb2378c7ea875a0e26e72ffee9b05e3a5423380b22c74cefaf",
    "observed": "After the production web/backend rebuild, the current desktop Chromium suite passes all 7 selected cases. The inspected capture preserves ranked interleaving, search relevance, and managed-clone/worktree exclusion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-build-and-e2e.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-no-build-e2e-after-mobile-check.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "New Task presents one ranked local/remote list with the existing search and source filter.",
        "visual_verdict": "pass",
        "visual": "The recently used remote is interleaved with local choices; search matches are readable and internal clone paths stay hidden."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-build-and-e2e.log": "d789272f8f382bb43638759a33f63e062a42e393bd833ac488a6c7caa7c883d0",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-no-build-e2e-after-mobile-check.log": "ec617030c6d133576155d1ba0c8b18540b60aec2c57d81e8633b2b864bca8cd9",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-task-mixed-repositories--desktop-repository-picker-ranked-after-reload.png": "ecae5cf579eccd21a053d1418158f5ddf3f28faab7d96b7f69a3629f10190e4d",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-task-mixed-repositories--desktop-repository-picker-kandev-search.png": "7661b328561866b503fc149c76d5b8e98b327a868dc4427c66fbae5312ee9126"
    },
    "verdict": "pass",
    "resolution": "Reopened the E2E work order for the reviewed desktop and phone picker hosts. Reproduced Add Workspace Sources clipping, changed its desktop DialogContent to overflow-visible while retaining the inner overflow-y-auto scroller, and added viewport/ancestor clipping checks to Add Workspace Sources and New Subtask on desktop and phone."
  },
  {
    "id": "desktop-attach-workspace-sources-recency",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "00ccfed85642f9cb2378c7ea875a0e26e72ffee9b05e3a5423380b22c74cefaf",
    "observed": "The desktop Add Workspace Sources flow records the attached repository and moves it to the top on the next picker open. The regression verifies two complete rows, visible Create Repository footer, no clipping ancestor, and overflow-y:auto on the dialog inner scroll container. New Subtask also passes its unclipped layout check.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix-error-context.md",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-build-and-e2e.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-no-build-e2e-after-mobile-check.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/add-workspace-sources--workspace-source-repository-picker-recent.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-subtask-mixed-repositories--new-subtask-repository-picker-unclipped.png"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/add-workspace-sources--workspace-source-repository-picker-recent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The picker keeps search, source filter, ranked rows, and its create action in a compact surface; the dialog keeps its inner scrolling region.",
        "visual_verdict": "pass",
        "visual": "Both ranked rows and the Create new repository footer are fully visible below the dialog border, and the New Subtask popover fits within its dialog."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix.log": "a11d50578471db6632e4a971bf0e9d6ab10bcae74409ccd89444dc75ca1896b7",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix.png": "2b95ff2bb398a0883c66ae798e82d851dc5ee1b8618482e4cd8fda86bcc25ddc",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/red/add-workspace-sources-pre-fix-error-context.md": "34932a532bcd23b8d297b041ab335ddcbf76cb51adcaaeca638f7d376e9ec162",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-build-and-e2e.log": "d789272f8f382bb43638759a33f63e062a42e393bd833ac488a6c7caa7c883d0",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-no-build-e2e-after-mobile-check.log": "ec617030c6d133576155d1ba0c8b18540b60aec2c57d81e8633b2b864bca8cd9",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/add-workspace-sources--workspace-source-repository-picker-recent.png": "c6ed3943d1eef0b66f4333fc144b69b2cd24a0f0d07230a8f7fc1ff7f266df47",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/desktop-captures-final/create-subtask-mixed-repositories--new-subtask-repository-picker-unclipped.png": "7782922f124f2eae0af68e461ec8c766d9ee4f7ed29414c9ae5f67d59f340217"
    },
    "verdict": "pass",
    "resolution": "The pre-fix helper reproduced the reviewed clipping. Changing the desktop dialog to overflow-visible exposes the full popover while the dedicated inner overflow-y-auto container remains intact; both desktop host flows pass in the rebuilt suite."
  },
  {
    "id": "phone-unified-picker-parity",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "0f09abf8edfefe4dcabbdafa46db7edc6122902e4e41eb2c2cc48e4f4e4593f8",
    "observed": "The phone New Task and New Subtask cases passed and the Add Workspace Sources picker passed its unclipped-surface guard, but the flow failed on an existing assertion that a native select option itself be visible. The test setup also logged a caught optional GitLab mock reset 503; the Playwright failure points to the option visibility assertion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-pre-fix-e2e.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-pre-fix/mobile-add-workspace-sources--mobile-add-workspace-repository-picker-unclipped.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-pre-fix/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-pre-fix-e2e.log": "18cdee782f9c2e481c445718766c5ecaba9ae8f6399e6aad94e593fa8c3989f4",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-pre-fix/mobile-add-workspace-sources--mobile-add-workspace-repository-picker-unclipped.png": "d5d226ca2e3cde55889d6db849305653bdf2576b51823d29c0c2f15ffd4d54db",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-pre-fix/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png": "4016129bc0321ef211d9cb55cc677a05be06e2e3008367bc1c009148f6c3a35a"
    },
    "verdict": "fail",
    "resolution": "Replaced the native-option visibility expectation with checks for the visible source select, its all-sources value, and the available Local option. The corrected suite is recorded as attempt 4."
  },
  {
    "id": "phone-unified-picker-parity",
    "attempt": 4,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "00ccfed85642f9cb2378c7ea875a0e26e72ffee9b05e3a5423380b22c74cefaf",
    "observed": "The current mobile-chrome Pixel 5 suite passes all 3 cases. New Task retains unified recency order, >=44 px targets, internal scrolling, and zero document horizontal overflow; Add Workspace Sources retains its single drawer scroll owner and complete picker actions; New Subtask repository selection persists in order. All three picker surfaces pass the viewport/ancestor clipping check.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-build-noop-e2e-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-add-workspace-sources--mobile-add-workspace-repository-picker-unclipped.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png"
    ],
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone picker keeps fixed heading and source controls, a single internally scrolling result list, and a reachable create action.",
        "visual_verdict": "pass",
        "visual": "Add Workspace Sources and New Subtask sheets fit inside the Pixel 5 viewport; New Task retains its interleaved list, internal scroll, and fixed footer."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-build-noop-e2e-final.log": "1d1c06697779c50046034d8f5addc245b9e730b9297fdcd26dc2b82e3eb381d9",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-add-workspace-sources--mobile-add-workspace-repository-picker-unclipped.png": "0f92186a5801565b2604a08ad279b1b6e2e31154167964824dbb4d29de2a3d38",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png": "eaf2bc4fa75c86429479e6516ef9145c16dac648c7a17abc1337902a46ddca2e",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/mobile-captures-final/mobile-create-task-mixed-repositories--mobile-repository-picker-ranked-after-reload.png": "b2a98fb31653d21953ec33ca36cd0499612960bf76e6f2805bd54c6a55b2d036"
    },
    "verdict": "pass",
    "resolution": "The corrected source-filter assertion now checks the native select control and available Local option without treating an option as a separately visible element. All three phone flows pass and their captures were visually inspected."
  }
]
```
