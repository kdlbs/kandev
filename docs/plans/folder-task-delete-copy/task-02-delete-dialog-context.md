---
id: "02-delete-dialog-context"
specification_version: 1
title: "Delete dialog context, keep-files explanation, folder-only notice"
status: done
wave: 2
depends_on: ["01-source-aware-cleanup-copy"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-DELETE-RECOVERY-003
acceptance_criteria:
  - AC-TASKS-DELETE-RECOVERY-003.1
  - AC-TASKS-DELETE-RECOVERY-003.2
  - AC-TASKS-DELETE-RECOVERY-003.3
  - AC-TASKS-DELETE-RECOVERY-003.4
  - AC-TASKS-DELETE-RECOVERY-003.5
system_design:
  - ../../specs/tasks/system-design/task-delete-recovery.md
---

# Task 02: Delete dialog context, keep-files explanation, folder-only notice

## Summary

Using the order 01 preflight summary, the delete dialog:
- names the task;
- shows where it runs and which files it uses;
- explains keep-files per location;
- replaces keep-files with a folder notice when only user folders are involved.

## In scope

- Heading `Delete "{{title}}"`. Apply `min-w-0` to the header and title, plus
  single-line truncation and a `title` attribute. Fall back to
  `task:deleteTaskTitle` when no title is available. The first paragraph
  becomes "This action cannot be undone." (new key). Update the existing
  heading and description tests.
- `TaskDeleteContextPanel`: Runs on (executor name or type label, location,
  remote badge), Files (folder paths), and Repository (name and branch),
  from `scope.task`, which stays present when cascade is toggled on. Loading
  shows a panel placeholder. Unknown rows are omitted. The panel is hidden when
  more than one root is selected.
- While loading, the keep-files checkbox stays visible and interactive
  (AC-TASKS-DELETE-RECOVERY-001.6), and only its info control is deferred.
- `KeepFilesInfo`: a Tooltip on fine pointers (`TooltipContent` at `z-[60]`)
  and an inline disclosure on coarse pointers. `onEscapeKeyDown` closes the
  open disclosure without dismissing the dialog. The control stays outside the
  checkbox label. Explanation keys are host, host_container, remote, and bulk,
  with the English copy in the plan table.
- `FolderOnlyDeleteNotice`, using `@kandev/ui/alert` (`Alert`, `AlertTitle`,
  `AlertDescription`). It lists deduplicated paths, at most 10 plus
  "+{{count}} more", with singular and plural keys.
- `hideKeepFiles = scope.folder_only_host && !requires_discard_consent &&
  inspection !== "unknown"`. When it is true, the cleanup summary omits its
  folder note. The synchronous `effectiveKeepFiles = hideKeepFiles ? false :
  keepFiles` is used for rendering and for every preflight request.
- A retain preview's `not_requested` inspection may refresh the cached scope,
  but must preserve a preceding delete preview's inspection and
  discard-consent fields.
- New keys in all locales, plus the generated zh-Hant and pseudo catalogs.

## Out of scope

- Archive dialogs, Quick Chat, per-provider copy, and backend changes beyond order 01.

## Acceptance

- Single delete: the heading, panel, and info control match UI-01, UI-02, and
  UI-04 for host, host_container (`local_docker`), remote (including
  `plugin_remote`), and missing-type cases. Remote tasks show the badge.
- Folder-only scope: no checkbox and no info control. The notice lists every
  deduplicated path up to the cap, and no retain request is sent even after a
  cascade toggle. Loading, unknown inspection, discard-consent, repository,
  remote, and inherit_parent scopes keep the checkbox.
- Info control: opens on hover and focus on desktop, and on tap inline on
  phone with a 44px target. Escape closes only the info, and clicking it never
  toggles keep-files. The long title truncates without horizontal overflow at 390px.

## ASCII UI preview

See [plan UI-01, UI-02, and UI-04](plan.md#ascii-ui-preview).

```text
UI-01:
|  * Any running agent sessions will be stopped.       |
| | (i) Your folder is not deleted                   | |
| |     ~/Downloads                                  | |
| |     This folder and its files stay where they... | |
|                                  [Cancel] [Delete]   |
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/folder-only-delete-notice.tsx","apps/web/components/task/keep-files-info.tsx","apps/web/components/task/task-cleanup-summary.test.ts","apps/web/components/task/task-cleanup-summary.ts","apps/web/components/task/task-delete-confirm-dialog.test.tsx","apps/web/components/task/task-delete-confirm-dialog.tsx","apps/web/components/task/task-delete-context-panel.tsx","apps/web/components/task/task-delete-dialog-context.test.tsx","apps/web/components/task/task-delete-dialog-presentation.tsx","apps/web/components/task/task-delete-dialog-utils.ts","apps/web/components/task/task-delete-dialog-validation.ts","apps/web/components/task/task-delete-keep-files.test.ts","apps/web/components/task/task-delete-keep-files.ts","apps/web/e2e/helpers/control-sizing.ts","apps/web/e2e/tests/task/create-task-workspace-contents-helpers.ts","apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts","apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts","apps/web/hooks/use-task-delete-dialog-controller.ts","apps/web/hooks/use-task-delete-preflight.test.ts","apps/web/hooks/use-task-delete-preflight.ts","apps/web/lib/task-delete-keep-files.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/chat.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/chat.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/chat.json","apps/web/src/locales/zh-tw/task.json",".changelog/pr-5969.json"],"scenarios":[{"id":"keep-files-matrix","ac":["AC-TASKS-DELETE-RECOVERY-003.3","AC-TASKS-DELETE-RECOVERY-003.5"],"owner":"02-delete-dialog-context","setup":"preflight results: folder_only_host clean; folder_only_host with requires_discard_consent; folder_only_host with unknown inspection; loading (checkbox shown, info deferred); repo scope per location (host, host_container, remote with name, remote without name); bulk mixed; a retain preview returning `workspace_inspection: not_requested` after a delete preview requiring discard consent","action":"call the hideKeepFiles, effectiveKeepFiles, and explanation-key selectors; select keep-files and receive the retain preview","expected":"hide only for clean folder_only_host; effectiveKeepFiles false whenever hidden; explanation key host/host_container/remote/bulk; remote falls back to the type label; retain preview preserves prior delete inspection and discard consent in the cached scope, so the choice stays visible and no delete request loop starts","check":"apps/web/components/task/task-delete-keep-files.test.ts","surfaces":[]},{"id":"dialog-render","ac":["AC-TASKS-DELETE-RECOVERY-003.1","AC-TASKS-DELETE-RECOVERY-003.2","AC-TASKS-DELETE-RECOVERY-003.4","AC-TASKS-DELETE-RECOVERY-003.5"],"owner":"02-delete-dialog-context","setup":"mocked preflight: Kubernetes repo task with a long title; local_docker task; folder-only task with 12 folders; no-title task; parent task with descendants; a pending preflight","action":"render; focus and press Escape on the info control; click the info control; toggle cascade on, check keep-files, toggle cascade off for the folder-only scope","expected":"title heading with title attribute, or fallback heading; panel rows and remote badge; local_docker labelled as a container on this machine; Escape closes only the info; info click does not toggle keep-files; notice lists 10 paths plus '+2 more'; no retain preflight request issued; the context panel stays visible after cascade is toggled on; the checkbox can be checked while the preflight is pending, and the choice is discarded if the scope resolves as folder-only","check":"apps/web/components/task/task-delete-confirm-dialog.test.tsx","surfaces":[]},{"id":"e2e-dialog","ac":["AC-TASKS-DELETE-RECOVERY-003.1","AC-TASKS-DELETE-RECOVERY-003.2","AC-TASKS-DELETE-RECOVERY-003.3","AC-TASKS-DELETE-RECOVERY-003.4","AC-TASKS-DELETE-RECOVERY-003.5"],"owner":"02-delete-dialog-context","setup":"a folder-only task on a temp folder with a seeded file, a repository task, and a source-free Worktree scratch task, all created through New Task","action":"reload; open Delete for the folder-only task and confirm; open Delete for the repository task and hover (desktop) or tap (phone) the info control; open Delete for the scratch task after reload and inspect its effects and keep-files help","expected":"folder-only: title heading, Runs on Local · this machine, folder path, notice, no checkbox; the folder and file survive. Repository: checkbox with the host explanation; phone inline disclosure with a 44px target; no horizontal overflow; scratch Worktree: worktree and branch deletion effect, keep-files checkbox and info disclosure, task remains after Cancel","check":"apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts and mobile-create-task-workspace-contents.spec.ts, plus UI review against UI-01, UI-02, and UI-04","surfaces":["desktop","phone"]}]}
```

## Verification

- AC-TASKS-DELETE-RECOVERY-003.3/.5 (keep-files-matrix): pure selector tests.
- AC-TASKS-DELETE-RECOVERY-003.1/.2/.4/.5 (dialog-render): component tests.
- AC-TASKS-DELETE-RECOVERY-003.1-.5 (e2e-dialog): desktop and phone after a reload, with UI review.

```bash
set -e
pnpm --dir apps/web exec vitest run components/task/task-cleanup-summary.test.ts components/task/task-delete-confirm-dialog.test.tsx components/task/task-delete-dialog-context.test.tsx components/task/task-delete-keep-files.test.ts hooks/use-task-delete-preflight.test.ts
pnpm --dir apps/web run i18n:zh-hant && pnpm --dir apps/web run i18n:pseudo && pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run lint && pnpm --dir apps/web run typecheck && pnpm --dir apps/web run build
CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project chromium e2e/tests/task/create-task-workspace-contents.spec.ts
CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project mobile-chrome e2e/tests/task/mobile-create-task-workspace-contents.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/task-delete-keep-files.ts` (new)
- `apps/web/components/task/task-delete-keep-files.test.ts` (new)
- `apps/web/components/task/task-delete-context-panel.tsx` (new)
- `apps/web/components/task/keep-files-info.tsx` (new)
- `apps/web/components/task/folder-only-delete-notice.tsx` (new)
- `apps/web/components/task/task-delete-confirm-dialog.tsx`
- `apps/web/components/task/task-delete-confirm-dialog.test.tsx`
- `apps/web/components/task/task-delete-dialog-presentation.tsx`
- `apps/web/components/task/task-delete-dialog-utils.ts`
- `apps/web/components/task/task-delete-dialog-validation.ts`
- `apps/web/hooks/use-task-delete-dialog-controller.ts`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts`
- `apps/web/e2e/tests/task/create-task-workspace-contents-helpers.ts`
- `.changelog/pr-5969.json` (user-facing release highlight for the approved delete confirmation)

## Dependencies

01-source-aware-cleanup-copy

## Risks

- `task-delete-confirm-dialog.tsx` is near the 600-line limit. Keep new UI in sibling files.
- Existing retain-mode tests may use folder-only fixtures. Switch them to worktree fixtures rather than weakening 003.5.
- A Tooltip inside an AlertDialog must not steal initial focus. Keep initial focus on Cancel.

## Parallelism

`sequential`

## Inputs

- The [requirement](../../specs/tasks/requirements/task-delete-recovery.md),
  the [design](../../specs/tasks/system-design/task-delete-recovery.md#dialog-behavior),
  the parent-workspace info pattern in
  `apps/web/components/task-create-dialog-parent-workspace-setting.tsx`, and
  `@kandev/ui/alert`.

## Results

```json

[
  {
    "id": "keep-files-matrix",
    "attempt": 1,
    "observed": "Selectors cover clean folder-only, consent-required, unknown inspection, loading, host, container, remote, fallback, and bulk cases; explanation choices pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/84-i18n-final.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log": "8288c8cc859113faf9dbda042e03aeb3b9bc42587380d97b7a9c3225404dab19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/84-i18n-final.log": "85a2021804bd5bbe26df0b1484e151b0dff793d57e06c9efb3c5b3b565ce3fb6"
    },
    "digest": "b255527822ca419d49096c17eb5b0901e5f689ce3e94328f6eae8eaab03b3bea",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "keep-files-matrix",
    "observed": "The six focused web files pass 96/96, including clean folder-only, pending, host, container, remote, and bulk keep-files choices.",
    "resolution": "Refreshed selector evidence after the review changes and E2E target timing correction.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log"
    ],
    "attempt": 2,
    "digest": "2e7a59d1f557fd0b59d47a449beefaa6432751c37f51f57f2314c05186a40a41",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191"
    }
  },
  {
    "id": "dialog-render",
    "attempt": 1,
    "observed": "Dialog tests verify title fallback/truncation, server context across cascade, folder-only path cap and no-retain request, loading checkbox usability, info control, and Escape behavior.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log": "8288c8cc859113faf9dbda042e03aeb3b9bc42587380d97b7a9c3225404dab19"
    },
    "digest": "b255527822ca419d49096c17eb5b0901e5f689ce3e94328f6eae8eaab03b3bea",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "dialog-render",
    "observed": "Dialog component and context tests pass in the focused 96-test web run; Runs-on uses a visible separator and the info control remains outside the checkbox label.",
    "resolution": "Refreshed dialog rendering evidence after the review changes.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/122-web-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/123-web-typecheck-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/124-web-build-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/125-e2e-sleep-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/126-i18n-check-final.log",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt"
    ],
    "attempt": 2,
    "digest": "2e7a59d1f557fd0b59d47a449beefaa6432751c37f51f57f2314c05186a40a41",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/122-web-lint-final.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/123-web-typecheck-final.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/124-web-build-final.log": "cbd85201a5731bafdd9e09e42517c6c7fab21e8838adf6ec802ec7bdc2107cb2",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/125-e2e-sleep-lint-final.log": "b6542ca5daaeb300e90f58bb744145e084eac01074cbd46b77297fbb50cdd846",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/126-i18n-check-final.log": "eb28577cd311e358294b1386a00c33710a63461680cf4109c0bb320f86e53130",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt": "cb85c37beaa2c785da5edd1d28f10d6edbe34e67ee193c856caaa4d043ae7c19"
    }
  },
  {
    "id": "e2e-dialog",
    "attempt": 1,
    "observed": "The final desktop project passed 5/5 and the phone project passed 3/3. Folder-only deletion leaves the seeded file intact; repository keep-files help opens by hover/focus on desktop and inline on phone.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/104-desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/105-mobile-e2e-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/106-phone-ui-review-before-fix.txt",
      "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-desktop.png",
      "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-phone.png",
      "docs/plans/folder-task-delete-copy/evidence/delete-repository-keep-files-info-desktop.png",
      "docs/plans/folder-task-delete-copy/evidence/delete-repository-keep-files-info-phone.png"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/104-desktop-e2e-final.log": "3c877448ac65715be2998922501ee9d3f6a5c594f192e0f214da53326562d343",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/105-mobile-e2e-final.log": "bb3fcb8ba04be60909ba4c7821c249a7ef9fee201a6784056875f4d47c670833",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/106-phone-ui-review-before-fix.txt": "33265fca6c1432bc186a1c693fa1cb209ae7c07c26f3ee979ee3f45e2ccd6dfb",
      "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-desktop.png": "89304ac025e70f6fc02dbd4619f8bf7f47f6fdcc21a37cd42651dec08a1272df",
      "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-phone.png": "cde388012e4783042639852fe28952454b40cc5757300e25e566ec4dcd8359e8",
      "docs/plans/folder-task-delete-copy/evidence/delete-repository-keep-files-info-desktop.png": "36f2641888099ee91b6deb691a3a218d906e71303c9f69482d7dcfdd6d4cdc79",
      "docs/plans/folder-task-delete-copy/evidence/delete-repository-keep-files-info-phone.png": "c62255f1e74d27c5bf986e2b0d7d0efe0e2c7e50b049f7e945b28c464b58ecef"
    },
    "digest": "b255527822ca419d49096c17eb5b0901e5f689ce3e94328f6eae8eaab03b3bea",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The title, executor and folder context, survival message, and actions are grouped in a short confirmation. The separate repository screenshot shows the keep-files tooltip.",
        "visual_verdict": "pass",
        "visual": "At desktop size the centered dialog shows the folder path and notice without clipping; the info tooltip is readable."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-folder-only-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The folder-survival notice and full-width actions make the result clear. The keep-files option stays on one line and its help appears below it.",
        "visual_verdict": "pass",
        "visual": "The phone dialog wraps the path and copy without horizontal overflow; the information disclosure sits below the checkbox row without overlap and keeps a 44px control target."
      }
    }
  },
  {
    "id": "e2e-dialog",
    "observed": "Final desktop project passed 5/5 and phone project passed 3/3. Scratch Worktree shows cleanup effects and keep-files help; Cancel leaves the task present. No phone overflow.",
    "resolution": "Added the source-free Worktree dialog path, visible Runs-on separator, and settled touch-target measurement; final browser projects pass on the final backend source.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/114-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/116-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/117-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log"
    ],
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The title, scratch cleanup effect, keep-files option, help tooltip, and actions are grouped in a short confirmation.",
        "visual_verdict": "pass",
        "visual": "The desktop dialog keeps the consequence and tooltip readable and shows the executor/location separator."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The scratch deletion consequence and keep-files explanation are clear, with visible Delete and Cancel actions.",
        "visual_verdict": "pass",
        "visual": "The phone layout has no horizontal overflow; its inline explanation and touch-sized controls remain usable."
      }
    },
    "attempt": 2,
    "digest": "2e7a59d1f557fd0b59d47a449beefaa6432751c37f51f57f2314c05186a40a41",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/114-mobile-e2e-full-fail.log": "2d6b6ab320b0027af012a20d43b0791ec395370ed89a66104cab3723d6426dc0",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/116-mobile-e2e-full-fail.log": "900cb003840ea9e884d7c8e3437af89534c5b09619067279b954f779ce96b8a4",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/117-mobile-e2e-full-fail.log": "767a7c18cef340b204393f7c86eb36152ae978635b7a3f7282b5a5ee9de50d71",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log": "9aedbb39f932c4b0095874ee71dbfa94165c9a00d37548b98ccc6ae9c538a2bf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log": "7651412faad84a1857c3d71bfaba900229e059b3253f872ad792701d315a4b07",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log": "d939cbbdc330e71c09599f5fb74e4b6a85f971341773f681273cd220a6cbf9cc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log": "8deb298a2864cfad394a7655141147c0e9b935cd13c0ea3a39c6aa38e6d64aa4",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c"
    }
  },
  {
    "id": "keep-files-matrix",
    "observed": "The focused web suite passed 96/96 on the formatted tree, covering keep-files selectors and dialog behavior.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log"
    ],
    "attempt": 3,
    "digest": "239589e692d6a48da5ee6aad1b2e7bcc09707bd0363837afb08712c48b8745b0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858"
    }
  },
  {
    "id": "dialog-render",
    "observed": "The focused web suite passed 96/96; desktop and phone Playwright projects passed 5/5 and 3/3 after formatting.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/122-web-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/123-web-typecheck-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/124-web-build-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/125-e2e-sleep-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/126-i18n-check-final.log",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "attempt": 3,
    "digest": "239589e692d6a48da5ee6aad1b2e7bcc09707bd0363837afb08712c48b8745b0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/122-web-lint-final.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/123-web-typecheck-final.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/124-web-build-final.log": "cbd85201a5731bafdd9e09e42517c6c7fab21e8838adf6ec802ec7bdc2107cb2",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/125-e2e-sleep-lint-final.log": "b6542ca5daaeb300e90f58bb744145e084eac01074cbd46b77297fbb50cdd846",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/126-i18n-check-final.log": "eb28577cd311e358294b1386a00c33710a63461680cf4109c0bb320f86e53130",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt": "cb85c37beaa2c785da5edd1d28f10d6edbe34e67ee193c856caaa4d043ae7c19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "e2e-dialog",
    "observed": "Desktop and phone Playwright projects passed 5/5 and 3/3 on the formatted tree.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/114-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/116-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/117-mobile-e2e-full-fail.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The title, scratch cleanup effect, keep-files option, help tooltip, and actions are grouped in a short confirmation.",
        "visual_verdict": "pass",
        "visual": "The desktop dialog keeps the consequence and tooltip readable and shows the executor/location separator."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The scratch deletion consequence and keep-files explanation are clear, with visible Delete and Cancel actions.",
        "visual_verdict": "pass",
        "visual": "The phone layout has no horizontal overflow; its inline explanation and touch-sized controls remain usable."
      }
    },
    "attempt": 3,
    "digest": "239589e692d6a48da5ee6aad1b2e7bcc09707bd0363837afb08712c48b8745b0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "c7fba4cb821c9af36bc048ac978c20c189d4fbd9388792d7e8a14458aa3dbb2f",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/114-mobile-e2e-full-fail.log": "2d6b6ab320b0027af012a20d43b0791ec395370ed89a66104cab3723d6426dc0",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/116-mobile-e2e-full-fail.log": "900cb003840ea9e884d7c8e3437af89534c5b09619067279b954f779ce96b8a4",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/117-mobile-e2e-full-fail.log": "767a7c18cef340b204393f7c86eb36152ae978635b7a3f7282b5a5ee9de50d71",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log": "9aedbb39f932c4b0095874ee71dbfa94165c9a00d37548b98ccc6ae9c538a2bf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log": "7651412faad84a1857c3d71bfaba900229e059b3253f872ad792701d315a4b07",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log": "d939cbbdc330e71c09599f5fb74e4b6a85f971341773f681273cd220a6cbf9cc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log": "8deb298a2864cfad394a7655141147c0e9b935cd13c0ea3a39c6aa38e6d64aa4",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "keep-files-matrix",
    "attempt": 4,
    "observed": "The six focused web files pass 97/97. The hook regression verifies a retain preview returning not_requested preserves the delete inspection and consent cache, keeps the selected checkbox visible, and makes no third request.",
    "resolution": "The new RED case failed before the hook fix. The final focused run passes; the initial test-length lint finding was resolved by extracting its body into a helper.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-red-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-web-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "edd2d71a5f3368d8ba4858267ab5b20cb5275068c7243dbd9f30efd75923f348",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log": "8a20ce765b369b1e423ddf5d7d5a5aba8ff176f5df2ac692ccfde6d3675ebace",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-red-web.log": "76300aebbc9ee5e1f6f904410113d4b72336eac00b70606d9cb3855a65f7552b",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-web-lint.log": "b4ba0cfb31805218ca6c2a938ad6efbbb0346715528dda281602da29f0e2cafe",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634"
    },
    "digest": "7d367351c5e02812199b84b52190e2724f8b3ed2b95066f208d4286316b485e9",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty"
  },
  {
    "id": "dialog-render",
    "attempt": 4,
    "observed": "Focused component and hook tests pass 97/97; desktop and phone dialog flows pass 5/5 and 3/3 after fresh production builds.",
    "resolution": "Re-ran component coverage and both managed browser projects after the retain-preview state correction; dialog markup and copy are unchanged.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "edd2d71a5f3368d8ba4858267ab5b20cb5275068c7243dbd9f30efd75923f348",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log": "8a20ce765b369b1e423ddf5d7d5a5aba8ff176f5df2ac692ccfde6d3675ebace",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log": "1e7c2f59bab0ec8171813116d74e8c917982f09047a373c7921d65d34496d9a5",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log": "5715d50d5069ce2d22bcaa4ce35f4d18aeb177251b75b7c522b7a3d2f5e7508e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634"
    },
    "digest": "7d367351c5e02812199b84b52190e2724f8b3ed2b95066f208d4286316b485e9",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty"
  },
  {
    "id": "e2e-dialog",
    "attempt": 4,
    "observed": "Managed desktop and phone dialog flows pass 5/5 and 3/3 after production builds. Folder-only deletion, repository consequences, and scratch Worktree keep-files help remain usable after reload.",
    "resolution": "Both current managed projects pass the refreshed scenario after reload. The code correction changes hook cache behavior rather than dialog layout; approved captures remain representative.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "edd2d71a5f3368d8ba4858267ab5b20cb5275068c7243dbd9f30efd75923f348",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log": "1e7c2f59bab0ec8171813116d74e8c917982f09047a373c7921d65d34496d9a5",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log": "5715d50d5069ce2d22bcaa4ce35f4d18aeb177251b75b7c522b7a3d2f5e7508e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c"
    },
    "digest": "7d367351c5e02812199b84b52190e2724f8b3ed2b95066f208d4286316b485e9",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity": "The scratch Worktree consequence, keep-files control, help, and actions form a short sequence.",
        "simplicity_verdict": "pass",
        "visual": "The desktop dialog shows the scratch deletion consequence and help tooltip without clipping.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity": "The scratch effect, keep-files control, inline explanation, and full-width actions make the choices clear.",
        "simplicity_verdict": "pass",
        "visual": "Phone content wraps within the dialog, the info disclosure stays below the checkbox, and no horizontal overflow is reported.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "keep-files-matrix",
    "observed": "The five focused web files pass 90/90, including folder-only keep-files hiding and host, container, remote, and bulk selection cases.",
    "resolution": "Re-ran the keep-files selector and preflight hook suite with the F3 scope behavior in place.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log": "9583bcf6c36546f1b4dc853b91400e0c689e48d3ddd0f3777f87c4b409c32f6c",
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "39a037e21b12d1f7b36d694e51644ffc0abd1c16f3decf761073ea76f2a23bb0"
    },
    "digest": "89a86e1be1fedff3d9df652defe6eb3bf6b66a0883e072b77f1be2675df40a21",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "attempt": 5
  },
  {
    "id": "dialog-render",
    "observed": "The five focused web files pass 90/90. Desktop and phone E2E flows pass with the folder-only notice, worktree consequence, keep-files control, and info disclosure usable.",
    "resolution": "Re-ran dialog and context tests plus the managed desktop and phone browser flows; the backend-only correction leaves UI markup unchanged.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log": "29a440e88262a3a29c42548cbdc9382f11eb20e9dcf7c2ddf50110c446751588",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log": "6f78d709c0b88c1420a0405659a3c5c400206a6cbc777091e586923b9b4a6cbd",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log": "9583bcf6c36546f1b4dc853b91400e0c689e48d3ddd0f3777f87c4b409c32f6c",
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "39a037e21b12d1f7b36d694e51644ffc0abd1c16f3decf761073ea76f2a23bb0"
    },
    "digest": "89a86e1be1fedff3d9df652defe6eb3bf6b66a0883e072b77f1be2675df40a21",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "attempt": 5
  },
  {
    "id": "e2e-dialog",
    "observed": "Managed desktop passes 5/5 after a fresh production build and phone passes 3/3 against the same build. Folder-only, repository, and scratch Worktree flows all pass after reload.",
    "resolution": "Re-ran the dialog scenario on both screen sizes after the F3 backend correction. The UI flow and existing captures remain representative.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-invocation.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-invocation.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log": "29a440e88262a3a29c42548cbdc9382f11eb20e9dcf7c2ddf50110c446751588",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-invocation.log": "631f2c0834817ec8072121885abb1fe378e3e471ff2f52ae9a7fd5e0d81ccaaf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log": "6f78d709c0b88c1420a0405659a3c5c400206a6cbc777091e586923b9b4a6cbd",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-invocation.log": "f69768c528b0b0fc7849441c8fac738ceae9206bb9734fb9b9f268dc8eccf7a7",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c",
      "docs/plans/folder-task-delete-copy/evidence/task-02-checks.txt": "39a037e21b12d1f7b36d694e51644ffc0abd1c16f3decf761073ea76f2a23bb0"
    },
    "digest": "89a86e1be1fedff3d9df652defe6eb3bf6b66a0883e072b77f1be2675df40a21",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity": "The scratch Worktree consequence, keep-files control, help, and actions form a short sequence.",
        "simplicity_verdict": "pass",
        "visual": "The desktop dialog shows the scratch deletion consequence and help tooltip without clipping.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity": "The scratch effect, keep-files control, inline explanation, and full-width actions make the choices clear.",
        "simplicity_verdict": "pass",
        "visual": "Phone content wraps within the dialog, the info disclosure stays below the checkbox, and no horizontal overflow is reported.",
        "visual_verdict": "pass"
      }
    },
    "attempt": 5
  },
  {
    "id": "keep-files-matrix",
    "observed": "The focused five-file web suite passes 90/90 with the declared release-note input present; keep-files selectors and prior delete inspection remain correct.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-web-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-changelog-validate.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt": "2fb03e999a968d06c268a30cc4cfe657213dd13c0dda5f848ba1a49c75837446",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-web-focused.log": "1c98374ef26d82ad83550eff607a0530ee0a2fc06aa0af12e32746853d360ffc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-changelog-validate.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
    },
    "attempt": 6,
    "digest": "3964b4599c8c9c10cfe3dfbd006f1108e8c6f5c2744729b45c339614b43d2d40",
    "verdict": "pass",
    "revision": "77f0a10e7487-dirty",
    "resolution": "Refreshed scenario proof after declaring the PR release note as an input; no production files changed in this refresh."
  },
  {
    "id": "dialog-render",
    "observed": "The focused web suite passes 90/90; managed desktop and phone dialog flows pass 5/5 and 3/3 after reload with context, notice, effects, and help visible.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-web-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-phone-e2e.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt": "2fb03e999a968d06c268a30cc4cfe657213dd13c0dda5f848ba1a49c75837446",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-web-focused.log": "1c98374ef26d82ad83550eff607a0530ee0a2fc06aa0af12e32746853d360ffc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-desktop-e2e.log": "ff489611d7455af846bd7c870328f4cac17080775a3519f79ebb4d842785575a",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-phone-e2e.log": "f56c8c542945eb3440200488bd7af63535874b5f22bfc4848f75c89a0855b7b2"
    },
    "attempt": 6,
    "digest": "3964b4599c8c9c10cfe3dfbd006f1108e8c6f5c2744729b45c339614b43d2d40",
    "verdict": "pass",
    "revision": "77f0a10e7487-dirty",
    "resolution": "Refreshed scenario proof after declaring the PR release note as an input; no production files changed in this refresh."
  },
  {
    "id": "e2e-dialog",
    "observed": "Managed desktop passes 5/5 and phone passes 3/3 on the fresh build. Folder-only, repository help, and scratch Worktree states are captured on both surfaces.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-phone-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-changelog-validate.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-02-delivery-highlight-checks.txt": "2fb03e999a968d06c268a30cc4cfe657213dd13c0dda5f848ba1a49c75837446",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-desktop-e2e.log": "ff489611d7455af846bd7c870328f4cac17080775a3519f79ebb4d842785575a",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-phone-e2e.log": "f56c8c542945eb3440200488bd7af63535874b5f22bfc4848f75c89a0855b7b2",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-changelog-validate.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-captures/create-task-workspace-contents--delete-folder-only-desktop.png": "4b11f31b485e5d878c1f5b75e7106c476c025325683e7b75f218429e71b0520e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-captures/mobile-create-task-workspace-contents--delete-folder-only-phone.png": "3d09940211fb498374a09b340e25e53a8d29aa128b58532c4d77abac746dad90"
    },
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-captures/create-task-workspace-contents--delete-folder-only-desktop.png",
        "simplicity": "The title, Local executor, selected folder, survival notice, and confirmation actions read in order.",
        "simplicity_verdict": "pass",
        "visual": "The desktop dialog fits the viewport and keeps the folder survival message and actions visible without clipping.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r4-captures/mobile-create-task-workspace-contents--delete-folder-only-phone.png",
        "simplicity": "The executor, folder, survival notice, and full-width actions are easy to scan.",
        "simplicity_verdict": "pass",
        "visual": "The phone dialog wraps within the viewport with no horizontal overflow and touch-sized actions.",
        "visual_verdict": "pass"
      }
    },
    "attempt": 6,
    "digest": "3964b4599c8c9c10cfe3dfbd006f1108e8c6f5c2744729b45c339614b43d2d40",
    "verdict": "pass",
    "revision": "77f0a10e7487-dirty",
    "resolution": "Refreshed scenario proof after declaring the PR release note as an input; no production files changed in this refresh."
  }
]

```
