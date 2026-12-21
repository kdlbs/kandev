---
id: "01-repository-chip-reopen"
specification_version: 1
title: Preserve repository chip identity after reopening
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-001
  - REQ-TASKS-MIXED-REPOSITORIES-004
  - REQ-TASKS-MIXED-REPOSITORIES-005
  - REQ-TASKS-REPO-ORDER-002
acceptance_criteria:
  - AC-TASKS-MIXED-REPOSITORIES-001.3
  - AC-TASKS-MIXED-REPOSITORIES-004.3
  - AC-TASKS-MIXED-REPOSITORIES-005.3
  - AC-TASKS-REPO-ORDER-002.5
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/tasks/system-design/repository-picker-order.md
---

# Task 01: Preserve repository chip identity after reopening

## Summary

Keep a user's selected local and remote sources when Cancel closes New Task and
the user reopens it in the same workspace. Keep source-specific labels and
icons stable while leaving durable last-used contents under backend ownership.

## In scope

- Snapshot repository selections before the Cancel handler resets form state.
- Restore only the matching workspace's transient draft and clear it on success.
- Keep `noRepository` mode aligned with restored rows when the saved last-used snapshot is explicitly empty.
- Preserve local labels and the local device icon; restore GitHub owner/repository
  identity when reading a saved URL.
- Cover desktop and phone behavior plus selection reset and source-default edge cases.

## Out of scope

- Backend preference schema or write behavior.
- Repository/provider identity or branch resolution policy.
- Edit-mode and locked subtask behavior.

## Acceptance

- Cancel and reopen in the same workspace preserves ordered local/remote rows and
  their selected branches; a workspace change cannot restore the old rows.
- Local chips keep the short local name and device icon. GitHub chips retain
  owner/repository context and the GitHub icon across saved-default restoration.
- Successful submission clears transient draft state; remote branch caches are
  reloaded rather than carried across dialog opens.
- An empty saved last-used snapshot cannot override a nonempty same-workspace
  draft restored after Cancel or enable no-repository mode for those rows.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

### UI-01: Desktop New Task after cancel and reopen

```text
Before fix, after reopen       After fix, after reopen
[github.com/acme/kandev]       [monitor kandev | from: main x] [GitHub acme/kandev | main x]
```

### UI-02: Phone repository manager after cancel and reopen

```text
+----------------------------------+
| Repositories (2)             Done|
| [monitor kandev | from: main  x] |
| [GitHub acme/kandev | main     x]|
+----------------------------------+
```

Both views map to AC-TASKS-MIXED-REPOSITORIES-001.3 and
AC-TASKS-MIXED-REPOSITORIES-005.3. Source identity is required; names and
spacing are illustrative. The phone uses the existing single repository sheet.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    ".changelog/pr-6047.json",
    "apps/web/components/folder-picker-browser.tsx",
    "apps/web/components/folder-picker.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.mobile.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-picker.tsx",
    "apps/web/components/task-create-dialog-repo-chip-parts.tsx",
    "apps/web/components/task-create-dialog-repo-chip-utils.tsx",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-reset-effects.test.ts",
    "apps/web/components/task-create-dialog-setup.ts",
    "apps/web/components/task-create-dialog-state.test.ts",
    "apps/web/components/task-create-dialog-state.ts",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog-workspace-defaults.test.tsx",
    "apps/web/components/task-create-dialog-workspace-defaults.ts",
    "apps/web/components/task-create-dialog-workspace-defaults-effect.ts",
    "apps/web/components/task-create-dialog-workspace-repo-chips.test.tsx",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/scripts/kubernetes-pins.test.ts",
    "apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts"
  ],
  "scenarios": [
    {
      "id": "cancel-reopen",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-001.3",
        "AC-TASKS-MIXED-REPOSITORIES-005.3"
      ],
      "owner": "01-repository-chip-reopen",
      "setup": "Seed a workspace with a saved GitHub URL, open New Task, and add a local repository.",
      "action": "Cancel without submitting and reopen the dialog in the same workspace on desktop and phone.",
      "expected": "Both source rows remain in order; the local chip shows its short name and monitor icon, and the remote chip retains its owner/repository name and GitHub icon. An explicitly empty saved last-used snapshot cannot override a restored nonempty draft or turn on no-repository mode.",
      "check": "Focused task-create Vitest suite, including the empty-snapshot dismissal regression, typecheck, oxlint, Prettier, and managed Playwright Chromium and Pixel 5 scenarios with chip captures.",
      "surfaces": [
        "desktop/reopened",
        "phone/reopened"
      ]
    },
    {
      "id": "picker-loading-focus",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.3",
        "AC-TASKS-REPO-ORDER-002.5"
      ],
      "owner": "01-repository-chip-reopen",
      "setup": "Open New Task with local folders and both local and provider repositories available.",
      "action": "Navigate to a typed folder path and confirm it. Search repositories in a usage order and refresh the results.",
      "expected": "The folder picker stays open until the user confirms the folder. Refresh keeps the repository picker open with its search and matching rows.",
      "check": "Run the existing workspace contents and mixed repository selection Playwright specs in Chromium and Pixel 5 with retries disabled.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root:

