---
status: draft
system: integrations
created: 2026-12-16
owners:
  - kandev
requirements:
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
---

# GitHub Multi-PR Status Presentation System Design

## Purpose and boundaries

The integrations system owns GitHub PR status aggregation, task-summary PR
projection, and the multi-PR popover/drawer presentation. This design unifies
multi-PR winner selection across the Go status-summary projector and React PR
status consumers, adds per-PR status glyphs to multi-PR popover tabs, removes
horizontal scrolling from the multi-PR tab strip, and moves multi-PR popover
unlinking to the shared `ChangeRequestPopoverHeader` action slot.

No new HTTP endpoints, WebSocket message types, database migrations, or GitHub
provider requests are needed.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001` | [Unified multi-PR winner selection](#unified-multi-pr-winner-selection), [Backend status-summary projection](#backend-status-summary-projection), [Frontend indicator consumers](#frontend-indicator-consumers) |
| `REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002` | [Multi-PR tab strip and header unlink](#multi-pr-tab-strip-and-header-unlink), [Desktop and phone composition](#desktop-and-phone-composition) |

## Unified multi-PR winner selection

Today, four separate selectors (`aggregatePRStatusColor`, `selectConflictPR`,
`aggregatePRCIState`, and `pickDefaultPR`, plus parallel logic in
`projector_pr.go`) independently choose winning PRs. Because drafts return
`MUTED_FOREGROUND` for base color while still competing in `selectConflictPR`
and `aggregatePRCIState`, a task with a conflicted draft PR and an active
running PR renders a mixed glyph (yellow icon from the active PR + red
conflict triangle from the draft PR) while `pickDefaultPR` opens the active PR.

Replace these independent selectors with one pure precedence and attention
model shared identically in Go and TypeScript:

1. **Pool selection** (`selectActivePRPool`):
   - Pool 1: open non-draft PRs (`state == "open"` and not draft).
   - Pool 2: open draft PRs (`state == "open"` and draft), used only when Pool
     1 is empty.
   - Pool 3: terminal PRs (`merged` / `closed`), used only when Pools 1 and 2
     are empty.
2. **Attention rank within the selected pool** (higher wins):
   - `100` — Merge conflict with failing active checks (`hasConflict && ciState == "failed_in_progress"`).
   - `95` — Merge conflict with active checks (`hasConflict && hasProgress`).
   - `90` — Merge conflict (idle).
   - `85` — Failed CI with active checks (`ciState == "failed_in_progress"`).
   - `80` — Changes requested or failed CI (`reviewState == "changes_requested" || ciState == "failed"`).
   - `70` — Workflow approval required (`ciState == "approval_required"`).
   - `60` — Workflow attention or unstable checks (`ciState == "attention"`).
   - `50` — Behind base or running CI (`mergeableState == "behind" || ciState == "in_progress"` or pending checks/review fallback).
   - `40` — Awaiting review (`isPRAwaitingReview`).
   - `30` — Blocked by branch protection (`isPRWaitingOnBranchProtection` / `mergeableState == "blocked"`).
   - `25` — Active merge queue (`isPRQueued`).
   - `20` — Ready to merge (`isPRReadyToMerge`).
   - `15` — Passing checks without review wait.
   - `10` — Neutral open / draft.
   - `5` — Terminal closed (`state == "closed"`).
   - `1` — Terminal merged (`state == "merged"`).
3. **Deterministic tie-breaker**: lowest `pr_number`, then lexicographically
   smallest `pr_url` (or `owner/repo` + `pr_number` when URL is empty).

Once the winning PR `winner` is chosen:
- Collapsed glyph color = `getPRMultiStatusColor(winner)`.
- Collapsed conflict badge = `hasPRMergeConflict(winner)`.
- Collapsed CI state = `getPRCIState(winner)`.
- Collapsed corner progress = `getTaskPRCornerProgress([winner])`.
- Collapsed corner failure = `conflictHasFailure([winner])`.
- Default multi-PR popover tab (`pickDefaultPR`) = `winner`.

The bounded summary's `AggregateState` is the color carrier for compact rows.
For summaries with more than one linked PR, project the winning PR to the same
status color decision used by `getPRMultiStatusColor` (`neutral` for muted unknown
states, `pending` for behind/running/attention, `passing` for successful checks
without merge readiness, and `ready` only for a clean, review-satisfied PR).
Keep the existing single-PR aggregate-state mapping unchanged. This follows
AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3, which requires compact and
hydrated rows to match, together with the explicit single-PR exclusion.

For single-PR tasks (including a single open draft PR), the pool contains only
that PR, so all existing single-PR and single-draft conflict/CI behaviors
remain unchanged.

## Backend status-summary projection

Update `apps/backend/internal/task/statussummary/projector_pr.go` so
`derivePullRequestSummary` uses the exact same pool selection and unified
winner rank:

- Partition `state.prs` into active non-draft open PRs, draft open PRs, and
  terminal PRs. Use an observed `is_draft` flag when present and fall back to
  `mergeableState == "draft"` for older rows where the flag is absent.
- Pick one `winner` from the highest non-empty pool using the attention rank
  and deterministic tie-breaker (`number`, then `url`).
- Populate the collapsed glyph fields from `winner`:
  - `summary.State`, `summary.Number`, `summary.URL`
  - `summary.AggregateState = pullRequestAggregateState(winner)` for one linked
    PR; for multi-PR summaries, use the winner's hydrated status-color mapping
    so compact glyph colors match `getPRStatusColor(winner)`.
  - `summary.HasMergeConflicts = pullRequestHasMergeConflict(winner)` (and
    `MergeConflictPRNumber` / `MergeConflictRepository` when true)
  - `summary.HasAnyMergeConflicts` = whether any open linked PR has conflicts;
    this aggregate supports compact accessible disclosure, while the visible
    collapsed glyph remains winner-scoped.
  - `summary.CIState`, `summary.CIHasActiveChecks`, `summary.CIPRNumber`,
    `summary.CIRepository`, `summary.CIStale` from `winner`
  - `summary.CornerHasProgress` and `summary.CornerHasFailure` from `winner`
- Keep task-level metadata fields accurate across all PRs:
  - `summary.Count` = total linked PRs.
  - `summary.OpenCount` = total open PRs (draft + non-draft).
  - `summary.AutoFixEnabled` / `summary.AutoMergeEnabled` = true if any open
    PR has the flag enabled.
  - `summary.WorkflowApprovalRequired` (plus PR number/repo/stale) = true when
    `winner` requires workflow approval, preserving compact disclosure alignment
    with the collapsed glyph; full PR hydration continues to disclose every
    PR's independent rows.

The projector carries the stored review count alongside required and pending
review counts. When a current-head GitHub `reviewDecision` is available in
stored Inbox evidence, use it to decide whether required approvals remain; the
GraphQL review list is bounded to its latest 100 entries. Fall back to the
stored review count when that evidence is unavailable. This keeps compact and
hydrated multi-PR winner decisions aligned without changing the existing
single-PR aggregate rules.

The bounded summary adds optional `has_any_merge_conflicts` and
`pr_projection_version` fields. The version marker triggers a one-time
reprojection of legacy summaries from persisted TaskPR rows, without a GitHub
request. Reprojection updates only PR-derived fields, advances the summary
revision, and preserves the existing summary if the local PR reader is
unavailable. No database column or migration is required.

## Frontend indicator consumers

Add a shared selector helper (`selectWinningTaskPR`) in
`apps/web/components/github/pr-task-icon.tsx` (or a small sibling helper
module imported by `pr-task-icon.tsx` and `pr-ci-state.ts` without circular
imports) and route every multi-PR consumer through it:

- `aggregatePRStatusColor(prs)` returns `getPRMultiStatusColor(winner)` for
  `winner = selectWinningTaskPR(prs)`.
- `pickDefaultPR(prs)` returns `selectWinningTaskPR(prs)`.
- `PRTaskIcon` (`apps/web/components/github/pr-task-icon.tsx`): uses `winner`
  for `iconColor`, `hasMergeConflicts`, `ciState`, `cornerHasProgress`, and
  `cornerHasFailure`. Keep `summaries` and `getTaskPRStatusAccessibleLabels`
  covering **all** linked PRs so tooltips, drawers, and screen readers retain
  secondary PR conditions (for example, a conflicted draft sibling alongside a
  running active PR).
- `PRTopbarButton` (`apps/web/components/github/pr-topbar-button.tsx`):
  `PRMultiButtonContent` passes `winner`-derived color, `hasMergeConflicts`,
  `ciState`, `cornerHasProgress`, and `cornerHasFailure` to `PRStatusGlyph`,
  while `MultiPRMenuContent` continues to render each PR's own `PRStatusGlyph`
  and `multiPRAccessibleStatus` retains every PR's status labels plus
  conflicts when any open PR has conflicts.
- `PRStatusChip` (`apps/web/components/github/pr-status-chip.tsx`):
  `PRStatusChipMultiHoverCard` and `PRStatusChipMultiDrawer` derive the
  collapsed chip status and `ChipStatusGlyph` from `winner` (passing
  `[winner]` for the glyph rather than raw `allPRs`), while keeping `prs.length`
  as the displayed count and all PRs in `MultiPRCIPopover` and accessible
  labels.
- `SubtaskCIGlyph` (`apps/web/components/task/task-subtask-row.tsx`): passes
  `winner`-derived props to `PRStatusGlyph`.
- `pr-task-pr-compact.ts` / `pr-task-workflow-projection.ts`: compact summary
  fields already map one winner's `aggregateState`, `hasMergeConflicts`,
  `ciState`, `cornerHasProgress`, and `cornerHasFailure` directly, so compact
  and hydrated renders match identically.

## Multi-PR tab strip and header unlink

Update `apps/web/components/github/multi-pr-ci-popover.tsx`,
`apps/web/components/github/pr-ci-popover.tsx`, and
`apps/web/components/integrations/change-request-ci-anatomy.tsx`:

1. **Per-tab `PRStatusGlyph`**:
   - In `PRTab`, replace the bare `<IconGitPullRequest>` with
     `<PRStatusGlyph size="task" colorClassName={getPRStatusColor(pr)} hasMergeConflicts={hasPRMergeConflict(pr)} ciState={getPRCIState(pr)} cornerHasProgress={getTaskPRCornerProgress([pr])} cornerHasFailure={conflictHasFailure([pr])} />`.
   - Each tab displays its own conflict triangle, CI failure mark, approval
     lock, attention mark, or running spinner without affecting sibling tabs.
2. **Scrollbar-free wrapped tab strip**:
   - Change the `role="tablist"` container in `MultiPRCIPopover` from
     `overflow-x-auto` to `flex-wrap content-start overflow-x-hidden
     overflow-y-auto overscroll-contain max-h-24` on desktop, retaining
     `max-md:h-[min(8rem,20dvh)]` on phone so mobile drawers keep stable
     header placement as PRs arrive.
   - Remove `shrink-0` on the tab button's repo label and apply `min-w-0
     max-w-[11rem] truncate` (desktop) / `max-md:max-w-full max-md:truncate`
     (phone) to `pr.repo` while keeping `#{pr.pr_number}` `shrink-0`.
   - Set `title={`${pr.owner ? `${pr.owner}/` : ""}${pr.repo} #${pr.pr_number}`}`
     and an accessible label naming the full repository, PR number, and status
     so truncated names remain discoverable via hover and assistive tech.
   - Keep WAI-ARIA roving `tabIndex` and `ArrowLeft`/`ArrowRight` keyboard
     navigation across the wrapped tab list.
