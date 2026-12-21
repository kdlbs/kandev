---
id: "01-cleanup-feedback"
specification_version: 1
title: "Explain cleanup eligibility and results"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
---

# Task 01: Explain cleanup eligibility and results

## Summary

Make the host rules easy to scan. Explain when Go cleanup can run and
what it removed.

## In scope

Update the shared rule body, review option and result presentation.
Add bytesBefore and bytesBeforeComplete to StorageGoCacheOutcome. Apply
the [result checks](../../specs/system-page/system-design/storage-controls.md#req-system-page-storage-controls-001)
once for the outcome, History and overview. Leave completedRunResult alone.
Extend buildStorageReviewOptions tests in storage-review-options.test.ts
and keep selection and refresh integration in storage-maintenance-settings.test.tsx.
Follow the [test matrix](plan.md#tests).

Use a localized count label for the dependency disclosure.
Localize these system keys across all locales and regenerate derived catalogs.

- storageGoCacheWithinLimit for the disabled review status.
- storageGoCacheEligibleTrigger for eligible size and trigger in review.
- storageGoCacheMeasuredTrigger for measured size and historical trigger.
- storageGoCacheZeroFreed for the neutral Go-only outcome.

Keep storageCleanAbove for the collapsed summary. It lacks a measured size.
Reuse storageGoCacheBelowLimit only in the overview guard and update its
wording to include equality. Keep storageGoCacheRemovedFact in result details.

## Out of scope

No backend changes, live cleanup, force override or new policy.

## Acceptance

- Measured Go zero remains visible with the historical comparison when known.
- All expanded controls are inset without clipping or losing draft values.
- Review distinguishes within-limit, unknown and blocked rows; refreshed eligibility removes unavailable selections, blocks stale busy overrides, and preserves accepted jobs.

## Expanded rules

Use the shared settings switch, wrap long paths, keep the Go warning with
its switch and align numeric values at the trailing edge. Suppress invalid
goals. Let users reveal the dependency directory list on demand.

## ASCII UI preview

UI-02: Settings > Storage, expanded Go rule and dependency list.
AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, rules scenario in both browser projects.
Keep risk visible, paths wrapping, help reachable and values readable.
Align Advanced and Review in one row on wide desktop layouts and stack them on phones. Spacing and copy are illustrative.

```text
Desktop
v Go build cache
  | Manage Go cache                         [on]
  | Start cleanup above (GB)                [25]
  | Target 18.75 GB when possible.
  | Clean during active builds              [on]
  | Active builds may fail. Cache deletion is permanent.
  | > Advanced options          [Review cleanup]

Phone
v Go build cache
  | Manage Go cache           [on]
  | Start cleanup above (GB)  [25]
  | Target 18.75 GB when possible.
  | Clean during active builds [on]
  | Active builds may fail.
  | Cache deletion is permanent.
  | > Advanced options
  | [Review cleanup]

Both layouts, dependency rule
  | > Folders Kandev will check (12)
  | [Clean workspace dependencies]
```

When the threshold is invalid, show its error in place of the goal.
Keep Review cleanup disabled until the policy is valid and saved or reset.

UI-01: Settings > Storage, expanded Docker rule, review and subsequent result.
Current rule bodies align with their headers. Review uses Unavailable and
the latest outcome hides zero removal.
These excerpts show separate states. Indentation, a leading border, readable
disabled reason and scoped removal are required. Figures are illustrative.

Desktop, scrolling settings and dialog body with fixed actions

```text
v Docker cleanup
  | Dedicated Docker daemon                   [on]
  | Docker build cache                        [on]
> Workspace dependencies

Review cleanup
[ ] Go build cache (disabled)          Within limit
    24.42 GB eligible. Trigger 25 GB.
[ ] Task workspaces
                         [Cancel] [Clean selected]

Go build cache freed 0 GB.              [History >]
Measured 24.37 GB. Trigger 25 GB.
```

Phone, stacked settings and bottom drawer with fixed actions

```text
v Docker cleanup
  | Dedicated Docker daemon [on]
  | Docker build cache      [on]
> Workspace dependencies

Review cleanup
[ ] Go build cache (disabled)
    Within limit
    24.42 GB eligible.
    Trigger 25 GB.
[ ] Task workspaces
[Cancel] [Clean selected]

Go build cache freed 0 GB.
Measured 24.37 GB.
Trigger 25 GB.
[History >]
```

Clean selected stays disabled until another eligible scope is checked.
After Analyze, an above-trigger row shows an estimate and can be selected.
Unknown remains selectable when estimates are stale or missing. Run errors keep their existing warning.
UI-01 maps to AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3, AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3 in the two storage-maintenance browser tests.

See [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6051.json",
    "apps/web/components/settings/system/storage/storage-policy-disclosure.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-rule-details.test.tsx",
    "apps/web/components/settings/system/storage/storage-review-options.ts",
    "apps/web/components/settings/system/storage/storage-review-options.test.ts",
    "apps/web/components/settings/system/storage/storage-go-cache-result.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card-go-cache-result.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/storage-actions.tsx",
    "apps/web/components/settings/system/storage/storage-go-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-adoption-field.tsx",
    "apps/web/components/settings/system/storage/storage-docker-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-cleanup-review.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-test-fixtures.ts",
    "apps/web/components/settings/system/storage/storage-run-summary.ts",
    "apps/web/components/settings/system/storage/storage-run-summary.test.ts",
    "apps/web/components/settings/system/storage/storage-run-history.tsx",
    "apps/web/components/settings/system/storage/storage-run-history.test.tsx",
    "apps/web/components/settings/system/storage/use-storage-review.ts",
    "apps/web/e2e/helpers/storage-maintenance.ts",
    "apps/web/e2e/scripts/kubernetes-pins.test.ts",
    "apps/web/e2e/tests/system/storage-maintenance.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-maintenance.spec.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "apps/web/components/settings/system/storage/storage-policy-fields.tsx",
    "apps/web/components/settings/system/storage/storage-policy-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx",
    "apps/web/components/settings/system/storage/storage-setting-help.tsx",
    "apps/web/components/settings/settings-control.ts"
  ],
  "scenarios": [
    {
      "id": "zero",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3"
      ],
      "owner": "01-cleanup-feedback",
      "setup": "Start with Unknown, confirm Go alone and intercept the request. Return a successful job and persist a manual run with 26163385120 bytes before and after, complete scan, 0 reclaimed, trigger 26843545600. Follow with analysis and a changed policy.",
      "action": "Observe completion and refresh, reload, open History and All disk usage. Repeat with mixed, partial and missing results.",
      "expected": "Show Go freed 0 GB and original comparison on all three persisted views after refresh. Never substitute analysis, mislabel mixed totals, guess missing bytes or mask partial failure. Preserve positive Go reclamation in mixed runs with an explicit Go cache label, without presenting that amount as the total.",
      "check": "Focused Vitest and both managed Playwright projects with assertions and screenshots; include mixed positive and zero-result history checks",
      "surfaces": [
        "desktop/zero",
        "desktop/mixed-positive",
        "desktop/history",
        "desktop/partial",
        "phone/zero",
        "phone/mixed-positive",
        "phone/history",
        "phone/partial",
        "desktop/overview",
        "phone/overview"
      ]
    },
    {
      "id": "rules",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4"
      ],
      "owner": "01-cleanup-feedback",
      "setup": "Open Host with six collapsed summaries and both Docker cleanup options enabled.",
      "action": "Expand each by keyboard or touch. Edit Docker retention, collapse and reopen. At 390px open Go Advanced adoption with a long path and inspect Docker rows, help, switches and paired inputs for clipping. Toggle both Go switches separately, enter 0 then 20 GB, collapse and reopen. Check a long managed path at 320px, a long Portuguese Docker summary at 320px, coarse touch at 820px and open and close the dependency list. At 1390px, confirm Advanced and Review share a row; at 820px coarse touch, hit-test and open all three Go help controls.",
      "expected": "Inset child controls only, preserve value and focus, aligned siblings, no overflow and 44px phone targets. One aligned 28px track per switch in either state. Wrap long paths and localized rule summaries without clipping. Show error without target at zero, restore 15 GB goal at 20 GB. Reveal all allowed folders without changing consent. Keep Advanced and Review aligned in one row when desktop space permits. At 820px coarse touch, each Go help control has a 44px target and opens its explanation; the threshold field uses the full row.",
      "check": "Focused Vitest and both managed Playwright projects below with assertions and screenshots",
      "surfaces": [
        "desktop/expanded",
        "desktop/collapsed",
        "phone/expanded",
        "phone/collapsed",
        "desktop/switch-off",
        "desktop/invalid",
        "phone/invalid",
        "phone/long-path",
        "phone/long-translated-summary",
        "tablet/touch",
        "phone/folders"
      ]
    },
    {
      "id": "review",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3"
      ],
      "owner": "01-cleanup-feedback",
      "setup": "Seed fresh owned 33 GB eligible with a 23 GB trigger and another selectable workspace scope.",
      "action": "Open global and Go rule review, select Go, and schedule the normal refresh_due_at while the review remains open. Refresh the eligible amount to 23 GB, then repeat with Go plus workspaces. Return 409 busy with force available, then refresh ownership to false through another scheduled overview GET. Verify force denial, empty and mixed selection behavior, recovery after fresh eligibility, repeated busy cancellation focus, and accepted-job preservation.",
      "expected": "Within limit with sizes through equality; after fresh refresh, remove newly unavailable scopes from editable selection, remove stale busy approval and warning, and disable confirm when no selectable scope remains. Mixed submission contains only the still-valid workspace scope. A fresh ownership denial suppresses force display and dispatch; recovery permits a new valid selection and busy attempt. Accepted jobs remain tracked through option refreshes.",
      "check": "Focused Vitest and both managed Playwright projects at desktop and phone; intercept regular and forced payloads after scheduled overview refresh and capture each listed state",
      "surfaces": [
        "desktop/within-limit",
        "desktop/unknown",
        "desktop/unowned",
        "desktop/eligible",
        "phone/within-limit",
        "phone/unknown",
        "phone/unowned",
        "phone/eligible",
        "desktop/live-sole",
        "desktop/live-mixed",
        "desktop/busy-denied",
        "desktop/recovered",
        "phone/live-sole",
        "phone/live-mixed",
        "phone/busy-denied",
        "phone/recovered"
      ]
    }
  ]
}
```

## Verification

Run the three scenarios above at 1390x900 and 390x844, with the rules
touch-target check at 820x900. Capture each named state and inspect focus,
wrapping, contrast and reachable controls.
Check the inset with the existing md:pr-16 desktop gutter and the narrow
phone adoption field and Docker controls.
Compare actual painted switch edges including pseudo-elements. Confirm
44px touch targets by hit testing and verify adjacent controls remain usable.
Highest risk is a disabled Go row remaining in a request after refresh.
Start above the trigger with Go selected, refresh below it and confirm
the intercepted payload contains only the other checked scope. Clearing
all scopes must send no request. Retain request assertions and screenshots.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/settings/system/storage)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/system/storage-maintenance.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome -- tests/system/mobile-storage-maintenance.spec.ts)
git diff --check
```

