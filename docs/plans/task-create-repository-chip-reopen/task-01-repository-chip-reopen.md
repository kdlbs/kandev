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
  - REQ-TASKS-MIXED-REPOSITORIES-005
acceptance_criteria:
  - AC-TASKS-MIXED-REPOSITORIES-001.3
  - AC-TASKS-MIXED-REPOSITORIES-005.3
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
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
    ".changelog/pr-6047.json",
    "apps/web/components/task-create-dialog-remote-repo-chip.mobile.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-picker.tsx",
    "apps/web/components/task-create-dialog-repo-chip-parts.tsx",
    "apps/web/components/task-create-dialog-repo-chip-utils.tsx",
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
    "apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts",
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

## Results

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
  }
]
```
