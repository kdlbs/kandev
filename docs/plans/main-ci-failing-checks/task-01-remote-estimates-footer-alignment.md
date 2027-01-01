---
id: "01-remote-estimates-footer-alignment"
specification_version: 1
title: "Align the recovery estimate footer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.6
  - AC-PLATFORM-REMOTE-CONTINUITY-005.8
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 01: Align the recovery estimate footer

## Summary

Fix the desktop task-create footer alignment failure in the current main E2E run while preserving wrapped notices, short-viewport behavior, and compact phone actions.

## In scope

- Inspect the failed trace and screenshot from E2E run 52957682766, shard 22/28.
- Correct the layout so the supporting workspace notice is vertically centered with Cancel and the launch action.
- Preserve the existing one-pixel E2E tolerance and short-viewport checks.

## Out of scope

- Changing recovery estimate content or profile selection behavior.
- Relaxing the geometry assertion or changing global retry settings.
- Changing phone compact actions or the stacked short-viewport layout.

## Acceptance

- At the desktop viewport, the centers of the notice, Cancel, and launch action differ by at most 1 CSS pixel.
- The focused E2E case passes with retries disabled.
- The notice still wraps and remains visible with both actions at the short viewport.

## UI mocks

The [mock source](mocks.html) and rendered [UI-01: Desktop task-create footer](../../../apps/web/.pr-assets/mocks/main-ci-failing-checks/ui-01-desktop-task-create-footer.png) show Before and After at the same scale. This view covers AC-PLATFORM-REMOTE-CONTINUITY-005.6 and AC-PLATFORM-REMOTE-CONTINUITY-005.8. The desktop notice and both actions share one row, with the notice center within 1 CSS pixel of both actions. Existing short-viewport stacking and compact phone actions stay unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-host-setup-action.tsx",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-supporting-notice.tsx",
    "apps/web/e2e/tests/task/remote-01-estimates-helpers.ts",
    "apps/web/e2e/tests/task/remote-01-estimates.spec.ts",
    "docs/specs/platform/requirements/remote-executor-continuity.md",
    "docs/specs/platform/system-design/remote-executor-continuity.md",
    "docs/plans/main-ci-failing-checks/mocks.html"
  ],
  "scenarios": [
    {
      "id": "desktop-footer-center",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.6",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.8"
      ],
      "owner": "01-remote-estimates-footer-alignment",
      "setup": "Open task creation at the 1440x900 desktop viewport and select a Worktree profile with a workspace hint.",
      "action": "Measure the supporting notice, Cancel action, and launch action bounding boxes.",
      "expected": "All three vertical centers differ by at most 1 CSS pixel; wrapped text and short-viewport placement remain intact.",
      "check": "(cd apps/web && pnpm e2e:run --host --project chromium tests/task/remote-01-estimates.spec.ts --grep \"recovery estimates follow the selected profile without moving task controls\" --workers=1 --retries=0)",
      "surfaces": [
        "desktop/task-create-dialog/full-desktop",
        "desktop/task-create-dialog/short-viewport"
      ]
    }
  ]
}
```

## Verification

Run the focused Chromium case with one worker and retries disabled:

```bash
cd apps/web
pnpm e2e:run --host --project chromium tests/task/remote-01-estimates.spec.ts --grep "recovery estimates follow the selected profile without moving task controls" --workers=1 --retries=0
```

## Files likely touched

- `apps/web/components/task-create-dialog-host-setup-action.tsx` and the task-create footer context.
- `apps/web/e2e/tests/task/remote-01-estimates.spec.ts` only if a distinct test defect is demonstrated; preserve the alignment tolerance.

## Dependencies

None.

## Risks

- A CSS adjustment for the desktop row could alter the short-viewport arrangement. Keep both layouts covered by the focused E2E scenario.

## Parallelism

Can run independently from work order 02.

## Inputs

- E2E run 52957682766, failed shard 22/28, test `task/remote-01-estimates.spec.ts`.
- Requirement AC-PLATFORM-REMOTE-CONTINUITY-005.8 and its current system design.

## Results

- Root cause: the task host setup wrapper was a desktop column with a 4px vertical gap. Its hidden, zero-height sign-in status item remained before the workspace notice, shifting the notice 2px below the centered wrapper. The wrapper now becomes a wrapped row with centered children at desktop widths; compact layouts keep the original column.
- Red: `pnpm e2e:run --host --project chromium tests/task/remote-01-estimates.spec.ts --grep "recovery estimates follow the selected profile without moving task controls" --workers=1 --retries=0` failed with the reproduced 2px mismatch.
- Green: `pnpm e2e:run --host --reuse-build --project chromium tests/task/remote-01-estimates.spec.ts --grep "recovery estimates follow the selected profile without moving task controls" --workers=1 --retries=0` passed after the layout change. The same scenario checks the 720x450 short viewport and wrapped multi-repository notice.
- No E2E assertion or product copy changed.

```json
[
  {
    "id": "desktop-footer-center",
    "attempt": 1,
    "observed": "The supporting notice aligns with both footer actions within 1 CSS pixel at desktop width and remains visible in the short and wrapped layouts.",
    "revision": "ec89c41705a131d987e6f71530dc41fd6e3c084e with current task-01 code and mock source included in the input digest",
    "digest": "e6aff0ac743e267b4d90a450b7fee2fcea06770c0f09cd91c75ed752ebeb109b",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/footer-e2e.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/footer-e2e-pr-fixup.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/footer-e2e.log": "9ccd7b5a492f67204f864b7d335935d705f6e712ae6450a2a88161685c4b4b6a",
      "apps/web/.pr-assets/remote-01-estimates-recovery-estimates-follow-the-selected-profile-without-moving-task-controls--task-picker-worktree-footer-full-desktop.png": "81b9effa442ec1f8757025090228ba8afb969527f3ab11014fa28a769a9c17b8",
      "apps/web/.pr-assets/remote-01-estimates-recovery-estimates-follow-the-selected-profile-without-moving-task-controls--task-picker-worktree-footer-200-percent.png": "6f3d13f4930a961b7c9c61f76b60be3f5e6e3bd38786dfbc41dfdaabfea85739",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/footer-e2e-pr-fixup.log": "283ae9f09ca4dbe42f1b032562dab568ef4e872873dc1302406cc7510e819662"
    },
    "review": {
      "desktop/task-create-dialog/full-desktop": {
        "capture": "apps/web/.pr-assets/remote-01-estimates-recovery-estimates-follow-the-selected-profile-without-moving-task-controls--task-picker-worktree-footer-full-desktop.png",
        "simplicity": "The workspace notice shares one task action row with Cancel and Start task.",
        "visual": "The notice and both actions share a clear vertical center and remain readable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/task-create-dialog/short-viewport": {
        "capture": "apps/web/.pr-assets/remote-01-estimates-recovery-estimates-follow-the-selected-profile-without-moving-task-controls--task-picker-worktree-footer-200-percent.png",
        "simplicity": "The short layout keeps the notice above the retained task actions.",
        "visual": "The notice and task actions stay inside the 720 by 450 viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
