---
id: "02-multi-pr-popover-tabs-and-header-unlink"
specification_version: 1
title: "Add per-tab glyphs, wrapped tabs, and header unlink"
status: done
wave: 2
depends_on:
  - "01-unified-multi-pr-projection-and-selector"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3
system_design:
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
---

# Task 02: Add per-tab glyphs, wrapped tabs, and header unlink

## Summary

Upgrade `MultiPRCIPopover`, `PRCIPopover`, and `ChangeRequestPopoverHeader` so
every multi-PR tab displays its own `PRStatusGlyph`, tabs wrap cleanly on
desktop and phone with repo truncation and zero horizontal scrollbar, and
multi-PR unlinking moves to an icon button beside **Open PR** in the selected
PR header.

## In scope

- Render `<PRStatusGlyph size="task">` inside `PRTab` in
  `apps/web/components/github/multi-pr-ci-popover.tsx` with each PR's own
  color, conflict, CI state, progress, and failure props.
- Replace desktop `overflow-x-auto` on `pr-multi-popover-tabs` with wrapped
  layout (`flex-wrap content-start overflow-x-hidden overflow-y-auto
  overscroll-contain max-h-24`), keeping `max-md:h-[min(8rem,20dvh)]` on phone.
- Truncate `pr.repo` on desktop and phone while keeping `#{pr.pr_number}`
  `shrink-0`, and expose full `owner/repo #number` via `title` and accessible
  text.
- Remove the inline per-tab unlink button from `PRTab` and wire multi-PR unlink
  (when `prs.length > 1 && onRemovePR`) through `PRCIPopover` and
  `PRCIPopoverHeader` into `ChangeRequestPopoverHeaderActions` in
  `apps/web/components/integrations/change-request-ci-anatomy.tsx` with
  `data-testid="pr-popover-remove-${prIdentitySlug(selected)}"`, localized
  association-specific `aria-label`, controlled pending spinner, error toast
  retry, `h-7 w-7` desktop sizing, and 48px phone/coarse touch sizing.
- Preserve keyboard roving tabindex (`ArrowLeft`/`ArrowRight`), post-removal
  adjacent-tab focus when `prs.length > 2`, and `onCollapseFocus` on 2-to-1
  collapse.
- Add and update component tests covering per-tab glyphs, wrapped truncation,
  and header unlink lifecycle.

## Out of scope

- Backend projection and collapsed icon aggregation (owned by Task 01).
- Playwright E2E suite updates and browser layout captures (owned by Task 03).

## Acceptance

1. Every multi-PR tab renders its own `PRStatusGlyph` (including conflict
   triangle, CI failure mark, approval lock, and progress ring), and opening
   the popover defaults to the winning PR selected by `pickDefaultPR`
   (`AC-001.4`).
2. `pr-multi-popover-tabs` wraps cleanly without horizontal overflow on desktop
   and phone, truncating long repo names while keeping `#number` visible and
   exposing full identity on `title`/accessible name (`AC-002.1`, `AC-002.2`).
3. When `prs.length > 1`, the unlink button renders beside **Open PR** in the
   selected PR header (never inside tab pills and omitted on single-PR
   popovers), handles pending/error/retry states, unlinks only the selected PR,
   and restores focus on removal (`AC-002.3`).

## ASCII UI preview

