---
created: 2026-12-16
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
system_design:
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
legacy_specs: []
---

# Implementation Plan: GitHub Multi-PR Status Presentation

## Overview

Unify multi-PR status aggregation across the Go task-status projector and React
PR indicator consumers so active non-draft PRs outrank drafts, a single winning
PR drives both the collapsed icon color and corner badge as well as the default
popover tab, every multi-PR popover tab shows its own `PRStatusGlyph`, and the
tab strip wraps without a horizontal scrollbar by moving the unlink action into
the selected PR's header.

Delivery order:
1. **Task 01** updates the backend projector and shared frontend selector so
   compact and hydrated task/topbar/composer/subtask indicators agree on the
   winning PR before touching popover layout.
2. **Task 02** updates `MultiPRCIPopover`, `PRCIPopover`, and
   `ChangeRequestPopoverHeader` to render per-tab status glyphs, wrapped
   scrollbar-free tabs with repo truncation, and the header unlink button.
3. **Task 03** updates and extends desktop and `mobile-chrome` Playwright E2E
   suites to verify end-to-end visual coherence, scrollbar elimination, and
   mobile touch ergonomics against the built app.

## Scope

### In scope

- Open non-draft > open draft > terminal pool precedence and single-winner
  attention ranking in `apps/backend/internal/task/statussummary/projector_pr.go`
  and frontend PR indicator selectors.
- Routing `PRTaskIcon`, `PRTopbarButton`, `PRStatusChip`, `SubtaskCIGlyph`, and
  `pickDefaultPR` through the same winning-PR helper while retaining all linked
  PRs in tooltips, drawers, and accessible labels.
- Rendering `<PRStatusGlyph>` inside each `PRTab` in `MultiPRCIPopover`.
- Replacing desktop horizontal tab scrolling (`overflow-x-auto`) with wrapped
  tabs (`flex-wrap`, bounded vertical scroll), desktop/mobile repo-name
  truncation with pinned `#number`, and moving the multi-PR unlink control to
  the selected PR header beside **Open PR** using `ChangeRequestPopoverHeader`.
- Updating affected unit, component, desktop Playwright, and `mobile-chrome`
  Playwright tests.

### Out of scope

- Single-PR status color rules, single-draft conflict/CI display, merge
  readiness, or CI automation eligibility.
- Context menu and card/sidebar `Edit` unlink menus.
- GitLab MR or plugin change-request indicators.
- New GitHub API endpoints, polling changes, or database migrations.

## Technical approach

1. **Backend projection (`apps/backend/internal/task/statussummary/projector_pr.go`)**:
   Partition observed PRs into open non-draft, open draft, and terminal pools,
   select one `winner` from the highest non-empty pool using the unified
   attention rank (`conflict+failed_in_progress > conflict+progress > conflict
   > failed_in_progress > failed/changes_requested > approval_required >
   attention/unstable > behind/in_progress > awaiting_review > blocked > queued
   > ready > passing > neutral > closed > merged`, tie-breaking by PR number
   then URL), and populate `AggregateState`, `HasMergeConflicts`, `CIState`,
   `CornerHasProgress`, and `CornerHasFailure` from `winner` while preserving
   `Count`, `OpenCount`, and open-PR automation flags across all PRs.
2. **Frontend shared winner (`apps/web/components/github/pr-task-icon.tsx`, `pr-ci-state.ts`, `pr-topbar-button.tsx`, `pr-status-chip.tsx`, `task-subtask-row.tsx`)**:
   Introduce one pure `selectWinningTaskPR(prs)` helper mirroring the Go rank
   and derive `aggregatePRStatusColor`, `pickDefaultPR`, and collapsed corner
   state from that single winner. Keep `hasAnyPRMergeConflict` and per-PR
   summaries intact for full accessible labels and multi-PR tooltips/drawers.
3. **Popover tabs and header unlink (`apps/web/components/github/multi-pr-ci-popover.tsx`, `pr-ci-popover.tsx`, `apps/web/components/integrations/change-request-ci-anatomy.tsx`)**:
   Reuse `PRStatusGlyph` inside `PRTab` and reuse `ChangeRequestPopoverHeader`'s
   existing `onUnlink` slot beside **Open PR** (extending it with controlled
   `unlinking`, `unlinkTestId`, `unlinkLabel`, `h-7 w-7` desktop sizing, and
   48px phone/coarse touch sizing). Wrap tabs with `flex-wrap overflow-x-hidden
   overflow-y-auto max-h-24` on desktop (`max-md:h-[min(8rem,20dvh)]` on phone)
   and truncate `pr.repo` while keeping `#number` `shrink-0`.

This is the simplest sufficient design because it reuses existing `PRStatusGlyph`,
`ChangeRequestPopoverHeader`, `PullRequestSummary` wire fields, and unlink
mutation hooks with zero new endpoints or schema changes.

## ASCII UI preview

### UI-01: Desktop multi-PR trigger and popover (Before vs. After)

