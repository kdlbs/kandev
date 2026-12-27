---



id: 03-coverage
specification_version: 1
title: Clarify coverage, rates and phone controls
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-TOKEN-USAGE-004
acceptance_criteria:
  - AC-COSTS-TOKEN-USAGE-004.14
system_design:
  - ../../specs/costs/system-design/token-usage.md
---




# Task 03. Clarify coverage, rates and phone controls

## Summary

Only unsupported dates trigger the incomplete coverage warning. A lifetime contribution clears that warning only when complete dated equivalents prove the same work, metric, source, model and provider totals.

## In scope

Trace projection metadata.HasUndated through the report API. Distinguish proven overlap from unknown date evidence using existing selection semantics. Cover both SQL dialects if projection changes. Use localized display rates and reflow date controls. Include every changed locale in scenario inputs.

Show partially priced subtotal amounts with the existing localized partial coverage label in the summary and filtered totals, while keeping the effective rate unavailable.

## Out of scope

Rounding persisted data, suppressing genuine gaps or changing Copy Stats precision.

## Acceptance

- Clear a lifetime warning only when complete dated contributions for the same selected work, metric, source, model and provider match its exact totals across all dates.
- Keep the warning for partial, mismatched or ambiguous evidence.
- Small nonzero rates remain distinguishable from zero and date controls fit at 393 px.
- Show a known partial cost amount with the Partial label in the summary and filtered totals; keep its rate unavailable and distinguish complete zero and unavailable cost.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-TOKEN-USAGE-004.14

UI-03 Statistics. Allow controls to wrap before clipping. Keep genuine coverage notices near the summary.
```text
Desktop   Stats        [Last week] [Last month] [All time] [Copy Stats]
          Token Usage  [Last week] [Last month] [All time] [Copy Stats]
                       Effective cost / 1M tokens   $0.2175
Phone     Stats        [Last week] [Last month] [All time] [Copy Stats]
          Token Usage  [Last week] [Last month] [All time]
                                                     [Copy Stats]
          Effective cost / 1M tokens
          $0.2175
          Some usage has no date. (only where supported by evidence)
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/stats/token-usage-utils.ts",
    "apps/web/app/stats/token-usage-utils.test.ts",
    "apps/web/app/stats/token-usage-copy.ts",
    "apps/web/app/stats/token-usage-sections.tsx",
    "apps/web/app/stats/token-usage-sections.test.tsx",
    "apps/web/app/stats/token-usage-details.tsx",
    "apps/web/app/stats/token-usage-data.ts",
    "apps/web/app/stats/stats-page-client.tsx",
    "apps/web/app/stats/token-usage-page-client.tsx",
    "apps/web/app/stats/stats-navigation.tsx",
    "apps/web/app/stats/token-usage-table.tsx",
    "apps/web/app/stats/token-usage-states.tsx",
    "apps/web/lib/api/domains/token-usage-amounts.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_range.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_source.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_coverage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_coverage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_scan_test.go",
    "apps/web/app/stats/token-usage-page-client.test.tsx",
    "apps/web/src/locales/en/stats.json",
    "apps/web/src/locales/fr/stats.json",
    "apps/web/src/locales/ja/stats.json",
    "apps/web/src/locales/ko/stats.json",
    "apps/web/src/locales/pt-pt/stats.json",
    "apps/web/src/locales/zh-cn/stats.json",
    "apps/web/src/locales/zh-tw/stats.json",
    "apps/web/src/locales/zh-hk/stats.json",
    "apps/web/src/locales/pseudo/stats.json",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_source_adoption_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_metric_applicability_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_queries_test.go"
  ],
  "scenarios": [
    {
      "id": "coverage",
      "ac": [
        "AC-COSTS-TOKEN-USAGE-004.14"
      ],
      "owner": "03-coverage",
      "setup": "One lifetime record with two complete dated records whose exact metric totals match across dates, mismatched model/provider/source alternatives with numerically equal amounts, a lifetime-only subject and a partial day",
      "action": "Compare all time and last week with provider, model and source filters",
      "expected": "Only complete exact totals for the same selected work, source, model, provider and metric clear the warning across all dates. Partial, mismatched or ambiguous evidence remains warned, and lifetime amounts stay outside dated rows",
      "check": "Compare filtered API metadata with the rendered notice in complete, incomplete and mixed cases",
      "surfaces": [
        "desktop/mixed",
        "phone/mixed"
      ]
    },
    {
      "id": "format",
      "ac": [
        "AC-COSTS-TOKEN-USAGE-004.14"
      ],
      "owner": "03-coverage",
      "setup": "Rates 0.217483578653617, 0.000001, zero and unavailable; partial priced cost of $0.50 with mixed basis, complete measured zero cost, and unavailable cost",
      "action": "Inspect summary and desktop/mobile filtered totals, then resize to 393 px and navigate date ranges by keyboard and touch",
      "expected": "Partial priced amounts display the existing Partial coverage label with unavailable rates; complete measured zero and unavailable cost remain distinct. Rates are readable, Copy Stats controls remain fully visible, and ranges are reachable without changing amounts",
      "check": "Verify the summary and desktop/mobile total row show the partial amount with the Partial label and unavailable rate; complete zero and unavailable values stay distinct. Also verify in-viewport Copy Stats geometry and text hit targets on overview and chart, then inspect summary, rows, details and copy output",
      "surfaces": [
        "desktop/rates",
        "phone/range",
        "desktop/overview",
        "phone/overview"
      ]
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
(cd apps/backend && go test ./internal/analytics/repository/sqlite -run "UsageHistory|UsageReport" -count=1)
```

