---
id: "01-writing-space"
specification_version: 1
title: "Phone New task writing space"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-003
acceptance_criteria:
  - AC-UI-MOBILE-TASK-LAYOUT-003.1
  - AC-UI-MOBILE-TASK-LAYOUT-003.2
  - AC-UI-MOBILE-TASK-LAYOUT-003.3
  - AC-UI-MOBILE-TASK-LAYOUT-003.4
  - AC-UI-MOBILE-TASK-LAYOUT-003.5
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
---

# Task 01: Phone New task writing space

## Summary

Size the phone prompt from the visible form so its actions stay above the keyboard. Match the workflow frame to the repository frame and stop clipping the executor label.

## In scope

- Phone create-mode height allocation, compact workflow trigger, executor trigger label, keyboard-open footer inset.

## Out of scope

- Desktop, session and edit sizing.
- Task creation behavior and footer copy.

## Acceptance

- Attach is inside the visible viewport with the keyboard open and after it closes, with attachments and a long prompt.
- Repository and workflow frames match; the executor trigger shows no clipped badge.
- Desktop dialog sizing is unchanged.

## UI mocks

Reviewed approved local UI-01 and UI-02 panels: header and footer stay fixed, the prompt fills the body with its toolbar at the bottom, and repository and workflow share one frame. Mock artifacts remain in the workspace and are excluded from this PR.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-form-body.tsx",
  "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-prompt-reference-editor.tsx",
    "apps/web/components/workflow-selector-row.tsx",
    "apps/web/components/workflow-selector-trigger.tsx",
    "apps/web/components/task-create-dialog-options.tsx",
    "apps/web/components/task-create-dialog-options.test.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-escape.spec.ts"
  ],
  "scenarios": [
    {
      "id": "keyboard-toolbar",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-003.1",
        "AC-UI-MOBILE-TASK-LAYOUT-003.2",
        "AC-UI-MOBILE-TASK-LAYOUT-003.5"
      ],
      "owner": "01-writing-space",
      "setup": "669px phone, New task, one attachment, long prompt",
      "action": "focus prompt, shrink visual viewport to 385px, pan it, restore",
      "expected": "Attach and footer stay inside the visible viewport without scrolling the body; prompt shrinks and grows; caret visible; no footer inset while open",
      "check": "mobile-chrome Playwright plus screenshot comparison with ui-01",
      "surfaces": ["phone/keyboard-open", "phone/keyboard-closed"]
    },
    {
      "id": "matched-choices",
      "ac": ["AC-UI-MOBILE-TASK-LAYOUT-003.3"],
      "owner": "01-writing-space",
      "setup": "phone with two workflows",
      "action": "open New task",
      "expected": "repository and workflow triggers have equal height, fill, border and radius; name starts beside the icon",
      "check": "mobile-chrome Playwright computed styles and boxes",
      "surfaces": ["phone/choices"]
    },
    {
      "id": "executor-label",
      "ac": ["AC-UI-MOBILE-TASK-LAYOUT-003.4"],
      "owner": "01-writing-space",
      "setup": "executor profile with type label equal to its name, and one differing with a long name",
      "action": "render the selected trigger",
      "expected": "equal label omitted; differing label whole and name truncates",
      "check": "vitest task-create-dialog-options.test.tsx",
      "surfaces": ["phone/choices", "desktop/dialog"]
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, observable effect and check.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/web && pnpm exec vitest run components/task-create-dialog-options.test.tsx)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts)
(cd apps/web && pnpm run lint && pnpm run typecheck)
```

## Files likely touched

- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task-create-dialog-selectors.tsx`
- `apps/web/components/task-create-dialog-form-body.tsx`
- `apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`
- `apps/web/components/task-prompt-reference-editor.tsx`
- `apps/web/components/workflow-selector-row.tsx`
- `apps/web/components/task-create-dialog-options.tsx`
- `apps/web/components/task-create-dialog-options.test.tsx`
- `apps/web/components/task-create-dialog-footer-slot.tsx`
- `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts`

## Dependencies

None.

## Risks

- Flex propagation through the shared composer can affect session-mode sizing.
- `task-create-dialog-selectors.tsx` is over the file limit; add no new growth that trips lint.

## Parallelism

`parallel-safe`

## Inputs

