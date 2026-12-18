---


id: 01-trends
specification_version: 1
title: Reconcile exact trend amounts
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-TOKEN-USAGE-004
acceptance_criteria:
  - AC-COSTS-TOKEN-USAGE-004.13
system_design:
  - ../../specs/costs/system-design/token-usage.md
---



# Task 01. Reconcile exact trend amounts

## Summary

Cost and tokens match the matching dated rows at every granularity.

## In scope

Replace stale decimal values in both merge loops. Reuse usageAmount and BigInt. Preserve nulls, safe numbers and overflow strings. Exercise three rows across pages and reverse their order.

## Out of scope

Changing stored metrics or grouping incompatible calendars and currencies.

## Acceptance

- Cost and tokens match the matching dated rows at every granularity.
- Unknown and very large values survive merging and row reordering.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-TOKEN-USAGE-004.13

UI-01 Desktop and phone, Token Usage. Keep one point per compatible period. Show unavailable values explicitly.
```text
Desktop   [All time] [Cost | Tokens] [Daily | Weekly | Monthly]
          Dec 15   $31.6412     145,487,766 tokens
Phone     [All time v]
          [Cost | Tokens]
          [Daily | Weekly | Monthly]
          Dec 15   $31.6412
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/stats/token-usage-utils.ts",
    "apps/web/app/stats/token-usage-utils.test.ts",
    "apps/web/app/stats/token-usage-sections.tsx",
    "apps/web/app/stats/token-usage-sections.test.tsx",
    "apps/web/app/stats/token-usage-data.ts",
    "apps/web/app/stats/stats-page-client.tsx",
    "apps/web/app/stats/stats-page-client.test.tsx",
    "apps/web/app/stats/token-usage-page-client.tsx",
    "apps/web/app/stats/token-usage-page-client.test.tsx",
    "apps/web/app/stats/token-usage-table.tsx",
    "apps/web/app/stats/token-usage-states.tsx",
    "apps/web/lib/api/domains/token-usage-amounts.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts"
  ],
  "scenarios": [
    {
      "id": "mixed-models",
      "ac": [
        "AC-COSTS-TOKEN-USAGE-004.13"
      ],
      "owner": "01-trends",
      "setup": "Two Dec 15 rows with both numeric and decimal fields, 9945 and 306467 subcents, 89436836 and 56050930 tokens",
      "action": "Switch metric and granularity, reverse rows and change table tab",
      "expected": "316412 subcents and 145487766 tokens for the same period",
      "check": "Assert chart labels and bars against dated API rows in stats-usage-history and mobile-stats-usage-history",
      "surfaces": [
        "desktop/chart",
        "phone/chart"
      ]
    },
    {
      "id": "boundary",
      "ac": [
        "AC-COSTS-TOKEN-USAGE-004.13"
      ],
      "owner": "01-trends",
      "setup": "Three pages including zero, null, incompatible currency, differing calendar and amounts above 2^53",
      "action": "Merge daily, weekly and monthly, then apply provider filter",
      "expected": "No stale first-row value, loss of precision or false zero",
      "check": "Extend token-usage-utils.test.ts with exact decimal, overflow and null permutations",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the scenarios above against the same revisions. Record red and green evidence, read back persistent effects and review visible states against the preview using the QA UI review guide. Follow the [setup](plan.md#verification) for the plugin checkout.

```bash
(cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx)
(cd apps/web && pnpm e2e:run tests/layout/stats-usage-history.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/layout/mobile-stats-usage-history.spec.ts)
```

## Files likely touched

- `apps/web/app/stats/token-usage-utils.ts`
- `apps/web/app/stats/token-usage-utils.test.ts`
- `apps/web/app/stats/token-usage-sections.tsx`
- `apps/web/app/stats/token-usage-sections.test.tsx`
- `apps/web/app/stats/token-usage-data.ts`
- `apps/web/app/stats/token-usage-page-client.tsx`
- `apps/web/app/stats/token-usage-table.tsx`
- `apps/web/app/stats/token-usage-states.tsx`
- `apps/web/lib/api/domains/token-usage-amounts.ts`
- `apps/web/e2e/tests/layout/stats-usage-history.spec.ts`
- `apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts`

## Dependencies

None

## Risks

The numeric field alone passes even when the displayed decimal is wrong. Assert the consumer value.

## Parallelism

sequential

## Inputs

Use the linked design and the exact scenario inputs above. Record both repository SHAs when exercising the plugin.

## Results

```json
[
  {
    "id": "mixed-models",
    "attempt": 1,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "a0fa0ba8fa316cd56bc4acd169dde79ac82dcb9bbec0a8062580f6ce29d368ec",
    "observed": "The regression reproduced: daily Dec 15 cost stayed at the first row's 9945 subcents instead of the exact 316412 sum. The same red case also covers reverse input order and weekly/monthly aggregation.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/red-vitest.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/red-vitest.log": "1d2c92778b34aae636a6ff181af1bfd1788b2b51d2d43d39ecd17afee16697d2"
    }
  },
  {
    "id": "mixed-models",
    "attempt": 2,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "a0fa0ba8fa316cd56bc4acd169dde79ac82dcb9bbec0a8062580f6ce29d368ec",
    "resolution": "Both merge loops now carry the merged exact decimal representation instead of allowing an earlier row's decimal to overwrite it.",
    "observed": "The focused web suite passed 36 tests. Desktop and phone assertions rendered $31.6412 and 145,487,766 for Dec 15, and 145,487,866 at weekly and monthly granularity after page changes and row reversal.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project chromium tests/layout/stats-usage-history.spec.ts",
      "cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-vitest.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chart keeps the metric and granularity controls in the existing flow while showing the reconciled period value.",
        "visual_verdict": "pass",
        "visual": "The desktop chart displays the exact daily total and remains readable through the metric and granularity changes."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing phone chart controls switch metrics and periods without adding another step.",
        "visual_verdict": "pass",
        "visual": "The phone chart fits the viewport and shows the same exact total as the desktop chart."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-vitest.log": "e41974b3480e1bc6be2d59a5ee97179fef81c82f89f6da4092267c5f7d8f692c",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log": "d7858b9a5fea21a20b78dc6f2ce1079180936e67ed8f98bc619166af6e25bf19",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log": "33013413bfb08af47abd7f9f1714246250f0e62011346ceca63818744e1a04c9",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log": "fba84dad2a74cc3c3f694b51108956d6c6bb1158f39379d9c0dfe0ca424bee40",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png": "43cd91616364b13ebc15ca4528e3430177f1a4cb8ecee5765005bdc98f97a23c",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "8eaa843c7f8ad0e8f288d27164511abe9b75a4ff958a1bf342a4879e69e772f7"
    }
  },
  {
    "id": "boundary",
    "attempt": 1,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "a0fa0ba8fa316cd56bc4acd169dde79ac82dcb9bbec0a8062580f6ce29d368ec",
    "observed": "The utility suite retained exact decimal and BigInt amounts beyond Number's safe range, null/unavailable values, mixed currency behavior, and ordering while the trend regression passed in both row orders.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log": "d7858b9a5fea21a20b78dc6f2ce1079180936e67ed8f98bc619166af6e25bf19"
    }
  },
  {
    "id": "mixed-models",
    "resolution": "Both merge loops preserve exact decimal sums through cost, token, granularity and row-order changes. The Stats page also retains valid all-time lifetime rows while keeping has_range_data false when no dated chart points exist.",
    "observed": "Updated-input checks passed: focused Stats Vitest 37/37, Chromium 7/7 and mobile Chrome 6/6. Assertions verify $31.6412 and 145,487,766 tokens for Dec 15, with 145,487,866 for weekly and monthly after metric/granularity switches and reversed page inputs. The installed historical import also displays its all-time $0.42 / 1,620-token row on desktop and phone.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd apps/web && E2E_PORT_OFFSET=28 pnpm e2e:run --host --project chromium -- --output=/root/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output tests/layout/stats-usage-history.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=29 pnpm e2e:run --host --no-build --project mobile-chrome -- --output=/root/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing metric and period controls keep the exact trend in the same chart flow.",
        "visual_verdict": "pass",
        "visual": "The captured monthly point shows 145,487,866 tokens; browser assertions verify the exact daily and weekly values too."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone controls switch the same metric and periods without adding another step.",
        "visual_verdict": "pass",
        "visual": "The chart and exact 145,487,866-token monthly point fit the phone viewport."
      }
    },
    "attempt": 3,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "38bd479f3ac2745c070bd494c1cf06053578f3c30e315af9110c342887548263",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log": "c9a38f70b69e8e34b476d14eb2068278a89fb65ba3c22399760f707c3ea75d11",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log": "841ae75ebfd14313d1051a81d84d4281ab7c03987a6b3b185afd0a3dee9acc09",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log": "06192388897a91013b57fb362c9c86519994abeb358d14906ff770dbaa6adf96",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png": "f5fc84981bb988e309e6a2de6999fd59bfd62b96cc8e052be99dd5b0834ec0d0",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "4afdb09d0e12eabc25ce38a25978713f83b3e501c8aa6a8b8f86b7017821dc10"
    }
  },
  {
    "id": "boundary",
    "resolution": "The exact merge path continues to carry BigInt and decimal values across pages while preserving null, unavailable, zero and incompatible-calendar behavior.",
    "observed": "The updated focused Stats suite passed 37 tests, covering decimal and BigInt amounts beyond Number safe range, null/unavailable values, mixed currency, ordering and the chart regression without false zero or stale first-row values.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log"
    ],
    "verdict": "pass",
    "attempt": 2,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "38bd479f3ac2745c070bd494c1cf06053578f3c30e315af9110c342887548263",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log": "c9a38f70b69e8e34b476d14eb2068278a89fb65ba3c22399760f707c3ea75d11"
    }
  },
  {
    "id": "mixed-models",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "55c451f6308710762459d036bc6c8151e6c295f3af763e98a0a49581bee2bb2e",
    "resolution": "Moved Copy Stats into responsive phone controls on the overview and Token Usage views while keeping the desktop header action. The phone regression checks button and label bounds, direct text hit testing, and horizontal scroll position.",
    "observed": "The red baseline measured the overview Copy Stats button's right edge at 507.4375 px in a 393 px viewport. After reflow, the full button and label fit on the overview and chart, with direct text hit targets and no horizontal page scroll. The focused mobile E2E passed 4/4, including exact chart totals, keyboard range and copy, touch range and copy, and 1280 px desktop checks.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd /root/.cache/kdev-control/runs/ownership-3ff2/report/apps/web && TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp E2E_PORT_OFFSET=28 pnpm e2e:run --host --no-build --project mobile-chrome -- --grep 'keeps overview Copy Stats fully visible|reconciles chart amounts across pages|fits date ranges at 393 px|exposes exact retained amounts and actor details' --output=/root/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output",
      "cd apps/web && pnpm exec prettier --check app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx app/stats/token-usage-page-client.test.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing desktop chart flow keeps the metric, granularity and Copy Stats controls together.",
        "visual_verdict": "pass",
        "visual": "At 1280 px the complete Copy Stats action remains visible in the header beside the chart controls."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone chart keeps range controls and Copy Stats reachable without horizontal scrolling.",
        "visual_verdict": "pass",
        "visual": "At 393 px the chart view has a complete Copy Stats label and the reconciled monthly trend."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md": "560e244f8c9da965d9a2999858d01ffbc86ee59b30b8531066ee81a3516e3501",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png": "1e03055f8e4287560ff7644bc8b547904929620cdb0a8573f045480af9723765",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log": "6f792eda6bc4feb7f42380167b0f9d8b0471bfed85b824d9904bdb874028e629",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "7beef5e202a315510e80ac0e020b87547e4c191d521a826cf106820eb97908bf",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png": "19c81bd7bd99c6f8fbafcfc56b53a04be4c7c1565973ab5ec921c1c687763638"
    }
  },
  {
    "id": "boundary",
    "attempt": 3,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "55c451f6308710762459d036bc6c8151e6c295f3af763e98a0a49581bee2bb2e",
    "resolution": "Rechecked the existing decimal, BigInt, null, unavailable, zero, currency and ordering cases against the updated Stats inputs.",
    "observed": "The focused Stats suite passed 37/37 tests. It retains exact amounts above Number's safe range and preserves null/unavailable and incompatible-calendar behavior alongside the cross-page trend totals.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log": "6f792eda6bc4feb7f42380167b0f9d8b0471bfed85b824d9904bdb874028e629"
    }
  },
  {
    "id": "mixed-models",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "c0d366b928a41f8bac87f5f46d57ad9bf6e7ed741a16878fd64b37b9df59af83",
    "resolution": "Refactored the page-client unit tests into smaller groups, centralized repeated test IDs, and retained disabled-state assertions for both responsive copy actions. Runtime and E2E inputs are unchanged from the prior passing phone and desktop run.",
    "observed": "The refreshed Stats suite passed 37/37, including explicit disabled assertions for the desktop topbar and mobile Copy Stats buttons while the report is preparing. The prior 4/4 mobile E2E and its 393 px / 1280 px screenshots remain applicable because this follow-up changed the unit test file only.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd apps/web && pnpm exec prettier --check app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx app/stats/token-usage-page-client.test.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx app/stats/token-usage-page-client.test.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing desktop chart flow keeps the metric, granularity and Copy Stats controls together.",
        "visual_verdict": "pass",
        "visual": "At 1280 px the complete Copy Stats action remains visible in the header beside the chart controls."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone chart keeps range controls and Copy Stats reachable without horizontal scrolling.",
        "visual_verdict": "pass",
        "visual": "At 393 px the chart view has a complete Copy Stats label and the reconciled monthly trend."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md": "560e244f8c9da965d9a2999858d01ffbc86ee59b30b8531066ee81a3516e3501",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png": "1e03055f8e4287560ff7644bc8b547904929620cdb0a8573f045480af9723765",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "7beef5e202a315510e80ac0e020b87547e4c191d521a826cf106820eb97908bf",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png": "19c81bd7bd99c6f8fbafcfc56b53a04be4c7c1565973ab5ec921c1c687763638",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log": "9a425ba8aa9dcea163933c7f26025914203f406ee982f19287df69734b694550"
    }
  },
  {
    "id": "boundary",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "c0d366b928a41f8bac87f5f46d57ad9bf6e7ed741a16878fd64b37b9df59af83",
    "resolution": "Re-ran exact decimal, BigInt, null, unavailable, zero, currency and ordering cases after the test-file refactor.",
    "observed": "The refreshed focused Stats suite passed 37/37 tests, preserving boundary values above Number's safe range and existing null, unavailable, mixed-currency and ordering behavior.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd apps/web && pnpm exec prettier --check app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx app/stats/token-usage-page-client.test.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings app/stats/stats-page-client.tsx app/stats/token-usage-page-client.tsx app/stats/token-usage-page-client.test.tsx e2e/tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log": "9a425ba8aa9dcea163933c7f26025914203f406ee982f19287df69734b694550"
    }
  },
  {
    "id": "mixed-models",
    "attempt": 6,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "e9c3d455d704427822d1b1a54187d23baa34ab281f310982c65366a3f5fcdb33",
    "resolution": "Kept the exact trend merge behavior and exposed partial cost coverage in the Stats summary and filtered totals, with the effective rate remaining unavailable.",
    "observed": "The current focused Stats suite passed 40/40 tests. It includes the daily/weekly/monthly exact amount and reverse-order regressions, plus partial cost labels in summary and desktop/mobile totals, complete measured zero, unavailable cost, and guarded effective rates. The chart aggregation implementation was unchanged; existing desktop and phone trend captures still show the reconciled dated totals. Fresh current-code Chromium 7/7 and mobile Chrome 7/7 E2E runs passed in the released private clone; the desktop and phone captures are from these new output directories.",
    "commands": [
      "cd /root/.cache/kdev-control/runs/ownership-3ff2/report/apps/web && TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx",
      "cd /root/.cache/kdev-control/runs/ownership-3ff2/report/apps/web && TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp E2E_PORT_OFFSET=27 pnpm e2e:run --host --no-build --project chromium -- --output=/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final tests/layout/stats-usage-history.spec.ts",
      "cd /root/.cache/kdev-control/runs/ownership-3ff2/report/apps/web && TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp E2E_PORT_OFFSET=27 pnpm e2e:run --host --no-build --project mobile-chrome -- --output=/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final tests/layout/mobile-stats-usage-history.spec.ts"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing metric and granularity controls keep the reconciled trend in the chart flow.",
        "visual_verdict": "pass",
        "visual": "The current desktop capture shows the exact merged trend with the controls still visible."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone chart keeps the same metric and period controls and the visible Copy Stats action.",
        "visual_verdict": "pass",
        "visual": "At 393px, the current capture shows the chart and complete Copy Stats label without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log": "c5242b544f780f0946478e538e3df47755026404e6da6ca8be07c63589ece0c9",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log": "41568a14f8231787d3569cb73f9b613d62dd3f745d965adb115f4c831c8e2ebf",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log": "94a90590f2c6b761c88f0b4dfa500bb05ecd50db1065ed1e31d40d31787dc33a",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log": "9bdbaffba866cf8a2fa77cf0855ee221df163117dc5d484c30c06253bfcb173e",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png": "4e55868d8a1d057a905260c9ee9e76fcd7b4c64a3d749f093d92b24ac02333bc",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "c1d9264b97394a218529ae25059d6ba9b5476e2bf96629e8fb492fb960cb2078"
    }
  },
  {
    "id": "boundary",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "e9c3d455d704427822d1b1a54187d23baa34ab281f310982c65366a3f5fcdb33",
    "resolution": "Kept the exact trend merge behavior and exposed partial cost coverage in the Stats summary and filtered totals, with the effective rate remaining unavailable.",
    "observed": "The current focused Stats suite passed 40/40 tests. It includes the daily/weekly/monthly exact amount and reverse-order regressions, plus partial cost labels in summary and desktop/mobile totals, complete measured zero, unavailable cost, and guarded effective rates. The chart aggregation implementation was unchanged; existing desktop and phone trend captures still show the reconciled dated totals.",
    "commands": [
      "cd /root/.cache/kdev-control/runs/ownership-3ff2/report/apps/web && TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp pnpm exec vitest run app/stats/token-usage-utils.test.ts app/stats/token-usage-sections.test.tsx app/stats/token-usage-page-client.test.tsx"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log"
    ],
    "verdict": "pass",
    "review": {},
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log": "c5242b544f780f0946478e538e3df47755026404e6da6ca8be07c63589ece0c9",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log": "41568a14f8231787d3569cb73f9b613d62dd3f745d965adb115f4c831c8e2ebf"
    }
  },
  {
    "id": "mixed-models",
    "attempt": 7,
    "revision": "f8c85e86d7850cadcc404863b72ec822a6783715",
    "digest": "7cb828169da7464f9ce25ce380850077db6c5264039d0ae76b28fca2177dacf1",
    "resolution": "Verify both responsive Copy Stats actions while loading and after all sections become ready.",
    "observed": "Stats tests passed. The responsive controls have matching disabled and enabled states. No product changes since the prior browser checks.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/controls-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing metric and granularity controls keep the reconciled trend in the chart flow.",
        "visual_verdict": "pass",
        "visual": "The current desktop capture shows the exact merged trend with the controls still visible."
      },
      "phone/chart": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone chart keeps the same metric and period controls and the visible Copy Stats action.",
        "visual_verdict": "pass",
        "visual": "At 393px, the current capture shows the chart and complete Copy Stats label without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/controls-final.log": "c975ef78f1a0ee95d0b3a4fb6398746522019c3dbe5ad770e36529cf54ac412a",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-d9116-ges-metrics-and-table-views-chromium/desktop-usage-chart.png": "4e55868d8a1d057a905260c9ee9e76fcd7b4c64a3d749f093d92b24ac02333bc",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "c1d9264b97394a218529ae25059d6ba9b5476e2bf96629e8fb492fb960cb2078"
    }
  },
  {
    "id": "boundary",
    "attempt": 6,
    "revision": "f8c85e86d7850cadcc404863b72ec822a6783715",
    "digest": "7cb828169da7464f9ce25ce380850077db6c5264039d0ae76b28fca2177dacf1",
    "resolution": "Verify both responsive Copy Stats actions while loading and after all sections become ready.",
    "observed": "Stats tests passed. The responsive controls have matching disabled and enabled states. No product changes since the prior browser checks.",
    "commands": [
      "cd apps/web && pnpm exec vitest run app/stats/"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/controls-final.log"
    ],
    "verdict": "pass",
    "review": {},
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/controls-final.log": "c975ef78f1a0ee95d0b3a4fb6398746522019c3dbe5ad770e36529cf54ac412a"
    }
  }
]
```