## Files likely touched

- `apps/web/app/stats/token-usage-utils.ts`
- `apps/web/app/stats/token-usage-utils.test.ts`
- `apps/web/app/stats/token-usage-copy.ts`
- `apps/web/app/stats/token-usage-sections.tsx`
- `apps/web/app/stats/token-usage-sections.test.tsx`
- `apps/web/app/stats/token-usage-details.tsx`
- `apps/web/app/stats/token-usage-data.ts`
- `apps/web/app/stats/token-usage-page-client.tsx`
- `apps/web/app/stats/stats-navigation.tsx`
- `apps/web/app/stats/token-usage-table.tsx`
- `apps/web/app/stats/token-usage-states.tsx`
- `apps/web/lib/api/domains/token-usage-amounts.ts`
- `apps/web/e2e/tests/layout/stats-usage-history.spec.ts`
- `apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_range.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_source.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_coverage.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_coverage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_scan_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go`
- `apps/web/app/stats/token-usage-page-client.test.tsx`
- `apps/web/src/locales/{en,fr,ja,ko,pt-pt,zh-cn,zh-tw,zh-hk,pseudo}/stats.json`

## Dependencies

None

## Risks

Lifetime presence alone cannot prove missing history. Preserve uncertainty when coverage evidence is insufficient.

## Parallelism

sequential

## Inputs

Use the linked design and the exact scenario inputs above. Record both repository SHAs when exercising the plugin.

## Results