```bash
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build-e2e-delivery-fixture
make -C apps/backend build-e2e-send-now-fixture
make -C apps/backend e2e-plugin-package
(cd apps/web && pnpm run build:e2e)
(cd apps/web && pnpm exec vitest run components/task-create-dialog-remote-repo-chip.mobile.test.tsx components/task-create-dialog-reset-effects.test.ts components/task-create-dialog-state.test.ts components/task-create-dialog-workspace-defaults.test.tsx components/task-create-dialog-workspace-repo-chips.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task-create-dialog-remote-repo-chip.mobile.test.tsx components/task-create-dialog-remote-repo-picker.tsx components/task-create-dialog-repo-chip-parts.tsx components/task-create-dialog-repo-chip-utils.tsx components/task-create-dialog-reset-effects.test.ts components/task-create-dialog-setup.ts components/task-create-dialog-state.test.ts components/task-create-dialog-state.ts components/task-create-dialog-submit.tsx components/task-create-dialog-types.ts components/task-create-dialog-workspace-defaults.test.tsx components/task-create-dialog-workspace-defaults.ts components/task-create-dialog-workspace-defaults-effect.ts components/task-create-dialog-workspace-repo-chips.test.tsx e2e/helpers/pr-asset-capture.ts e2e/tests/task/create-task-workspace-contents.spec.ts e2e/tests/task/mobile-create-task-workspace-contents.spec.ts)
(cd apps/web && pnpm exec prettier --check components/task-create-dialog-remote-repo-chip.mobile.test.tsx components/task-create-dialog-remote-repo-picker.tsx components/task-create-dialog-repo-chip-parts.tsx components/task-create-dialog-repo-chip-utils.tsx components/task-create-dialog-reset-effects.test.ts components/task-create-dialog-setup.ts components/task-create-dialog-state.test.ts components/task-create-dialog-state.ts components/task-create-dialog-submit.tsx components/task-create-dialog-types.ts components/task-create-dialog-workspace-defaults.test.tsx components/task-create-dialog-workspace-defaults.ts components/task-create-dialog-workspace-defaults-effect.ts components/task-create-dialog-workspace-repo-chips.test.tsx e2e/helpers/pr-asset-capture.ts e2e/tests/task/create-task-workspace-contents.spec.ts e2e/tests/task/mobile-create-task-workspace-contents.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project chromium e2e/tests/task/create-task-workspace-contents.spec.ts --grep "keeps local and remote repository chips" --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome e2e/tests/task/mobile-create-task-workspace-contents.spec.ts --grep "mobile task creation restores local and remote chips after dismissing" --retries=0)
git diff --check
```

## Files likely touched