Relevant excerpt of [UI-01 and UI-02 in plan.md](plan.md#ascii-ui-preview) (`AC-001.4`, `AC-002.1`–`.3`):

```text
Desktop (UI-01):                                  Phone drawer (UI-02):
+---------------------------------------------+   +------------------------------------+
| [PR(grey+!) kandev #3920]                   |   | [*PR(red+!) gst-apps-code... #55]  |
| [*PR(yel+o) kandev #5953]                   |   | [PR(yel+o) platform-bill... #418]  |
+---------------------------------------------+   +------------------------------------+
| #5953 feat: add Agent...   [Open PR [^]][x] |   | #55 feat: auth...  [Open PR][Unlk] |
| [pr-popover-scroll-body]                    |   | [pr-popover-scroll-body]           |
+---------------------------------------------+   +------------------------------------+
```

Fixed wrapped tab strip (`max-h-24` desktop; `max-md:h-[min(8rem,20dvh)]` phone) + fixed PR header (`Open PR` + `Unlink`, `28px` desktop / `48px` phone) + single vertical scroll body.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/github/multi-pr-ci-popover.tsx",
    "apps/web/components/github/pr-task-icon.tsx",
    "apps/web/components/github/pr-task-status.ts",
    "apps/web/components/github/pr-ci-popover.automation.test.tsx",
    "apps/web/components/github/pr-ci-popover.opening-height.test.tsx",
    "apps/web/components/github/pr-ci-popover.tsx",
    "apps/web/components/github/pr-multi-popover-tabs.test.tsx",
    "apps/web/components/github/pr-status-chip.test.tsx",
    "apps/web/components/github/pr-topbar-button.ci-state.test.tsx",
    "apps/web/components/integrations/change-request-ci-anatomy.tsx",
    "docs/specs/integrations/requirements/github-pr-unlink-menus.md"
  ],
  "scenarios": [
    {
      "id": "per-tab-glyphs-and-default-tab",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4"
      ],
      "owner": "02-multi-pr-popover-tabs-and-header-unlink",
      "setup": "Render MultiPRCIPopover with conflicted draft #3920 and running active #5953, plus mixed conflict + running non-draft pair",
      "action": "Mount MultiPRCIPopover and inspect tabs and active tabpanel",
      "expected": "Active tab matches pickDefaultPR winner; each tab renders its own PRStatusGlyph corner badge without leaking onto sibling tabs",
      "check": "targeted Vitest component suite; integrated desktop and phone captures and visual review are recorded in Task 03",
      "surfaces": []
    },
    {
      "id": "wrapped-tabs-truncation-and-header-unlink",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1",
        "AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2",
        "AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3"
      ],
      "owner": "02-multi-pr-popover-tabs-and-header-unlink",
      "setup": "Render MultiPRCIPopover with long repository names and onRemovePR handler",
      "action": "Inspect tab container classes, repo truncation and title tooltip, switch tabs, activate header unlink button, and simulate failure then success",
      "expected": "No inline unlink button inside tabs; unlink button renders beside Open PR with repo+number aria-label, shows spinner while pending, toasts on error with retry, and restores focus on success/collapse",
      "check": "targeted Vitest component suite; desktop and phone geometry and unlink interaction are reviewed in Task 03",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk UI regression: `usePRCIDesktopOpeningHeight` mis-measuring a
multi-row wrapped tab header or `ChangeRequestPopoverHeader` regressing GitLab
or single-PR callers that omit unlink props. Run component suites plus web
typecheck and lint:

```sh
(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-multi-popover-tabs.test.tsx components/github/pr-status-chip.test.tsx components/github/pr-ci-popover.automation.test.tsx components/github/pr-ci-popover.opening-height.test.tsx components/github/pr-topbar-button.ci-state.test.tsx components/gitlab/mr-ci-popover.test.tsx components/gitlab/mr-ci-popover.optional-manual.test.tsx components/gitlab/mr-status-chip.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck && pnpm --filter @kandev/web run lint)
```

## Files likely touched

- `apps/web/components/github/multi-pr-ci-popover.tsx`
- `apps/web/components/github/pr-ci-popover.tsx`
- `apps/web/components/integrations/change-request-ci-anatomy.tsx`
- `apps/web/components/github/pr-multi-popover-tabs.test.tsx`
- `apps/web/components/github/pr-status-chip.test.tsx`
- `apps/web/components/github/pr-ci-popover.automation.test.tsx`
- `apps/web/components/github/pr-ci-popover.opening-height.test.tsx`
- `apps/web/components/github/pr-topbar-button.ci-state.test.tsx`
- `docs/specs/integrations/requirements/github-pr-unlink-menus.md`