## Files likely touched

See the scenario inputs for the exact component, test and catalog paths.

## Dependencies

None.

## Risks

Never treat an unknown amount as zero or a Go result as the total for other providers.

## Parallelism

sequential

## Inputs

[Storage controls](../../specs/system-page/requirements/storage-controls.md)
and [design](../../specs/system-page/system-design/storage-controls.md), sections 001 through 003.

## Results

```json
[
  {
    "id": "zero",
    "attempt": 1,
    "revision": "094fe7eb06 + tests before implementation",
    "digest": "Pre-implementation TDD red run; earlier scenario digest was not recorded",
    "observed": "The focused storage suite reported 10 failing new assertions and 71 passing existing tests. The new cases exposed missing zero-result comparisons, incomplete measurement guards and eligibility states.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/tdd-red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/tdd-red.log": "084b6d8dad8296447fc35cda05842df178d6176d21e1c39de630223dcaa3496c"
    },
    "verdict": "fail"
  },
  {
    "id": "zero",
    "attempt": 2,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. A successful Go-only zero remains visible with the saved measured size and trigger in outcome, History and All disk usage after refresh. Mixed and partial results keep their distinct totals and warnings. Focused Vitest passed 19 files and 171 tests.",
    "resolution": "The first phone run used a Sonner selector for the app toast and timed out. Updated it to use the ToastProvider test id, closed the start toast before capture, then reran the phone suite successfully.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-toast-selector-failure.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json": "50fd93fd466a14b4abb01d857667f764c838dc451d9d55cddbb4865124a021ff",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log": "111e105651e76bf5a3b83a8ea0d4a7dc3ad5e1e04519a01fa8d4a82034f61a28",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log": "b375cf9199cf93534912c92730a091b7ab5ed422eb09a070ebab58a3585be463",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log": "afcb540b0060bb65094e118adffd5a0a5f2998dcac53c51048a827f3ecdbf3c0",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-toast-selector-failure.log": "11d90887434e523f3e7ee175338d23ee322d8b50180187952826be98571d712d",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-outcome-desktop.png": "c99c09ee4bcc5d040c918cdded5d3268ff5bac2a3bc6f951621300d143d3eced",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-history-desktop.png": "72b251f420344e36aa17b6cee9499d3cf1877a1acdfcd0741625561aa6765ff4",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--partial-history-desktop.png": "3635ff4eb5d02c90080790e60d7c79484f6749071fff44153f62d3ceaf6e857f",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-outcome.png": "9555d6c62c1c848cb674464c92425756ddb0d633654b6f95916aa7496c6c9e11",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-history.png": "b9d94d0be90f8e9957999426b64e1992fecb754d29599031ba2c557a0418efba",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-partial-history.png": "653a89c64001735a6168d2a88cb6925f9f7d7e43cda0cdc0936411216af1a01d",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-overview-desktop.png": "4ba0bb1462c8f5239e5b4d93875aab34c58f1c55553ca32a25c6b830ed51c7a8",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-overview.png": "034a77ed7f6664d93e4451cfc1eefa9cdce8fd3d5edfeb5051cc7f5ffc6649be"
    },
    "verdict": "pass",
    "review": {
      "desktop/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-outcome-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The result names zero freed and preserves the measured size and trigger.",
        "visual_verdict": "pass",
        "visual": "The zero result and historical comparison share one readable line."
      },
      "desktop/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "History retains the saved Go measurement and original trigger.",
        "visual_verdict": "pass",
        "visual": "Run rows and status chips stay aligned with the expanded result details."
      },
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--partial-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial cleanup keeps its warning beside the removed and remaining amounts.",
        "visual_verdict": "pass",
        "visual": "The warning sits below the amounts with clear spacing."
      },
      "phone/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone outcome keeps zero freed distinct from the original measurement.",
        "visual_verdict": "pass",
        "visual": "The comparison and History action wrap below the disk card without clipping."
      },
      "phone/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "History keeps the saved Go facts available with each run.",
        "visual_verdict": "pass",
        "visual": "Status, run type and timestamps remain readable in stacked rows."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-partial-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial cleanup preserves its warning and remaining size.",
        "visual_verdict": "pass",
        "visual": "The warning wraps below the amounts with separation from adjacent text."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--zero-overview-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "All disk usage repeats the saved measurement and trigger.",
        "visual_verdict": "pass",
        "visual": "Go details sit below the resource label and path without clipping."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-zero-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "All disk usage repeats the saved Go result after refresh.",
        "visual_verdict": "pass",
        "visual": "The measured facts stack beneath the resource row with comfortable spacing."
      }
    }
  },
  {
    "id": "rules",
    "attempt": 1,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. Draft values survived collapse and reopen. The 320px long path and 820px coarse-touch layout had no horizontal overflow; phone switches were at least 44px and both Go tracks remained 28px. The allowed-folder disclosure left consent unchanged.",
    "resolution": "Bound the shared switch pseudo-element hit area after the overflow check. The 820px capture then exposed a vertically wrapped Off status; kept short summaries on one line and reran both browser projects.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json": "50fd93fd466a14b4abb01d857667f764c838dc451d9d55cddbb4865124a021ff",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log": "111e105651e76bf5a3b83a8ea0d4a7dc3ad5e1e04519a01fa8d4a82034f61a28",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log": "b375cf9199cf93534912c92730a091b7ab5ed422eb09a070ebab58a3585be463",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log": "afcb540b0060bb65094e118adffd5a0a5f2998dcac53c51048a827f3ecdbf3c0",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--go-cache-expanded.png": "45a73dcad138f443e0acdce03920caf3a1ecb2d0c6c83d00b4e7c0a514fe70fb",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-docker-draft-collapse.png": "8780771f3e123b5eff043134280fdfb734a84c7893be2eff6b25cb79adf55a82",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png": "44efa31f5054c0e4b9132ccbf329465e2fe51d2df2bc5fbe879597fa66b51860",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png": "3da62effddbcbad7d38d2fba352471d047df5d823c3fcc12ef36104d462cc627",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-switch-off.png": "9c4dbdfb78d543b9fafa3004c9c059e8743fdd925164ca5889ae5be2172d87b2",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-invalid.png": "5e760d4bc997b220855afbd1a9cf9dbef0a77229aed717bfc5976391a3174de0",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-invalid.png": "2a8eb95f8ed42165c21c460c0e616d290f668cc44eb81122bf77178739b930da",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png": "37903621c7a731de0a6b0921c40b197fa6b78be77affb125e07427ce5abd1f88",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png": "27143ce60938871b0c84f30bc8e181676abf0bd7109469cb989db7ef6c79d89a",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-dependency-folders.png": "cbf5e18c47195be1ca609a6c81f8738a8530d2a1e7be4062a5613e2da40beed5"
    },
    "verdict": "pass",
    "review": {
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Go controls, adoption and review actions stay inside the expanded rule.",
        "visual_verdict": "pass",
        "visual": "The warning and path wrap while values and switches remain legible."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Docker retention draft remains 20 after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The edited value stays grouped with its label in the inset rule."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Go controls and adoption stay within the expanded rule on a phone.",
        "visual_verdict": "pass",
        "visual": "Long copy wraps; controls remain reachable above the fixed save bar."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Docker draft remains available after reopening the rule.",
        "visual_verdict": "pass",
        "visual": "Phone fields stack inside the inset disclosure with no overlap."
      },
      "desktop/switch-off": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-switch-off.png",
        "simplicity_verdict": "pass",
        "simplicity": "The off state is clear while unsaved settings keep review disabled.",
        "visual_verdict": "pass",
        "visual": "The one-line status and switch remain contained in the rule row."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An invalid zero threshold shows an error without a misleading target.",
        "visual_verdict": "pass",
        "visual": "The error sits directly below its field and the row remains aligned."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone shows the invalid value and keeps Save reachable.",
        "visual_verdict": "pass",
        "visual": "Number fields stack and the error stays under its field."
      },
      "phone/long-path": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "A long managed path wraps at 320px while the controls remain usable.",
        "visual_verdict": "pass",
        "visual": "Text wraps within the rule border without horizontal clipping."
      },
      "tablet/touch": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png",
        "simplicity_verdict": "pass",
        "simplicity": "Coarse-touch switches remain usable and short status text stays together.",
        "visual_verdict": "pass",
        "visual": "At 820px the dependency label wraps while Off stays on one line."
      },
      "phone/folders": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-dependency-folders.png",
        "simplicity_verdict": "pass",
        "simplicity": "The allowed-folder list is revealed without enabling cleanup consent.",
        "visual_verdict": "pass",
        "visual": "The count control and directory list stay inside the inset rule."
      }
    }
  },
  {
    "id": "review",
    "attempt": 1,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. Below-trigger and equality Go rows were disabled and excluded after refresh; Unknown stayed selectable, unowned Go showed its ownership reason, and above-trigger Go was selectable with its estimate. Intercepted submissions contained only the requested scopes.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json": "50fd93fd466a14b4abb01d857667f764c838dc451d9d55cddbb4865124a021ff",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop-e2e.log": "111e105651e76bf5a3b83a8ea0d4a7dc3ad5e1e04519a01fa8d4a82034f61a28",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile-e2e.log": "b375cf9199cf93534912c92730a091b7ab5ed422eb09a070ebab58a3585be463",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/storage-vitest.log": "afcb540b0060bb65094e118adffd5a0a5f2998dcac53c51048a827f3ecdbf3c0",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-within-limit.png": "f86a885ff638d5d2c7c612567e552a7d5e653c145c3af4e8def7b430c07f9cf2",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-unknown.png": "ea9ee2bb8a6b33b41af4cc2724c21ab79a4a88ebdd33f37575e05e613055a1d6",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-unowned.png": "4d8166d82a466185f28a3def15564765ee6d0a932f5f49162dabc89ff98410fc",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-eligible.png": "993abf11301ef8901d9d4dea11bf79a0c371bfc35b7779994721612c76a80349",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-within-limit.png": "2f946f8bf6b0964ecfb55f477187229687ac070d20193e5ac90d24468e998a1c",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-unknown.png": "6ed47ba1b70c03d7b33f04cd1a04c5c925eb6c84b79c9d48923b4db39773b9d5",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-unowned.png": "ada6546c655b1a959d227cbc2d7ed70ce647a7f5dfb777702a40d2fffa4b1c69",
      "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-eligible.png": "8bb35416209af809fa176d4d0eff6d82c96de2e760b01c3ad6f025fccbdc8715"
    },
    "verdict": "pass",
    "review": {
      "desktop/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Go is disabled at the saved trigger while another cleanup scope remains available.",
        "visual_verdict": "pass",
        "visual": "Eligible size and trigger align within the Go row."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unknown Go remains selectable when an estimate is unavailable.",
        "visual_verdict": "pass",
        "visual": "The Go checkbox, status and permanent-deletion warning remain legible."
      },
      "desktop/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unowned Go is blocked with an ownership explanation.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps beneath the row without obscuring other scopes."
      },
      "desktop/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/desktop/storage-maintenance--storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Above-trigger Go and task workspaces remain explicit selections.",
        "visual_verdict": "pass",
        "visual": "Estimates align at the trailing edge above the fixed actions."
      },
      "phone/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The within-limit Go row is disabled while other scopes remain available.",
        "visual_verdict": "pass",
        "visual": "The bottom drawer keeps its header and actions fixed around the scroll body."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unknown Go remains selectable on a phone.",
        "visual_verdict": "pass",
        "visual": "The selected row and warning stay readable above the fixed actions."
      },
      "phone/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "The ownership block explains why Go cannot be selected.",
        "visual_verdict": "pass",
        "visual": "The reason wraps below the row label inside the drawer."
      },
      "phone/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/mobile/mobile-storage-maintenance--mobile-storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Above-trigger Go is selected alongside the separately selectable workspace scope.",
        "visual_verdict": "pass",
        "visual": "Estimates and warning fit above the sticky drawer actions."
      }
    }
  },
  {
    "id": "zero",
    "attempt": 3,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "Desktop and phone browser suites passed 13 tests each. The persisted Go zero amount, original trigger, mixed positive Go amount, History and overview remained distinct after refresh; focused storage Vitest passed 171 tests.",
    "resolution": "Kept the work-order highlight and affected files declared as inputs, then reran both browser projects on the corrected 1390px desktop review tests and refreshed all capture hashes.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--partial-history-desktop.png": "f22d9851f4823221281923922add6784c79c1a0ce2d34ee5e58ae46c2f0fae2a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-mixed-positive-outcome.png": "819dbd2d04d51557f1b3e6f1b06861ce3effda0416d8f7245050c35819511ff0",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-history-desktop.png": "6176d96eb3474293aa14d19ef69cacd29f484b2b11c58ccd1adbec3f31f03cfc",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-outcome-desktop.png": "35b98135fd3cfb19ea6a77d3c31f2f0ecdc0393ac33d8f490f8be24f1f757a3f",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-overview-desktop.png": "4ba0bb1462c8f5239e5b4d93875aab34c58f1c55553ca32a25c6b830ed51c7a8",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log": "6915656306a006e4f5d2407b3788e0b02aa75630b926456c69106c498a7a047e",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log": "8367f6cc4d6895b762f451d01c2ce2b6fa50a57c4406e8d6f6b07e60e6efdee3",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log": "12843504cee34698c712ede439e1232055c85c2707126292418b272b73338710",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log": "a9b935fdb78e74258b5a6aeacf1753746265e223a560505eeb6349bf90422e1d",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log": "771cf2b286457b280a6386b73ec3dfa7f6501a87ea98bef6e043ab6e8ed07960",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-partial-history.png": "653a89c64001735a6168d2a88cb6925f9f7d7e43cda0cdc0936411216af1a01d",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png": "8312740151722d90710508625b7a4cf54f6df22adba3d180fcc7727e9fc09474",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-history.png": "b9d94d0be90f8e9957999426b64e1992fecb754d29599031ba2c557a0418efba",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-outcome.png": "17d5beeadfa7e4618b313d3fbfba83d5622a7749b49fd03fe901d4a37eed20d6",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-overview.png": "034a77ed7f6664d93e4451cfc1eefa9cdce8fd3d5edfeb5051cc7f5ffc6649be",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log": "22a4c98f65ce5e623bc03387383c1515131beb1cb51af6f3bc253a6d9cb1de78",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log": "9666e3c70cec410a0696ce946c69603ea57edfcd222051405d878c82e258cf9a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json": "195571b581d41215fb90e22b8629dd603c7b0f8369f248565bfd3928aa599a34",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json": "cafb494618d38cc6ec398bed7efe335fca308497094042118354ccaccd5e43c2",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328"
    },
    "verdict": "pass",
    "review": {
      "desktop/zero": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-outcome-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the saved Go measurement and reclaimed amount across result views.",
        "visual_verdict": "pass",
        "visual": "Zero reclaimed is legible beside the historical measurement and trigger."
      },
      "desktop/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Labels Go cache reclamation separately from the mixed total.",
        "visual_verdict": "pass",
        "visual": "The Go amount and mixed total remain distinct and readable."
      },
      "desktop/history": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps the saved run measurements and trigger in History.",
        "visual_verdict": "pass",
        "visual": "Run details and status remain aligned."
      },
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--partial-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps partial failure status with removed and remaining amounts.",
        "visual_verdict": "pass",
        "visual": "The warning wraps below amounts without overlap."
      },
      "phone/zero": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the saved Go measurement and reclaimed amount across result views.",
        "visual_verdict": "pass",
        "visual": "Zero reclaimed is legible beside the historical measurement and trigger."
      },
      "phone/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Labels Go cache reclamation separately from the mixed total.",
        "visual_verdict": "pass",
        "visual": "The Go amount and mixed total remain distinct and readable."
      },
      "phone/history": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps the saved run measurements and trigger in History.",
        "visual_verdict": "pass",
        "visual": "Run details and status remain aligned."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-partial-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps partial failure status with removed and remaining amounts.",
        "visual_verdict": "pass",
        "visual": "The warning wraps below amounts without overlap."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--zero-overview-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repeats saved Go facts in All disk usage.",
        "visual_verdict": "pass",
        "visual": "Go measurement details fit below the resource row."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-zero-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repeats saved Go facts in All disk usage.",
        "visual_verdict": "pass",
        "visual": "Go measurement details fit below the resource row."
      }
    }
  },
  {
    "id": "rules",
    "attempt": 2,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "Desktop and phone browser suites passed 13 tests each. Review action alignment passed at 1390x900; the 820px coarse-touch test hit-tested all three help targets at 44px and verified the threshold full row; the 320px Portuguese summary wrapped without clipping.",
    "resolution": "Added the long localized summary surface and refreshed the full desktop and phone evidence after matching the desktop review regressions to 1390x900.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--go-cache-expanded.png": "8fcf8380bee20aba92184bee30c7d77af7a40860969d1a6626ca1fe2db2fa85c",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-docker-draft-collapse.png": "c5af9fe9fd67543bd3ffbb2eccec2366f32a1103f3dc18a1cb5f5ac21353ae4a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-invalid.png": "1202d707056a802b0a60fbf3a1dd5c8eec4af4205edca8c013df92c4b50ae2e4",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-switch-off.png": "3323a13297dbfa59276718af20fcb9b1b79ed9aa58978b7810f23e03f5f78339",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log": "6915656306a006e4f5d2407b3788e0b02aa75630b926456c69106c498a7a047e",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log": "8367f6cc4d6895b762f451d01c2ce2b6fa50a57c4406e8d6f6b07e60e6efdee3",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log": "12843504cee34698c712ede439e1232055c85c2707126292418b272b73338710",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log": "a9b935fdb78e74258b5a6aeacf1753746265e223a560505eeb6349bf90422e1d",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log": "771cf2b286457b280a6386b73ec3dfa7f6501a87ea98bef6e043ab6e8ed07960",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-go-cache-expanded.png": "9aabdecf26247347516b659c516a528b52ce57bd45e97d25101ebdf2199c6c70",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-dependency-folders.png": "1434cf908469fac761147e0e86978b930187fbc8c875001b7d1af26ddb6dbcfa",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png": "34935315bc1f77e343e9d5c8c1666cfcc434e2d653dd23eeebcaf3ffdee32ba8",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-invalid.png": "2a8eb95f8ed42165c21c460c0e616d290f668cc44eb81122bf77178739b930da",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png": "bbbbc2cd3707997dbad1fbcc78afd7b6ca0a83767d9c925a2f71cc2be79678e9",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png": "02c66277a1a07a14081b17b11f765a29eeaa2122b87aa63753a47d99d5956a52",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png": "c59b64ba58c35ecee957e2ad83d1be9d8531d59a8371de58659a9438f6713215",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log": "22a4c98f65ce5e623bc03387383c1515131beb1cb51af6f3bc253a6d9cb1de78",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log": "9666e3c70cec410a0696ce946c69603ea57edfcd222051405d878c82e258cf9a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json": "195571b581d41215fb90e22b8629dd603c7b0f8369f248565bfd3928aa599a34",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json": "cafb494618d38cc6ec398bed7efe335fca308497094042118354ccaccd5e43c2",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328"
    },
    "verdict": "pass",
    "review": {
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go settings, adoption and review actions within the expanded rule.",
        "visual_verdict": "pass",
        "visual": "Warnings, paths, values and switches remain legible inside the rule."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retains the Docker draft after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The retained draft stays grouped with its rule."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go settings, adoption and review actions within the expanded rule.",
        "visual_verdict": "pass",
        "visual": "Warnings, paths, values and switches remain legible inside the rule."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retains the Docker draft after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The retained draft stays grouped with its rule."
      },
      "desktop/switch-off": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-switch-off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Makes the disabled state clear and keeps the switch contained.",
        "visual_verdict": "pass",
        "visual": "The status and switch remain contained in one row."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the zero-threshold error and restores the valid goal after correction.",
        "visual_verdict": "pass",
        "visual": "The validation message sits directly below its field."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the zero-threshold error and restores the valid goal after correction.",
        "visual_verdict": "pass",
        "visual": "The validation message sits directly below its field."
      },
      "phone/long-path": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wraps the managed Go path at 320px without clipping.",
        "visual_verdict": "pass",
        "visual": "The long path wraps with no horizontal overflow."
      },
      "phone/long-translated-summary": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wraps the long Portuguese Docker summary at 320px.",
        "visual_verdict": "pass",
        "visual": "The translated summary wraps cleanly with its disclosure arrow visible."
      },
      "tablet/touch": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps all three Go help buttons reachable at coarse touch and gives the threshold field a full row.",
        "visual_verdict": "pass",
        "visual": "The help controls and fields remain reachable in the tablet layout."
      },
      "phone/folders": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-dependency-folders.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reveals allowed dependency folders without changing consent.",
        "visual_verdict": "pass",
        "visual": "The disclosure stays readable inside the rule card."
      }
    }
  },
  {
    "id": "review",
    "attempt": 2,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "At 1390x900 and 390x844, scheduled overview refreshes cleared newly ineligible Go selections, preserved the still-selectable workspace, disabled empty confirmation, suppressed stale force after fresh ownership denial, and restored focus after repeated 409 busy responses. Accepted cleanup requests stayed tracked.",
    "resolution": "Added sole and mixed live-refresh regressions plus fresh ownership, force-denial, recovery and repeated-busy focus checks; reran both complete browser projects and refreshed evidence.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-busy-denied.png": "b4c02ac6356ca22a9435c8620ee0e527b4a3522232d5360adce47fb25adec19e",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-busy-recovered.png": "3418856935061504be5b35cf831377a0a438bad1816f53503be523540ec75a8a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-eligible.png": "13ae430c296fd66139f6e593657a469df3b5da08ec753f72ffcdd8637d241b62",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-live-mixed-selection.png": "0cd316762a3560137a5345c4aecfaeac1a08107915b3ad94b6645a22f01c7540",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-live-sole-selection.png": "778aa569e68dc6c7234cf8b0869822e3dac7520399889044c18121091a83419b",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-unknown.png": "7b5b7408d27a61cce279b599abc9cc3f97c38100895060df8f02e646d945f731",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-unowned.png": "b8c3d2cf5c5e98a166358061cebdfdb68b6f0a7d0d7102dc07aa6c0d29f6406c",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-within-limit.png": "03ff8fd74f4a6b195f442020e290e6bce848b284936820b411cb561f186fda86",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-e2e.log": "6915656306a006e4f5d2407b3788e0b02aa75630b926456c69106c498a7a047e",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/diff-check.log": "8367f6cc4d6895b762f451d01c2ce2b6fa50a57c4406e8d6f6b07e60e6efdee3",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/docs-validate.log": "12843504cee34698c712ede439e1232055c85c2707126292418b272b73338710",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/format-check.log": "a9b935fdb78e74258b5a6aeacf1753746265e223a560505eeb6349bf90422e1d",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/i18n-check.log": "771cf2b286457b280a6386b73ec3dfa7f6501a87ea98bef6e043ab6e8ed07960",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-busy-denied.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png": "846250c09884d201bab7d60816922beac1cd169c5e94533795f8b33b6c850cdc",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-eligible.png": "70450d4c9f2f36e59855ff81adb6ec332563e9647ccb41fb61f1152c87bdd3f9",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png": "70a1d130a0875378c2f4f0bbff4778ccb5d624212e4e8fa7e21bb8e88223dd8b",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png": "ceff4abd7801b412c9e515aa3a4a1c46396d4f2a77dafbfcd14f195fec1d2416",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-unknown.png": "6024b9bc118e156785fcd6b2ae58d3fb870a106299bab474ba98085aa19350b6",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-unowned.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-within-limit.png": "98e42ceab8b13d11ff9f32e863b2be1223a82fbf6150dda60a1d360c458a67a2",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-e2e.log": "22a4c98f65ce5e623bc03387383c1515131beb1cb51af6f3bc253a6d9cb1de78",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/storage-vitest.log": "9666e3c70cec410a0696ce946c69603ea57edfcd222051405d878c82e258cf9a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verification.json": "195571b581d41215fb90e22b8629dd603c7b0f8369f248565bfd3928aa599a34",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/verified-captures.json": "cafb494618d38cc6ec398bed7efe335fca308497094042118354ccaccd5e43c2",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328"
    },
    "verdict": "pass",
    "review": {
      "desktop/within-limit": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows Go disabled at the saved trigger while other scopes remain available.",
        "visual_verdict": "pass",
        "visual": "The estimate and trigger remain aligned in the review row."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go selectable when its estimate is unavailable.",
        "visual_verdict": "pass",
        "visual": "The warning and selectable row remain legible."
      },
      "desktop/unowned": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explains the ownership denial and prevents Go selection.",
        "visual_verdict": "pass",
        "visual": "The ownership explanation wraps beneath the Go row."
      },
      "desktop/eligible": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows Go selection above its saved trigger.",
        "visual_verdict": "pass",
        "visual": "Estimates remain aligned above the fixed actions."
      },
      "phone/within-limit": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows Go disabled at the saved trigger while other scopes remain available.",
        "visual_verdict": "pass",
        "visual": "The estimate and trigger remain aligned in the review row."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go selectable when its estimate is unavailable.",
        "visual_verdict": "pass",
        "visual": "The warning and selectable row remain legible."
      },
      "phone/unowned": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explains the ownership denial and prevents Go selection.",
        "visual_verdict": "pass",
        "visual": "The ownership explanation wraps beneath the Go row."
      },
      "phone/eligible": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows Go selection above its saved trigger.",
        "visual_verdict": "pass",
        "visual": "Estimates remain aligned above the fixed actions."
      },
      "desktop/live-sole": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clears the newly ineligible Go selection and disables an empty submit.",
        "visual_verdict": "pass",
        "visual": "The unchecked disabled Go row and disabled action agree."
      },
      "desktop/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes only Go from the checked scopes and submits the still-valid workspace selection.",
        "visual_verdict": "pass",
        "visual": "The remaining checked workspace scope and enabled action are clear."
      },
      "desktop/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes stale busy approval and prevents force after fresh ownership denial.",
        "visual_verdict": "pass",
        "visual": "The stale force action disappears and the empty action remains disabled."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/desktop-capture/storage-maintenance--storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows a new busy confirmation after fresh eligibility returns.",
        "visual_verdict": "pass",
        "visual": "The explicit retry action remains visible after eligibility recovers."
      },
      "phone/live-sole": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clears the newly ineligible Go selection and disables an empty submit.",
        "visual_verdict": "pass",
        "visual": "The unchecked disabled Go row and disabled action agree."
      },
      "phone/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes only Go from the checked scopes and submits the still-valid workspace selection.",
        "visual_verdict": "pass",
        "visual": "The remaining checked workspace scope and enabled action are clear."
      },
      "phone/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes stale busy approval and prevents force after fresh ownership denial.",
        "visual_verdict": "pass",
        "visual": "The stale force action disappears and the empty action remains disabled."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/review-storage.KTcZTNbb/attempt-20261221T0051/mobile-capture/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows a new busy confirmation after fresh eligibility returns.",
        "visual_verdict": "pass",
        "visual": "The explicit retry action remains visible after eligibility recovers."
      }
    }
  }
]
```