- `apps/web/components/task-create-dialog-state.ts`
- `apps/web/components/task-create-dialog-setup.ts`
- `apps/web/components/task-create-dialog-submit.tsx`
- `apps/web/components/task-create-dialog-types.ts`
- `apps/web/components/task-create-dialog-workspace-defaults-effect.ts`
- Repository chip, picker and defaults files listed in Scenarios inputs.
- Their focused unit tests and both task-create E2E specs listed in Scenarios inputs.
- `apps/web/e2e/helpers/pr-asset-capture.ts`

## Dependencies

None.

## Risks

Cancel resets the form before the dialog's close effect runs. The transient
snapshot must be saved before reset, stay workspace-scoped, and be discarded on
successful submission.

## Parallelism

`sequential`

## Inputs

- [Mixed repository requirements](../../specs/tasks/requirements/mixed-repository-selection.md), AC-TASKS-MIXED-REPOSITORIES-001.3 and 005.3.
- [Mixed repository system design](../../specs/tasks/system-design/mixed-repository-selection.md), Ordered draft and Last-used state.
- [Workspace contents work order](../workspace-contents-creation/task-03-restore-workspace-defaults.md), last-used defaults and cancellation behavior.
- Existing repository selection and chip tests.

## QA follow-up: picker focus during loading

`AC-TASKS-MIXED-REPOSITORIES-004.3` requires the Folders tab to allow users to
enter a host path and add that folder in place. The existing Chromium workspace
contents tests reproduced the popover dismissal on both the PR and its pre-fix
base. Disabling the focused Go button moved focus to the parent dialog.
The desktop search and refresh test also reproduced a dismissal after activating
Refresh. `AC-TASKS-REPO-ORDER-002.5` requires usage-ordered results to remain
usable while history loads.

- Keep Go focusable in `folder-picker-browser.tsx` while the listing loads.
  Guard repeat navigation and preserve the existing empty input behavior.
- Keep Refresh focusable in `task-create-dialog-repository-picker.tsx` while
  refreshing. Guard repeat refreshes and keep the query and source filter intact.
- Rebuild the E2E web bundle and run the existing desktop and mobile workspace
  contents and mixed repository specs with one worker and retries disabled.
  Keep the existing folder, scratch-state, refresh, and repository-chip assertions.

```bash
(cd apps/web && pnpm run build:e2e)
(cd apps/web && pnpm exec vitest run components/folder-picker.test.tsx components/task-create-dialog-remote-repo-chip.mobile.test.tsx components/task-create-dialog-reset-effects.test.ts components/task-create-dialog-state.test.ts components/task-create-dialog-workspace-defaults.test.tsx components/task-create-dialog-workspace-repo-chips.test.tsx)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project chromium tests/task/create-task-workspace-contents.spec.ts tests/task/create-task-mixed-repositories.spec.ts -- --workers=1 --retries=0 --grep 'orders local and remote task repositories across search, filters and refresh|keeps local and remote repository chips|adds a folder and repository')
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-create-task-workspace-contents.spec.ts tests/task/mobile-create-task-mixed-repositories.spec.ts -- --workers=1 --retries=0 --grep 'orders local and remote task repositories across search, filters and refresh|mobile task creation adds a folder|mobile task creation restores local and remote chips')
```

## Results

### CI follow-up: E2E build command assertion

Frontend CI on the PR merge tree failed `kubernetes-pins.test.ts` after an
upstream change wrapped the E2E backend build in `build_stage backend`. The
workflow still passes the same SemVer to the same build target. Accept the
direct and wrapped forms while requiring the version and `build-kandev`
target on the same command line. Run the existing nine tests against both
the PR branch and the current merge tree. All nine passed in both checkouts.

During the merge with `main`, #6052 replaced the TypeScript command assertion
with an execution test in `.github/scripts/e2e-tests-workflow-contract_test.py`.
Keep the upstream test, which verifies that the version reaches `build-kandev`.
Recheck the retained desktop and phone picker behavior against #6052's layout.

