---
id: "01-show-known-pr-status"
title: "Show known PR status on entry"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.1
  - AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.2
  - AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.3
  - AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.4
system_design:
  - ../../specs/integrations/system-design/github-task-pr-entry-status.md
---

# Task 01 — Show known PR status on entry

## Summary

Show the selected task's known GitHub PR status as soon as the top bar and
composer render. Use the full associations for actions as soon as they
arrive.

## Scope

- Reuse `taskPRInfoFromSummary`, `getPRAggregateStatusColor`,
  `getCompactPRStatusAccessibleLabels`, and `PRStatusGlyph`.
- Give the top bar and composer the same scoped selection and handoff rules.
- Use the existing chip position for native chat and passthrough. Use the
  phone task picker and existing PR drawer for the mobile flow.
- Apply the existing request lifecycle.
  [Shared PR sync](../../specs/integrations/system-design/github-task-pr-sync-coordination.md)

## Acceptance

- With PR sync held, the desktop top bar and composer show the known PR.
  The phone composer shows it after the task picker closes.
- Full records replace the initial status and provide existing actions.
  The composer shows the correct count for multiple links and uses the
  terminal notice for a single merged or closed PR.
- A switch, unlink, or settled empty result clears ineligible initial
  status. Both surfaces share the existing sync request.

## ASCII UI preview

**UI-01 Desktop task view** and **UI-02 Phone task view**, with details pending.

```text
Desktop   Top bar [PR #42]     Phone   [Task name v]
          Chat                          Chat
          [CI PR glyph]                 [CI PR glyph]
          [Message]                     [Message]
```

The chip sits above the input at both sizes. On phones the task header
supplies the picker. These views map to criteria 001.1 through 001.3.
[Before and after](plan.md#ascii-ui-preview)

## Verification

Run the commands from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/github/pr-entry-status.test.tsx components/github/pr-topbar-button.ci-state.test.tsx components/github/pr-status-chip.test.tsx hooks/domains/github/task-pr-sync-resource.test.ts components/task/chat/pr-archive-banners.test.tsx)
(cd apps/web && pnpm e2e:run --project chromium tests/pr/pr-sidebar-background-refresh.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/pr/mobile-pr-sidebar-background-refresh.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Add a case named `shows known PR status before sync completes` to each
Playwright spec. Use the existing pair of seeded tasks. Hold the target
task's sync on the gateway socket before selection. Keep the other frames
live. The desktop case must fail on the current code while the sync is held.
Release the sync and observe a full-record interaction in each viewport.

Use `pr-entry-status.test.tsx` for the scoped selector and handoff cases that
the browser flow cannot isolate. Cover a settled empty result, unlink before
the summary update, and another task or workspace during a pending load.
Include a single terminal link and a multi-PR count with terminal siblings.

## Files likely touched

- `apps/web/components/github/pr-entry-status.tsx` and
  `pr-entry-status.test.tsx` for shared display and scoped status selection.
- `apps/web/components/github/pr-topbar-button.tsx` and
  `pr-topbar-button.ci-state.test.tsx`.
- `apps/web/components/task/task-top-bar.tsx`.
- `apps/web/components/github/pr-status-chip.tsx`.
- `apps/web/e2e/tests/pr/pr-sidebar-background-refresh.spec.ts`,
  `mobile-pr-sidebar-background-refresh.spec.ts`, and their shared fixtures.

## Dependencies

The selected task's sidebar overview and the existing shared PR sync.

## Risks

A cached full list can bypass the state under test. Make sure that the
target has only its summary before selection in the browser fixture. Guard the
full-to-empty case after unlink against the older summary.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/integrations/requirements/github-task-pr-entry-status.md).
- [System design](../../specs/integrations/system-design/github-task-pr-entry-status.md).
- `PRTaskIcon` for compact status and `PRStatusChipDrawer` for touch details.

## Results

Implemented on 2026-12-03.

- `pr-entry-status.tsx` shares summary selection, the compact glyph, colors,
  accessible labels, and the read-only top-bar and composer positions.
- `PRTopbarButton` consumes the rendered task ID. `PRStatusChip` keeps the
  existing detail subscription and hands off as soon as full records arrive.
- `PRMergedBanner` and `PRClosedBanner` use the same summary while the single
  terminal PR's detail request is pending, then keep their existing full-record
  behavior.
- The summary is scoped to the active workspace and generation, and unlink
  tombstones suppress the initial indicator until the detail list settles.
- The pending terminal notice is read-only. Archive is enabled only after the
  full list proves every PR is terminal, so an old merged or closed summary
  cannot archive a task whose PR was reopened or joined by an open sibling.
- The compact glyph reuses the shared workflow-approval CI decision, so a
  legacy summary without `ci_state` keeps its approval badge and an explicit
  `ci_state: "none"` stays clear.
- E2E holds the target task's `github.task_pr.sync` frame before selection.
  Desktop and phone both show the compact indicator, then the full control.

Evidence:

```text
Focused Vitest: 5 files, 104 tests passed.
PR/chat/passthrough regression Vitest: 124 files, 1216 tests passed.
Chromium pr-sidebar-background-refresh: 2 tests passed.
Mobile pr-sidebar-background-refresh: 2 tests passed.
Mobile terminal-notice full-record E2E: 1 test passed.
Chromium pr-topbar-popover: 7 tests passed.
Mobile mobile-pr-ci-chip: 11 tests passed.
Typecheck, oxlint, documentation catalog validation, spec lint, and
`git diff --check` passed.
```

Phone evidence uses Chromium Pixel 5 emulation. Physical-device validation was
not available in this environment and remains a follow-up closure gate for
device-specific touch behavior.
