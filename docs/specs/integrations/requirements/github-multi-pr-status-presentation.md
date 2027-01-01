---
status: draft
system: integrations
created: 2026-12-16
owners:
  - kandev
---

# GitHub Multi-PR Status Presentation Requirements

## Overview

When a Kandev task links multiple GitHub pull requests with different states
(for example, a superseded draft PR with merge conflicts alongside an active
open PR with running CI, or multiple open PRs across repositories with
conflicting, failing, approval-gated, and passing checks), the collapsed task
PR indicator and multi-PR popover must agree on which PR drives the indicator
and let users inspect every PR without horizontal scrollbar clutter.

The integrations system owns this capability because GitHub PR lifecycle,
conflict, check, and task-association semantics define both the aggregated
task indicator and the multi-PR status disclosure.

## Terminology

- **Active non-draft PR**: A linked GitHub pull request whose state is `open`
  and which is not a draft.
- **Draft PR**: A linked GitHub pull request whose state is `open` and whose
  draft status is active.
- **Terminal PR**: A linked GitHub pull request whose state is `merged` or
  `closed`.
- **Winning PR**: The single PR selected by the deterministic multi-PR
  precedence and attention ranking to drive a task's collapsed PR glyph and
  the default selected tab in multi-PR disclosures.

## Requirements

### REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001: Coherent multi-PR status aggregation and tab attribution

**Intent:** Ensure that a task's collapsed PR glyph never mixes one PR's base
color with another PR's corner badge, prevents stale draft PRs from overriding
active non-draft PRs, and clearly attributes each linked PR's own status in
multi-PR popovers and drawers.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1:** When a task has multiple
  linked GitHub PRs, the system shall partition candidates into three
  precedence pools: open non-draft PRs, open draft PRs, and terminal PRs. Open
  non-draft PRs shall drive the collapsed task PR indicator whenever at least
  one exists; open draft PRs shall drive it only when every open PR is a
  draft; terminal PRs shall drive it only when no open PR exists.
- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2:** Within the active
  precedence pool, the system shall select one winning PR using a single
  deterministic attention order: confirmed merge conflict (prioritizing
  failing active checks, then active checks, then idle conflict), failed CI or
  changes requested (prioritizing failed with active checks before idle
  failure), workflow approval required, workflow attention or unstable checks,
  behind base or running CI, awaiting review, blocked by branch protection,
  active merge queue, ready to merge, passing checks, then neutral (breaking
  ties by lowest PR number, then PR URL). Every collapsed multi-PR glyph
  (sidebar, Kanban card, rich task list, task picker, subtask row, task top
  bar, and composer chip) shall derive its base icon color, corner symbol,
  progress ring, and failure ring color exclusively from that winning PR.
- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3:** The bounded task-status
  summary projection shall apply the same precedence pools and winning-PR
  selection as full PR records so compact task rows match hydrated rows before
  and after reload without additional provider requests. Hover tooltips,
  phone drawers, and accessible names shall continue to retain every linked
  PR's independent status conditions, including conflicts or CI states on
  non-winning or draft siblings.
- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4:** When a user opens a
  multi-PR popover or phone drawer, the default selected tab shall match the
  winning PR driving the collapsed indicator. Every PR tab in the tab strip
  shall render that PR's own complete status glyph (status color plus any
  conflict triangle, CI failure mark, approval lock, attention mark, or
  progress ring) without borrowing badges from sibling PRs.

### REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002: Scrollbar-free multi-PR tab strip and header unlink control

**Intent:** Keep multi-PR popovers and phone drawers readable and free of
horizontal scrollbars when tasks span multiple repositories with long names,
while preserving safe, accessible PR unlinking.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1:** In both desktop popovers
  and phone drawers, the multi-PR tab strip shall wrap PR tabs onto multiple
  rows without horizontal overflow (`scrollWidth <= clientWidth`) and without
  a horizontal scrollbar. When linked PR tabs exceed the strip's bounded
  vertical height, the tab strip shall scroll vertically inside its own
  bounded region while keeping the selected PR header and detail scroll body
  visible and reachable.
- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2:** Each multi-PR tab shall
  truncate long repository names with an ellipsis on both desktop and phone
  while keeping the `#number` suffix visible without clipping. Hovering or
  inspecting a tab with assistive technology shall expose the full repository
  and PR number identity.
- **AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3:** When a task has more than
  one linked GitHub PR, the popover and phone drawer shall remove the
  per-tab inline unlink button from tab pills and instead render an unlink
  icon control alongside **Open PR** in the selected PR's header. Activating
  that control shall unlink only the currently selected PR with an
  association-specific localized accessible name, duplicate-activation guard,
  pending spinner, error toast with retry on failure, and deterministic focus
  restoration (adjacent tab when multiple PRs remain, or the surviving trigger
  when collapsing from two PRs to one). On phones and coarse pointers, the
  header unlink control shall provide a hit target of at least 44 by 44 pixels
  without clipping or horizontal page overflow.

## Out of scope

- Changing single-PR icon colors, single-draft conflict/CI visibility, merge
  readiness (`isPRReadyToMerge`), or auto-fix / auto-merge eligibility.
- Changing right-click context menus or sidebar/Kanban card `Edit` unlink
  menus (`AC-INTEGRATIONS-GITHUB-PR-UNLINK-MENUS-001.1` through `.7`).
- Changing GitLab merge request or third-party plugin change-request badges.
- Adding new GitHub API calls, polling intervals, or database schema columns.

## Related contracts

- [GitHub PR conflict indicator](github-pr-conflict-indicator.md): single-PR
  conflict observation and indicator rules; multi-PR aggregate selection is
  refined by `REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001`.
- [GitHub PR CI bubble](github-pr-ci-bubble.md): corner badge geometry, ring
  timing, and CI classification; multi-PR winner coherence extends
  `AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.25`.
- [GitHub pull request unlink menus](github-pr-unlink-menus.md): contextual
  and card unlink menus remain unchanged; multi-PR popover tab unlink
  placement (`001.8`–`001.10`) is superseded by
  `REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002`.
- [PR task status summary](../../ui/requirements/pr-task-status-summary.md):
  shared task-row hover tooltip and phone drawer disclosure.

## Implementation plan

- [GitHub multi-PR status presentation plan](../../../plans/github-multi-pr-status-presentation/plan.md)