- [Layout design](../../specs/ui/system-design/mobile-task-layout.md#phone-writing-space-req-ui-mobile-task-layout-003).
- `apps/web/components/task-create-dialog-selectors.tsx`: `TaskDescriptionInput` holds the `dvh` classes.
- `apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`: the inline trigger frame to match.
- `apps/web/components/workflow-selector-row.tsx`: `WorkflowSelectorTrigger`.
- `apps/web/components/task-create-dialog-options.tsx`: `renderExecutorProfileOptionLabel`.
- `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts`: `setSimulatedVisualViewport`, `assertTaskCreateLayout`.

## Results

```json
[
  {
    "id": "keyboard-toolbar",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "5595d27f037675d435c9773438bf88b68fd2224ff42750a3fd1f8cfa110554df",
    "observed": "At a 385px simulated visual viewport, the attachment chip and footer stayed in view while the long prompt scrolled inside the editor. Restoring the viewport grew the editor. The stale body-scroll assertion was updated to check the editor scroll owner and the final task route after creation.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard.png",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard-closed.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard.png": "5401205ec46e8d102a012f1c2214348b6d46fbdf44242a8eb28bb3de483eee9a",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard-closed.png": "93764f3a4b774c65a31e671a4293fc47735b7691f4f28ee1fa928a03395b2232"
    },
    "verdict": "pass",
    "review": {
      "phone/keyboard-open": {
        "capture": "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can keep writing without moving the whole form; the attachment action and submit controls remain reachable.",
        "visual_verdict": "pass",
        "visual": "Compared with UI-01, the existing workspace notice and title field remain present, while the prompt scrolls internally and its toolbar stays at the bottom of the visible composer."
      },
      "phone/keyboard-closed": {
        "capture": "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-writing-space-keyboard-closed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The prompt grows after the keyboard closes without changing the creation controls.",
        "visual_verdict": "pass",
        "visual": "Compared with UI-02, the prompt and surrounding choices retain the existing hierarchy; no executor badge is clipped and the footer is below the content frame."
      }
    }
  },
  {
    "id": "matched-choices",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "5595d27f037675d435c9773438bf88b68fd2224ff42750a3fd1f8cfa110554df",
    "observed": "Repository and workflow controls have equal dimensions, border color and radius, and both labels fit.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png": "a5241133f9364bc2fa2763f003771f856bc80f372592d2dc00b774c54d5a7b62"
    },
    "verdict": "pass",
    "review": {
      "phone/choices": {
        "capture": "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repository and workflow choices are adjacent, consistently sized controls.",
        "visual_verdict": "pass",
        "visual": "Compared with UI-02, the two controls have matching frames and the repository branch label remains readable."
      }
    }
  },
  {
    "id": "executor-label",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "5595d27f037675d435c9773438bf88b68fd2224ff42750a3fd1f8cfa110554df",
    "observed": "The matching executor type label is omitted; a differing type badge stays whole while the executor name truncates as needed. The focused four-file suite passed all 117 tests.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-create-task-dialog.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png": "a5241133f9364bc2fa2763f003771f856bc80f372592d2dc00b774c54d5a7b62",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-create-task-dialog.png": "a18a635354afbc385fe4b8e2ba3c13438f1bbb513a32ce6019e08e72e348eb98"
    },
    "verdict": "pass",
    "review": {
      "phone/choices": {
        "capture": "apps/web/.pr-assets-history/run.fs7E0Yq4/assets/mobile-task-create-composition-phone-writing-space-keeps-the-attachment-action-visible-through-keyboard-resizing--mobile-create-matched-choice-frames.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected executor stays visible beside the prompt controls without an extra interaction.",
        "visual_verdict": "pass",
        "visual": "The selected profile name and differing provider badge remain whole at phone width, and the repository and workflow frames match."
      },
      "desktop/dialog": {
        "capture": "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-create-task-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "The executor selection is visible in the create dialog before the user starts the task.",
        "visual_verdict": "pass",
        "visual": "The existing desktop executor row remains readable and the selected name and profile badge fit without clipping."
      }
    }
  },
  {
    "id": "keyboard-toolbar",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "737741d5883cfb3f0ad670803456432d1c273d095df18ffb2e6bc13dd76ec51e",
    "observed": "phone/keyboard-open: Editor 95px; Attach bottom 278 inside body bottom 285; footer bottom 368 of 385; body scrollTop 0; panned by 60px Attach top 294 and footer bottom 428; phone/keyboard-closed: Editor grew 95px to 320px and the footer inset returned",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-open.png",
      "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-closed.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-open.png": "5744a875bbd5e2ad4da8c22cb8177e252bcdde8ad9ab994525dd143e71cd02eb",
      "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-closed.png": "45d5a7cc744632bd2c4a9320780f88b5053f07abfa3f0fb4d94f13c387c5084c"
    },
    "verdict": "pass",
    "resolution": "Keyboard-open fill, wrapped attachments and Task name focus fixed in QA.",
    "review": {
      "phone/keyboard-open": {
        "capture": "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      },
      "phone/keyboard-closed": {
        "capture": "apps/web/.pr-assets/qa6571/keyboard-toolbar-phone-keyboard-closed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  },
  {
    "id": "matched-choices",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "737741d5883cfb3f0ad670803456432d1c273d095df18ffb2e6bc13dd76ec51e",
    "observed": "phone/choices: Both 313x44px with identical fill, border, radius and font size; label insets 35px and 35px",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/matched-choices-phone-choices.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/matched-choices-phone-choices.png": "aadb0542ac8ddf414169062cdad7368e66122e57754bf6b1fefcfe62f4048248"
    },
    "verdict": "pass",
    "resolution": "Workflow label alignment, size and dark-theme fill fixed in QA.",
    "review": {
      "phone/choices": {
        "capture": "apps/web/.pr-assets/qa6571/matched-choices-phone-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  },
  {
    "id": "executor-label",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "737741d5883cfb3f0ad670803456432d1c273d095df18ffb2e6bc13dd76ec51e",
    "observed": "phone/choices: Equal label omitted (trigger \"Worktree\"); for a long profile name the Worktree badge is whole and the name truncates; desktop/dialog: Equal label omitted (trigger \"Worktree\"); for a long profile name the Worktree badge is whole and the name truncates",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/executor-label-phone-choices.png",
      "apps/web/.pr-assets/qa6571/executor-label-desktop-dialog.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/executor-label-phone-choices.png": "c3b10baaec09561bf27f4e0a94238b88764011fa3f40d2cee4423294e8096e21",
      "apps/web/.pr-assets/qa6571/executor-label-desktop-dialog.png": "79a18952a2ed1bca308fc9717bee618e8aae98242f285d0d49b00da44b9e87f9"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by QA fixes; rechecked.",
    "review": {
      "phone/choices": {
        "capture": "apps/web/.pr-assets/qa6571/executor-label-phone-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      },
      "desktop/dialog": {
        "capture": "apps/web/.pr-assets/qa6571/executor-label-desktop-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  }
]
```