## Dependencies

`01-unified-multi-pr-projection-and-selector`

## Risks

- `ChangeRequestPopoverHeader` is shared across GitHub, GitLab, and plugin
  popovers; keep new props optional and preserve existing behavior when
  `onUnlink` is omitted or passed as a legacy `AbortSignal` callback.
- Ensure `pr-popover-remove-${prIdentitySlug(selected)}` updates cleanly as the
  user switches tabs and cannot fire an unlink for a previously selected PR
  while a removal is in flight.

## Parallelism

`sequential`

## Inputs

- [Plan](plan.md)
- [Requirements](../../specs/integrations/requirements/github-multi-pr-status-presentation.md)
- [System design](../../specs/integrations/system-design/github-multi-pr-status-presentation.md)
- [Task 01](task-01-unified-multi-pr-projection-and-selector.md)

## Results

The tabs now expose full repository/PR identity and per-PR accessible status,
show their own glyphs, wrap within a bounded scroll area, and keep `#number`
pinned. Multi-PR unlinking is scoped to the selected PR's header and preserves
pending, error/retry, adjacent-tab focus, and collapse-focus behavior. Existing
GitLab header dimensions stay unchanged; the 28px desktop and 48px coarse/phone
target applies to the multi-PR GitHub unlink action. Existing localized
`github:removeFromTask` copy is reused for every supported locale.

Intermediate failures are retained in the private run directory: the initial
Vitest assertion failures were caused by fixture assumptions in
`task02-vitest-attempt1.log`; the first full lint runs flagged the expanded test
file and hook shape in `task02-lint-final.log` and `task02-lint-attempt2.log`.
The fixtures were corrected, tests moved to a focused suite, and unlink state was
extracted into a small hook before the passing checks below. Desktop and phone
browser captures, geometry, and visual review are recorded in Task 03.

The independent review of handoff identity
`9b93187556dc5ac4c33df5edf12bf17e47e5407f900ce2ffe8c087df9d53ce65` found that
conflict tabs omitted the conflict status from their accessible names and that
an in-flight unlink could override a newly selected tab. The tab now announces
localized conflict status, and selection recovery only changes a still-selected
tab after unlink completes; two-to-one collapse still returns focus to the
remaining PR. These are corrections to AC-001.3 and AC-001.4, with no change to
their expected behavior. The red and green component runs are recorded in
attempt 2 below.

The follow-up review correction routes each multi-PR tab through the same
multi-PR-aware status-color selector used by compact task rows. Per-tab status
and accessible labels still retain each PR's own state. The review did not
change the single-PR color rules or the approved tab and unlink behavior.

