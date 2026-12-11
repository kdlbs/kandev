---
id: "02-render-mixed-ci-badge"
title: "Render the combined CI badge and disclosures"
status: done
wave: 2
depends_on:
  - "01-persist-selected-ci-activity"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.2
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.3
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.7
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.9
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.10
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.12
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.13
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.15
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.16
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.18
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.20
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.21
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
---

# Work order 02. Render the combined CI badge and disclosures

## Summary

Render the combined CI mark from the compact task summary or the hydrated PR.
Show the status on task rows, in the topbar, and above the composer. Explain
both conditions in the existing desktop and phone disclosures.

## In scope

- Map optional activity and failure to the shared display state. Use the same
  compact/full freshness decision for the mark, name, and summary row.
- Reuse a single mark in the shared corner and composer failure position.
  Apply existing conflict priority in the shared corner. Use a static
  amber circle and a stationary red cross in reduced motion. Use an explicit
  6px symbol and 8px halo for each corner state. Center the 4px automation
  dots on their corners to leave the underlying PR endpoints visible.
- Localize the accessible name and detail text. Update the
  badge explanation in the GitHub section of `docs/public/integrations.md`
  when the behavior lands. Add the combined cue to its existing badge legend.

## Out of scope

- PR navigation controls, drawer layout, and merge settings.
- GitLab and plugin-provider badges.

## Acceptance

- Compact rows and hydrated task controls show a single combined mark and
  both conditions in the accessible name. The failure-only and progress-only
  cues appear after the respective newer updates.
- The desktop disclosure and phone drawer identify the same PR and both
  conditions. The mixed status remains legible in light and dark themes and
  under reduced motion.
- The existing corner, row width, keyboard focus, and phone hit area
  accommodate the mark. When a conflict owns the corner, the disclosure
  still includes both CI conditions.

## ASCII UI preview

### UI-01 Desktop task row and composer

```text
Task row PR corner       [PR] (x)
Above the composer       [CI  (x)]
Hover or focus           PR #42
                         Checks failed. CI is still in progress.
```

### UI-02 Phone task picker and composer

```text
Task picker row           [PR] (x)     (tap PR control)
Above the composer        [CI  (x)]    (tap CI control)

Task picker PR drawer     PR #42
                          Checks failed. CI is still in progress.
Composer CI drawer        PR #42
                          Checks in progress  1
                          Failed checks       1
```