Entry point: Task sidebar row (`PRTaskIcon`) and topbar `2 PRs` button (`PRTopbarButton`) hovering open `MultiPRCIPopover` (`w-96`).
State: Draft PR `#3920` (conflicts) + active open PR `#5953` (CI running), and long-name 2-PR / 4-PR tasks.

```text
BEFORE (mixed-PR icon + hidden 24px tab gaps + horizontal scrollbar)
-----------------------------------------------------------------------
Sidebar: [v] projects  [PR(yellow) + red ! + 2]
Topbar:  [PR(yellow) + red !] 2 PRs v
+---------------------------------------------------+  <- fixed w-96
| [PR(grey) bff-tools #1203   ] [PR gst-apps-cod... |  <- overflow-x-auto
| [=================                  ]             |  <- ugly scrollbar
+---------------------------------------------------+
| #1203 fix: resolve snyk...         [Open PR [^]]  |  <- fixed header
| [scroll body: checks, review, mergeability...]    |  <- scrolls vertically
+---------------------------------------------------+

AFTER (coherent winner + per-tab glyphs + wrapped tabs + header unlink)
-----------------------------------------------------------------------
Sidebar: [v] projects  [PR(yellow) + amber ring + 2]
Topbar:  [PR(yellow) + amber ring] 2 PRs v
+---------------------------------------------------+  <- fixed w-96
| [PR(grey+!) kandev #3920] [*PR(yel+o) kandev #5953]| <- flex-wrap, no h-scroll
+---------------------------------------------------+     (max-h-24 y-scroll at 6+ PRs)
| #5953 feat: add Agent Projects...  [Open PR [^]][x]| <- fixed header (Open PR + Unlink)
| by carlosflorencio                                |
|---------------------------------------------------|
| Pass rate                            34/93 (37%)  |  <- single vertical scroll body
| [v] Passed                                    34  |
| [o] In progress                               59  |
| [shield] Blocked by branch protection             |
+---------------------------------------------------+

Long repo names (4 PRs, wrapped cleanly, #num pinned):
+---------------------------------------------------+
| [*PR(red+!) gst-apps-codebust... #55]             |  <- repo truncates, #num shrink-0
| [PR(yel+o) platform-billing-... #418] [PR bff #12]|  <- every tab shows its own glyph
| [PR(grn) design-system-tokens #92]                |  <- zero horizontal scrollbar
+---------------------------------------------------+
```

Structural requirements (AC-001.1, AC-001.2, AC-001.4, AC-002.1–.3):
- Collapsed icon color, corner badge, and default active tab (`*`) come from the same winning PR.
- Every tab renders its own `PRStatusGlyph` and truncates only `pr.repo` while keeping `#number` pinned.
- Tab strip never overflows horizontally; unlink icon (`[x]`) sits beside `Open PR` in the fixed header (`h-7 w-7` desktop).
Illustrative details: PR titles, check counts, and exact wrap breakpoint per repo name length.

### UI-02: Phone multi-PR bottom drawer (`PRStatusChipDrawer`)

Entry point: Tapping `PRStatusChip` in the mobile session bar opens `PRStatusChipDrawer` (`max-h-[80dvh]`).

```text
+------------------------------------------+  <- fixed DrawerHeader (PR count + close)
| 2 PRs                                [X] |
+------------------------------------------+
| [*PR(red+!) gst-apps-codebu... #55]      |  <- fixed-height bounded vertical scroll
| [PR(yel+o) platform-bill... #418]        |     (max-md:h-[min(8rem,20dvh)], 0 h-scroll,
|                                          |      48px tab height)
+------------------------------------------+
| #55 feat: update auth   [Open PR] [Unlk] |  <- fixed header (48x48px Open PR & Unlink)
| by carlosflorencio                       |
+------------------------------------------+
| Pass rate                    12/14 (86%) |  <- primary vertical scroll body
| [checks, review, mergeability, auto...]  |     (pr-popover-scroll-body, safe-area)
+------------------------------------------+
| Updated just now                         |  <- fixed footer
+------------------------------------------+
```

Structural requirements (AC-001.4, AC-002.1–.3, mobile parity):
- Tab strip keeps bounded height (`max-md:h-[min(8rem,20dvh)]`) so arriving PRs never shift the PR header vertically, with zero horizontal overflow and `>= 44px` (48px nominal) tab height.
- Header `Open PR` and `Unlink` buttons both render `>= 44x44px` (`min-h-12 min-w-12`) without clipping or horizontal page overflow.

## Tests

- `apps/backend/internal/task/statussummary/projector_pr_precedence_test.go` — AC-001.1, AC-001.2, AC-001.3: pool precedence (active non-draft > draft > terminal), single-winner coherence across mixed open PRs, all-draft fallback, and deterministic ties.
- `apps/backend/internal/task/statussummary/projector_ci_state_test.go` & `projector_pr_observation_test.go` — AC-001.1, AC-001.2, AC-001.3: verify compact projection matches full frontend rules for conflict/CI/progress combinations.
- `apps/web/components/github/pr-task-icon.test.ts` & `pr-task-icon-conflicts.test.ts` & `pr-ci-state.test.ts` — AC-001.1, AC-001.2, AC-001.3, AC-001.4: `selectWinningTaskPR`, `aggregatePRStatusColor`, `pickDefaultPR`, and retained accessible labels/tooltip rows for draft siblings.
- `apps/web/components/github/pr-topbar-button.ci-state.test.tsx`, `pr-status-chip.test.tsx`, `pr-status-chip.ci-state.test.tsx`, `pr-ci-popover.automation.test.tsx` — AC-001.2, AC-001.4, AC-002.1, AC-002.2, AC-002.3: per-tab `PRStatusGlyph`, wrapped tablist classes, repo truncation + title tooltip, header unlink button (pending state, error toast retry, focus return, 2->1 collapse).