```json
[
  {
    "id": "per-tab-glyphs-and-default-tab",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with the current uncommitted changes",
    "digest": "c726ada3719a1837586eaf81d5c73d39a2461a0fb54a4cdc1964463d41918fd7",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-vitest-attempt3.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-typecheck-attempt3.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-lint-pass.txt",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-vitest-attempt3.log": "86ae9c869785c75a4907368c2d5cf031b3d3ec3307b5fe79e3765b008b91a1fd",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-typecheck-attempt3.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-lint-pass.txt": "7b860f3765d7d2feebdd9d438bf2d6802e3b669b6be0bc08f2af438e078459c7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-diff-check.log": "cec008285586fdaf0052bfdabe10eff9725146e49a4966b5181a0761e168f66d"
    }
  },
  {
    "id": "wrapped-tabs-truncation-and-header-unlink",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with the current uncommitted changes",
    "digest": "c726ada3719a1837586eaf81d5c73d39a2461a0fb54a4cdc1964463d41918fd7",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-vitest-attempt3.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-typecheck-attempt3.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-lint-pass.txt",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-vitest-attempt3.log": "86ae9c869785c75a4907368c2d5cf031b3d3ec3307b5fe79e3765b008b91a1fd",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-typecheck-attempt3.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-lint-pass.txt": "7b860f3765d7d2feebdd9d438bf2d6802e3b669b6be0bc08f2af438e078459c7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task02-diff-check.log": "cec008285586fdaf0052bfdabe10eff9725146e49a4966b5181a0761e168f66d"
    }
  },
  {
    "id": "per-tab-glyphs-and-default-tab",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes in the working tree",
    "digest": "3485e06a158795033adf5c77e53db332e6517a2e7239005a5090c2d4b261b602",
    "verdict": "pass",
    "resolution": "Added a conflicted-tab accessible-name assertion. The new assertion was red before the localized Conflicts label was included; the complete requested Vitest set then passed with the conflict announcement and per-tab glyph intact.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log": "c7deadd65e3f18ad7e07b9c421ec687ae974a2a8476c56f6f1c2b69353fd07fc",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log": "9966e42aa7bd67cd1e5e328ec480f84274bd9519fc3513d666f5e88dbaccd24b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log": "88a570e9ce27f8caa7847d316e02c9cd62b16731c9ffe05627f6a5311df28b8c",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log": "7e92825c3213bf7505cce53f301812acee8d3806fcd7a79081ae8289e58831ae"
    }
  },
  {
    "id": "wrapped-tabs-truncation-and-header-unlink",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes in the working tree",
    "digest": "3485e06a158795033adf5c77e53db332e6517a2e7239005a5090c2d4b261b602",
    "verdict": "pass",
    "resolution": "Added an in-flight unlink regression proving a user-selected tab remains selected after the request resolves, while preserving two-to-one collapse focus return. The first implementation attempt exposed the collapse-focus regression and is retained; the final hook passes both cases. The conflict tab accessible name and full tab/header behavior also pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-focused.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log": "c7deadd65e3f18ad7e07b9c421ec687ae974a2a8476c56f6f1c2b69353fd07fc",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-focused.log": "f32d6621a1c6ce72b8f1daf13e93ce7ef6e1247619651b5b2de55031a017510a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log": "df304f7ecd94f359be4d119ad2dca53fee5cca0a03d451a45d7394613f945f8b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log": "9966e42aa7bd67cd1e5e328ec480f84274bd9519fc3513d666f5e88dbaccd24b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log": "88a570e9ce27f8caa7847d316e02c9cd62b16731c9ffe05627f6a5311df28b8c",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log": "7e92825c3213bf7505cce53f301812acee8d3806fcd7a79081ae8289e58831ae"
    }
  },
  {
    "id": "per-tab-glyphs-and-default-tab",
    "attempt": 3,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current implementation worktree after refreshed winner selection, accessible conflict labels, and in-flight unlink recovery.",
    "digest": "7f9d094a6e73714cf554ca0a2f2337a705ed857d2756a104829b0eb9a03348fb",
    "verdict": "pass",
    "resolution": "The final component regressions passed with the full targeted Vitest set; web typecheck, web lint, and Prettier also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log": "5d525687ed5078b5018d9977c7f0d066459e7928f7f002d6f4ef3cdcc288b7e6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "wrapped-tabs-truncation-and-header-unlink",
    "attempt": 3,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current implementation worktree after refreshed winner selection, accessible conflict labels, and in-flight unlink recovery.",
    "digest": "7f9d094a6e73714cf554ca0a2f2337a705ed857d2756a104829b0eb9a03348fb",
    "verdict": "pass",
    "resolution": "The final component suite passed for per-tab status, conflict announcements, wrapped tabs, unlink pending/error/focus behavior, and selection stability.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log": "5d525687ed5078b5018d9977c7f0d066459e7928f7f002d6f4ef3cdcc288b7e6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  }
]
```
