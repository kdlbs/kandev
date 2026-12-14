---
id: "01-align-glyph"
title: "Align shared PR glyphs and preserve failure identity"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
  - REQ-INTEGRATIONS-GITHUB-PR-CONFLICT-INDICATOR-001
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.1
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.2
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.3
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.7
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.9
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.10
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.12
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.15
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.16
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.20
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.23
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.24
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.25
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.26
  - AC-INTEGRATIONS-GITHUB-PR-CONFLICT-INDICATOR-001.1
  - AC-INTEGRATIONS-GITHUB-PR-CONFLICT-INDICATOR-001.2
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.2
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.3
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
  - ../../specs/integrations/system-design/github-pr-conflict-indicator.md
  - ../../specs/integrations/system-design/github-workflow-attention.md
---

# Align shared PR glyphs and preserve failure identity

## Summary and inputs

Implement [UI-01](plan.md#ascii-ui-preview) using the
[shared presentation rules](../../specs/integrations/system-design/github-pr-ci-bubble.md#shared-presentation).
The current combined halo moves the spinner and state-dependent margins shift text.

## In scope and files likely touched

1. Extend the combined-progress case in `apps/web/components/github/pr-status-glyph.test.tsx`
   as “keeps the running ring fixed when a check fails”. Run the Vitest
   command below first. Expect the current larger halo, amber ring and
   inner cross to fail. Replace superseded expectations in the listed tests.
2. In `apps/backend/internal/task/statussummary/{model,projector_pr,projector_ci_state_test}.go`
   project and test the optional active-conflict failure flag. Cover a
   pending conflict with a mixed sibling, two mixed PRs, and flag removal.
   Map it in `apps/web/lib/{types/task-status-summary,task-pr-info}.ts`.
3. Under `apps/web/components/github/`, use `pr-ci-state.ts` and
   `pr-task-pr-compact.ts` for full and compact selection. Pass the selected
   evidence through `pr-task-icon.tsx` and `pr-task-icon-disclosure.tsx`.
   Change `pr-status-glyph.tsx` and `pr-status-corner.tsx` to own the slot,
   dots, idle marks and one ring. Remove extra compensation from disclosure,
   `pr-entry-status.tsx`, `pr-topbar-button.tsx`, `pr-status-chip.tsx`,
   `../task/task-contribution-icons.tsx` and `../task/task-subtask-row.tsx`.
4. Update `apps/web/e2e/helpers/pr-badge-geometry.ts` and the PR specs below.
   Compare the untransformed halo centers relative to the branch and
   actual text positions across updates, including before hydration.

## Out of scope

No provider reads, check selection, storage, review or merge logic, new
labels, interaction changes or unrelated PR link icons.

## Acceptance

1. UI-01 keeps a 21px task or 23px top-bar slot across empty, idle,
   running, mixed, cleared and terminal states. Both rings are 8px and
   share a center. Last job completion leaves a cross if failure remains.
2. Only same-head failures turn the active ring red. Exercise reruns,
   sibling isolation, old payloads, reload and hydration. Conflict,
   approval and warning symbols sit below progress without covering dots.
3. At both sizes in light, dark and reduced motion, check 2px clearance,
   no clipping or horizontal overflow, accessible reasons, desktop focus
   and phone drawer behavior. Verify both automation dots together.

## ASCII UI preview

UI-01. Sidebar PR rows and phone picker, mapped to CI bubble criteria .19 and .22 through .26.
Each pair of brackets represents one control. The first line shows the upper marker.

```text
Current             Proposed
   o                   o
[PR  #5875]          [PR  #5875]   amber, running
     (x)               o
[PR   #5870]        [PR  #5870]   red, running with failure
                       x
                    [PR  #5870]   red, failure only
                       o
                    [PR! #5870]   conflict below spinner
```

Spacing is illustrative. The branch, spinner axis and following text stay fixed.
The same arrangement applies in top-bar and draft chip glyphs. Desktop hover
or focus explains both conditions. Phone tap opens the existing scrolling
drawer from the whole control. Preserve the 44px touch target and focus return.

## Verification

Run from the repository root in order. Compare desktop and phone with UI-01.
Record results and remaining differences here and in the plan.

```sh
go test -C apps/backend -trimpath ./internal/task/statussummary -run 'CIState|Display'
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm exec vitest run --retry=0 lib/task-pr-info.test.ts components/github/pr-ci-state.test.ts components/github/pr-entry-status.test.tsx components/github/pr-status-glyph.test.tsx components/github/pr-topbar-button.ci-state.test.tsx components/github/pr-task-icon.compact-ci.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx components/github/pr-status-chip.ci-state.test.tsx
pnpm e2e:run --host --project chromium tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-multi-popover.spec.ts -- --retries=0
pnpm e2e:run --host --no-build --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts tests/pr/mobile-pr-sidebar-automation-indicators.spec.ts -- --retries=0
```

## Dependencies, parallelism and risks

No prerequisites or parallel work. Keep producer and consumer in one change.
An aggregate failure can belong to a sibling. Missing evidence must never
turn an unrelated spinner red.

## Results

Completed on 2026-12-14. The initial Vitest regression reproduced the
13px mixed offset versus 7px for ordinary progress. The final Go checks
and all 126 listed Vitest cases passed. Including workflow projection,
approval and task icon render tests, 206 frontend tests passed across 12 files.
All 19 Chromium and 9 mobile Chrome tests passed with retries disabled.
UI-01 matched the rendered spinner positions and stable label placement.
The phone picker and drawer preserved CI explanations. Web type checking,
changed-file lint, specification validation and public docs validation passed.

PR follow-up verified the frozen-lockfile installation and reran the listed
Vitest command. All 126 tests passed. A focused Chromium check also showed
the entire spinner inside the top-bar button at eight rotation angles.
