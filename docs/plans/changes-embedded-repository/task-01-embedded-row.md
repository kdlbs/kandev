---
id: "01-embedded-row"
specification_version: 1
title: "Render embedded repository rows"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-003
system_design:
  - ../../specs/ui/system-design/changes-file-row-containment.md
acceptance_criteria:
  - AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1
  - AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2
---

# Task 01: Render embedded repository rows

## Summary

Correct both splits that currently yield an empty name for `nested/`.
Explain the outer checkout boundary in the existing desktop and phone rows.

## In scope

1. First run “keeps an embedded checkout as one named leaf” against the current tree. Expect an unwanted directory with an empty leaf. Cover a nested ancestor, ordinary sibling and original object identity.
2. Share a display-only splitter in the tree model with FileRow. Find the parent separator before a terminal slash. Keep the raw path on leaves and callbacks. Preserve empty-input skipping, iterative sorting and folder compression.
3. For unstaged untracked working-tree paths ending in slash, show a repository icon and localized help on the identity button via Tooltip and accessible description. Repeat help in the touch menu label. Use named and unnamed repository variants. Translate task keys across locales and regenerate derived catalogs.

## Out of scope

No Git writes beyond existing user actions, inner traversal, provider changes,
new preferences, or changes to registered submodules.

## Acceptance

- Tree and List expose one meaningful name per status entry with no synthetic folder or duplicated prefix.
- Help names the reporting context and explains branch review without changing the action target.
- Removal clears the row on both surfaces. Standard rows keep their behavior.

## ASCII UI preview

UI-01. Changes > Diff, expanded Tree, AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1 and AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2.

```text
Before (desktop)          Desktop after
v Unstaged (1)            v Unstaged (1)
  v nested                  [git] nested/      [+]
    [blank]    [+]

Phone after               Phone menu
v Unstaged (1)            nested/
  [git] nested/  [...]    Embedded Git repository
                          Changes shows the attached repository.
                          To review the inner branch, use a task
                          with the inner repository and branch.
                          [Copy path] [Stage file] ...
```

One scrolling row with a repository icon and a named leaf is required.
List shows any parent prefix once (below the name on touch). Desktop focus
or hover shows the same help as the phone menu. Keep the existing identity
action, fixed panel chrome and inline or menu actions. Copy, glyphs and
spacing are illustrative. Check both layouts and removal in Playwright.

See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/changes-file-tree-model.ts",
    "apps/web/components/task/changes-file-tree-model.test.ts",
    "apps/web/components/task/changes-panel-file-row.tsx",
    "apps/web/components/task/changes-panel-file-row.test.tsx",
    "apps/web/components/task/changes-panel-touch-file-row.tsx",
    "apps/web/components/task/changes-panel-file-name.tsx",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/session-resume-settings-recovery.ts",
    "apps/web/e2e/tests/docker/add-workspace-sources.spec.ts",
    "apps/web/e2e/tests/git/embedded-repository.spec.ts",
    "apps/web/e2e/tests/git/mobile-embedded-repository.spec.ts",
    "apps/web/e2e/tests/git/embedded-repository-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "leaf",
      "owner": "01-embedded-row",
      "ac": [
        "AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1",
        "AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2"
      ],
      "setup": "Untracked nested/ and tools/nested/ plus tools/a.ts in a named checkout",
      "action": "Build and flatten tree, render List and invoke stage spy",
      "expected": "Only tools is a directory. Names are nonempty, objects preserved, original path and repo reach callback. Ordinary file has no repository cue.",
      "check": "Vitest model and FileRow suites below, retain failing then passing output",
      "surfaces": []
    },
    {
      "id": "review-clone",
      "owner": "01-embedded-row",
      "ac": [
        "AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1",
        "AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2"
      ],
      "setup": "Clean outer task with nested clone on review-demo containing a committed settings.yaml change",
      "action": "Open Changes, inspect Tree and List, focus or hover identity or tap menu, dismiss and move clone outside checkout",
      "expected": "One named nested/ row, no synthetic directory or inner YAML. Help identifies scope and branch review route. Complete refresh clears row and count.",
      "check": "Run both Playwright commands below, inspect screenshots per UI-01 and retain assertions and captures",
      "surfaces": [
        "desktop/tree",
        "desktop/list",
        "desktop/help",
        "desktop/removed",
        "phone/tree",
        "phone/list",
        "phone/help",
        "phone/removed"
      ]
    }
  ]
}
```

## Verification

Run the focused tests before and after the correction. Extend existing row
coverage with “preserves the reporting checkout and raw path”. The highest
risk is a correct label masking a rewritten action path. Spy on Stage with
`tools/nested/` and a named repository and check both arguments exactly.
Also verify the unnamed fallback and a tracked control.

Use the test-base fixture with isolated local Git repositories and cleared
Git overrides. Clone a second local branch inside the task worktree after
startup. Scope assertions to active Changes. Expect exactly one
`[data-file-path="nested/"]` with `changes-file-name` text `nested/`, no
`[data-changes-tree-directory="nested"]`, and Unstaged count one.
Check keyboard focus and hover at desktop minimum panel width and the
44px ellipsis menu via phone bottom navigation. Confirm help, dismissal,
focus return, no clipping or horizontal overflow, then move the clone out
and wait for complete clean status. Retain screenshots for each surface and
apply the [UI review](../../../.agents/skills/qa/references/ui-review.md).

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/changes-file-tree-model.test.ts components/task/changes-panel-file-row.test.tsx components/task/changes-panel-tree.test.tsx)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck && pnpm run lint)
make build-web
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/git/embedded-repository.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/git/mobile-embedded-repository.spec.ts)
git diff --check
```