The ring and cross form one mark. Each drawer uses its existing scrolling body
and dismissal. The counts illustrate loaded checks. See the [full
preview](plan.md#ascii-ui-preview) for the comparison and criteria.

## Verification

Extend the badge tests for one mixed PR, failure and progress on different PRs,
and transitions in both directions. Test a new compact single-state update
against stale full mixed data and a new full clear against stale compact data.
Use the existing compact disclosure coverage to verify attribution by PR.

In the existing badge E2E specs, seed real check records with
`mockGitHubSeedPRFeedback`. Persist them with
`GET /api/v1/github/prs/:owner/:repo/:number?workspace_id=<workspace-id>`
using the fixture API. This invokes the selected feedback path before the
browser opens any details. Assert the compact icon before hover or tap. Use
the same sequence to send new provider observations while the page stays open.

On desktop, assert the sidebar and composer marks and the topbar glyph.
Check CI and conflict dimensions, clearance from the topbar border and PR
number, and automation dot placement. Verify both statuses through focus and
hover. On phone, tap the compact task picker control and verify the combined
sentence in its drawer.
Verify both check buckets in the composer drawer. Check focus return and
the current touch target. Check the full ring in reduced motion and a
rotating amber accent with motion. Include the dark phone picker.
Check that the mixed badge centers the red cross and clears its stroke ends
from the inner edge on desktop and phone.
Record the observed results for UI-01 and UI-02.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run \
  components/github/pr-ci-state.test.ts components/github/pr-task-status-summary.test.ts \
  components/github/pr-task-workflow-projection.ci-disclosure.test.ts \
  components/github/pr-task-icon.compact-ci.test.tsx components/github/pr-status-chip.ci-state.test.tsx \
  components/github/pr-status-glyph.test.tsx lib/task-pr-info.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/pr/pr-ci-bubble.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/lib/types/{github-checks,task-status-summary}.ts` and
  `apps/web/lib/task-pr-info.ts`.
- `apps/web/components/github/pr-ci-state.ts`,
  `pr-task-workflow-projection.ts`, `pr-task-icon.tsx`, and
  `pr-task-status-summary.tsx`.
- `apps/web/components/github/pr-status-glyph.tsx`, `pr-status-chip.tsx`,
  and `pr-ci-popover.tsx`. Audit `pr-topbar-button.tsx` through its shared
  glyph and accessible-name path.
- `apps/web/components/integrations/change-request-task-status-summary.tsx`
  for the localized outcome row.
- `apps/web/src/locales/*/github.json` and the existing Vitest and Playwright
  files listed above.
- `docs/public/integrations.md`.

## Dependencies

Work order 01 supplies the full and compact observations before the UI uses
them.

## Risks

The composer has a separate inline failure glyph. Cover it directly even when
the shared PR glyph tests pass. A newer compact observation must replace the
previous mixed row and label together.

## Parallelism

`sequential`

## Inputs

- [Shared presentation](../../specs/integrations/system-design/github-pr-ci-bubble.md#shared-presentation).
- [Nearest phone interactions](../../specs/integrations/system-design/github-pr-ci-bubble.md#desktop-and-phone-composition).
- [Full UI preview](plan.md#ascii-ui-preview).

## Results

The new desktop and phone tests first failed on the missing badge with the
pre-change web bundle. After `make build-web-e2e`, the managed Playwright
runner passed the desktop spec (seven tests) and the phone spec (three tests)
with `--host --no-build`.

- UI-01 verified the light-theme sidebar, topbar, and composer marks. It
  checked focus and hover, reduced motion, and the updates to failure-only
  and progress-only badges. A conflict kept the corner while the tooltip
  reported both CI conditions.
- UI-02 verified the dark-theme task picker mark, tap and focus return, and
  both check groups in the composer drawer. The phone spec also verified the
  existing expanded touch target.

The compact corner regression reproduced the oversized halo in both projects.
With the smaller mark, all seven desktop and three phone tests passed. The
desktop assertion also checked clearance from the border and the PR number.

A follow-up browser audit measured 12px failure, approval, and attention SVGs
inside 10px halos in the topbar. The running and conflict halos crossed the
PR stroke. The automation dots covered the branch endpoints. The updated
badges cleared the PR stroke and label in the task row, topbar, and 24px
control in light and dark themes. The Playwright checks cover the updated
corner dimensions and automation placement on desktop and phone.

The frozen dependency install, localization checks, 83 focused Vitest tests,
and TypeScript check passed. The public documentation validator accepted all
59 published pages and its own 63 tests passed.

PR fixup reproduced the frontend shard failure in
`components/github/pr-status-refresh-routes.test.tsx`. The route test now
checks that the conflict marker sits inside the PR glyph. The Playwright
checks measure its clearance. Running the route suite and the seven Vitest
suites above with `--retry=0` passed all 92 tests.

```bash
pnpm --dir apps/web exec vitest run --retry=0 \
  components/github/pr-status-refresh-routes.test.tsx \
  components/github/pr-ci-state.test.ts components/github/pr-task-status-summary.test.ts \
  components/github/pr-task-workflow-projection.ci-disclosure.test.ts \
  components/github/pr-task-icon.compact-ci.test.tsx components/github/pr-status-chip.ci-state.test.tsx \
  components/github/pr-status-glyph.test.tsx lib/task-pr-info.test.ts
```

The disclosure tests now require one primary CI row for the mixed state,
including when the desktop conflict marker takes the corner. All seven
desktop cases and three phone cases passed with retries disabled.

```bash
pnpm --dir apps/web e2e:run --host --project chromium \
  tests/pr/pr-ci-bubble.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome \
  tests/pr/mobile-pr-ci-bubble.spec.ts -- --retries=0
```

A rendered check reproduced the missing top edge in reduced motion. The
updated badge passed the same seven desktop and three phone tests. The
matrix also showed complete rings in both themes at task row, topbar, and
compact control sizes, including while the accent rotates.

The cross clearance regression found that the stroke extended 0.18 CSS px
into the corner ring. The 4px cross SVG leaves 0.25 CSS px of radial clearance
in the rendered comparison. All seven desktop and three phone Playwright
cases passed, including the center and clearance checks in the composer.
