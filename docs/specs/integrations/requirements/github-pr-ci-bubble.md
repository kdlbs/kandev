---
status: active
system: integrations
created: 2026-11-10
owners:
  - kandev
---

# GitHub PR CI Bubble Requirements

## Overview

Draft pull requests use a muted status icon. Users need to see CI problems and waits without opening the status details.
Successful CI must not add a green bubble. Skipped checks must not produce a false failure, progress indicator, or success claim.

The integrations system owns this capability because GitHub check and workflow evidence define the displayed state.
The existing [task status disclosure](../../ui/requirements/pr-task-status-summary.md) owns the shared disclosure interaction.

This requirement extends [workflow attention](github-workflow-attention.md), including its task approval badge.
The November 11 amendment restores the shared conflict/CI position and conflict priority requested by the user.
The amendment is implemented in the [corner-badge fix](../../../plans/pr-conflict-corner-badge/plan.md).
Workflow evidence eligibility, stale-observation handling, and automation protections remain applicable.

## Terminology

- **CI bubble:** A small right-side status marker on a task's PR status glyph.
- **Skipped check:** A completed check whose conclusion is `skipped`.
- **All skipped:** A nonempty detailed check observation containing only completed skipped checks.
- **Workflow approval:** Approval needed to run a GitHub Actions workflow. This differs from approval of the pull request review.

## Requirements

### REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001: CI visibility on task PR indicators

**Intent:** Show actionable CI states while keeping successful and skipped-only CI visually quiet.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.1:** For an open draft PR, the main icon shall remain muted. Its corner badge shall use the same conflict/CI priority as other PR glyphs.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.2:** Without a merge conflict, the failure-only badge shall show a red cross. The progress-only badge shall show an open amber spinner.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.3:** Without a merge conflict, confirmed workflow approval shall show an amber lock, including approval gates with no started checks. Other confirmed workflow attention shall show an amber warning triangle.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.4:** Successful CI shall add no CI bubble, including results that combine passed and completed skipped checks. An independent conflict badge shall remain eligible.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.5:** All-skipped results shall add no CI bubble. Available detailed observations shall identify all-skipped results without calling them passed or unstarted.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.6:** Completed skipped checks shall contribute neither failures nor pending work. Available skipped counts shall remain separate from passed counts in the details.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.7:** Without a merge conflict, badge priority shall be combined failure and progress, failure alone, workflow approval, other CI attention, then progress alone. Details shall retain each independent condition.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.8:** A task with multiple linked PRs shall follow the open-non-draft over draft over terminal pool precedence and single-winner selection in [GitHub multi-PR status presentation](github-multi-pr-status-presentation.md) (`REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001`). Details and per-PR popover tabs shall attribute conditions to their respective PRs.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.9:** A confirmed conflict shall show a red triangle at upper right when idle and below the spinner during activity. It takes precedence over other symbols. No trailing indicator shall follow the PR number.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.10:** Existing auto-fix and auto-merge dots shall remain distinguishable at upper left and along the bottom respectively. When conflicts hide a CI marker, accessible names and status details shall retain both conditions.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11:** Sidebar rows, task lists, cards, task pickers, subtask indicators, the task top bar, and the composer CI control shall use consistent CI classification.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.12:** Compact rows shall apply conflict/CI badge priority before hover or tap, including after reload. Rendering shall not add provider requests, polling, or session subscriptions.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.13:** Authoritative updates shall clear obsolete bubbles after CI resolution, head changes, closure, merge, or unlinking. Older compact or full observations shall not restore an obsolete bubble.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.14:** Missing checks, unavailable evidence, review requests, and mergeability alone shall not imply failed CI, running CI, or workflow approval. Bubble absence shall not imply that CI passed.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.15:** Desktop hover and keyboard focus shall explain the state. Phone tap shall use the existing PR drawer without task navigation or an extra badge target.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.16:** The indicator and details shall use localized text and accessible names. Light, dark, phone, and reduced-motion views shall preserve the status meaning without clipping or horizontal overflow.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.17:** Display aggregation and skipped metadata shall not authorize merging or change CI repair eligibility. Cancelled, neutral, stale, and superseded checks shall retain their existing action semantics.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.18:** After authoritative conflict resolution, the corner shall immediately show the currently eligible CI marker, or no marker for `none`. This presentation change shall require no additional provider request.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19:** An open PR with a confirmed failure and at least one queued or running check shall show both conditions in one badge. The badge shall appear on compact task rows before details load and in the composer PR control. The desktop disclosure, phone drawer, and accessible name shall communicate both conditions.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.20:** The next authoritative CI update shall clear the progress cue when the last queued or running check finishes and a failure remains. It shall show progress alone when a rerun clears the final failure and any existing higher-priority condition is absent.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.21:** The combined failure badge shall require failure and activity among the latest selected checks for one open PR on its current head. Superseded, cancelled, and skipped checks shall contribute neither condition. A rollup without eligible selected evidence shall use the existing single-state fallback.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22:** Every running state shall use the same open 8px spinner at the progress-only upper-right position. It shall be red when the running PR also has a confirmed CI failure and amber otherwise. The center shall be empty. With motion enabled, the shared progress ring shall complete one turn every 1.39 seconds at constant speed. Reduced motion shall keep the arc open and stationary. The standalone composer mark shall retain its size.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.23:** The entire progress ring and halo shall remain visible in compact and hydrated rows, phone pickers and single and multiple PR top-bar controls. The halo shall clear the top-bar button edges and PR number or count by at least 2 CSS pixels. It shall not obscure adjacent text, automation dots or the dropdown arrow. The button height and base PR glyph sizes shall remain unchanged.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.24:** During activity, show at most one stationary symbol below the spinner, in priority order of red conflict triangle, amber approval lock and amber attention triangle. A failure takes priority over workflow markers and uses the red spinner alone unless a conflict also applies. Accessible names and details shall retain all independent conditions.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.25:** The spinner, failure color and any lower symbol shall refer to the same open PR and current head. Approval alone shall never imply activity. Clearing a condition shall reveal the remaining state before and after hydration or reload.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.26:** Within each surface every PR status glyph shall reserve equal width across states, including no badge, terminal states and both automation dots. Task glyphs shall occupy 21 CSS pixels and top-bar glyphs 23. Changing only status shall leave the PR branch, adjacent labels and timestamp aligned.
- **AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.27:** In compact task rows and phone pickers, the complete PR indicator shall occupy 21 CSS pixels for one or multiple PRs. Show a single-digit count above one in the spinner position or directly below an occupied upper position. Preserve both status marks when they fill the corner. Keep the exact count accessible and available in details even when both positions are occupied or the number needs multiple digits. The top-bar label shall remain unchanged.

## Out of scope

- GitHub approval, rerun, cancellation, or merge actions.
- Provider polling schedules, credential selection, and check-selection redesign.
- GitLab, plugin-provider indicators, and PR navigation icons that do not represent task status.
- Replacing the existing PR disclosures or changing task navigation.
- Changing the main PR status-color precedence, review rules, or merge-queue behavior.

## Implementation plan

- [GitHub PR CI bubble](../../../plans/github-pr-ci-bubble/plan.md)
- [Restore the PR conflict corner badge](../../../plans/pr-conflict-corner-badge/plan.md)
- [Show failure with ongoing CI](../../../plans/github-pr-mixed-ci-badge/plan.md)
- [Consistent GitHub PR status and combined badges](../../../plans/github-pr-indicator-parity/plan.md)
- [Align PR status icons](../../../plans/pr-status-alignment/plan.md)
- [Slow the CI progress rings](../../../plans/pr-ci-spinner-speed/plan.md)
