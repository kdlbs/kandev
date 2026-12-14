---
created: 2026-12-14
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
  - REQ-INTEGRATIONS-GITHUB-PR-CONFLICT-INDICATOR-001
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
  - ../../specs/integrations/system-design/github-pr-conflict-indicator.md
  - ../../specs/integrations/system-design/github-workflow-attention.md
legacy_specs: []
---

# Align GitHub PR status icons

## Overview

Compare two sidebar tasks with queued checks. Give only the second PR a
failed check on the same head. The existing progress halo is 10px wide at
right -7px. The mixed halo is 14px at right -13px, shifting its center 4px
right and 2px down. The disclosure also reserves 13px instead of 7px.
The previous design explicitly prescribed this difference.

## Scope and technical approach

Amend the [CI bubble](../../specs/integrations/requirements/github-pr-ci-bubble.md),
[conflict](../../specs/integrations/requirements/github-pr-conflict-indicator.md)
and [approval](../../specs/integrations/requirements/github-workflow-attention.md)
contracts. Follow the [shared design](../../specs/integrations/system-design/github-pr-ci-bubble.md#shared-presentation).
Centralize width in the glyph and replace the mixed cross with a red arc.
Keep base colors, CI eligibility, automation actions, polling, navigation
and non-GitHub indicators unchanged. The only projection change preserves
the active conflict PR's own failure evidence across hydration.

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

## Work orders

1. [Align the shared glyph and preserve failure identity](task-01-align-glyph.md) (done).
   One vertical change keeps full and compact rendering consistent.

## Tests and E2E tests

Start with the paired-row regression. Exercise state transitions, multi-PR
identity and automation in component tests. Compare UI-01 in the existing
desktop and phone suites using the [work order checks](task-01-align-glyph.md#verification).

```sh
go test -C apps/backend -trimpath ./internal/task/statussummary -run 'CIState|Display'
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm exec vitest run --retry=0 lib/task-pr-info.test.ts components/github/pr-ci-state.test.ts components/github/pr-entry-status.test.tsx components/github/pr-status-glyph.test.tsx components/github/pr-topbar-button.ci-state.test.tsx components/github/pr-task-icon.compact-ci.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx components/github/pr-status-chip.ci-state.test.tsx
pnpm e2e:run --host --project chromium tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-multi-popover.spec.ts -- --retries=0
pnpm e2e:run --host --no-build --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts tests/pr/mobile-pr-sidebar-automation-indicators.spec.ts -- --retries=0
```

## Risks and open questions

Red can also mean conflict or requested changes on the branch. Keep spinner
color tied to CI evidence and preserve explicit text in existing disclosures.
Check for clipping or shifted counts when removing custom margins. No open decisions.

## Verification results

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
