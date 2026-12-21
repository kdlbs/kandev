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
    "apps/web/components/settings/system/storage/storage-policy-card.tsx",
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
    "apps/web/e2e/tests/system/mobile-storage-actions-layout.spec.ts",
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
      "expected": "Inset child controls only, preserve value and focus, aligned siblings, no overflow and 44px phone targets. The phone schedule summary and presets stay within the initial viewport, and tablet header controls do not overlap. One aligned 28px track per switch in either state. Wrap long paths and keep localized rule summaries within their available width without clipping; a summary that fits may stay on one line. Show error without target at zero, restore 15 GB goal at 20 GB. Reveal all allowed folders without changing consent. Keep Advanced and Review aligned in one row when desktop space permits. At 820px coarse touch, each Go help control has a 44px target and opens its explanation; the threshold field uses the full row.",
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
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "zero",
    "attempt": 2,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. A successful Go-only zero remains visible with the saved measured size and trigger in outcome, History and All disk usage after refresh. Mixed and partial results keep their distinct totals and warnings. Focused Vitest passed 19 files and 171 tests.",
    "verdict": "pass",
    "resolution": "The first phone run used a Sonner selector for the app toast and timed out. Updated it to use the ToastProvider test id, closed the start toast before capture, then reran the phone suite successfully.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "rules",
    "attempt": 1,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. Draft values survived collapse and reopen. The 320px long path and 820px coarse-touch layout had no horizontal overflow; phone switches were at least 44px and both Go tracks remained 28px. The allowed-folder disclosure left consent unchanged.",
    "verdict": "pass",
    "resolution": "Bound the shared switch pseudo-element hit area after the overflow check. The 820px capture then exposed a vertically wrapped Off status; kept short summaries on one line and reran both browser projects.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "review",
    "attempt": 1,
    "revision": "094fe7eb06 + working tree",
    "digest": "3bc0e56a59012d087ed237e85374ad3bae90ea90e93df643377313b338099962",
    "observed": "Both managed browser projects passed 10 tests. Below-trigger and equality Go rows were disabled and excluded after refresh; Unknown stayed selectable, unowned Go showed its ownership reason, and above-trigger Go was selectable with its estimate. Intercepted submissions contained only the requested scopes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "zero",
    "attempt": 3,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "Desktop and phone browser suites passed 13 tests each. The persisted Go zero amount, original trigger, mixed positive Go amount, History and overview remained distinct after refresh; focused storage Vitest passed 171 tests.",
    "verdict": "pass",
    "resolution": "Kept the work-order highlight and affected files declared as inputs, then reran both browser projects on the corrected 1390px desktop review tests and refreshed all capture hashes.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "rules",
    "attempt": 2,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "Desktop and phone browser suites passed 13 tests each. Review action alignment passed at 1390x900; the 820px coarse-touch test hit-tested all three help targets at 44px and verified the threshold full row; the 320px Portuguese summary wrapped without clipping.",
    "verdict": "pass",
    "resolution": "Added the long localized summary surface and refreshed the full desktop and phone evidence after matching the desktop review regressions to 1390x900.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "review",
    "attempt": 2,
    "revision": "9ea07dbf0c + working tree",
    "digest": "13ecb671081e372fc551d46ab1af001a440ca6cf4e63565e90842cfc2aa1306f",
    "observed": "At 1390x900 and 390x844, scheduled overview refreshes cleared newly ineligible Go selections, preserved the still-selectable workspace, disabled empty confirmation, suppressed stale force after fresh ownership denial, and restored focus after repeated 409 busy responses. Accepted cleanup requests stayed tracked.",
    "verdict": "pass",
    "resolution": "Added sole and mixed live-refresh regressions plus fresh ownership, force-denial, recovery and repeated-busy focus checks; reran both complete browser projects and refreshed evidence.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/prior-work-order-attempts-before-renewal.json": "a7c196dc910c1482b5f23c442aad54a956ffaf7337829a17c99ccac960a1fdec"
    },
    "archived_details": "Full attempt record, per-surface reviews, proof paths and hashes retained in the referenced JSON archive."
  },
  {
    "id": "zero",
    "attempt": 4,
    "revision": "13e8bd9d48eadabd30e10ddc58d63123f0db5014",
    "digest": "578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572",
    "observed": "Fresh Chromium desktop and phone E2E each passed 13 tests; focused storage Vitest passed 20 files and 179 tests. Persisted Go zero, original trigger, mixed positive Go amount, History and overview stayed distinct; partial failure remained visible after refresh.",
    "resolution": "Replaced stale proof with fresh results bound to the current input digest after rebasing the unchanged storage candidate onto origin/main. The managed runner rebuilt Vite artifacts before these browser runs.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-outcome-desktop.png": "d8704023bc1844eb917149fcfb2af2121139ec621276879cfb189fe3b0175f16",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-mixed-positive-outcome.png": "34842999370a67bf0a746afa82a925a67847907dceb0f57a592febe1b01b1a27",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-history-desktop.png": "6176d96eb3474293aa14d19ef69cacd29f484b2b11c58ccd1adbec3f31f03cfc",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--partial-history-desktop.png": "f22d9851f4823221281923922add6784c79c1a0ce2d34ee5e58ae46c2f0fae2a",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-outcome.png": "7897f71fa546c3847d4e39fad95dc59fb3ef00b242844648daba7ff935f5a08e",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png": "af8a95e61f72dda0bbe7f1dcf5d6fd4497663d1de543ff670281350edbe98e26",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-history.png": "b9d94d0be90f8e9957999426b64e1992fecb754d29599031ba2c557a0418efba",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-partial-history.png": "653a89c64001735a6168d2a88cb6925f9f7d7e43cda0cdc0936411216af1a01d",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-overview-desktop.png": "4ba0bb1462c8f5239e5b4d93875aab34c58f1c55553ca32a25c6b830ed51c7a8",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-overview.png": "034a77ed7f6664d93e4451cfc1eefa9cdce8fd3d5edfeb5051cc7f5ffc6649be"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
    "review": {
      "desktop/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-outcome-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the saved Go measurement and reclaimed amount across result views.",
        "visual_verdict": "pass",
        "visual": "Zero reclaimed is legible beside the historical measurement and trigger."
      },
      "desktop/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Labels Go cache reclamation separately from the mixed total.",
        "visual_verdict": "pass",
        "visual": "The Go amount and mixed total remain distinct and readable."
      },
      "desktop/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps the saved run measurements and trigger in History.",
        "visual_verdict": "pass",
        "visual": "Run details and status remain aligned."
      },
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--partial-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps partial failure status with removed and remaining amounts.",
        "visual_verdict": "pass",
        "visual": "The warning wraps below amounts without overlap."
      },
      "phone/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the saved Go measurement and reclaimed amount across result views.",
        "visual_verdict": "pass",
        "visual": "Zero reclaimed is legible beside the historical measurement and trigger."
      },
      "phone/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Labels Go cache reclamation separately from the mixed total.",
        "visual_verdict": "pass",
        "visual": "The Go amount and mixed total remain distinct and readable."
      },
      "phone/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps the saved run measurements and trigger in History.",
        "visual_verdict": "pass",
        "visual": "Run details and status remain aligned."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-partial-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps partial failure status with removed and remaining amounts.",
        "visual_verdict": "pass",
        "visual": "The warning wraps below amounts without overlap."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-overview-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repeats saved Go facts in All disk usage.",
        "visual_verdict": "pass",
        "visual": "Go measurement details fit below the resource row."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repeats saved Go facts in All disk usage.",
        "visual_verdict": "pass",
        "visual": "Go measurement details fit below the resource row."
      }
    }
  },
  {
    "id": "rules",
    "attempt": 3,
    "revision": "13e8bd9d48eadabd30e10ddc58d63123f0db5014",
    "digest": "578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572",
    "observed": "Fresh Chromium desktop and phone E2E each passed 13 tests. Rule behavior retained values through collapse, rejected zero and recovered at 20 GB; 320px wrapping, 820px coarse-touch 44px help target and full-row threshold, and the 1390px aligned Advanced and Review row passed.",
    "resolution": "Replaced stale proof with fresh results bound to the current input digest after rebasing the unchanged storage candidate onto origin/main. The managed runner rebuilt Vite artifacts before these browser runs.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--go-cache-expanded.png": "8fcf8380bee20aba92184bee30c7d77af7a40860969d1a6626ca1fe2db2fa85c",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-docker-draft-collapse.png": "3f6da415c9f3eb3e83bdc7e4852f1c02292290059b2a8865626fa882633fc42c",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-go-cache-expanded.png": "9aabdecf26247347516b659c516a528b52ce57bd45e97d25101ebdf2199c6c70",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png": "34935315bc1f77e343e9d5c8c1666cfcc434e2d653dd23eeebcaf3ffdee32ba8",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-switch-off.png": "a472f65c70852d546d892000d785b690e7de75d9170da7e1f1ecea07fd00e75b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-invalid.png": "e217c3ae9956ec02da820f97e0c0d941c726aa2ab2b6e017a168987bc50e078e",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-invalid.png": "2a8eb95f8ed42165c21c460c0e616d290f668cc44eb81122bf77178739b930da",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png": "bbbbc2cd3707997dbad1fbcc78afd7b6ca0a83767d9c925a2f71cc2be79678e9",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png": "02c66277a1a07a14081b17b11f765a29eeaa2122b87aa63753a47d99d5956a52",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png": "c59b64ba58c35ecee957e2ad83d1be9d8531d59a8371de58659a9438f6713215",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-dependency-folders.png": "1434cf908469fac761147e0e86978b930187fbc8c875001b7d1af26ddb6dbcfa"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
    "review": {
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go settings, adoption and review actions within the expanded rule.",
        "visual_verdict": "pass",
        "visual": "Warnings, paths, values and switches remain legible inside the rule."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retains the Docker draft after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The retained draft stays grouped with its rule."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go settings, adoption and review actions within the expanded rule.",
        "visual_verdict": "pass",
        "visual": "Warnings, paths, values and switches remain legible inside the rule."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retains the Docker draft after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The retained draft stays grouped with its rule."
      },
      "desktop/switch-off": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-switch-off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Makes the disabled state clear and keeps the switch contained.",
        "visual_verdict": "pass",
        "visual": "The status and switch remain contained in one row."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the zero-threshold error and restores the valid goal after correction.",
        "visual_verdict": "pass",
        "visual": "The validation message sits directly below its field."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows the zero-threshold error and restores the valid goal after correction.",
        "visual_verdict": "pass",
        "visual": "The validation message sits directly below its field."
      },
      "phone/long-path": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wraps the managed Go path at 320px without clipping.",
        "visual_verdict": "pass",
        "visual": "The long path wraps with no horizontal overflow."
      },
      "phone/long-translated-summary": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wraps the long Portuguese Docker summary at 320px.",
        "visual_verdict": "pass",
        "visual": "The translated summary wraps cleanly with its disclosure arrow visible."
      },
      "tablet/touch": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps all three Go help buttons reachable at coarse touch and gives the threshold field a full row.",
        "visual_verdict": "pass",
        "visual": "The help controls and fields remain reachable in the tablet layout."
      },
      "phone/folders": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-dependency-folders.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reveals allowed dependency folders without changing consent.",
        "visual_verdict": "pass",
        "visual": "The disclosure stays readable inside the rule card."
      }
    }
  },
  {
    "id": "review",
    "attempt": 3,
    "revision": "13e8bd9d48eadabd30e10ddc58d63123f0db5014",
    "digest": "578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572",
    "observed": "Fresh Chromium desktop and phone E2E each passed 13 tests. Scheduled refresh cleared a newly ineligible Go selection, retained a selected workspace, disabled empty confirmation and revoked stale force after ownership denial. Recovery, repeated-busy Cancel focus, opener focus on success, and accepted-job tracking passed.",
    "resolution": "Replaced stale proof with fresh results bound to the current input digest after rebasing the unchanged storage candidate onto origin/main. The managed runner rebuilt Vite artifacts before these browser runs.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-within-limit.png": "0d0c9daba196b41f5ce5379649bb1532fa6f08111dad0e14e9d36f181fe6b075",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unknown.png": "35e0e6163cb26d16e296e13c044750ae9cb0d5ca4bd1a1ef4d42ef7e733f189b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unowned.png": "d70440660090a535e631d8c4e5511ece8817207387dc3119ec4a3b119ab480c8",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-eligible.png": "4e93c4dcbe0a26f83a9e16ef805afbf1bbc95fe3f3de0782ce86fe11a161fc4f",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png": "98e42ceab8b13d11ff9f32e863b2be1223a82fbf6150dda60a1d360c458a67a2",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unknown.png": "6024b9bc118e156785fcd6b2ae58d3fb870a106299bab474ba98085aa19350b6",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unowned.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-eligible.png": "70450d4c9f2f36e59855ff81adb6ec332563e9647ccb41fb61f1152c87bdd3f9",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-sole-selection.png": "8fe8a6ff22422d88b6017d0b036a5e5c0b197150069ee3dd07fd699d0d2ab583",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-mixed-selection.png": "fc4e52e50734f5ebb1b748974f04ed696a54e98589d0fbcd902feea914e57573",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-denied.png": "a57cf3bb05be3f1e0d5d81e0a84dcf5d1a0e79e1004bff8a18b2836492ed0177",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-recovered.png": "1108829be3e75eb6ea4fbcdd69ab9ab1cb9a7e9465a6923a60fa081394b9fdc3",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png": "ceff4abd7801b412c9e515aa3a4a1c46396d4f2a77dafbfcd14f195fec1d2416",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png": "70a1d130a0875378c2f4f0bbff4778ccb5d624212e4e8fa7e21bb8e88223dd8b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png": "846250c09884d201bab7d60816922beac1cd169c5e94533795f8b33b6c850cdc"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
    "review": {
      "desktop/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows Go disabled at the saved trigger while other scopes remain available.",
        "visual_verdict": "pass",
        "visual": "The estimate and trigger remain aligned in the review row."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go selectable when its estimate is unavailable.",
        "visual_verdict": "pass",
        "visual": "The warning and selectable row remain legible."
      },
      "desktop/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explains the ownership denial and prevents Go selection.",
        "visual_verdict": "pass",
        "visual": "The ownership explanation wraps beneath the Go row."
      },
      "desktop/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows Go selection above its saved trigger.",
        "visual_verdict": "pass",
        "visual": "Estimates remain aligned above the fixed actions."
      },
      "phone/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Shows Go disabled at the saved trigger while other scopes remain available.",
        "visual_verdict": "pass",
        "visual": "The estimate and trigger remain aligned in the review row."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keeps Go selectable when its estimate is unavailable.",
        "visual_verdict": "pass",
        "visual": "The warning and selectable row remain legible."
      },
      "phone/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explains the ownership denial and prevents Go selection.",
        "visual_verdict": "pass",
        "visual": "The ownership explanation wraps beneath the Go row."
      },
      "phone/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows Go selection above its saved trigger.",
        "visual_verdict": "pass",
        "visual": "Estimates remain aligned above the fixed actions."
      },
      "desktop/live-sole": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clears the newly ineligible Go selection and disables an empty submit.",
        "visual_verdict": "pass",
        "visual": "The unchecked disabled Go row and disabled action agree."
      },
      "desktop/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes only Go from the checked scopes and submits the still-valid workspace selection.",
        "visual_verdict": "pass",
        "visual": "The remaining checked workspace scope and enabled action are clear."
      },
      "desktop/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes stale busy approval and prevents force after fresh ownership denial.",
        "visual_verdict": "pass",
        "visual": "The stale force action disappears and the empty action remains disabled."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows a new busy confirmation after fresh eligibility returns.",
        "visual_verdict": "pass",
        "visual": "The explicit retry action remains visible after eligibility recovers."
      },
      "phone/live-sole": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clears the newly ineligible Go selection and disables an empty submit.",
        "visual_verdict": "pass",
        "visual": "The unchecked disabled Go row and disabled action agree."
      },
      "phone/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes only Go from the checked scopes and submits the still-valid workspace selection.",
        "visual_verdict": "pass",
        "visual": "The remaining checked workspace scope and enabled action are clear."
      },
      "phone/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removes stale busy approval and prevents force after fresh ownership denial.",
        "visual_verdict": "pass",
        "visual": "The stale force action disappears and the empty action remains disabled."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allows a new busy confirmation after fresh eligibility returns.",
        "visual_verdict": "pass",
        "visual": "The explicit retry action remains visible after eligibility recovers."
      }
    }
  },
  {
    "id": "zero",
    "attempt": 5,
    "revision": "d0bd88bd141e76c3d462f289e5d7bc03b9c02ae7 + worktree",
    "digest": "9ed0fa42433e93de78fd2975e277d84c002c355b2022892c858e388b6c7745f3",
    "observed": "Storage Vitest passed 171 tests; desktop and mobile suites passed 13/18. Zero, mixed, partial, History and overview remained distinct after refresh; current-main synthetic merge checks passed.",
    "resolution": "Replaced stale digest 578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572 with current inputs after layout and mobile assertion fixes. Refreshed desktop and phone suites, then checked the same source candidate against origin/main d4b5cbd0dc40d7a0743fee77a269d69a62885b32.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--partial-history-desktop.png": "f22d9851f4823221281923922add6784c79c1a0ce2d34ee5e58ae46c2f0fae2a",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-mixed-positive-outcome.png": "34842999370a67bf0a746afa82a925a67847907dceb0f57a592febe1b01b1a27",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-history-desktop.png": "6176d96eb3474293aa14d19ef69cacd29f484b2b11c58ccd1adbec3f31f03cfc",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-outcome-desktop.png": "d8704023bc1844eb917149fcfb2af2121139ec621276879cfb189fe3b0175f16",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-overview-desktop.png": "4ba0bb1462c8f5239e5b4d93875aab34c58f1c55553ca32a25c6b830ed51c7a8",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-partial-history.png": "653a89c64001735a6168d2a88cb6925f9f7d7e43cda0cdc0936411216af1a01d",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png": "af8a95e61f72dda0bbe7f1dcf5d6fd4497663d1de543ff670281350edbe98e26",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-history.png": "b9d94d0be90f8e9957999426b64e1992fecb754d29599031ba2c557a0418efba",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-outcome.png": "7897f71fa546c3847d4e39fad95dc59fb3ef00b242844648daba7ff935f5a08e",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-overview.png": "034a77ed7f6664d93e4451cfc1eefa9cdce8fd3d5edfeb5051cc7f5ffc6649be"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
    "review": {
      "desktop/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-outcome-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--partial-history-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/zero": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/mixed-positive": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/history": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-partial-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--zero-overview-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-zero-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      }
    }
  },
  {
    "id": "rules",
    "attempt": 4,
    "revision": "d0bd88bd141e76c3d462f289e5d7bc03b9c02ae7 + worktree",
    "digest": "9ed0fa42433e93de78fd2975e277d84c002c355b2022892c858e388b6c7745f3",
    "observed": "At desktop, phone and coarse tablet sizes, summary and presets fit without overlap or clipping; values persist through collapse, zero validation recovers at 20 GB, phone controls meet 44px, and desktop Review actions align.",
    "resolution": "Replaced stale digest 578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572 after fixing phone overflow, allowing a one-line Portuguese summary, and adding a coarse-tablet overlap assertion. Preserved the assertion mutation failure, refreshed full browser checks and captures, and checked a synthetic merge with current main. Localization generators rewrote unrelated catalogs; those changes were restored to pre-check HEAD and the final i18n check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--go-cache-expanded.png": "8fcf8380bee20aba92184bee30c7d77af7a40860969d1a6626ca1fe2db2fa85c",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--storage-docker-draft-collapse.png": "c5af9fe9fd67543bd3ffbb2eccec2366f32a1103f3dc18a1cb5f5ac21353ae4a",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--storage-switch-off.png": "f3ced58bd4725f514f6eed09860f103747ab9fcb6db4c3e8f665fbc1c8c8fa4d",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-go-cache-expanded.png": "e804775cf129d2205bbd159fc037ad053a44934d1603390af16ca22a1bb463f2",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-dependency-folders.png": "0581c5a4e8111c00be32a862138b3f74a91e4bc8ca779e8c75c49a90020cbe77",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png": "dae142a4240da2633a606405ae6a543db5fbf82dcd7853032a7207f63b10eab2",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png": "07ef01288b260b0586d44365a9afad3dedca2e08d603e67cbaa3b09b8894c482",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png": "a41328006b19c3986e13a0b6130a4211b34f4eb76326b0cc518cab21682aabc8",
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png": "8ac7fef2df296a88d151b4a13f452b6760851c685900ce690f999b22f96552a7",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-invalid.png": "e217c3ae9956ec02da820f97e0c0d941c726aa2ab2b6e017a168987bc50e078e",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-invalid.png": "2a8eb95f8ed42165c21c460c0e616d290f668cc44eb81122bf77178739b930da"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
    "review": {
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/switch-off": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/desktop-capture/storage-maintenance--storage-switch-off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/long-path": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/long-translated-summary": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "tablet/touch": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/folders": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/mobile-capture-4tests/mobile-storage-maintenance--mobile-storage-dependency-folders.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      }
    }
  },
  {
    "id": "review",
    "attempt": 4,
    "revision": "d0bd88bd141e76c3d462f289e5d7bc03b9c02ae7 + worktree",
    "digest": "9ed0fa42433e93de78fd2975e277d84c002c355b2022892c858e388b6c7745f3",
    "observed": "Simulated desktop and phone runs passed: scheduled refresh removed ineligible Go scopes, mixed submissions stayed eligible, fresh denial revoked force, recovery and repeated-busy Cancel focus worked, and accepted jobs remained tracked. Synthetic merge checks passed.",
    "resolution": "Replaced stale digest 578b2c420b6c40d7c1b8613410d3ed8e8cf912ff0b761a0be503c78cc330b572 with fresh full-suite and synthetic-merge results. Review-flow visuals are unchanged by this layout correction, so previous per-state captures remain; the current suites re-exercised sole, mixed, denied, recovery and accepted-job paths.",
    "evidence": [
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-denied.png": "a57cf3bb05be3f1e0d5d81e0a84dcf5d1a0e79e1004bff8a18b2836492ed0177",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-recovered.png": "1108829be3e75eb6ea4fbcdd69ab9ab1cb9a7e9465a6923a60fa081394b9fdc3",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-eligible.png": "4e93c4dcbe0a26f83a9e16ef805afbf1bbc95fe3f3de0782ce86fe11a161fc4f",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-mixed-selection.png": "fc4e52e50734f5ebb1b748974f04ed696a54e98589d0fbcd902feea914e57573",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-sole-selection.png": "8fe8a6ff22422d88b6017d0b036a5e5c0b197150069ee3dd07fd699d0d2ab583",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unknown.png": "35e0e6163cb26d16e296e13c044750ae9cb0d5ca4bd1a1ef4d42ef7e733f189b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unowned.png": "d70440660090a535e631d8c4e5511ece8817207387dc3119ec4a3b119ab480c8",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-within-limit.png": "0d0c9daba196b41f5ce5379649bb1532fa6f08111dad0e14e9d36f181fe6b075",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png": "846250c09884d201bab7d60816922beac1cd169c5e94533795f8b33b6c850cdc",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-eligible.png": "70450d4c9f2f36e59855ff81adb6ec332563e9647ccb41fb61f1152c87bdd3f9",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png": "70a1d130a0875378c2f4f0bbff4778ccb5d624212e4e8fa7e21bb8e88223dd8b",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png": "ceff4abd7801b412c9e515aa3a4a1c46396d4f2a77dafbfcd14f195fec1d2416",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unknown.png": "6024b9bc118e156785fcd6b2ae58d3fb870a106299bab474ba98085aa19350b6",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unowned.png": "a5d4fff23dcf9647ce07e05d9760ea36da5108f15312cfd75b9b916ef05a10a4",
      "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png": "98e42ceab8b13d11ff9f32e863b2be1223a82fbf6150dda60a1d360c458a67a2"
    },
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
    "review": {
      "desktop/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/within-limit": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/unowned": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-unowned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/eligible": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/live-sole": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/pr-assets/storage-maintenance--storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/live-sole": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/live-mixed": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/busy-denied": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/pr-assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choices are easy to scan.",
        "visual_verdict": "pass",
        "visual": "Text and actions fit."
      }
    }
  }
]
```