## E2E tests

- `apps/web/e2e/tests/pr/pr-multi-popover.spec.ts` (`chromium`) — AC-001.1, AC-001.2, AC-001.3, AC-001.4, AC-002.1, AC-002.2, AC-002.3: conflicted draft + running active PR coherence (compact + hydrated after reload), mixed open PRs, per-tab glyphs, zero horizontal tab scrollbar with long repo names, header unlink + reload persistence + focus return.
- `apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts` (`mobile-chrome`) — AC-001.4, AC-002.1, AC-002.2, AC-002.3: phone multi-PR drawer per-tab glyphs, zero horizontal overflow with long repo names and 12 PRs, header unlink >= 44x44px target, tap unlink without activating another tab, and 2->1 collapse focus restoration.
- `apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts` & `apps/web/e2e/tests/pr/pr-status-badge.spec.ts` (`chromium`) — AC-001.1, AC-001.2, AC-001.3: verify no regressions on single-PR and single-draft conflict/CI badges.

## Work orders

- [x] [Task 01: Unify multi-PR projection and winning-PR selector](task-01-unified-multi-pr-projection-and-selector.md) (done, wave 1)
- [x] [Task 02: Add per-tab glyphs, wrapped tabs, and header unlink](task-02-multi-pr-popover-tabs-and-header-unlink.md) (done, wave 2)
- [x] [Task 03: Verify multi-PR coherence and tab UX in desktop and mobile E2E](task-03-multi-pr-e2e-and-mobile-verification.md) (done, wave 3)

## Verification results

Task 03 completed the built-app desktop and phone browser flows. The final
desktop run passed all 33 multi-PR, single-PR bubble, and badge tests; the final
phone run passed all 13 mobile chip tests, including the 12-tab drawer and
2-to-1 selected-header unlink recovery. Web typecheck and lint passed, and the
desktop and phone captures passed separate visual and simplicity reviews.

Exact checks:

- `scripts/run-quiet e2e --summary -- env CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium e2e/tests/pr/pr-multi-popover.spec.ts e2e/tests/pr/pr-ci-bubble.spec.ts e2e/tests/pr/pr-status-badge.spec.ts` — 33 passed.
- `scripts/run-quiet e2e --summary -- env CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome e2e/tests/pr/mobile-pr-ci-chip.spec.ts` — 13 passed.
- `pnpm --filter @kandev/web run typecheck` — passed.
- `pnpm --filter @kandev/web run lint` — passed.
- `python3 scripts/list-docs.py validate` — validated 501 decisions and 2327 specifications.
- `python3 scripts/lint-spec-files.py --all` — all specification files passed.
- `python3 scripts/plan.py next docs/plans/github-multi-pr-status-presentation --json` — `action=complete`, no errors or evidence gaps.
- `git diff --check` — passed.
- `python3 scripts/plan.py handoff docs/plans/github-multi-pr-status-presentation --phase implement --base origin/main --json` — `action=complete`.

Run logs, SHA256 hashes, reviewed desktop/phone captures, and failed-attempt
resolutions are recorded in
[Task 03 results](task-03-multi-pr-e2e-and-mobile-verification.md#results).

The implementation handoff check identified three related existing
requirements that had been reconciled during design but were absent from the
work-order input manifests. The CI-bubble and conflict-indicator requirements
are now declared under Task 01; the unlink-menus requirement is declared under
Task 02. Their evidence digests were refreshed, and `python3 scripts/plan.py
next docs/plans/github-multi-pr-status-presentation --json` now reports
`action=complete` with no evidence gaps.

## Risks

- Existing tests in `pr-multi-popover.spec.ts`, `mobile-pr-ci-chip.spec.ts`, `pr-task-icon-conflicts.test.ts`, and `projector_pr_observation_test.go` assert the older "any open draft conflict overrides active sibling" and "inline tab unlink button" behaviors; those assertions must be intentionally updated in lockstep with the new specs rather than left contradictory.
- Moving the unlink button into `PRCIPopoverHeader` shares space with the PR title and **Open PR** button inside `w-96` and phone drawers; keep `min-w-0 flex-1` on the title column and verify no horizontal overflow or touch-target clipping below 768px.
- Ensure `PRCIDesktopPopoverContent`'s opening-height measurement (`usePRCIDesktopOpeningHeight`) accounts for 2-row wrapped tabs so opening a 4-PR popover does not clip the footer or compress `pr-popover-scroll-body`.