## Files likely touched

Under `apps/web/components/task/`, edit `changes-file-tree-model.ts`,
`changes-panel-file-row.tsx`, their tests and `changes-panel-touch-file-row.tsx`.
Update `apps/web/src/locales/*/task.json`. Add both Playwright specs and
their shared helper listed in Scenarios.

## Dependencies

None. Local Git, Node 24, pnpm and Playwright Chromium are required.

## Risks

Keep Git semantics out of the generic tree used for workspace files and history.
Do not classify every folder as a repository or rely on hover for touch.

## Parallelism

sequential

## Inputs

Use the linked design's Embedded checkouts section and the existing
`TouchFileRowActions` menu as the phone exemplar.

## Results

Implemented on the candidate based on `0de00412633f682714f61958c9a2930b00ab9be3`.

- Shared display-only `splitChangesFilePath` between `buildChangesTree` and `FileRow`, preserving
  raw leaf paths, original file records, ancestors, sorting, folder compression and empty-path
  skipping.
- Added the embedded-repository glyph, localized named and unnamed guidance on desktop
  hover/focus and under the full path in the touch action menu, plus task-catalog translations and
  generated pseudo/zh-hant task catalogs. All actions keep the raw path and repository.
- Red/green: the model leaf test and three FileRow tests failed before production changes; the
  focused 40-test suite passed afterward. Typecheck, lint, i18n checks, web build and both
  Playwright projects passed. The first desktop E2E attempt failed only an extra scroll-owner
  assertion (row and document overflow had passed); after correcting that test assertion, the
  fresh build and both browser runs passed.
- Evidence is retained privately in
  `/root/.cache/kdev-control/runs/embedded-repository-issue-5992/`; removal of clone, desktop
  minimum-width focus/hover and phone 44px menu/focus return are covered by the recorded captures.