```json
[
  {
    "id": "coverage",
    "attempt": 1,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "b20176e4326f1eda5717958ce5bf908016aa4243f08af1f6a8216f9dd35e808a",
    "observed": "With report coverage recomputation temporarily omitted, the new repository regressions failed: the exact complete lifetime/date alternative stayed warned and dimension-mismatched totals were not represented by the expected report metadata.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.3zEl31He.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.3zEl31He.log": "54fa4d1c6d4d715c238334ab35fc0c74e60d369a06e74752043baa27a2780756"
    }
  },
  {
    "id": "coverage",
    "attempt": 2,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "b20176e4326f1eda5717958ce5bf908016aa4243f08af1f6a8216f9dd35e808a",
    "resolution": "The report now derives coverage from its selected generation and suppresses a lifetime warning only when every required exact metric sum matches complete dated contributions for the same work, model, provider and source. Partial and dimension-mismatched alternatives keep the warning.",
    "observed": "Both new SQLite repository cases and existing partial-import/lifetime-only report cases passed. The report fixtures verify a 31-token lifetime-only value stays off the dated axis, a smaller partial dated value keeps the warning, exact dated totals 14+17 tokens and 500+750 subcents clear it, and numerically equal alternatives with changed model/provider/source stay warned. Desktop and phone rendering tests verify the API warning is visible near the summary.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.6HHbuYH3.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.kOclBLU4.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The genuine coverage notice stays beside the usage summary without adding a separate warning step.",
        "visual_verdict": "pass",
        "visual": "The desktop table keeps the incomplete-coverage notice visible alongside the selected usage data."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning is present with the date controls and summary, while lifetime-only values remain separate from dated chart rows.",
        "visual_verdict": "pass",
        "visual": "The warning and 44px date options fit in the 393px phone viewport without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.6HHbuYH3.log": "d789579e61c5f8899ebd97ae22e43a5ccbaf6d2446817fe32847e57e24c42f90",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.go-test.kOclBLU4.log": "955dac89b555f8c2dba6061f23b271d949c417e24eae85369498acc992d16def",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log": "33013413bfb08af47abd7f9f1714246250f0e62011346ceca63818744e1a04c9",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log": "fba84dad2a74cc3c3f694b51108956d6c6bb1158f39379d9c0dfe0ca424bee40",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "8d270ae92c66090fa16df7545011ed422e081ffddc6c99b19d36434d2ba58327"
    }
  },
  {
    "id": "format",
    "attempt": 1,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "b20176e4326f1eda5717958ce5bf908016aa4243f08af1f6a8216f9dd35e808a",
    "observed": "The rate regression failed as expected: a positive value below the four-decimal display precision rounded to zero instead of using the localized lower-bound text.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/red-rate-vitest.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/red-rate-vitest.log": "9602f316398a95fb1ea7f84e5b82913f3cb865480bec393465984f42086716f6"
    }
  },
  {
    "id": "format",
    "attempt": 2,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "b20176e4326f1eda5717958ce5bf908016aa4243f08af1f6a8216f9dd35e808a",
    "resolution": "Rate labels now use a localized nonzero precision bound while Copy Stats retains the full rate; the phone date range is keyboard and touch accessible at 393px.",
    "observed": "The web tests, all locale checks, desktop E2E and all six phone E2E cases passed. Desktop assertions distinguish $0.2175, the lower bound, $0.00 and unavailable; Portuguese uses localized copy. Phone assertions confirm three 44px options, keyboard selection, touch selection and no horizontal overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.web-test.SKQaCq5Q.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.CF36mVVv.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rate precision and the existing Copy Stats action remain in the current table and details flow.",
        "visual_verdict": "pass",
        "visual": "Positive small, zero and unavailable rates are visually distinct, with the exact rate retained by copy."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "Range selection stays in the page header and supports the existing keyboard and touch input patterns.",
        "visual_verdict": "pass",
        "visual": "All three date options and the coverage notice fit at 393px with no horizontal scrolling."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.web-test.zyGIm34s.log": "d7858b9a5fea21a20b78dc6f2ce1079180936e67ed8f98bc619166af6e25bf19",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.web-test.SKQaCq5Q.log": "6bb8bbf0a008517a846515f87acd7a76ccbeeaaea74d6d102347c532b2b4e75b",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.sIZWhVF8.log": "33013413bfb08af47abd7f9f1714246250f0e62011346ceca63818744e1a04c9",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.CF36mVVv.log": "c78db84189acfa86f57d64355170fd47ce9691cc5b6d8d54339495dad09589ee",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.NBfxwbBa.log": "fba84dad2a74cc3c3f694b51108956d6c6bb1158f39379d9c0dfe0ca424bee40",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/green-desktop-output-final5/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/green-phone-output-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "8d270ae92c66090fa16df7545011ed422e081ffddc6c99b19d36434d2ba58327"
    }
  },
  {
    "id": "coverage",
    "resolution": "Coverage is proven only when the exact totals for the same selected work, metric, source, model and provider match across complete dated contributions. has_range_data remains false for all-time lifetime rows without dated chart points; the page renders them when total_rows is nonzero.",
    "observed": "The new page-client regression first failed with the empty-range state shown over total_rows=1; after the total_rows guard, the current 37-test Stats suite passed. The updated SQLite report suite passed, including TestUsageReportUnfilteredAllTimeFindsLifetimeImport: the filtered session and unfiltered model reports retain exactly 1,620 tokens / 4,200 subcents, with one lifetime row, has_history=true, has_range_data=false, dated_coverage=true and undated_coverage=false. Partial and model/provider/source-mismatched alternatives keep the warning; exact complete dated sums clear it. The UI regression suite and both desktop/phone stats specs passed. The installed Session Cost 0.9.0 smoke also passed both projects and showed $0.42 / 1,620 tokens with dated coverage; its metadata records core HEAD 004d2389ba9e29b4b8e6b513d14779b7526fb8a7, plugin HEAD 4bf08d03a51747f8eb71138a65a249f24d8dc110, archive SHA256 e7d2b05445b283942c6f4cda07c0900b901ef26eaab6456a7da995ab27cff699 and the isolated private host used for that smoke.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/backend-history-report-current.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/02-repeat/smoke-run-metadata.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/02-repeat/host-action-smoke-final.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/02-repeat/desktop-import-stats.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/02-repeat/phone-import-stats.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.web-test.l8sYsP35.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/02-repeat/desktop-import-stats.png",
        "simplicity_verdict": "pass",
        "simplicity": "The proven all-time row remains in the summary, trend and model table without an extra coverage step.",
        "visual_verdict": "pass",
        "visual": "The imported desktop report shows $0.42, 1,620 tokens and dated coverage available."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "A genuine date-coverage gap stays beside the summary and range controls.",
        "visual_verdict": "pass",
        "visual": "The 393px page keeps the warning and all date options visible without horizontal overflow."
      }
    },
    "attempt": 3,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "431f4567cf76a4cb826c9ee7f358346fe9c673502e7694216ee622b7413b6ad6",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/backend-history-report-current.log": "3a01d8fe5f627f6d83c04ec56e2f9d4088ad0fe7f632716d06521427f881dc39",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log": "c9a38f70b69e8e34b476d14eb2068278a89fb65ba3c22399760f707c3ea75d11",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log": "841ae75ebfd14313d1051a81d84d4281ab7c03987a6b3b185afd0a3dee9acc09",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log": "06192388897a91013b57fb362c9c86519994abeb358d14906ff770dbaa6adf96",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/02-repeat/smoke-run-metadata.txt": "9d9c411836134dba0297e371e729333e5d24e08ae45383e1379debb6e3e90286",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/02-repeat/host-action-smoke-final.txt": "afce3d0981420677c195a92842a2a7ea7750741b99df1ab40712fd22b089ac88",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/02-repeat/desktop-import-stats.png": "6f5d930e0df5511948d9c5aa379e8e6697dff672e790a3e38f9198b4bf54d66a",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/02-repeat/phone-import-stats.png": "57e431246349ff9208926f0a396df5bf52fccb6763b5e78e23ea74d8edd3983a",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "8d270ae92c66090fa16df7545011ed422e081ffddc6c99b19d36434d2ba58327",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.web-test.l8sYsP35.log": "821ac00b92ada187eaa0f3a46727f52da4397cd6eaefac32f1d5526a6de7f3e1"
    }
  },
  {
    "id": "format",
    "resolution": "Displayed rates keep small positive values distinct from zero and unavailable, Copy Stats retains exact localized values, and phone range controls remain reachable by keyboard and touch.",
    "observed": "Updated Stats Vitest passed 37/37 and i18n:check passed. Current Chromium 7/7 and mobile Chrome 6/6 confirm $0.2175, Less than $0.0001, $0.00 and Unavailable; exact Copy Stats output remains localized in English and Portuguese. At 393px the three 44px date options support keyboard and touch with no horizontal overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/i18n-current.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rate precision and the existing Copy Stats action stay in the current table and details flow.",
        "visual_verdict": "pass",
        "visual": "The captured details show the small positive rate distinctly; the test also checks ordinary, zero and unavailable rates."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "Range selection remains in the page header and supports keyboard and touch.",
        "visual_verdict": "pass",
        "visual": "All three date options and the coverage notice fit at 393px with no horizontal scrolling."
      }
    },
    "attempt": 3,
    "revision": "004d2389ba9e29b4b8e6b513d14779b7526fb8a7-dirty",
    "digest": "431f4567cf76a4cb826c9ee7f358346fe9c673502e7694216ee622b7413b6ad6",
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/web-stats-vitest-current.log": "c9a38f70b69e8e34b476d14eb2068278a89fb65ba3c22399760f707c3ea75d11",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/i18n-current.log": "6bb8bbf0a008517a846515f87acd7a76ccbeeaaea74d6d102347c532b2b4e75b",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/kandev-run.e2e.Ym2agXND.log": "841ae75ebfd14313d1051a81d84d4281ab7c03987a6b3b185afd0a3dee9acc09",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/kandev-run.e2e.JQRxh8CI.log": "06192388897a91013b57fb362c9c86519994abeb358d14906ff770dbaa6adf96",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "5ba46a19077789ee03d8625b30d5530a736072552ddaf754223354cf36bbab00",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-03/updated-phone-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "8d270ae92c66090fa16df7545011ed422e081ffddc6c99b19d36434d2ba58327"
    }
  },
  {
    "id": "coverage",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "b23babb5df5956cd8670954224b5d28bc9bbfbe9b594aaac698917da4c5205d4",
    "resolution": "Revalidated the exact coverage predicates with focused current SQLite report tests and refreshed the phone warning/control evidence after the responsive action change.",
    "observed": "The current SQLite coverage tests passed, including complete dated alternatives, unmatched provider evidence and the unfiltered all-time lifetime import. The phone range view keeps the genuine warning visible with all range controls and the complete Copy Stats action at 393 px. The desktop coverage capture remains valid at 1280 px.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/backend-coverage-focused-current.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The genuine coverage notice remains beside the selected usage data without adding another step.",
        "visual_verdict": "pass",
        "visual": "The desktop report shows the coverage context with readable rates and amounts."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning remains beside the range, summary and reachable Copy Stats action.",
        "visual_verdict": "pass",
        "visual": "At 393 px the warning, date options and full copy label fit without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/backend-coverage-focused-current.log": "220f70b1cfd3f8ec63a86234d945a9454243f548b39a8a21b46c30780272afd2",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log": "6f792eda6bc4feb7f42380167b0f9d8b0471bfed85b824d9904bdb874028e629",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "5ba46a19077789ee03d8625b30d5530a736072552ddaf754223354cf36bbab00"
    }
  },
  {
    "id": "format",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "b23babb5df5956cd8670954224b5d28bc9bbfbe9b594aaac698917da4c5205d4",
    "resolution": "Placed Copy Stats in the responsive phone action area on both Stats views. The regression waits until the button is enabled and verifies the button, label and text hit target before checking keyboard and touch use.",
    "observed": "The baseline geometry regression failed at 393 px with the overview button right edge at 507.4375 px. The new layout passes in the 393 px overview and chart views, preserves the complete 1280 px desktop action, and supports keyboard range selection and copy plus touch range and copy. The focused mobile E2E passed 4/4; Stats Vitest passed 37/37. Prettier and the targeted production/E2E Oxlint checks passed. An additional Oxlint run including token-usage-page-client.test.tsx reports max-lines-per-function (137 lines) and no-duplicate-string warnings in that broader shared test file.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rate precision and the existing desktop Copy Stats action stay in the current table and details flow.",
        "visual_verdict": "pass",
        "visual": "Small positive, zero and unavailable rates remain distinct in the desktop capture."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-width range stays in the chart content and Copy Stats is directly below it with keyboard and touch access.",
        "visual_verdict": "pass",
        "visual": "At 393 px the complete range and copy controls, summary and warning fit without horizontal scrolling."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overview keeps the existing desktop range and copy action together.",
        "visual_verdict": "pass",
        "visual": "At 1280 px the full Copy Stats control remains visible in the header."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "Range and Copy Stats share the responsive phone controls area.",
        "visual_verdict": "pass",
        "visual": "At 393 px the full button label fits beside the range control and receives the text hit target."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md": "560e244f8c9da965d9a2999858d01ffbc86ee59b30b8531066ee81a3516e3501",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png": "1e03055f8e4287560ff7644bc8b547904929620cdb0a8573f045480af9723765",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-core-final.log": "6f792eda6bc4feb7f42380167b0f9d8b0471bfed85b824d9904bdb874028e629",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png": "e3a69a7d0aeb97f3d51caf76d1ad8884334e6c561243df39347fc103cc17a3bc",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "7beef5e202a315510e80ac0e020b87547e4c191d521a826cf106820eb97908bf",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png": "19c81bd7bd99c6f8fbafcfc56b53a04be4c7c1565973ab5ec921c1c687763638",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "5ba46a19077789ee03d8625b30d5530a736072552ddaf754223354cf36bbab00"
    }
  },
  {
    "id": "coverage",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "4e001167747c302de621bc9d51def1929cf9aedd13f05ec262c7fe526c9d9a88",
    "resolution": "Refactored only the page-client test file; the current SQLite report and mobile rendering evidence remain valid because backend and runtime inputs did not change.",
    "observed": "The refreshed Stats suite passed 37/37, including current lifetime report assertions. The focused SQLite coverage log and 4/4 mobile E2E remain unchanged from the previous attempt; the phone capture still shows the warning and full range/copy controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/backend-coverage-focused-current.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The genuine coverage notice remains beside the selected usage data without adding another step.",
        "visual_verdict": "pass",
        "visual": "The desktop report shows the coverage context with readable rates and amounts."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning remains beside the range, summary and reachable Copy Stats action.",
        "visual_verdict": "pass",
        "visual": "At 393 px the warning, date options and full copy label fit without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/backend-coverage-focused-current.log": "220f70b1cfd3f8ec63a86234d945a9454243f548b39a8a21b46c30780272afd2",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "5ba46a19077789ee03d8625b30d5530a736072552ddaf754223354cf36bbab00",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log": "9a425ba8aa9dcea163933c7f26025914203f406ee982f19287df69734b694550"
    }
  },
  {
    "id": "format",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "4e001167747c302de621bc9d51def1929cf9aedd13f05ec262c7fe526c9d9a88",
    "resolution": "Split retained usage page checks into focused describe groups and centralized repeated selectors. Both desktop and mobile disabled Copy Stats assertions are present and pass.",
    "observed": "After the test-only cleanup, Stats Vitest passed 37/37, Prettier passed, and Oxlint passed across the touched page, test and E2E files. The preceding 4/4 mobile run and its phone/desktop screenshots remain valid because no runtime or E2E source changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rate precision and the existing desktop Copy Stats action stay in the current table and details flow.",
        "visual_verdict": "pass",
        "visual": "Small positive, zero and unavailable rates remain distinct in the desktop capture."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-width range stays in the chart content and Copy Stats is directly below it with keyboard and touch access.",
        "visual_verdict": "pass",
        "visual": "At 393 px the complete range and copy controls, summary and warning fit without horizontal scrolling."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overview keeps the existing desktop range and copy action together.",
        "visual_verdict": "pass",
        "visual": "At 1280 px the full Copy Stats control remains visible in the header."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "Range and Copy Stats share the responsive phone controls area.",
        "visual_verdict": "pass",
        "visual": "At 393 px the full button label fits beside the range control and receives the text hit target."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/error-context.md": "560e244f8c9da965d9a2999858d01ffbc86ee59b30b8531066ee81a3516e3501",
      "~/.cache/kdev-control/runs/ownership-3ff2/red-overview-output-2/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/test-failed-1.png": "1e03055f8e4287560ff7644bc8b547904929620cdb0a8573f045480af9723765",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3.log": "2684ef92aedc5908b42b9ef4a4c5607453fd66a1e4269c1cb9f50f043d668646",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png": "e3a69a7d0aeb97f3d51caf76d1ad8884334e6c561243df39347fc103cc17a3bc",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-usage-chart.png": "7beef5e202a315510e80ac0e020b87547e4c191d521a826cf106820eb97908bf",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/desktop-usage-chart-copy-button.png": "19c81bd7bd99c6f8fbafcfc56b53a04be4c7c1565973ab5ec921c1c687763638",
      "~/.cache/kdev-control/runs/ownership-3ff2/phone-e2e-current-final-3-output/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/usage-import-reporting/task-01/updated-desktop-output/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "5ba46a19077789ee03d8625b30d5530a736072552ddaf754223354cf36bbab00",
      "~/.cache/kdev-control/runs/ownership-3ff2/web-stats-vitest-after-testrefactor.log": "9a425ba8aa9dcea163933c7f26025914203f406ee982f19287df69734b694550"
    }
  },
  {
    "id": "coverage",
    "attempt": 6,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "fa4ca5ce0151e05f1ed581f374960759f5980f810d00e76f6f0ee415c81b40bd",
    "resolution": "The report aggregate now returns a known same-currency subtotal for partial cost coverage. When unknown cost exists, only known cost amounts with matched rate evidence contribute, preserving work applicability. The effective rate remains unavailable until cost and token coverage are complete and matched.",
    "observed": "The synthetic ownership publication contained a known USD contribution worth 28,798 subcents and an unknown-price contribution. The report retained USD, mixed basis, and partial coverage while exposing the known subtotal and no effective rate. SQLite and disposable PostgreSQL 18.6 checks passed; day and monthly summaries retain the subtotal, known zero stays present, unrelated prices remain excluded, and mixed currencies still suppress a single-currency subtotal.",
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/03-coverage-partial-cost.json"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/03-coverage-partial-cost.json": "39f6e82f730e111506304ed80839dc700bf2989d8b0cd4ccc1a3d6d012a2b238"
    }
  },
  {
    "id": "coverage",
    "attempt": 7,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "c96070fdfc818501f83e83e7dc8615b79db3f4ad3b4b1de1fd83525e33b89248",
    "resolution": "The report retains the known same-currency subtotal for partial cost coverage, and the Stats summary and filtered totals now label the partial amount while keeping its effective rate unavailable. Complete dated evidence still governs whether lifetime coverage warnings clear.",
    "observed": "Backend SQLite and PostgreSQL 18.6 reporting checks passed: a known USD contribution of 28,798 subcents remains visible beside unknown-price usage as a partial subtotal with no effective rate. The focused Stats suite passed 40/40; partial $0.50 with mixed basis renders “Mixed cost basis · Partial” in the summary, desktop total and phone total, while the effective rate stays unavailable. Complete measured zero remains $0.00 with a $0.00 rate and unavailable cost remains distinct. Fresh current-code Chromium and mobile Chrome stats E2Es passed 7/7 each; the phone capture shows the coverage gap and all three range controls.",
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/03-coverage-partial-cost.json",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing summary, chart and table keep the usage report in one flow.",
        "visual_verdict": "pass",
        "visual": "The current desktop capture shows the report amount and rate context; repository assertions verify incomplete evidence retains its coverage warning."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The coverage notice remains beside the range and summary without an extra step.",
        "visual_verdict": "pass",
        "visual": "At 393 px the current phone capture shows the gap notice, all three date choices and the full Copy Stats control without horizontal overflow."
      }
    },
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/03-coverage-partial-cost.json": "39f6e82f730e111506304ed80839dc700bf2989d8b0cd4ccc1a3d6d012a2b238",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log": "c5242b544f780f0946478e538e3df47755026404e6da6ca8be07c63589ece0c9",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log": "41568a14f8231787d3569cb73f9b613d62dd3f745d965adb115f4c831c8e2ebf",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log": "94a90590f2c6b761c88f0b4dfa500bb05ecd50db1065ed1e31d40d31787dc33a",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log": "9bdbaffba866cf8a2fa77cf0855ee221df163117dc5d484c30c06253bfcb173e",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91"
    }
  },
  {
    "id": "format",
    "attempt": 6,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "c96070fdfc818501f83e83e7dc8615b79db3f4ad3b4b1de1fd83525e33b89248",
    "resolution": "Partial cost is now explicit in the Stats summary and filtered totals using the existing localized coverage label. The known amount remains visible and the effective rate remains unavailable; complete zero and unavailable cost stay distinct.",
    "observed": "The red page-client regression failed because the summary showed “Mixed cost basis” without “Partial”. The current focused Stats suite passed 40/40: the partial $0.50 amount and label appear in the summary, desktop filtered total and phone total; effective cost per million tokens stays Unavailable. Complete measured zero displays $0.00 with Reported cost and a $0.00 rate; unavailable cost remains Unavailable with no Partial label. Fresh Chromium and mobile Chrome stats E2Es passed 7/7 each, confirming rate and phone control behavior on current code.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary and table keep rates and cost context beside the current usage view.",
        "visual_verdict": "pass",
        "visual": "The desktop capture remains readable across the summary and breakdown; rate assertions distinguish small, zero and unavailable values."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone range and Copy Stats controls stay reachable in the existing chart flow.",
        "visual_verdict": "pass",
        "visual": "At 393 px the range, summary and coverage notice fit without horizontal overflow."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop overview keeps its existing range and Copy Stats actions together.",
        "visual_verdict": "pass",
        "visual": "The current capture shows the complete desktop Copy Stats control in the header."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone overview puts Copy Stats beside the responsive range control.",
        "visual_verdict": "pass",
        "visual": "At 393 px the full Copy Stats label is visible and usable."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-red.log": "c5242b544f780f0946478e538e3df47755026404e6da6ca8be07c63589ece0c9",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-ui-vitest-final.log": "41568a14f8231787d3569cb73f9b613d62dd3f745d965adb115f4c831c8e2ebf",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-desktop-e2e-final.log": "94a90590f2c6b761c88f0b4dfa500bb05ecd50db1065ed1e31d40d31787dc33a",
      "/root/.cache/kdev-control/runs/ownership-3ff2/partial-cost-phone-e2e-final.log": "9bdbaffba866cf8a2fa77cf0855ee221df163117dc5d484c30c06253bfcb173e",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png": "a3d98baf2925872004b6fd1ab82c217d19814c8b40a667181583932824643a11",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae"
    }
  },
  {
    "id": "coverage",
    "attempt": 8,
    "revision": "ffc2ebbf1b0c + Session Cost 9d7b825 (paired SDK)",
    "digest": "05f7ce036b89287afb75ed753d0860ab02fcd0a1da8a5312355904aeabdd4779",
    "resolution": "Pair unpriced rates with the corresponding token fact and retain known summary costs.",
    "observed": "18 repository tests passed across SQLite and PostgreSQL 18.6. Browser captures predate this SQL correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing summary, chart and table keep the usage report in one flow.",
        "visual_verdict": "pass",
        "visual": "The current desktop capture shows the report amount and rate context; repository assertions verify incomplete evidence retains its coverage warning."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The coverage notice remains beside the range and summary without an extra step.",
        "visual_verdict": "pass",
        "visual": "At 393 px the current phone capture shows the gap notice, all three date choices and the full Copy Stats control without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log": "d85d430d14eb2da95b0b5cb395ab8607ff1f9825db8461c31457cd72048d6a0a",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log": "3119965550245bd732dbf1d67d2a732285ea559d53c22e2cf9979cb6c86d55a1",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log": "9c72c59ab7b1415763eaa88b8be00d0ae01c86d63ab49137e085a4634ce54086",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91"
    }
  },
  {
    "id": "format",
    "attempt": 7,
    "revision": "ffc2ebbf1b0c + Session Cost 9d7b825 (paired SDK)",
    "digest": "05f7ce036b89287afb75ed753d0860ab02fcd0a1da8a5312355904aeabdd4779",
    "resolution": "Pair unpriced rates with the corresponding token fact and retain known summary costs.",
    "observed": "18 repository tests passed across SQLite and PostgreSQL 18.6. Browser captures predate this SQL correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary and table keep rates and cost context beside the current usage view.",
        "visual_verdict": "pass",
        "visual": "The desktop capture remains readable across the summary and breakdown; rate assertions distinguish small, zero and unavailable values."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone range and Copy Stats controls stay reachable in the existing chart flow.",
        "visual_verdict": "pass",
        "visual": "At 393 px the range, summary and coverage notice fit without horizontal overflow."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop overview keeps its existing range and Copy Stats actions together.",
        "visual_verdict": "pass",
        "visual": "The current capture shows the complete desktop Copy Stats control in the header."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone overview puts Copy Stats beside the responsive range control.",
        "visual_verdict": "pass",
        "visual": "At 393 px the full Copy Stats label is visible and usable."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log": "d85d430d14eb2da95b0b5cb395ab8607ff1f9825db8461c31457cd72048d6a0a",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log": "3119965550245bd732dbf1d67d2a732285ea559d53c22e2cf9979cb6c86d55a1",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log": "9c72c59ab7b1415763eaa88b8be00d0ae01c86d63ab49137e085a4634ce54086",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png": "a3d98baf2925872004b6fd1ab82c217d19814c8b40a667181583932824643a11",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae"
    }
  },
  {
    "id": "coverage",
    "attempt": 9,
    "revision": "14707d953b145833e0352750a4cdfdb38e1480ec",
    "digest": "5b0ec06a17c2d29cce6bf59898d41700777c084ae865b477b8df1c5897e08f60",
    "resolution": "Log the PostgreSQL server version and run the same publication assertions on both supported test images.",
    "observed": "Claim transfer and complete history retention passed on SQLite, PostgreSQL 16.16 and 18.6. Only the test version check changed. Prior browser checks still apply.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log",
      "docs/plans/usage-import-reporting/evidence/03-coverage/earlier-checks.json"
    ],
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing summary, chart and table keep the usage report in one flow.",
        "visual_verdict": "pass",
        "visual": "The current desktop capture shows the report amount and rate context; repository assertions verify incomplete evidence retains its coverage warning."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The coverage notice remains beside the range and summary without an extra step.",
        "visual_verdict": "pass",
        "visual": "At 393 px the current phone capture shows the gap notice, all three date choices and the full Copy Stats control without horizontal overflow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log": "898f139ce8dc876abc1c8ef172c0de73deefe790898f370d96b9b563394c5310",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log": "7f7fd06e0f8729417f0ef8b5ebee77cc5bd40e1b813d5f090769c118ec1e1c5c",
      "docs/plans/usage-import-reporting/evidence/03-coverage/earlier-checks.json": "48df978af9f300ef039dcea07501a73e83bbb515cac908430a58aa7e35651199",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91"
    },
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run '^TestUsageOwnership(Postgres)?PublicationMovesClaimsAndRetainsCompleteHistory$' with disposable postgres:16 and postgres:18.6"
    ]
  },
  {
    "id": "format",
    "attempt": 8,
    "revision": "14707d953b145833e0352750a4cdfdb38e1480ec",
    "digest": "5b0ec06a17c2d29cce6bf59898d41700777c084ae865b477b8df1c5897e08f60",
    "resolution": "Log the PostgreSQL server version and run the same publication assertions on both supported test images.",
    "observed": "Claim transfer and complete history retention passed on SQLite, PostgreSQL 16.16 and 18.6. Only the test version check changed. Prior browser checks still apply.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log",
      "docs/plans/usage-import-reporting/evidence/03-coverage/earlier-checks.json"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rates": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary and table keep rates and cost context beside the current usage view.",
        "visual_verdict": "pass",
        "visual": "The desktop capture remains readable across the summary and breakdown; rate assertions distinguish small, zero and unavailable values."
      },
      "phone/range": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone range and Copy Stats controls stay reachable in the existing chart flow.",
        "visual_verdict": "pass",
        "visual": "At 393 px the range, summary and coverage notice fit without horizontal overflow."
      },
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop overview keeps its existing range and Copy Stats actions together.",
        "visual_verdict": "pass",
        "visual": "The current capture shows the complete desktop Copy Stats control in the header."
      },
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone overview puts Copy Stats beside the responsive range control.",
        "visual_verdict": "pass",
        "visual": "At 393 px the full Copy Stats label is visible and usable."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log": "898f139ce8dc876abc1c8ef172c0de73deefe790898f370d96b9b563394c5310",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log": "7f7fd06e0f8729417f0ef8b5ebee77cc5bd40e1b813d5f090769c118ec1e1c5c",
      "docs/plans/usage-import-reporting/evidence/03-coverage/earlier-checks.json": "48df978af9f300ef039dcea07501a73e83bbb515cac908430a58aa7e35651199",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/desktop-final/layout-stats-usage-history-aeecc-shows-genuine-coverage-gaps-chromium/desktop-usage-rates.png": "6f74faf3b2c169e2990c8fb583a4a9ffcec09b8f6de969bfce2f381ff783d4e7",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--debed-d-touch-with-a-coverage-gap-mobile-chrome/phone-usage-range.png": "caeae012b78de8b5d8565118c0d39c4ce4e65bccc2576ec554c4ec38d823ae91",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/desktop-stats-overview-copy-button.png": "a3d98baf2925872004b6fd1ab82c217d19814c8b40a667181583932824643a11",
      "~/.cache/kdev-control/runs/ownership-3ff2/partial-cost-e2e-current-output/phone-final/layout-mobile-stats-usage--754be-ats-fully-visible-at-393-px-mobile-chrome/phone-stats-overview-copy-button.png": "3043168d0554f9a40ab71df40a2e9ceeac5d3ce1cc19f00c17e24b1fcb359cae"
    },
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run '^TestUsageOwnership(Postgres)?PublicationMovesClaimsAndRetainsCompleteHistory$' with disposable postgres:16 and postgres:18.6"
    ]
  }
]
```