3. **Header unlink control**:
   - Remove the inline `<button data-testid="pr-popover-remove-...">` from
     `PRTab`, reclaiming 24px per tab on desktop and 48px per tab on phone.
   - Extend `PRCIPopover` and `PRCIPopoverHeader` with optional unlink props
     (`onRemovePR?: () => Promise<void>`, `removing?: boolean`,
     `removeTestId?: string`, `removeLabel?: string`) forwarded to
     `ChangeRequestPopoverHeader`.
   - Update `ChangeRequestPopoverHeaderActions` in
     `apps/web/components/integrations/change-request-ci-anatomy.tsx` so the
     unlink icon button supports an optional `unlinkTestId`, optional custom
     `unlinkLabel`, controlled `unlinking` state, `h-7 w-7` desktop sizing
     (matching `Open PR`'s `h-7` height), and
     `[@media(pointer:coarse)]:min-h-12 [@media(pointer:coarse)]:min-w-12
     [@media(max-width:767px)]:min-h-12 [@media(max-width:767px)]:min-w-12`
     touch sizing (matching `Open PR`'s 48px target on phones and coarse
     pointers).
   - `MultiPRCIPopover` passes these unlink props only when
     `prs.length > 1 && Boolean(onRemovePR)` so single-PR popovers remain
     unchanged. Preserves `data-testid="pr-popover-remove-${prIdentitySlug(selected)}"`,
     duplicate-click guard (`removingId`), error toast with retry, adjacent-tab
     focus when `prs.length > 2`, and `onCollapseFocus` when collapsing from 2
     PRs to 1.

## Desktop and phone composition

- **Desktop user outcome and mobile entry point**: On desktop, hovering or
  focusing `PRTopbarButton` or `PRStatusChip` opens `MultiPRCIPopover` inside
  `PRCIDesktopPopoverContent` (`w-96`). On phone/coarse pointers, tapping
  `PRStatusChip` opens `PRStatusChipDrawer` (bottom `Drawer`), and tapping
  sidebar/switcher rows' PR indicator opens `PRTaskIconDrawer`.
- **Nearest shipped mobile exemplars**: `PRStatusChipDrawer` in
  `apps/web/components/github/pr-status-chip.tsx` and
  `ChangeRequestPopoverHeader` in
  `apps/web/components/integrations/change-request-ci-anatomy.tsx`.
- **Hierarchy and primary action**: Fixed wrapped tab strip at top (identifying
  every linked PR and its own status glyph) -> fixed selected PR header with
  title, author, **Open PR**, and compact **Unlink** button -> single internal
  vertical scroll region (`pr-popover-scroll-body`) for checks, review,
  mergeability, and automation -> fixed merge action and status footer.
- **Presentation choice and rationale**: Retaining the existing bottom `Drawer`
  on phones and `Popover` on desktop keeps status inspection temporary and
  in-context without leaving the active task session.
- **Scroll owners, dynamic viewport, safe areas, and touch targets**:
  - Tab strip owns bounded vertical scroll only when PRs exceed 2–3 rows
    (`max-h-24` desktop; `max-md:h-[min(8rem,20dvh)]` phone) with zero
    horizontal overflow (`scrollWidth === clientWidth`).
  - `pr-popover-scroll-body` remains the primary vertical scroll owner for PR
    details inside `80dvh` drawer / `PR_CI_DESKTOP_POPOVER_CLASS` bounds with
    existing safe-area clearance.
  - Phone/coarse-pointer tab buttons keep `min-h-12` (48px), and the header
    **Open PR** and **Unlink** buttons share `min-h-12 min-w-12` (48px nominal,
    guaranteed >= 44px rendered `boundingBox`) while fine-pointer desktop
    retains compact `min-h-6` tabs and `h-7` header actions.
- **Shared logic vs. mobile presentation**: `selectWinningTaskPR`,
  `MultiPRCIPopover`, `PRTab`, `PRCIPopover`, and `removePR` mutation/focus
  state are shared identically across viewports; only the outer container
  (`Popover` vs. `Drawer`) and responsive sizing classes differ.

## Failure and recovery

- Unlink failures show the existing localized error toast, clear `removingId`,
  keep the PR tab selected, and allow immediate retry without closing the
  popover or drawer.
- The selected PR remains selected while its association remains in `prs`,
  including after a remote close. `MultiPRCIPopover` falls back to
  `pickDefaultPR(prs)` when unlink removes the selected association.
- Compact summaries from older payloads without the optional projection fields
  degrade safely. `has_any_merge_conflicts` preserves sibling conflict
  disclosure when the winner itself is clear, and `pr_projection_version`
  triggers local one-time reprojection from stored TaskPR rows.

## Verification

- **Go unit tests**: `apps/backend/internal/task/statussummary/projector_pr_observation_test.go`
  and `projector_ci_state_test.go` verify draft-vs-active pool precedence,
  single-winner coherence across conflict/failed/approval/running PRs, and
  all-draft / all-terminal fallbacks.
- **Frontend unit/component tests**: `pr-task-icon.test.ts`,
  `pr-task-icon-conflicts.test.ts`, `pr-ci-state.test.ts`,
  `pr-topbar-button.ci-state.test.tsx`, `pr-status-chip.test.tsx`, and
  `pr-ci-popover.automation.test.tsx` verify winning-PR selection, per-tab
  `PRStatusGlyph` rendering, default tab alignment, repo truncation, and header
  unlink behavior.
- **Playwright E2E (`chromium` + `mobile-chrome`)**:
  `apps/web/e2e/tests/pr/pr-multi-popover.spec.ts` and
  `apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts` (plus
  `pr-ci-bubble.spec.ts` / `pr-status-badge.spec.ts` as needed) verify
  conflicted-draft + running-active coherence, mixed open PRs, zero horizontal
  tab scrollbar with long repo names, header unlink + reload persistence +
  focus restoration, and >= 44px phone hit targets.

## Related designs

- [GitHub PR conflict indicator](github-pr-conflict-indicator.md)
- [GitHub PR CI bubble](github-pr-ci-bubble.md)
- [GitHub pull request unlink menus](github-pr-unlink-menus.md)
- [PR task status summary](../../ui/system-design/pr-task-status-summary.md)