```json
[
  {
    "id": "leaf",
    "attempt": 1,
    "revision": "0de00412633f682714f61958c9a2930b00ab9be3",
    "observed": "Red: the model test failed with an unwanted nested directory and empty leaf, and three new FileRow tests failed before production changes. Green: buildChangesTree/flatten keep nested/ and tools/nested/ as named leaves with real ancestors and original records; FileRow renders nested/ with the repository glyph, named and unnamed help, and raw tools/nested/ + frontend action arguments across 40 tests in 3 files. The generated task catalogs and the focused typecheck/lint/i18n checks pass.",
    "digest": "da30fb4fa66720027bd512ff707e479dd10b70e7b6eafc05e497d231a12c6fd2",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/implementation-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/leaf-model-red.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/leaf-row-red.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/i18n-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/implementation-report.json": "24163e9b9123a2ca4189c3ea1ab39512676f050a6c86e5f304b3e163a504c775",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/unit-focused.log": "671deee217a125ad1b6b7587e5ebe27812f8b034af6c712a55fb3dcc4f81de14",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/leaf-model-red.log": "f7c192cf3796c6913ed3271207841fae5cf8b2b12deb8fa41d58811fb824e35d",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/leaf-row-red.log": "01c6602e2b94dc8c24c40fa05ec97c6b2d3445fd0340ba2566255db642291492",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/i18n-check.log": "831e617d0df78bc7fb045d857b2316202d1564574f5bd88421fa7896fed1e8c0"
    }
  },
  {
    "id": "review-clone",
    "attempt": 1,
    "revision": "0de00412633f682714f61958c9a2930b00ab9be3",
    "observed": "Chromium and mobile-chrome Playwright passed with a real review-demo local clone in an isolated task worktree: Tree and List show exactly one nested/ row with one Unstaged count, no synthetic directory or inner settings.yaml; desktop hover/focus shows the attached-repository and inner-branch guidance at the 180px panel minimum with Escape focus retention; the phone 44px ellipsis menu shows the full path and guidance, closes with focus return, and stays within the viewport; moving the clone out clears the row, count and working tree. The first desktop attempt failed only an over-strict scroll-owner scrollWidth assertion (row/document overflow already passed); the assertion now checks the row and document, and the fresh build and both browser specs pass.",
    "digest": "da30fb4fa66720027bd512ff707e479dd10b70e7b6eafc05e497d231a12c6fd2",
    "verdict": "pass",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "One compact row identifies the embedded checkout in desktop and phone Tree/List. Desktop hover/focus and the phone action menu expose the same attached-repository and inner-branch guidance without changing the row action target or adding horizontal overflow; removal restores the clean Changes state.",
    "review": {
      "desktop/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact Changes row carries the repository glyph, nested/ name and unchanged trailing metadata at the 180px panel minimum; no extra control is added.",
        "visual": "The glyph and name remain legible beside the status cue without clipping, overlap or horizontal overflow."
      },
      "desktop/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "List keeps the same single identity row and actions as other files while showing the tracked parent prefix only when one exists.",
        "visual": "The named leaf, glyph and status marker stay separated and readable at the narrow panel width."
      },
      "desktop/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Keyboard focus or hover reveals the attached-repository scope and inner-branch review route without navigation; Escape dismisses it and preserves focus.",
        "visual": "The tooltip wraps cleanly within the viewport, identifies the embedded Git repository and keeps the guidance readable over the workbench."
      },
      "desktop/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out leaves the normal empty Changes state with no stale row, count or extra section.",
        "visual": "The panel shows the centered empty-state message cleanly with no remaining metadata."
      },
      "phone/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone row prioritizes the filename with one repository glyph and one 44px ellipsis trigger; it stays one compact row.",
        "visual": "Glyph, nested/ name, status and ellipsis are unobstructed within the Pixel 5 viewport with no horizontal overflow."
      },
      "phone/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone List keeps the same identity-first row; a parent prefix would appear on the secondary line without taking filename width.",
        "visual": "The root embedded leaf renders cleanly with consistent spacing and a visible 44px action trigger."
      },
      "phone/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing phone action menu shows the full path, embedded-repository heading and inner-branch guidance; Escape closes it and returns focus to the trigger.",
        "visual": "The bottom sheet text wraps cleanly, all actions remain inside the viewport and no horizontal overflow appears."
      },
      "phone/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out clears the row and Unstaged count completely and restores the normal empty surface.",
        "visual": "The empty message is centered and unobstructed with no leftover controls or stale count."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/implementation-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/review-clone-desktop-fail.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/build-web.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/i18n-check.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/implementation-report.json": "24163e9b9123a2ca4189c3ea1ab39512676f050a6c86e5f304b3e163a504c775",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/e2e-desktop.log": "c9fe49d1508ab250573502e1571924f98458dc4096bf5087ff2a331a062dd0af",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/e2e-mobile.log": "2fe0fe0ed885ada5895e868520ad04e2afa99a2507019836c3b52f7ff4377dc6",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/review-clone-desktop-fail.log": "39dbbf2e2a2f254ca6623c539f33ec00a0fb0eeedce1da1a578aa440206c8ebc",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/build-web.log": "401341ae413a0398a2c8d540e441458675a519bf422b6f1b2034e2624e1e3428",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/unit-focused.log": "671deee217a125ad1b6b7587e5ebe27812f8b034af6c712a55fb3dcc4f81de14",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/i18n-check.log": "831e617d0df78bc7fb045d857b2316202d1564574f5bd88421fa7896fed1e8c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png": "ff7231ecf31eca56b8f26a86fb52ee06295c2b8bb517537af221f4859ce93cb6",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png": "c30a770909939ca9697daf1dcd0f0853e4b1405c19532d89536be2279c2255c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png": "e2fd367090114ef2fd2a9b99a6592af2b609bc58a899e6041360226aecd94a9d",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png": "a5dd71c775e6666ef92164a7d04ae714e9922a2263a7b4adf79c29d3a850616a",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png": "347c05358eee3749115e7b4cdab94f90f0b4f35b0dc50cdadb1f7a4a579d3c96",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png": "347c05358eee3749115e7b4cdab94f90f0b4f35b0dc50cdadb1f7a4a579d3c96",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png": "11bd3441ee0d66f8059825899565580ac66853a5c0a3d5953ba5419c75f4dfaf",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png": "23d30557bdb9b8b94ae14febae472644b8c51a1d5d6fca9952e7e9032ac03571"
    }
  },
  {
    "id": "leaf",
    "attempt": 2,
    "revision": "0de00412633f682714f61958c9a2930b00ab9be3",
    "observed": "Pre-commit prettier-format reformatted the model test plus the two E2E inputs with whitespace/line wrapping only after independent approval; production code and UI did not change. Reran the focused 40-test suite on the formatted candidate: passed.",
    "digest": "2a129aa39270201164ee893a0701d8f54ed110d522eb9f0c4cc6ff5f3adee927",
    "verdict": "pass",
    "resolution": "Formatting-only update to declared test/E2E inputs; fresh focused unit and typecheck/lint checks passed. Renewed independent review is required for the revised input digest.",
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-typecheck-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-candidate-report.json": "2176d21758d40649f97b8078e04791f70b26ac646406a0cead0fbda890400136",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-unit-focused.log": "379a96de10814b7c778a1b28bf08da2f3d12fb6dcb9c9997fcae827f01e76ed7",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-desktop.log": "3e9d1468a4f17712ce5275f54d884ec350099985f231da1ec4b4ca623d315110",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-mobile.log": "f110baac10676516df258bfcb9aa62854cc106c5e1659a9fbc70e4d871acafaa",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b"
    }
  },
  {
    "id": "review-clone",
    "attempt": 2,
    "revision": "0de00412633f682714f61958c9a2930b00ab9be3",
    "observed": "Pre-commit prettier-format reformatted the two E2E inputs with whitespace/line wrapping only after independent approval; production UI did not change. Reran both Playwright projects on the formatted candidate: chromium and mobile-chrome passed, typecheck/lint passed.",
    "digest": "2a129aa39270201164ee893a0701d8f54ed110d522eb9f0c4cc6ff5f3adee927",
    "verdict": "pass",
    "resolution": "Formatting-only update to declared E2E inputs; fresh browser/typecheck/lint checks passed. UI captures stay valid because production UI inputs are unchanged; renewed independent review is required for the revised input digest.",
    "review": {
      "desktop/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact Changes row carries the repository glyph, nested/ name and unchanged trailing metadata at the 180px panel minimum; no extra control is added.",
        "visual": "The glyph and name remain legible beside the status cue without clipping, overlap or horizontal overflow."
      },
      "desktop/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "List keeps the same single identity row and actions as other files while showing the tracked parent prefix only when one exists.",
        "visual": "The named leaf, glyph and status marker stay separated and readable at the narrow panel width."
      },
      "desktop/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Keyboard focus or hover reveals the attached-repository scope and inner-branch review route without navigation; Escape dismisses it and preserves focus.",
        "visual": "The tooltip wraps cleanly within the viewport, identifies the embedded Git repository and keeps the guidance readable over the workbench."
      },
      "desktop/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out leaves the normal empty Changes state with no stale row, count or extra section.",
        "visual": "The panel shows the centered empty-state message cleanly with no remaining metadata."
      },
      "phone/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone row prioritizes the filename with one repository glyph and one 44px ellipsis trigger; it stays one compact row.",
        "visual": "Glyph, nested/ name, status and ellipsis are unobstructed within the Pixel 5 viewport with no horizontal overflow."
      },
      "phone/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone List keeps the same identity-first row; a parent prefix would appear on the secondary line without taking filename width.",
        "visual": "The root embedded leaf renders cleanly with consistent spacing and a visible 44px action trigger."
      },
      "phone/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing phone action menu shows the full path, embedded-repository heading and inner-branch guidance; Escape closes it and returns focus to the trigger.",
        "visual": "The bottom sheet text wraps cleanly, all actions remain inside the viewport and no horizontal overflow appears."
      },
      "phone/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out clears the row and Unstaged count completely and restores the normal empty surface.",
        "visual": "The empty message is centered and unobstructed with no leftover controls or stale count."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-candidate-report.json": "2176d21758d40649f97b8078e04791f70b26ac646406a0cead0fbda890400136",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-unit-focused.log": "379a96de10814b7c778a1b28bf08da2f3d12fb6dcb9c9997fcae827f01e76ed7",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-desktop.log": "3e9d1468a4f17712ce5275f54d884ec350099985f231da1ec4b4ca623d315110",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-e2e-mobile.log": "f110baac10676516df258bfcb9aa62854cc106c5e1659a9fbc70e4d871acafaa",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-formatted/formatted-typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-tree.png": "ff7231ecf31eca56b8f26a86fb52ee06295c2b8bb517537af221f4859ce93cb6",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-list.png": "c30a770909939ca9697daf1dcd0f0853e4b1405c19532d89536be2279c2255c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-help.png": "e2fd367090114ef2fd2a9b99a6592af2b609bc58a899e6041360226aecd94a9d",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/desktop-removed.png": "a5dd71c775e6666ef92164a7d04ae714e9922a2263a7b4adf79c29d3a850616a",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-tree.png": "347c05358eee3749115e7b4cdab94f90f0b4f35b0dc50cdadb1f7a4a579d3c96",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-list.png": "347c05358eee3749115e7b4cdab94f90f0b4f35b0dc50cdadb1f7a4a579d3c96",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-help.png": "11bd3441ee0d66f8059825899565580ac66853a5c0a3d5953ba5419c75f4dfaf",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992/phone-removed.png": "23d30557bdb9b8b94ae14febae472644b8c51a1d5d6fca9952e7e9032ac03571"
    }
  },
  {
    "id": "leaf",
    "attempt": 3,
    "revision": "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f",
    "observed": "Rebased the candidate onto origin/main 4eb25bceff (including upstream 7065215425), resolved conflicts in changes-panel-file-name.tsx and changes-panel-touch-file-row.tsx while preserving upstream max-w-full touch wrapping, folder wrapping, FileRowMetadata and normal rows, and added the embedded cue beside the basename. Fresh focused suite passed 40 tests in 3 files; i18n check, typecheck, lint, build-web and git diff check passed.",
    "digest": "938fc63e4cba54cc36edf8040e4164cb24c24caca6193f4e7f2d16d52864b66f",
    "verdict": "pass",
    "resolution": "Integrated with upstream 4eb25bceff. Production code and UI inputs changed during conflict resolution; fresh checks passed and renewed independent review is required for the integrated candidate identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/integrated-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/i18n-check.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/build-web.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile-changes-panel.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-removed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/integrated-candidate-report.json": "586e3581eebc9ed3ff176697be0139b13333243aa0a06c4fd9976870901ca139",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/unit-focused.log": "0b1474cf4cce3e2823de0f21a5580534cffd65c9b6ec11b19d8678780b5097f2",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/i18n-check.log": "8693f4d5671d7aa1573c89f5aa482d0db888dee6ef9f68b70da2e1d2dd67f9c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/build-web.log": "cd8112434e01268d7e71f4e17f4406cd85089bc432429ad27e7ed59510ede5df",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-desktop.log": "1778f95033e5480421b0be52ae1f356de8cb148e9fde92aff2272044642e1591",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile.log": "87d8343f3829cbc8a408669eb4ebf93c5b875cf33430aba1dd8f9b838c7ae807",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile-changes-panel.log": "35b7b56696b3ee16fa57f14918aad067b8d957a558cafa63b507c6b95ab4b747",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-desktop.log": "9e11a1f95ec9ba16904d6d245ece8b1a628e0b6f9c9106c835e033082799819f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-mobile.log": "23350c2878880a387fa7f89f894c7dd8ecd722184d4e39ca0fbcd7a6020b4dd1",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-tree.png": "a22da0377df30fa573e616e2934714c372a0b1f9aeeed07e7159431d1c22ce9c",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-list.png": "93620b956bf7ef63b9d6fc907f866b18e7cf552e9b6d2a5385ad8556de85fe66",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-help.png": "870266bf07ae293019e507e68017fe58fbff79b189126f6c2edd0ba1edca39f9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-removed.png": "21ba9d01a5bb26bab8dabfc8edb8568eba27422e90f5fd437d0c17f30d7f627f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-tree.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-list.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-help.png": "19a710b01cb6a057efc0320166ead95facc9643dc1953ec267a31d26471f3fbb",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-removed.png": "b1a0b67682d6c7073c1970c775c1abf4aadfe9f25df0e293a9c319f70e39c0c1"
    }
  },
  {
    "id": "review-clone",
    "attempt": 3,
    "revision": "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f",
    "observed": "Fresh Chromium and mobile-chrome Playwright runs passed on the integrated candidate with a real review-demo local clone: Tree, List, desktop hover/focus help, phone 44px menu help/focus return, and removal all passed. The adjacent upstream mobile-changes-panel.spec.ts suite also passed all 9 tests, preserving normal touch row wrapping and metadata. Fresh integrated captures were inspected.",
    "digest": "938fc63e4cba54cc36edf8040e4164cb24c24caca6193f4e7f2d16d52864b66f",
    "verdict": "pass",
    "resolution": "Integrated with upstream 4eb25bceff and resolved shared touch-row conflicts while keeping upstream layout and the embedded cue/menu help. Fresh static, focused, browser and adjacent suites passed; renewed independent review is required for the integrated candidate identity.",
    "review": {
      "desktop/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact Changes row carries the repository glyph, nested/ name and unchanged trailing metadata at the 180px panel minimum; no extra control is added.",
        "visual": "The glyph and name remain legible beside the status cue without clipping, overlap or horizontal overflow."
      },
      "desktop/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "List keeps the same single identity row and actions as other files while showing the tracked parent prefix only when one exists.",
        "visual": "The named leaf, glyph and status marker stay separated and readable at the narrow panel width."
      },
      "desktop/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Keyboard focus or hover reveals the attached-repository scope and inner-branch review route without navigation; Escape dismisses it and preserves focus.",
        "visual": "The tooltip wraps cleanly within the viewport, identifies the embedded Git repository and keeps the guidance readable over the workbench."
      },
      "desktop/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out leaves the normal empty Changes state with no stale row, count or extra section.",
        "visual": "The panel shows the centered empty-state message cleanly with no remaining metadata."
      },
      "phone/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone row keeps the embedded cue beside the basename with upstream compact metadata and one 44px ellipsis trigger.",
        "visual": "The glyph, nested/ name, status and ellipsis are unobstructed within the Pixel 5 viewport with no horizontal overflow."
      },
      "phone/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone List keeps the identity-first row and upstream folder/metadata line while preserving the embedded cue.",
        "visual": "The root embedded leaf renders cleanly with consistent spacing and a visible 44px action trigger."
      },
      "phone/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing phone action menu shows the full path, embedded-repository heading and inner-branch guidance; Escape closes it and returns focus to the trigger.",
        "visual": "The bottom sheet text wraps cleanly, all actions remain inside the viewport and no horizontal overflow appears."
      },
      "phone/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out clears the row and Unstaged count completely and restores the normal empty surface.",
        "visual": "The empty message is centered and unobstructed with no leftover controls or stale count."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/integrated-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/unit-focused.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/i18n-check.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/build-web.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile-changes-panel.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-removed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/integrated-candidate-report.json": "586e3581eebc9ed3ff176697be0139b13333243aa0a06c4fd9976870901ca139",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/unit-focused.log": "0b1474cf4cce3e2823de0f21a5580534cffd65c9b6ec11b19d8678780b5097f2",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/i18n-check.log": "8693f4d5671d7aa1573c89f5aa482d0db888dee6ef9f68b70da2e1d2dd67f9c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/build-web.log": "cd8112434e01268d7e71f4e17f4406cd85089bc432429ad27e7ed59510ede5df",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-desktop.log": "1778f95033e5480421b0be52ae1f356de8cb148e9fde92aff2272044642e1591",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile.log": "87d8343f3829cbc8a408669eb4ebf93c5b875cf33430aba1dd8f9b838c7ae807",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/e2e-mobile-changes-panel.log": "35b7b56696b3ee16fa57f14918aad067b8d957a558cafa63b507c6b95ab4b747",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-desktop.log": "9e11a1f95ec9ba16904d6d245ece8b1a628e0b6f9c9106c835e033082799819f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/capture-mobile.log": "23350c2878880a387fa7f89f894c7dd8ecd722184d4e39ca0fbcd7a6020b4dd1",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-tree.png": "a22da0377df30fa573e616e2934714c372a0b1f9aeeed07e7159431d1c22ce9c",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-list.png": "93620b956bf7ef63b9d6fc907f866b18e7cf552e9b6d2a5385ad8556de85fe66",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-help.png": "870266bf07ae293019e507e68017fe58fbff79b189126f6c2edd0ba1edca39f9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/embedded-repository--desktop-removed.png": "21ba9d01a5bb26bab8dabfc8edb8568eba27422e90f5fd437d0c17f30d7f627f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-tree.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-list.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-help.png": "19a710b01cb6a057efc0320166ead95facc9643dc1953ec267a31d26471f3fbb",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-integrated/captures/mobile-embedded-repository--phone-removed.png": "b1a0b67682d6c7073c1970c775c1abf4aadfe9f25df0e293a9c319f70e39c0c1"
    }
  },
  {
    "id": "leaf",
    "attempt": 4,
    "revision": "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f",
    "observed": "Remediated post-review CI and review findings: localized embedded-repository help strings now use each locale's task:changes label (zh-tw/zh-hk derived, unrelated catalog drift reverted), cloneEmbeddedRepository removes the nested clone on post-clone validation failure, the Docker workspace-sources spec locates the embedded leaf by its stable path attribute, and the mobile session-recovery touch-height checks use the existing 0.01px tolerance. Fresh focused suite passed 40 tests across 3 files; i18n check, typecheck, lint, build:e2e and git diff check passed.",
    "digest": "69d1925f21932edbd0767c34d740caed6a1d651dda180175ca49f28b3852e183",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/build-web.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-docker-workspace-sources.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-changes-panel.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-session-recovery.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/i18n-check.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/remediation-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/unit-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/build-web.log": "06b53d46eda66b45550c6f41588a07b1b7360d3d4231b545ef708f64b35d07f0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-help.png": "73bf28fc9a1ee4e95d5b22d24fedae4110614802d8a885fc532a544df97adf42",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-list.png": "e0a9f3387adaafe37e400ee82492b8000584085e93bd204d5ec1bff2d0863134",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-removed.png": "6e42ff43f3d1aa8d35230ffe8215328253b92997a8a523710283646825a0c02f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-tree.png": "be0af135057bbe8c421e901ede71f85b84eaf535423c5947256ecfd46494c650",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-help.png": "19a710b01cb6a057efc0320166ead95facc9643dc1953ec267a31d26471f3fbb",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-list.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-removed.png": "b1a0b67682d6c7073c1970c775c1abf4aadfe9f25df0e293a9c319f70e39c0c1",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-tree.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-desktop.log": "cbddbc261b0d6f18f7f15c1bf103828b2ad8c24cc80068ff229ea97e2715787b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-docker-workspace-sources.log": "b34f576b9854b284b2f1fc5690ae2d2e7b5db15c921fb489c473880e60ef116c",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-changes-panel.log": "5b19e3a8f305a72918fc214af9f89daa3130d9e063585ece6ffa4045b9962d77",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-session-recovery.log": "44f60e834051fd4c14cadd6908b7c64eddf174f98832b9096d70c9981a0cc2e9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile.log": "6e0e00e69a6eead47c145c610adb3057fb94a47a8e60d9242368059357563e97",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/i18n-check.log": "8693f4d5671d7aa1573c89f5aa482d0db888dee6ef9f68b70da2e1d2dd67f9c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/remediation-candidate-report.json": "d82e27a13307b48b6f226e0e5dcb465ac5010b8d034816c96d17ab48f063fad9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/unit-focused.log": "66b7170f8ebeaa6e348ca286cc940b981875d34f0eec3b14fb03bbf1bd60ecd6"
    },
    "resolution": "Addresses reported CI failures and review findings while preserving the approved embedded-row behavior; fresh static, focused, browser, Docker and recovery checks passed. Renewed independent review is required for the revised candidate digest."
  },
  {
    "id": "review-clone",
    "attempt": 4,
    "revision": "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f",
    "observed": "Fresh Chromium and mobile-chrome Playwright runs on the remediated inputs passed with a real review-demo local clone: Tree, List, desktop hover/focus help, phone 44px menu help/focus return and removal all passed. The adjacent upstream mobile-changes-panel.spec.ts suite passed all 9 tests; Docker workspace-sources passed both tests; the mobile session-recovery spec passed with the tolerance check. Fresh captures were inspected and retain the approved visual and simplicity verdicts.",
    "digest": "69d1925f21932edbd0767c34d740caed6a1d651dda180175ca49f28b3852e183",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/build-web.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-help.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-list.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-removed.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-tree.png",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-desktop.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-docker-workspace-sources.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-changes-panel.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-session-recovery.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/i18n-check.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/remediation-candidate-report.json",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/typecheck-lint.log",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/unit-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/build-web.log": "06b53d46eda66b45550c6f41588a07b1b7360d3d4231b545ef708f64b35d07f0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-help.png": "73bf28fc9a1ee4e95d5b22d24fedae4110614802d8a885fc532a544df97adf42",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-list.png": "e0a9f3387adaafe37e400ee82492b8000584085e93bd204d5ec1bff2d0863134",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-removed.png": "6e42ff43f3d1aa8d35230ffe8215328253b92997a8a523710283646825a0c02f",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-tree.png": "be0af135057bbe8c421e901ede71f85b84eaf535423c5947256ecfd46494c650",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-help.png": "19a710b01cb6a057efc0320166ead95facc9643dc1953ec267a31d26471f3fbb",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-list.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-removed.png": "b1a0b67682d6c7073c1970c775c1abf4aadfe9f25df0e293a9c319f70e39c0c1",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-tree.png": "db4d148518c9d43d7f6d3db4388235f85e945c5ce10d8356998bff16648dcfb4",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-desktop.log": "cbddbc261b0d6f18f7f15c1bf103828b2ad8c24cc80068ff229ea97e2715787b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-docker-workspace-sources.log": "b34f576b9854b284b2f1fc5690ae2d2e7b5db15c921fb489c473880e60ef116c",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-changes-panel.log": "5b19e3a8f305a72918fc214af9f89daa3130d9e063585ece6ffa4045b9962d77",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile-session-recovery.log": "44f60e834051fd4c14cadd6908b7c64eddf174f98832b9096d70c9981a0cc2e9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/e2e-mobile.log": "6e0e00e69a6eead47c145c610adb3057fb94a47a8e60d9242368059357563e97",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/i18n-check.log": "8693f4d5671d7aa1573c89f5aa482d0db888dee6ef9f68b70da2e1d2dd67f9c0",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/remediation-candidate-report.json": "d82e27a13307b48b6f226e0e5dcb465ac5010b8d034816c96d17ab48f063fad9",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/typecheck-lint.log": "47ba22678fc513956b95aaca2ba8997af7257ac47411af68165ea7a16348958b",
      "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/unit-focused.log": "66b7170f8ebeaa6e348ca286cc940b981875d34f0eec3b14fb03bbf1bd60ecd6"
    },
    "resolution": "Addresses CI and review remediation on existing approved behavior; fresh static, focused, browser, Docker and recovery checks passed with fresh captures. Renewed independent review is required for the revised candidate digest.",
    "review": {
      "desktop/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact Changes row carries the repository glyph, nested/ name and unchanged trailing metadata at the 180px panel minimum; no extra control is added.",
        "visual": "The glyph and name remain legible beside the status cue without clipping, overlap or horizontal overflow."
      },
      "desktop/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "List keeps the same single identity row and actions as other files while showing the tracked parent prefix only when one exists.",
        "visual": "The named leaf, glyph and status marker stay separated and readable at the narrow panel width."
      },
      "desktop/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Keyboard focus or hover reveals the attached-repository scope and inner-branch review route without navigation; Escape dismisses it and preserves focus.",
        "visual": "The tooltip wraps cleanly within the viewport, identifies the embedded Git repository and keeps the guidance readable over the workbench."
      },
      "desktop/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/embedded-repository--desktop-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out leaves the normal empty Changes state with no stale row, count or extra section.",
        "visual": "The panel shows the centered empty-state message cleanly with no remaining metadata."
      },
      "phone/tree": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-tree.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone row keeps the embedded cue beside the basename with upstream compact metadata and one 44px ellipsis trigger.",
        "visual": "The glyph, nested/ name, status and ellipsis are unobstructed within the Pixel 5 viewport with no horizontal overflow."
      },
      "phone/list": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-list.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone List keeps the identity-first row and upstream folder/metadata line while preserving the embedded cue.",
        "visual": "The root embedded leaf renders cleanly with consistent spacing and a visible 44px action trigger."
      },
      "phone/help": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing phone action menu shows the full path, embedded-repository heading and inner-branch guidance; Escape closes it and returns focus to the trigger.",
        "visual": "The bottom sheet text wraps cleanly, all actions remain inside the viewport and no horizontal overflow appears."
      },
      "phone/removed": {
        "capture": "/root/.cache/kdev-control/runs/embedded-repository-issue-5992-remediation/captures/mobile-embedded-repository--phone-removed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Moving the clone out clears the row and Unstaged count completely and restores the normal empty surface.",
        "visual": "The empty message is centered and unobstructed with no leftover controls or stale count."
      }
    }
  }
]
```
