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
- Review distinguishes within-limit, unknown and blocked rows and preserves selection safety.

## Expanded rules

Use the shared settings switch, wrap long paths, keep the Go warning with
its switch and align numeric values at the trailing edge. Suppress invalid
goals. Let users reveal the dependency directory list on demand.

## ASCII UI preview

UI-02: Settings > Storage, expanded Go rule and dependency list.
AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, rules scenario in both browser projects.
Keep risk visible, paths wrapping, help reachable and values readable.
Stack the actions on phones. Spacing and copy are illustrative.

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
    "apps/web/components/settings/system/storage/storage-policy-disclosure.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-rule-details.test.tsx",
    "apps/web/components/settings/system/storage/storage-review-options.ts",
    "apps/web/components/settings/system/storage/storage-review-options.test.ts",
    "apps/web/components/settings/system/storage/storage-go-cache-result.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card-go-cache-result.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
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
      "expected": "Show Go freed 0 GB and original comparison on all three persisted views after refresh. Never substitute analysis, mislabel mixed totals, guess missing bytes or mask partial failure.",
      "check": "Focused Vitest and both managed Playwright projects below with assertions and screenshots",
      "surfaces": [
        "desktop/zero",
        "desktop/history",
        "desktop/partial",
        "phone/zero",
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
      "setup": "Open Host with six collapsed summaries.",
      "action": "Expand each by keyboard or touch. Edit Docker retention, collapse and reopen. At 390px open Go Advanced adoption with a long path and inspect Docker rows, help, switches and paired inputs for clipping. Toggle both Go switches separately, enter 0 then 20 GB, collapse and reopen. Check a long managed path at 320px, coarse touch at 820px and open and close the dependency list.",
      "expected": "Inset child controls only, preserve value and focus, aligned siblings, no overflow and 44px phone targets. One aligned 28px track per switch in either state. Wrap paths. Show error without target at zero, restore 15 GB goal at 20 GB. Reveal all allowed folders without changing consent.",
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
      "setup": "Seed fresh owned 24.42 GB eligible with 25 GB trigger and larger physical usage.",
      "action": "Open global and Go rule review, attempt Go selection, select only workspaces and inspect intercepted request. Repeat at equality, stale and unowned. Analyze above trigger and reopen from the enabled overview action.",
      "expected": "Within limit with sizes through equality, no Go submitted while blocked, selectable Unknown for stale, ownership explanation on denial, estimate and explicit Go selection after recovery.",
      "check": "Focused Vitest and both managed Playwright projects below with assertions and screenshots",
      "surfaces": [
        "desktop/within-limit",
        "desktop/unknown",
        "desktop/unowned",
        "desktop/eligible",
        "phone/within-limit",
        "phone/unknown",
        "phone/unowned",
        "phone/eligible"
      ]
    }
  ]
}
```

## Verification

Run the three scenarios above at 1440x900 and 390x844. Capture each
named state and inspect focus, wrapping, contrast and reachable controls.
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
  }
]
```
