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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35"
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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35"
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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Local managed host E2E, Chromium desktop and mobile emulation; synthetic/intercepted storage and job responses; no physical device or live cleanup.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/desktop/e2e.log": "29b65ee84039d17f026ec8ac4072d56b7b6baf5ab3511cf73dd70cfe1a210820",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/mobile/e2e.log": "a9dbceedcc02737aa1ef190f033dc37d8a499b4420554f4fb3203cba1d2a8810",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/storage-vitest.log": "05c56578d6551c4a1d984d9c1866e061713b8f21e63d35a29208a7c714903bf1",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-typecheck.log": "4dbbbe7a0b5b349c6daaa5052bbfa73be06b5553f9b3dc0a7ff3fdbb9a7b2328",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/web-lint.log": "9a166d26d00b1e2e59e60d914d787c6f2a529b17e9e03a3fbe025abfd9f2864a",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/i18n-check.log": "1f6a400d8fa0b35d9e9146ea704ef132464c6a4cee3ed86e4bf1c80147308385",
   "~/.cache/kdev-control/runs/storage-cleanup-renew4b-20261221/verified-captures.json": "94d0eaf1f7c618817a217d30fc45b1db0ff0eaca7260649374a954b6dd7d6a35"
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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b"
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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b"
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
  "verdict": "pass",
  "proof_kind": "simulated",
  "proof_environment": "Managed host E2E with intercepted storage/jobs; synthetic current-main merge in a disposable clone; no live cleanup or physical device.",
  "archived_details": "Full original attempt JSON, including prior per-surface reviews and capture digests, is retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/prior-results-before-renewal.json (SHA-256 a5c0eaec316126e92211df4fb612aff246dc4c4edd1bf8fae629854fd38a13b0).",
  "sha256": {
   "~/.cache/kdev-control/runs/storage-cleanup-delivery-20261221/implementation-evidence.json": "f756658eb7b1c91e4f09e01cb1a3177b61cc0ec677c63fe41c5b8d3f96fe411b"
  }
 },
 {
  "id": "zero",
  "attempt": 6,
  "revision": "942780e013fe7543cf3e4499a5b1d38d71917975",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "Focused unit tests passed 35/35; managed desktop and phone storage suites passed 14/14 each, including skipped-provider outcome and History captures.",
  "verdict": "pass",
  "resolution": "Reproduced zero Go reclamation with workspace cleanup skipped. The compact result remains generic while History retains measured bytes and the skipped reason; desktop and phone regressions pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json": "291732654e92eadc90e29e5ef2f2a4891e5dbe3dbec4586390afec6789d41a7f"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed app E2E with simulated storage and cleanup jobs; no physical device or live cleanup.",
  "archived_details": "Full pre-compaction attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-compaction.json (SHA-256 5e5473a3d2800120f15e6b958111ca68ee3023a6896589bf762b69ffdd74124b)."
 },
 {
  "id": "rules",
  "attempt": 5,
  "revision": "942780e013fe7543cf3e4499a5b1d38d71917975",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "Disclosure and switch assertions passed; desktop and phone suites passed 14/14 each. Full web lint and typecheck passed.",
  "verdict": "pass",
  "resolution": "Strengthened disclosure open-state and node_modules visibility checks, preserved dependency consent, and checked transparent switch rendering by alpha. Desktop and phone suites pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json": "291732654e92eadc90e29e5ef2f2a4891e5dbe3dbec4586390afec6789d41a7f"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed app E2E with simulated storage and cleanup jobs; no physical device or live cleanup.",
  "archived_details": "Full pre-compaction attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-compaction.json (SHA-256 5e5473a3d2800120f15e6b958111ca68ee3023a6896589bf762b69ffdd74124b)."
 },
 {
  "id": "review",
  "attempt": 5,
  "revision": "942780e013fe7543cf3e4499a5b1d38d71917975",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "Storage refresh and ownership regressions passed in desktop and phone managed E2E suites. PR review correction was reproduced with simulated jobs; the local candidate is not pushed.",
  "verdict": "pass",
  "resolution": "Revalidated refreshed sole and mixed selections, busy denial and recovery, focus return, and accepted jobs against the merged latest-main base; desktop and phone suites pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-evidence.json": "291732654e92eadc90e29e5ef2f2a4891e5dbe3dbec4586390afec6789d41a7f"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed app E2E with simulated storage and cleanup jobs; no physical device or live cleanup.",
  "archived_details": "Full pre-compaction attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-compaction.json (SHA-256 5e5473a3d2800120f15e6b958111ca68ee3023a6896589bf762b69ffdd74124b)."
 },
 {
  "id": "zero",
  "attempt": 7,
  "revision": "970b20b53df1c51ff1e49244570b997ccf883ad2",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json": "c1d467369bc8a368f32f6d2893e2968d2ec1351bb4e63c8bb120f2541c189a62"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "archived_details": "Full previous attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-capture-helper-refresh.json (SHA-256 06ca719875e02c2b5a87a4627790b108e56e7dbf1b3c7a907dba522232c78968)."
 },
 {
  "id": "rules",
  "attempt": 6,
  "revision": "970b20b53df1c51ff1e49244570b997ccf883ad2",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json": "c1d467369bc8a368f32f6d2893e2968d2ec1351bb4e63c8bb120f2541c189a62"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "archived_details": "Full previous attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-capture-helper-refresh.json (SHA-256 06ca719875e02c2b5a87a4627790b108e56e7dbf1b3c7a907dba522232c78968)."
 },
 {
  "id": "review",
  "attempt": 6,
  "revision": "970b20b53df1c51ff1e49244570b997ccf883ad2",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-after-main-evidence.json": "c1d467369bc8a368f32f6d2893e2968d2ec1351bb4e63c8bb120f2541c189a62"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "archived_details": "Full previous attempt records and per-surface proof maps are retained at ~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/full-results-before-capture-helper-refresh.json (SHA-256 06ca719875e02c2b5a87a4627790b108e56e7dbf1b3c7a907dba522232c78968)."
 },
 {
  "id": "zero",
  "attempt": 8,
  "revision": "eb2a42663c67ba5e77b6706c80c627c45a3f059b",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json": "b9dea68b3298ddd0afad57871500180e16bf8ca30bd919ddfb84e7ee47792698",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-outcome-desktop.png": "2047085d3fca6285d20609e72887ca43110b576e95ca206a76e73957e5b63aaf",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-mixed-positive-outcome.png": "5045b301ea74f0b9e1a86794db597aea8063952b08414e2ebfa857facb4806ce",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-history-desktop.png": "d24926b63884607725001570f7dc69596b1838ce44818af94fd9d15ff425c025",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--partial-history-desktop.png": "58ec7c70966561aad670d54ec1bb231a8d36adf7b0b971f0d75e0efcca6ae8d7",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-outcome.png": "8bd908830a6c5cd035b6a4701af7141d1e0d92b495b452e42ea1183d0a24e06f",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png": "589409579cf78f574c5fc3f21f92817566950929a418425ee5118315bea94fe7",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-history.png": "34403d5c98c19b21a914ede3c098bef303c9a38f8a175865b6c4b28da1dbb9f1",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-partial-history.png": "e21ace046e744d5e435be28c26a23c660fdf945a6a1a7d5d0e01aa8f498f7296",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-overview-desktop.png": "a8aebf68221ca9d2673ee8bd4b218f4a3e48ac8bdbd9d4c28ea85f6a1e2bdb60",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-overview.png": "381cb870618aae9028404bd533bece711c923dd00935870c33039b871417408a"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "review": {
   "desktop/zero": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-outcome-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/mixed-positive": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-mixed-positive-outcome.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/history": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-history-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/partial": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--partial-history-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/zero": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-outcome.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/mixed-positive": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-mixed-positive-outcome.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/history": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-history.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/partial": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-partial-history.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/overview": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--zero-overview-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/overview": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-zero-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   }
  }
 },
 {
  "id": "rules",
  "attempt": 7,
  "revision": "eb2a42663c67ba5e77b6706c80c627c45a3f059b",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json": "b9dea68b3298ddd0afad57871500180e16bf8ca30bd919ddfb84e7ee47792698",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--go-cache-expanded.png": "8fcf8380bee20aba92184bee30c7d77af7a40860969d1a6626ca1fe2db2fa85c",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-docker-draft-collapse.png": "c5af9fe9fd67543bd3ffbb2eccec2366f32a1103f3dc18a1cb5f5ac21353ae4a",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-go-cache-expanded.png": "e804775cf129d2205bbd159fc037ad053a44934d1603390af16ca22a1bb463f2",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png": "dae142a4240da2633a606405ae6a543db5fbf82dcd7853032a7207f63b10eab2",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-switch-off.png": "82a1cd9085eee9945844daf298b12f62cc1c169a202c932c81b066ff4b15a8cc",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-invalid.png": "d624640a438b1ecc7ca4a90bdb94c95a339b6e4b66ac384c0811766cedd816f7",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-invalid.png": "0950d53e169d861dba85c780d229bbe856c7f5448ca2707b68b3b222badfc939",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png": "07ef01288b260b0586d44365a9afad3dedca2e08d603e67cbaa3b09b8894c482",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png": "a41328006b19c3986e13a0b6130a4211b34f4eb76326b0cc518cab21682aabc8",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png": "8ac7fef2df296a88d151b4a13f452b6760851c685900ce690f999b22f96552a7",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-dependency-folders.png": "0581c5a4e8111c00be32a862138b3f74a91e4bc8ca779e8c75c49a90020cbe77"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "review": {
   "desktop/expanded": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--go-cache-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/collapsed": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-docker-draft-collapse.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/expanded": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-go-cache-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/collapsed": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-docker-draft-collapse.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/switch-off": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-switch-off.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/invalid": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/invalid": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/long-path": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-rule-long-path-320.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/long-translated-summary": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-rule-long-translation-320.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "tablet/touch": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-tablet-touch-820.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/folders": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-dependency-folders.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   }
  }
 },
 {
  "id": "review",
  "attempt": 7,
  "revision": "eb2a42663c67ba5e77b6706c80c627c45a3f059b",
  "digest": "eac8e4e63e6916734761eac193f8aedce513565483145932ef39e55d8adeca7e",
  "observed": "After merging latest main, focused storage tests passed 35/35; desktop Chromium and phone mobile-chrome E2E passed 14/14 each. Full web lint/typecheck and i18n checks passed.",
  "verdict": "pass",
  "resolution": "Merged latest main and reran focused storage regressions, full web lint/typecheck and both managed E2E suites. Skipped-provider result, History, disclosure, selection refresh, stale busy denial, focus, recovery and accepted-job cases all pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/renewal-latest-main-evidence.json": "b9dea68b3298ddd0afad57871500180e16bf8ca30bd919ddfb84e7ee47792698",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-within-limit.png": "fa0dd71a55dbce5cc1c8389093455f085f537582d30a9394caeacf5613f35392",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-unknown.png": "c05acada386f044f5509c64ead91537f6ded428238bc80b69a5834edfc754331",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-unowned.png": "dc0d5f766559712ca6fb5e992a72aefdcbad0a781ec889a6ea63067047acaf9b",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-eligible.png": "b4c577d3b522f83b8e88ccbda2b290afd1ac8f54275d01bd049b8d81d4b0c364",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png": "a682b53783b5994b8bb64cf5b23e13d95af1908654de00bf443f350d346bdc1d",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-unknown.png": "e648525874e4b71c7c0c225336c9fd20ad4ac8282433c18102b06ce94a50e257",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-unowned.png": "09abc89bde8f36a7e1e4c4a4b700e7b9ef484c12762260a96e7c85e7f1f6d327",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-eligible.png": "51042e51ee5e388c0d1f73bc176426a3513cd68a551d07617d3b0ef113e6c98b",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-live-sole-selection.png": "3535b0cf9ded07a5604ecf3a7754f0aa47fbf35a9a800404c1bc135326945702",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-live-mixed-selection.png": "08a207be69eaa30decb3330e01e074ce6c1a98e37c0a9322e8810a125d138b22",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-busy-denied.png": "0fd6055684cab19d74d0fe397fe4bb2a96bcd0d54b0e86061078ab46975b4ce6",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-busy-recovered.png": "3266ded8a8b837728791e3aa606438259d6624411c299b58ff44b02581cd33ec",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png": "35411e590fc0a9157c62a30365c674390ecf1837d5ad4f36a72664e1d3e79527",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png": "10604dd4f974fa3ef52b4b9f1beeb458655849c6a51f390301615064d60beede",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-after-main/assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png": "09abc89bde8f36a7e1e4c4a4b700e7b9ef484c12762260a96e7c85e7f1f6d327",
   "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png": "c5d38148cefd244815bbf4a560ec09b7490faa9743e3fbdca79bde425732124d"
  },
  "proof_kind": "simulated",
  "proof_environment": "Managed Chromium at 1390x900 and mobile-chrome at 390x844; simulated storage/jobs; no physical device or live cleanup.",
  "review": {
   "desktop/within-limit": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-within-limit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/unknown": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-unknown.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/unowned": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-unowned.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/eligible": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-eligible.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/within-limit": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-within-limit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/unknown": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-unknown.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/unowned": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-unowned.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/eligible": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-eligible.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/live-sole": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-live-sole-selection.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/live-mixed": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-live-mixed-selection.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/busy-denied": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-busy-denied.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "desktop/recovered": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/desktop-latest/assets/storage-maintenance--storage-review-busy-recovered.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/live-sole": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-live-sole-selection.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/live-mixed": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-live-mixed-selection.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   },
   "phone/busy-denied": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-after-main/assets/mobile-storage-maintenance--mobile-storage-review-busy-denied.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Previously inspected drawer capture; current run verifies fresh denial and disabled submit."
   },
   "phone/recovered": {
    "capture": "~/.cache/kdev-control/runs/pr6051-fixup.uRTIFTFf/renewal-final-20261221/mobile-latest/assets/mobile-storage-maintenance--mobile-storage-review-busy-recovered.png",
    "simplicity_verdict": "pass",
    "simplicity": "Choices are easy to scan.",
    "visual_verdict": "pass",
    "visual": "Text and actions fit."
   }
  }
 }
]
```