```json
[
  {
    "id": "cancel-reopen",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707-dirty",
    "digest": "0cd539ac0798344f72b74a5d1b19e1bfe8ddb5c5b3076aba9ab74c8bf475f3fc",
    "observed": "The focused task-create suite passed 59 tests across five files. Desktop Chromium and phone Pixel 5 each passed the cancel/reopen scenario. Both reopened dialogs retained the local E2E Repo with a monitor icon and the GitHub acme/remote-repo identity and icon. Typecheck, oxlint, Prettier, and git diff --check passed.",
    "verdict": "pass",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/final-checks.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/desktop-e2e.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/mobile-e2e.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/final-checks.log": "949aad62422dca065d3a01f6f758210c0e52b1de70f9810f880e4364249cf241",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/desktop-e2e.log": "cbf05521d23284912f5d2a56be42fdbe72dc0ae018bca07bc36113ede54fdbe0",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/mobile-e2e.log": "49e5a7b992783ecebd4d844b175fee82fd658fff978feb20d4d82b1ea5e9a9d2",
      "apps/web/.pr-assets/create-task-workspace-contents--github-chip-restored-desktop.png": "6c1c0a02ab6a316c447044274af626bd4f5f4e5e984dbb0fb87015d1bf9adac9",
      "apps/web/.pr-assets/create-task-workspace-contents--local-chip-restored-desktop.png": "cbfb721923a2322d369b5e9a6aa7cf2ae1d9a68ec7775956bfdd0c528520dc2e",
      "apps/web/.pr-assets/mobile-create-task-workspace-contents--github-chip-restored-phone.png": "7bd393dd03eb575778b7bded7cc7eb0304a292fc89835bbb1947d02175ac1ff3",
      "apps/web/.pr-assets/mobile-create-task-workspace-contents--local-chip-restored-phone.png": "c6372dbec72826d47d21fab1130cd74458456f65bc5d88a75e3bc6228bb7c873"
    },
    "review": {
      "desktop/reopened": {
        "capture": "apps/web/.pr-assets/create-task-workspace-contents--local-chip-restored-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both canceled repository selections restore in the existing desktop dialog without requiring another selection step.",
        "visual_verdict": "pass",
        "visual": "Reviewed both desktop captures: E2E Repo has the monitor icon, and acme/remote-repo has the GitHub icon; neither chip is clipped."
      },
      "phone/reopened": {
        "capture": "apps/web/.pr-assets/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both canceled repository selections restore in the existing phone repository manager without extra steps.",
        "visual_verdict": "pass",
        "visual": "Reviewed both phone captures: E2E Repo has the monitor icon, and acme/remote-repo has the GitHub icon; both fit the viewport."
      }
    }
  },
  {
    "id": "cancel-reopen",
    "attempt": 2,
    "revision": "9dcdd1817a23b49f4881aa6b47baed2a0f0ab6cf-dirty",
    "digest": "7efa30ebda62467528262eed2c26b20dc50aa402a1bb36c606afe991ba3eedaf",
    "observed": "The new regression test failed before the production fix: canceled local rows restored, but the explicit empty saved snapshot set noRepository back to true.",
    "verdict": "fail",
    "resolution": "The last-used defaults effect now checks a workspace-scoped restored-draft marker before changing repository rows or mode. An interim lint warning caused by the combined test describe was fixed by moving the regression into its own describe; the final changed-file lint passed.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/empty-snapshot-before-fix.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/empty-snapshot-before-fix.log": "8fb73d01afe45bd044ec8df10ba919416e06eb87bc3acff77dd6523e6b6f6097"
    }
  },
  {
    "id": "cancel-reopen",
    "attempt": 3,
    "revision": "9dcdd1817a23b49f4881aa6b47baed2a0f0ab6cf-dirty",
    "digest": "57c61b402a9a67bf245f6a4682185e6a3e9553486d622a8ca7ed888cdb17e209",
    "observed": "The focused task-create suite passed 60 tests across five files, including the empty-snapshot cancellation/reopen regression. Typecheck, oxlint, Prettier, and git diff --check passed. The E2E web build passed, and desktop Chromium and phone Pixel 5 each passed one cancel/reopen test. Fresh captures show the local monitor icon and the GitHub owner/repository label on both viewports.",
    "verdict": "pass",
    "resolution": "The per-workspace draft-restore marker prevents stale last-used row and mode hydration for the restored open cycle; all focused checks and both browser captures pass after the earlier failing regression.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/focused-checks.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/build-e2e.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/desktop-capture.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/mobile-capture.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/focused-checks.log": "05b8edeade3170a6781173f74a9b360f16f40804c617f0f6c840a06d2f5ff011",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/build-e2e.log": "83a3dc4a0b9dfbffcabcfe52bb688693f2d695a0888af230ad09d10402518435",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/desktop-capture.log": "747495a303449d19a0e025c5a8ddc4c72ebfc4562e1e2db52e1ed4178564b871",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/fixup/mobile-capture.log": "a452c7018d5363e9ca6fd9ca522722cb7dca149b25ec5c28d23c24c9013e70a3",
      "apps/web/.pr-assets/create-task-workspace-contents--github-chip-restored-desktop.png": "6c1c0a02ab6a316c447044274af626bd4f5f4e5e984dbb0fb87015d1bf9adac9",
      "apps/web/.pr-assets/create-task-workspace-contents--local-chip-restored-desktop.png": "cbfb721923a2322d369b5e9a6aa7cf2ae1d9a68ec7775956bfdd0c528520dc2e",
      "apps/web/.pr-assets/mobile-create-task-workspace-contents--github-chip-restored-phone.png": "7bd393dd03eb575778b7bded7cc7eb0304a292fc89835bbb1947d02175ac1ff3",
      "apps/web/.pr-assets/mobile-create-task-workspace-contents--local-chip-restored-phone.png": "c6372dbec72826d47d21fab1130cd74458456f65bc5d88a75e3bc6228bb7c873"
    },
    "review": {
      "desktop/reopened": {
        "capture": "apps/web/.pr-assets/create-task-workspace-contents--local-chip-restored-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both canceled repository selections restore in the existing desktop dialog without requiring another selection step.",
        "visual_verdict": "pass",
        "visual": "Reviewed both fresh desktop captures: E2E Repo has the monitor icon, and acme/remote-repo has the GitHub icon; neither chip is clipped."
      },
      "phone/reopened": {
        "capture": "apps/web/.pr-assets/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both canceled repository selections restore in the existing phone repository manager without extra steps.",
        "visual_verdict": "pass",
        "visual": "Reviewed both fresh phone captures: E2E Repo has the monitor icon, and acme/remote-repo has the GitHub icon; both fit the viewport."
      }
    }
  },
  {
    "id": "cancel-reopen",
    "attempt": 4,
    "revision": "90278e821e613375dad3b71fd9037a6b3d9deb35-dirty",
    "digest": "d1f2619a64943532f59e69e1171cbc5af5bc19c8f0c4eb808f2cdaaf943efbbe",
    "observed": "All 75 focused tests passed across six files. Chromium and Pixel 5 verified restored local and GitHub chips after dismissal. The E2E web build and typecheck passed.",
    "verdict": "pass",
    "resolution": "Refreshed the repository-chip proof after the loading focus fixes.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.VOTU44Fq.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-build.YCiosfPG.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-typecheck.BA7WIaXB.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--github-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--github-chip-restored-phone.png"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.VOTU44Fq.log": "27bf9b219199260368aa4e69c05ac0ba2c21eb3aa739d05140b5490a092c65da",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-build.YCiosfPG.log": "90bc1eeee22b17b0293d1a1c920c2bdaaf111c1727d4828879d39e19ad884366",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-typecheck.BA7WIaXB.log": "ca7f56d7418c87f38732f8adb827c9ff6fbab799f942f1d42e2998677aff84ba",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log": "5cf66019ff2ba99a5ba3feaf758683a6bf6b2e31efe93a0c12002508e722a667",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log": "4d9056a8b63ba7b37982717e1d60b0210962f9200d59fb0b90003c38908259e2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png": "afbdf2f30100cab4c4c54c30ecddea31517c89cfb7adb64c179006dd88ccdbe2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png": "5bd49c20ecaa5dde27fdb5b24240839af79a4d180e5a5bb439cc38f7e498d995",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--github-chip-restored-desktop.png": "d99bc5f6ee2fae01a70a5868552b66e429c0d905e084745666b7a81339929867",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--github-chip-restored-phone.png": "17c2341a70a58a9035bcc237981a4f16612f3a592b7b2370c711f742a537a35c"
    },
    "review": {
      "desktop/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop restores both selections without reopening a picker to choose them again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both Desktop chip captures. The local name and monitor icon and the GitHub owner/repository name and icon are fully visible."
      },
      "phone/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone restores both selections without reopening a picker to choose them again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both Phone chip captures. The local name and monitor icon and the GitHub owner/repository name and icon are fully visible."
      }
    }
  },
  {
    "id": "picker-loading-focus",
    "attempt": 1,
    "revision": "90278e821e613375dad3b71fd9037a6b3d9deb35-dirty",
    "digest": "d1f2619a64943532f59e69e1171cbc5af5bc19c8f0c4eb808f2cdaaf943efbbe",
    "observed": "Chromium and Pixel 5 each passed three focused cases with retries disabled. Folder navigation kept the picker open through confirmation. Refresh retained the search and results. The combined changes also passed five focused Chromium cases against a merge with main.",
    "verdict": "pass",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.5XzHP0Mi.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.ZXXDxMlZ.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.75vUGjOY.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.5XzHP0Mi.log": "d1729bc082de9f8d0c0941966822c1d0fc871c1f1c14cae68853bf7074c3e4c9",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.ZXXDxMlZ.log": "90e84a2cffbb3843216966317ea0cb15c3a0a0d33c853687e6fcb960f4472b12",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log": "5cf66019ff2ba99a5ba3feaf758683a6bf6b2e31efe93a0c12002508e722a667",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log": "4d9056a8b63ba7b37982717e1d60b0210962f9200d59fb0b90003c38908259e2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.75vUGjOY.log": "572659fd780854f5ab3ff72c62151de459586095ae5fa75f5eb37a3845e2f016"
    }
  },
  {
    "id": "cancel-reopen",
    "attempt": 5,
    "revision": "138822da3f25c1c609cc4782b9e5ca82afd886d3-dirty",
    "digest": "9b85ebde88dfd4776d0df6d606259f3b2d7473527f9613f7e23b024f35c58cae",
    "observed": "All 75 focused tests passed across six files. Chromium and Pixel 5 verified restored local and GitHub chips after dismissal. The E2E web build and typecheck passed.",
    "verdict": "pass",
    "resolution": "Retained the previous browser and unit proof because the application code is identical. The test-only follow-up accepts both build invocation forms. All nine Kubernetes pin tests passed on both the PR branch and the merged tree.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.VOTU44Fq.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-build.YCiosfPG.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-typecheck.BA7WIaXB.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--github-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--github-chip-restored-phone.png"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.VOTU44Fq.log": "27bf9b219199260368aa4e69c05ac0ba2c21eb3aa739d05140b5490a092c65da",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-build.YCiosfPG.log": "90bc1eeee22b17b0293d1a1c920c2bdaaf111c1727d4828879d39e19ad884366",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-typecheck.BA7WIaXB.log": "ca7f56d7418c87f38732f8adb827c9ff6fbab799f942f1d42e2998677aff84ba",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log": "5cf66019ff2ba99a5ba3feaf758683a6bf6b2e31efe93a0c12002508e722a667",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log": "4d9056a8b63ba7b37982717e1d60b0210962f9200d59fb0b90003c38908259e2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png": "afbdf2f30100cab4c4c54c30ecddea31517c89cfb7adb64c179006dd88ccdbe2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png": "5bd49c20ecaa5dde27fdb5b24240839af79a4d180e5a5bb439cc38f7e498d995",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--github-chip-restored-desktop.png": "d99bc5f6ee2fae01a70a5868552b66e429c0d905e084745666b7a81339929867",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--github-chip-restored-phone.png": "17c2341a70a58a9035bcc237981a4f16612f3a592b7b2370c711f742a537a35c"
    },
    "review": {
      "desktop/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/create-task-workspace-contents--local-chip-restored-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop restores both selections without reopening a picker to choose them again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both Desktop chip captures. The local name and monitor icon and the GitHub owner/repository name and icon are fully visible."
      },
      "phone/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone restores both selections without reopening a picker to choose them again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both Phone chip captures. The local name and monitor icon and the GitHub owner/repository name and icon are fully visible."
      }
    }
  },
  {
    "id": "picker-loading-focus",
    "attempt": 2,
    "revision": "138822da3f25c1c609cc4782b9e5ca82afd886d3-dirty",
    "digest": "9b85ebde88dfd4776d0df6d606259f3b2d7473527f9613f7e23b024f35c58cae",
    "observed": "Chromium and Pixel 5 each passed three focused cases with retries disabled. Folder navigation kept the picker open through confirmation. Refresh retained the search and results. The combined changes also passed five focused Chromium cases against a merge with main.",
    "verdict": "pass",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.5XzHP0Mi.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.ZXXDxMlZ.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.75vUGjOY.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.3sUvL5nD.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.swP6xUzt.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.5XzHP0Mi.log": "d1729bc082de9f8d0c0941966822c1d0fc871c1f1c14cae68853bf7074c3e4c9",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.ZXXDxMlZ.log": "90e84a2cffbb3843216966317ea0cb15c3a0a0d33c853687e6fcb960f4472b12",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.JJEiN20M.log": "5cf66019ff2ba99a5ba3feaf758683a6bf6b2e31efe93a0c12002508e722a667",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.SOAWXnrY.log": "4d9056a8b63ba7b37982717e1d60b0210962f9200d59fb0b90003c38908259e2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.e2e.75vUGjOY.log": "572659fd780854f5ab3ff72c62151de459586095ae5fa75f5eb37a3845e2f016",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.3sUvL5nD.log": "995d2199c2d764b2854f47c742e26e26f3362e9f139ad2580e3c1de9f2317e2b",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/qa-followup/kandev-run.web-test.swP6xUzt.log": "5735e1a186376bedd92e4e1944c8ffbaa84b33ab7f3ff111aa4ee4ac3373f25a"
    },
    "resolution": "Retained the previous browser and unit proof because the application code is identical. The test-only follow-up accepts both build invocation forms. All nine Kubernetes pin tests passed on both the PR branch and the merged tree."
  },
  {
    "id": "cancel-reopen",
    "attempt": 6,
    "revision": "65532148d57fd9a1d9dade0d9b8db75970077b21-dirty",
    "digest": "13405e3e4ee37011e1388c46d8ca1197e27738509937a498a33a63442fedba36",
    "observed": "94 focused Vitest checks, typecheck, and 28 workflow contract tests passed. Chromium and Pixel 5 both restored the local and GitHub chips with the expected labels and icons.",
    "verdict": "pass",
    "resolution": "Merged main at 6a5fd747a. Kept the upstream executable build-version assertion and verified the PR picker behavior alongside the upstream phone layout.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-test.vQfYFCg1.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-typecheck.RVJ6v7tu.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.k43ebd5h.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.6VnqAEFV.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/workflow-contract.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/create-task-workspace-contents--github-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/create-task-workspace-contents--local-chip-restored-desktop.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/mobile-create-task-workspace-contents--github-chip-restored-phone.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.3Y3qmnOW.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.fAvHtVsI.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-test.vQfYFCg1.log": "1c60057419310f7cc9ad28c9241e09932bf578605aab3accf4fe15f82a04b55b",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-typecheck.RVJ6v7tu.log": "ca7f56d7418c87f38732f8adb827c9ff6fbab799f942f1d42e2998677aff84ba",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.k43ebd5h.log": "a2f30240276526b4db988637f46d063e0be7d6bdb707237615ec340e3cac1d22",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.6VnqAEFV.log": "cdcb955da940e268e08dced8c93af1f960b323abb435b6cfb9762d63769069c2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/workflow-contract.log": "91589f36fb4381f4718b43f520c502b3cb3e0fc44ace991c4e449189bc086c46",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/create-task-workspace-contents--github-chip-restored-desktop.png": "d99bc5f6ee2fae01a70a5868552b66e429c0d905e084745666b7a81339929867",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/create-task-workspace-contents--local-chip-restored-desktop.png": "afbdf2f30100cab4c4c54c30ecddea31517c89cfb7adb64c179006dd88ccdbe2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/mobile-create-task-workspace-contents--github-chip-restored-phone.png": "76ac08b8d10085d67c5b517c1fb0971b8e00d9418e62bfe9d31c78739493de35",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/mobile-create-task-workspace-contents--local-chip-restored-phone.png": "a6aacad2273c2869fad5659542f9542a7a19097c9aa738b42239edb01b16cb08",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.3Y3qmnOW.log": "847c193d7436c9e5bbc62098b76e7e312a47c77228211d8506df31ddf1033564",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.fAvHtVsI.log": "88846deeafecd553f894f4ca89efeecd39ddd7506757bb13269633e53b6a94ed"
    },
    "review": {
      "desktop/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/create-task-workspace-contents--local-chip-restored-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop restores both sources without requiring selection again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both captures. The local name and monitor icon and the GitHub owner/repository label and icon are fully visible."
      },
      "phone/reopened": {
        "capture": "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/mobile-create-task-workspace-contents--local-chip-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone restores both sources without requiring selection again.",
        "visual_verdict": "pass",
        "visual": "Reviewed both captures. The local name and monitor icon and the GitHub owner/repository label and icon are fully visible."
      }
    }
  },
  {
    "id": "picker-loading-focus",
    "attempt": 3,
    "revision": "65532148d57fd9a1d9dade0d9b8db75970077b21-dirty",
    "digest": "13405e3e4ee37011e1388c46d8ca1197e27738509937a498a33a63442fedba36",
    "observed": "Three browser checks passed on each viewport with retries disabled. The repository picker retained search through refresh, the folder picker stayed open through confirmation, and both chips survived cancel and reopen.",
    "verdict": "pass",
    "resolution": "Merged main at 6a5fd747a. Kept the upstream executable build-version assertion and verified the PR picker behavior alongside the upstream phone layout.",
    "evidence": [
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-test.vQfYFCg1.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-typecheck.RVJ6v7tu.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.k43ebd5h.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.6VnqAEFV.log",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/workflow-contract.log"
    ],
    "sha256": {
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-test.vQfYFCg1.log": "1c60057419310f7cc9ad28c9241e09932bf578605aab3accf4fe15f82a04b55b",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.web-typecheck.RVJ6v7tu.log": "ca7f56d7418c87f38732f8adb827c9ff6fbab799f942f1d42e2998677aff84ba",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.k43ebd5h.log": "a2f30240276526b4db988637f46d063e0be7d6bdb707237615ec340e3cac1d22",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/kandev-run.e2e.6VnqAEFV.log": "cdcb955da940e268e08dced8c93af1f960b323abb435b6cfb9762d63769069c2",
      "/home/agent/.cache/kdev-control/runs/task-create-chip-reopen/conflict-resolution/workflow-contract.log": "91589f36fb4381f4718b43f520c502b3cb3e0fc44ace991c4e449189bc086c46"
    }
  }
]
```
