---
id: "01-filter-github"
specification_version: 1
title: "Filter GitHub statistics by the selected range"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-STATS-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-STATS-001.1
  - AC-INTEGRATIONS-GITHUB-PR-STATS-001.2
  - AC-INTEGRATIONS-GITHUB-PR-STATS-001.3
  - AC-INTEGRATIONS-GITHUB-PR-STATS-001.4
system_design:
  - ../../specs/integrations/system-design/github-pr-statistics.md
---

# Task 01. Filter GitHub statistics

## Summary

Connect the Stats range to the GitHub request. Apply the same rolling cutoff as workspace analytics to each aggregate.

## In scope

1. Reproduce the missing range with the page test and a real SQLite controller test.
2. Share the server cutoff calculation. Preserve explicit dates and omitted ranges.
3. Pass the active range through the client. Reset the GitHub panel for each workspace and period.
4. Keep all date options visible on the phone overview.

## Out of scope

Storage, authorization, synchronization, formulas, other panels, other layout changes, new copy and new controls.

## Acceptance

- The HTTP results match the seeded workspace and cutoff for every card and daily bucket.
- A click, tap or reload shows only the current selection, including after a failure or delayed response.
- The Settings panel still sends a workspace-only request.

## ASCII UI preview

**UI-01. Stats overview, GitHub section.** [Full view](plan.md#ascii-ui-preview).
On phones the tabs and range control wrap below the title, above the scrolling content.

```text
Last Month -> Last Week -> loading -> GitHub
Desktop: Created 1    Reviewed 1    Comments 2
         CI 100%      Approval 100% Merge 3h
Phone:   Statistics              Copy Stats
         Overview    Token Usage
         [Last Week] Last Month All Time
         Created 1    Reviewed 1
         Comments 2   CI 100%
         Approval 100% Merge 3h
Both:    PRs by Day (one day)
```

The example values illustrate the selected records. Keep card order and column counts.
An empty result hides the chart. On failure, the unavailable message replaces the results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/stats_range.go",
    "apps/backend/internal/analytics/handlers/stats_handlers.go",
    "apps/backend/internal/analytics/handlers/stats_handlers_test.go",
    "apps/backend/internal/github/controller.go",
    "apps/backend/internal/github/controller_stats_test.go",
    "apps/backend/internal/github/controller_test.go",
    "apps/backend/internal/github/controller_read_endpoints_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/service_reviews.go",
    "apps/backend/internal/github/store.go",
    "apps/web/app/stats/stats-page-client.tsx",
    "apps/web/app/stats/stats-page-client.test.tsx",
    "apps/web/app/stats/stats-navigation.tsx",
    "apps/web/app/stats/stats-utils.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/components/page-shell.tsx",
    "apps/web/components/page-topbar.tsx",
    "apps/web/e2e/tests/layout/mobile-stats-nav.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/stats-token-usage-nav.spec.ts",
    "apps/web/components/github/pr-stats.tsx",
    "apps/web/components/github/pr-stats.test.tsx",
    "apps/web/components/github/github-settings.tsx",
    "apps/web/lib/api/domains/github-api.ts",
    "apps/web/lib/api/domains/stats-api.ts",
    "apps/web/lib/types/github.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/helpers/control-sizing.ts",
    "apps/web/app/globals.css",
    "apps/packages/ui/src/button.tsx",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/layout/stats-github-range-helpers.ts",
    "apps/web/e2e/tests/layout/stats-github-range.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-github-range.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-resume-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "github-window",
      "owner": "01-filter-github",
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-STATS-001.1", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.2", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.4"],
      "setup": "Use setupControllerStoreTest with records aged 2, 14 and 45 days and a recent record in another workspace.",
      "action": "Read GitHub stats for week, month, all, omitted range and explicit dates.",
      "expected": "The first four reads include 1, 2, 3 and 3 records respectively. All aggregates and daily buckets exclude the other workspace. Explicit bounds retain their meaning.",
      "check": "Run the focused Go command. Save the HTTP and aggregate assertion results.",
      "surfaces": []
    },
    {
      "id": "github-selection",
      "owner": "01-filter-github",
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-STATS-001.1", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.3", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.4"],
      "setup": "Render the real panel in Stats with controlled requests. Also mount the panel with Settings props.",
      "action": "Change the selected range and workspace. Complete older reads last. Inspect the Settings request.",
      "expected": "Only the latest result survives. Settings sends only workspace_id. Invalid page ranges use month.",
      "check": "Run the focused Vitest command. Retain the request and response ordering assertions.",
      "surfaces": []
    },
    {
      "id": "github-range-journey",
      "owner": "01-filter-github",
      "verification_kind": "simulated",
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-STATS-001.1", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.2", "AC-INTEGRATIONS-GITHUB-PR-STATS-001.3"],
      "setup": "Open Stats in the fixture workspace. Intercept GitHub stats only and return distinct responses by range.",
      "action": "Select Last Week, reload, select All Time and return to Last Month. Exercise pending, empty and failed reads and recover.",
      "expected": "All three options fit on phones before interaction. The selected control, workspace request, all six values and daily series agree. Pending, empty and failed states hide previous results. The next selection restores matching data.",
      "check": "Run both Playwright commands and inspect UI-01 captures for each state.",
      "surfaces": ["desktop/month","desktop/week","desktop/all","desktop/loading","desktop/empty","desktop/error","desktop/recovered","phone/month","phone/week","phone/all","phone/loading","phone/empty","phone/error","phone/recovered"]
    }
  ]
}
```

## Verification

1. Run the new focused tests before the fix. Expect the page request to omit the period
   and the week HTTP request to return three records. Retain the first failures.
2. For `github-window`, vary comments, check results, review state and merge durations.
   Assert each aggregate independently. Check the exact inclusive start with a fixed instant
   and a record just before it. Keep malformed-date and analytics default tests passing.
3. For `github-selection`, resolve an obsolete success and rejection after a newer success.
   Check the selected values after both completions. Preserve existing Copy Stats tests.
4. For `github-range-journey`, arm an HTTP wait before each action. Check the workspace and range.
   Check the full date control before taps and after selection. Check 320, 360, 390, 768, 820 and 1024 px widths. Hold one response to inspect loading.
   Check chart dates and bar counts as well as cards. Check empty, failure and recovery with distinct responses.
5. Inspect each capture using the [UI review](../../../.agents/skills/qa/references/ui-review.md).
   Record focus, tap reachability, clipping, simplicity and visual quality per viewport.
   Keep current logs and captures in a private run directory. No live GitHub account is necessary.

The highest risk is the active range above stale totals. A changed URL alone cannot demonstrate success.
Use distinct totals across ranges and release older requests last.

Run from the repository root. Install dependencies before the first web command.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/handlers ./internal/github -run 'TestParseStatsRange|TestController_GetStats' -count=1 -v)
(cd apps/web && pnpm test app/stats/stats-page-client.test.tsx components/github/pr-stats.test.tsx)
bash scripts/lint-go-changed apps/backend/internal/analytics/stats_range.go apps/backend/internal/analytics/handlers/stats_handlers.go apps/backend/internal/github/controller.go apps/backend/internal/github/controller_stats_test.go
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings app/stats/stats-navigation.tsx app/stats/stats-page-client{,.test}.tsx components/github/pr-stats{,.test}.tsx lib/api/domains/github-api.ts e2e/tests/layout/*stats-github-range*.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/layout/stats-github-range.spec.ts tests/layout/stats-token-usage-nav.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --no-build --project mobile-chrome tests/layout/mobile-stats-github-range.spec.ts tests/layout/mobile-stats-nav.spec.ts tests/layout/mobile-stats-usage-history.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
git status --short -- docs/plans/stats-github-range
```

The mobile recovery test also failed in CI. Check that the mock agent delays
only the startup that the test cancels. Repeat the touch retry without test retries.

```bash
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/session/mobile-session-resume-recovery.spec.ts -- --retries=0 --grep 'cancel fences the delayed startup before a touch retry' --repeat-each=3
```

## Files likely touched

- Backend analytics range helper and handler, GitHub controller and controller test.
- Web Stats client, GitHub panel, GitHub API client and the two component tests.
- Desktop and mobile Playwright specs and their shared helper. The scenario inputs list exact paths.

## Dependencies

None.

## Risks

Date-only conversion loses precision. A default range on the shared component changes Settings.
Test the legacy path independently of the Stats page.

## Parallelism

Sequential.

## Inputs

- [Requirements](../../specs/integrations/requirements/github-pr-statistics.md) and [design](../../specs/integrations/system-design/github-pr-statistics.md).
- Reuse the Stats calendar tests for route fixtures and the existing controller store for HTTP coverage.

## Results

The commands in Verification ran against the working tree at the revision below.
The browser checks used simulated GitHub responses. The HTTP tests used SQLite.
The first phone review identified clipping. The follow-up checks cover the header and results.

```json
[
  {
    "id": "github-window",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b2a328d27211567ccf7679e877c2ccc19069e66103b56299e7ec6b8e87aef9e",
    "observed": "Before the fix, week and month returned all three records. Both records around the exact cutoff passed the filter.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/red-go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/red-go-edge.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/red-go.txt": "36b7b9b27282504165c3926413e534f82228c0cd193c347c1289303d8e0c163c",
      "~/.cache/kdev-control/runs/stats-971b53bd/red-go-edge.txt": "45e9e2e565f510ec7b236731049c98c4a028cffe6a20dc18a4c7dbc6ce61dc11"
    }
  },
  {
    "id": "github-window",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b55be3ef8dd5fba7b73cc1dd9a50bc629fcf8acf4ccfff8530e9a2d58804b41",
    "observed": "SQLite returned one, two and three records for week, month and all. Every aggregate, explicit dates, omitted range and inclusive cutoff passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/lintgo.txt"
    ],
    "verdict": "pass",
    "resolution": "Use the shared UTC calculation when explicit dates are absent.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/go.txt": "b0d58c6868d513db6d54765b10e2a1d31eb0ded844135e55f2cfedd3c26ba2fa",
      "~/.cache/kdev-control/runs/stats-971b53bd/lintgo.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "github-selection",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b2a328d27211567ccf7679e877c2ccc19069e66103b56299e7ec6b8e87aef9e",
    "observed": "The page sent only workspace_id. The test expected the default month range.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/red-web.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/red-web.txt": "e4faef7eb3c76949ac2d7f68a6cfb624e46aa90a56c2eb5e8949c4adc1bb6594"
    }
  },
  {
    "id": "github-selection",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b55be3ef8dd5fba7b73cc1dd9a50bc629fcf8acf4ccfff8530e9a2d58804b41",
    "observed": "Six tests passed. Obsolete success and failure left the latest workspace results intact. Settings requested only the workspace.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/web.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/lintweb.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/types.txt"
    ],
    "verdict": "pass",
    "resolution": "Pass the active range through the panel and key it by selection. Separate the range test from the recovery suite to satisfy lint.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/web.txt": "5cf56ee2274c5e96067b8cb7c6f8a908646d3deb92fefdd1cdf5f2ea67c8e57c",
      "~/.cache/kdev-control/runs/stats-971b53bd/lintweb.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/stats-971b53bd/types.txt": "b91d396eda892b5898e7abbb833faaaaef26e37e31fa202e654760f1315f1956"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b2a328d27211567ccf7679e877c2ccc19069e66103b56299e7ec6b8e87aef9e",
    "observed": "Chromium selected Last Month while the GitHub request omitted range.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/red-e2e.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/setup.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/setup2.txt"
    ],
    "verdict": "fail",
    "proof_kind": "simulated",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/red-e2e.txt": "895b8f71e2992529779e846407bd1f5932bd565af05952064ae918d4295c624a",
      "~/.cache/kdev-control/runs/stats-971b53bd/setup.txt": "fa469a2774436e519001bb7426a05b58c1c1d192a72318075e593d6fba70436c",
      "~/.cache/kdev-control/runs/stats-971b53bd/setup2.txt": "6a318f135f6b9a800f6183f6262df3fade3a8a4b02e11afa753a2cce6cb3230b"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "5b55be3ef8dd5fba7b73cc1dd9a50bc629fcf8acf4ccfff8530e9a2d58804b41",
    "observed": "Chromium and Pixel 5 emulation each passed one scenario. The six cards and chart followed each selection, reload and recovery. Desktop clicks retained focus. Phone taps changed the range.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Run the fixture without inherited Kandev settings and with local Chromium libraries. Serialize the range for Stats reads.",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Two bars match two created records. All six cards align in three columns."
      },
      "desktop/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "One bar fills the chart and both endpoints show the same date. All six cards align in three columns."
      },
      "desktop/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. Selecting All Time restores the older records.",
        "visual_verdict": "pass",
        "visual": "Three bars and the oldest date return. All six cards align in three columns."
      },
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop Chromium. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two bars and the matching totals replace the fallback. All six cards align in three columns."
      },
      "phone/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Two bars match two created records. The two-column grid fits. The heading meets the top bar at this scroll offset."
      },
      "phone/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "One bar fills the chart and both endpoints show the same date. The two-column grid fits. The heading meets the top bar at this scroll offset."
      },
      "phone/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. Selecting All Time restores the older records.",
        "visual_verdict": "pass",
        "visual": "Three bars and the oldest date return. The existing header partly clips All Time, but the tap succeeds. The two-column grid fits. The heading meets the top bar at this scroll offset."
      },
      "phone/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pixel 5 emulation. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two bars and the matching totals replace the fallback. The two-column grid fits. The heading meets the top bar at this scroll offset."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop.txt": "52a003ec5c63621bfdfc5795914f44bea92b81b3b9381e235457bdfa65df35e3",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone.txt": "3380f59db9b54e026f85006c9f9828f81bc592076de268763f93b62dbc89270e",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-month.png": "a6e2ebfcc319a3ae932aefcdcf4c18005466fadb11770a77b15744710d393007",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-week.png": "6d2adbb75f8ec59a6d4eab64afb1eeaa9ce5374ccbc007a88a5888aef35a3dfd",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-all.png": "6637ea6a75de17c5a5e69fd42c84aab6d9d94ba018c46a598bc43c25b5fb47f0",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-loading.png": "82ee64d4895a6712fe58a977bc2d7b3d833648d0813afa0c6ba1cf2d7bb09984",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-empty.png": "a431fb7a8f3200b41385eedcce0d3bf0652687bd557bdb73070d56755b60ac16",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-error.png": "ba9de4c909f332188f659efdd75e58a400cfd447f2eb8c039ce1cd414d7e622a",
      "~/.cache/kdev-control/runs/stats-971b53bd/desktop-recovered.png": "555d37b528a019d0b8752636aef812778372f2348abde34d9c6dc1954219d2c2",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-month.png": "5f8b8cf5062241cd0b924e774969aaed0b445838061d32a49f5bc5ad6032c643",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-week.png": "6baca86e73dee3655d17f8e087486ee9624e622e512435e14f5a467e70998b94",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-all.png": "06aeea6c462bc21cb03dcd1976fad65d86244d08025e98a5061a579409a00835",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-loading.png": "634c6078186365c418d98b8addbc6c0fd635a95e93040e76b22dda8e8874c41a",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-empty.png": "644f1071d233236654996d3a8fc7a7399cb5469a08abbf3c2c9745c79bb9c348",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-error.png": "e3924c3576cc5e056a04b5af75e1aed6bf6904f6aa65c12f893c2e8a76bf48f7",
      "~/.cache/kdev-control/runs/stats-971b53bd/phone-recovered.png": "58f36e973c2e1efad69333015643fbe37c5821561fbfb26fd20b0cc8dc2e3617"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "76cb40f7fea76320e29c00c308a9ede8e9f606285357eb89dfb72b4e6b1210e6",
    "observed": "Only 73.6% of the date group was visible before the first tap.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/red.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/ratio.txt"
    ],
    "verdict": "fail",
    "resolution": "Check viewport containment before interaction to reproduce the header finding.",
    "proof_kind": "simulated",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/red.txt": "b73676876b1cc9b73336e51bbfee1fb2aa43024e19fc30208c1ffe0089e54d01",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/ratio.txt": "48ccaa344a5b476a4d9475aff66ce6896a66162a18036c8d9332759a15925236"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 4,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "127619734ecc3dd41f9c47b0c088d2b2e8a1a19295fb63ecd9a36f08769b8535",
    "observed": "The date labels fit. The top border displaced half a pixel of the Copy Stats target.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/phone.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/copy.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/phone-all.png"
    ],
    "verdict": "fail",
    "resolution": "Move the tabs and date controls below the title and check Copy Stats too.",
    "proof_kind": "simulated",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/phone.txt": "44dba514cf841692273b8e6b08202eba69b8132b3f36245588a42c94f474d2e8",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/copy.txt": "2700d45fc239ec9523310adba63001c3bfdae1dc1ad78f2c30c782fda5bd1f32",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/first/phone-all.png": "65b7b847d35eaba10f6f8c4fd70340472958dbdd8b2f8a132a97723faac8e450"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 5,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "e638587000143ec05aea67d633f462f82f52fe4d707960fb4ea93809716a91d9",
    "observed": "Moving the divider below the controls fixed phone widths. With the sidebar at 768 px, only 6.6% of Copy Stats was visible.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/red.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/copy.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/probe-768.png",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/probe-820.png"
    ],
    "verdict": "fail",
    "resolution": "Extend the geometry check to the sidebar breakpoint.",
    "proof_kind": "simulated",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/red.txt": "960fa7e68fff0bee41e472ec38f23f8fa74a4946c5d5d3c8c2c99e2dbb7d9336",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/copy.txt": "caf3fc9bc1e7797f7c596d2c5ca005bea7c4adacedfd0bb28e40d4915e53e5cd",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/probe-768.png": "cd0c0e8de60525833167232c3f2de31529e6b5865235bccd3ef4ac7a0adbd704",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/compact/probe-820.png": "8c87f2a0ee815f04acfd40be459ebefafbcd93e2c6cfbcb44f99805b21f4da6c"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 6,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "f0bd6517a3f97221433987642a63f08715d305a5215f34d4e84170752b14c611",
    "observed": "Phone and compact widths passed. An extra check at 1024 px found the top half pixel of the touch target outside the browser.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/probe.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/copy.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/phone.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/fixture.txt"
    ],
    "verdict": "fail",
    "resolution": "Use the compact arrangement through 1023 px. Run the same build with a fresh fixture after setup returned a missing workspace error.",
    "proof_kind": "simulated",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/probe.txt": "f69f3dead5ec11f005bbd349b46b057b048ef68c6b1ec1fbc572bde1b0ef66fc",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/copy.txt": "3191bf1d39dbed05b94d23f096f6f79477d63402a725c825d66fec33def2756f",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/phone.txt": "f9fe977e350fbc9fd48aa9340ef3a8fb0c7342d0d80eea87cce28304da20543c",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/tablet/desktop.txt": "1f877940c297d47960ba7445c98d9be3fb54b8460d204d6ea5e5ba71bd279db7",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/fixture.txt": "9f6a5d7516243f3b177b9a9b518cfa44af8581dbc0da0b7e4e2b412f0a7dfd41"
    }
  },
  {
    "id": "github-window",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "602637c0049667ca4848e6994eb8e52d0ce339fe89def0977e9a361ec40d78b9",
    "observed": "Both Go packages passed. The inclusive cutoff, workspace isolation and legacy requests still pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/lintgo.txt"
    ],
    "verdict": "pass",
    "resolution": "Recheck the shared input set after the phone layout change.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/go.txt": "eba77f821d21881c3efc3dfa405793e742be690d92e6c0634e5323dc45a466bf",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/lintgo.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "github-selection",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "602637c0049667ca4848e6994eb8e52d0ce339fe89def0977e9a361ec40d78b9",
    "observed": "Six tests passed. The Stats range, workspace and Settings request checks still pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/web.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/lintweb.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/types.txt"
    ],
    "verdict": "pass",
    "resolution": "Retain one set of controls and the existing state and callbacks.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/web.txt": "f7c4867868d66ab0a933e8fa56d3500d470caa0f1cd2c47a6072c98494e7041a",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/lintweb.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/types.txt": "8dbb11659bbb0ca28a226953108bb8b599d1b05c6efe8bf716056819406c2f33"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 7,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "digest": "602637c0049667ca4848e6994eb8e52d0ce339fe89def0977e9a361ec40d78b9",
    "observed": "Four browser tests passed. The full range control stayed visible across all states. All three touch targets and Copy Stats fit at 320, 360, 390, 768, 820 and 1024 px. Desktop clicks retained focus. Navigation, taps, reload, cards and daily series passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-1024.png",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-320.png",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-fr.png",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-768.png",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-820.png"
    ],
    "verdict": "pass",
    "resolution": "Keep the controls below the title until full desktop width. Use the existing phone action style and let the top bar grow to include the full touch targets on tablets.",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. All six cards align in three columns above the daily bars."
      },
      "desktop/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. All six cards align in three columns above the daily bars."
      },
      "desktop/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. All six cards align in three columns above the daily bars."
      },
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. All six cards align in three columns above the daily bars."
      },
      "phone/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub. The title row and all date labels fit."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h. The title row and all date labels fit."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload. The title row and all date labels fit."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop.txt": "a0b7100183c7f9ccb52f805dd7552dd5244be211cbc64dc3c5bf6bb4b88955dd",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone.txt": "54aec49ec8108665ee1b528fb1312d1fd6976f35e7390a383a8251b9a716e923",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe.txt": "a41e15627c3928bd50fa1f9920cbe5428a31559c45b5239037e70733734cb08f",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-1024.png": "ec2165c304903d42f54724130cea25d63fc2028b734299d7c259af7f60d8afb8",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-320.png": "d13c9e65757c8b665c101b11aed339926c3f494a723b5371ed65a337af6a75ad",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-fr.png": "02a29c53ad088d4d7f498e75a11106406eec8983dc8c5c0c52001c354daad0c2",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-768.png": "aae150a8ac29f8e82afacc184de3010aaddc6d6573fa04da4719203af0da7561",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/probe-820.png": "4b06fc551584fef4bc2d407dc1b0ec4b497c3dde4d9e250bfd2f571acac0718d",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-month.png": "3575d97cb846a7eabeee86a2bae3bec93c0aeed09a2c979daa9f40934ba09e16",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-week.png": "131b68d2ebfac4437cb0cfacec45fd90360312299d963bdedfe0868cfedbabce",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-all.png": "bf37c59f090de5c75f052b1a8ac94b2323c3cdb7628b9d22409ee24d4a1a0965",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-loading.png": "ba563efb45d142cb1f0759b0272e15c30a7f51ef3c8ba7a7b03960cbd0847498",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-empty.png": "e73d398e2ac433070300c4fec92c95434e5e6415969f57232b4e90c0d09ed18e",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-error.png": "46f4691811503dae7a121fb6e47ecfdf0eaa96418652212ea67154299ded5446",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/desktop-recovered.png": "528493e118237f347da29b779b2467c7f919acb7aaf761813da4e4826dd93d8b",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-month.png": "c5ba1cb497cfcb7fe73d3530e1174bc614281201bb0d51ba76ef64019494f530",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-week.png": "af5a71a403fd6f45683acd9e9ac86df348108c04bfe3ed053d6c09d00260fb38",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-all.png": "2fcc5178bff7f2d754f2d44913cf8f5545e97f688469527c3f08579f479c3942",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-loading.png": "6b93348f48d038ad811db49f1c57ff352e162436f99bbc16b15dde3bdf586306",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-empty.png": "45267f924c6fc6f83402372f07cad06ee67b560d0353a43e836b8557cbbc6a0a",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-error.png": "53b8e9257f3cf33221d97a3f095a67e1f421efd3855b8b2375dcb76f86d305cb",
      "~/.cache/kdev-control/runs/stats-971b53bd-mobile/phone-recovered.png": "b3b3cbefbd651acb260d205ff254defd906c68e9472c640bb5dc0aa578c0b0fc"
    }
  },
  {
    "id": "github-window",
    "attempt": 4,
    "revision": "6bdcabe3385e45f9b5f8205672c13aa03ab78ed3",
    "digest": "19863f016b4ea09cd2b48bb6ae8cf03f10c6f9569915b24d1a7e5af0d859846e",
    "observed": "SQLite HTTP tests passed for rolling cutoffs, daily totals, malformed dates and workspace isolation.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/lintgo.txt"
    ],
    "verdict": "pass",
    "resolution": "Recheck the integrated branch after upstream changes to Stats navigation, range styles and Copy Stats.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/go.txt": "38844a3b95c2ed11374c5bcf67084f558dec52b1c2a2e06a92e8165aaaf23589",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/lintgo.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "github-selection",
    "attempt": 4,
    "revision": "6bdcabe3385e45f9b5f8205672c13aa03ab78ed3",
    "digest": "19863f016b4ea09cd2b48bb6ae8cf03f10c6f9569915b24d1a7e5af0d859846e",
    "observed": "Six web tests passed, including disabled Copy Stats during recovery, obsolete responses and Settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/web.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/types.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/lintweb.txt"
    ],
    "verdict": "pass",
    "resolution": "Recheck the integrated branch after upstream changes to Stats navigation, range styles and Copy Stats.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/web.txt": "c833bb4b5238a997fc64bf2c9bb8dcd7db55fd63db440dd5924f72f6f089501d",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/types.txt": "8dbb11659bbb0ca28a226953108bb8b599d1b05c6efe8bf716056819406c2f33",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/lintweb.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 8,
    "revision": "6bdcabe3385e45f9b5f8205672c13aa03ab78ed3",
    "digest": "19863f016b4ea09cd2b48bb6ae8cf03f10c6f9569915b24d1a7e5af0d859846e",
    "observed": "The range and navigation journeys passed on desktop and phone after integration. The full range and Copy Stats fit through the sidebar transition. The adjacent mobile usage history suite passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Recheck the integrated branch after upstream changes to Stats navigation, range styles and Copy Stats.",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. All six cards align in three columns above the daily bars."
      },
      "desktop/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. All six cards align in three columns above the daily bars."
      },
      "desktop/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. All six cards align in three columns above the daily bars."
      },
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. All six cards align in three columns above the daily bars."
      },
      "phone/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub. The title row and all date labels fit."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h. The title row and all date labels fit."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload. The title row and all date labels fit."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop.txt": "4d2aab95c248094e322230d7f6d1f10734f7507354e5d3782c3159e1415de807",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone.txt": "932dec83fe34cdd05afb5557cd92f1ad20da6d04816c78509f588ba9856c20db",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-month.png": "3575d97cb846a7eabeee86a2bae3bec93c0aeed09a2c979daa9f40934ba09e16",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-week.png": "b88c5607403020e902bff53f3cea9518a8d34c824cf73e0f32f862909bdc11a8",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-all.png": "bf37c59f090de5c75f052b1a8ac94b2323c3cdb7628b9d22409ee24d4a1a0965",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-loading.png": "3d5037b908eaf00cfa3b1f429aeb7d5d4754aca8da6b0458f11ad9655f81d0da",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-empty.png": "e73d398e2ac433070300c4fec92c95434e5e6415969f57232b4e90c0d09ed18e",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-error.png": "46f4691811503dae7a121fb6e47ecfdf0eaa96418652212ea67154299ded5446",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/desktop-recovered.png": "6ca3ba5d79d1c191e6ab7d79479c0851a3b989995c2f5289c7af2289df66f3e7",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-month.png": "c5ba1cb497cfcb7fe73d3530e1174bc614281201bb0d51ba76ef64019494f530",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-week.png": "0dcc3b775bc7f004be50b5d74c6e8efc449f80092af85ea4427b3b032bb1b6ed",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-all.png": "2fcc5178bff7f2d754f2d44913cf8f5545e97f688469527c3f08579f479c3942",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-loading.png": "0bbf12e128e8ed9a75848f538e9c0d6890ae99a40bca305d16ab6414e739efb8",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-empty.png": "3bc9549ff39f55cc575b5056c14cb6b41bfcd8b35b3327e2d263c11074062d9a",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-error.png": "29fc3974a83d7d2ce8a97c74caa41232b0d8e33580f5cd69add1aba3ab6bacc1",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/phone-recovered.png": "b3b3cbefbd651acb260d205ff254defd906c68e9472c640bb5dc0aa578c0b0fc"
    }
  },
  {
    "id": "github-window",
    "attempt": 5,
    "revision": "701cfba34adf83f2b16c3e3ecd260d5bc67f3e53",
    "digest": "e349cf6880b03f62345ddb554d5057ab9f3766c3089142802cfebe79bf89ff38",
    "observed": "SQLite HTTP tests passed for rolling cutoffs, daily totals, malformed dates and workspace isolation.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/lintgo.txt"
    ],
    "verdict": "pass",
    "resolution": "Repeat validation after adding the scoped Git status check to the work order.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/go.txt": "f5edee0df96ff585999ecd44f6d3042f441aa5a133a915bb06f1794b2b79e307",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/lintgo.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "github-selection",
    "attempt": 5,
    "revision": "701cfba34adf83f2b16c3e3ecd260d5bc67f3e53",
    "digest": "e349cf6880b03f62345ddb554d5057ab9f3766c3089142802cfebe79bf89ff38",
    "observed": "Six web tests passed, including disabled Copy Stats during recovery, obsolete responses and Settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/web.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/types.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/lintweb.txt"
    ],
    "verdict": "pass",
    "resolution": "Repeat validation after adding the scoped Git status check to the work order.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/web.txt": "9a402f1326d7fd543f965085b284eb314a83e81fdad1a5f4b8473d4dba0885ab",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/types.txt": "8dbb11659bbb0ca28a226953108bb8b599d1b05c6efe8bf716056819406c2f33",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/lintweb.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 9,
    "revision": "701cfba34adf83f2b16c3e3ecd260d5bc67f3e53",
    "digest": "e349cf6880b03f62345ddb554d5057ab9f3766c3089142802cfebe79bf89ff38",
    "observed": "The range and navigation journeys passed on desktop and phone after integration. The full range and Copy Stats fit through the sidebar transition. The adjacent mobile usage history suite passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Repeat validation after adding the scoped Git status check to the work order.",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. All six cards align in three columns above the daily bars."
      },
      "desktop/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. All six cards align in three columns above the daily bars."
      },
      "desktop/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. All six cards align in three columns above the daily bars."
      },
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. All six cards align in three columns above the daily bars."
      },
      "phone/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub. The title row and all date labels fit."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h. The title row and all date labels fit."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload. The title row and all date labels fit."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop.txt": "e06e9b6104035bac659de5651faccaede47e81ea3bf773810447b07e6d34dd63",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone.txt": "5f9ba3ddb988048a38ff3f7b7448a365d3f6e50e4cb2bc7a563dd0e3a3e3647c",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-month.png": "3575d97cb846a7eabeee86a2bae3bec93c0aeed09a2c979daa9f40934ba09e16",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-week.png": "b88c5607403020e902bff53f3cea9518a8d34c824cf73e0f32f862909bdc11a8",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-all.png": "bf37c59f090de5c75f052b1a8ac94b2323c3cdb7628b9d22409ee24d4a1a0965",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-loading.png": "3d5037b908eaf00cfa3b1f429aeb7d5d4754aca8da6b0458f11ad9655f81d0da",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-empty.png": "e73d398e2ac433070300c4fec92c95434e5e6415969f57232b4e90c0d09ed18e",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-error.png": "46f4691811503dae7a121fb6e47ecfdf0eaa96418652212ea67154299ded5446",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/desktop-recovered.png": "78a8ee74ff8ca7d3f9c5e0296e7392d0687a1a716c3736cb5aac5c1d4c847bff",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-month.png": "c5ba1cb497cfcb7fe73d3530e1174bc614281201bb0d51ba76ef64019494f530",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-week.png": "af5a71a403fd6f45683acd9e9ac86df348108c04bfe3ed053d6c09d00260fb38",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-all.png": "2fcc5178bff7f2d754f2d44913cf8f5545e97f688469527c3f08579f479c3942",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-loading.png": "4e5bdadccb17851abd116dbdda66bbec406758dff10fae5699799e1516bc2aec",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-empty.png": "733f995ba04a29a1b4d404078a41c89bb8c82bb3e7ec3579749e0bc37dc5c688",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-error.png": "d17b86f146aa69feb8fd036e5ad23de2088fce5ec2493c140b7af61b5076854f",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/renew/phone-recovered.png": "b3b3cbefbd651acb260d205ff254defd906c68e9472c640bb5dc0aa578c0b0fc"
    }
  },
  {
    "id": "github-window",
    "attempt": 6,
    "revision": "2bc860b413fb94315e12ccd9bf44fa77b6f452aa",
    "digest": "69277bf2736d816fbecf920aa6b19bed8051539895a0eac7ffc0ceafc6bc6174",
    "observed": "SQLite HTTP tests passed for rolling cutoffs, daily totals, malformed dates and workspace isolation.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/go.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/lintgo.txt"
    ],
    "verdict": "pass",
    "resolution": "Repeat verification after isolating the simulated startup delay in the mobile session recovery test.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/go.txt": "7fcc45e3e82659f892bbfe26292386a8f0ca209d5ef106138c4f7d0fe2aa80bb",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/lintgo.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "github-selection",
    "attempt": 6,
    "revision": "2bc860b413fb94315e12ccd9bf44fa77b6f452aa",
    "digest": "69277bf2736d816fbecf920aa6b19bed8051539895a0eac7ffc0ceafc6bc6174",
    "observed": "Six web tests passed, including disabled Copy Stats during recovery, obsolete responses and Settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/web.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/types.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/lintweb.txt"
    ],
    "verdict": "pass",
    "resolution": "Repeat verification after isolating the simulated startup delay in the mobile session recovery test.",
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/web.txt": "28f933f65ecd8f646f194193e98281e9bda1b916a73e6e19e7b9ef9a18a93d9b",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/types.txt": "8dbb11659bbb0ca28a226953108bb8b599d1b05c6efe8bf716056819406c2f33",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/lintweb.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2"
    }
  },
  {
    "id": "github-range-journey",
    "attempt": 10,
    "revision": "2bc860b413fb94315e12ccd9bf44fa77b6f452aa",
    "digest": "69277bf2736d816fbecf920aa6b19bed8051539895a0eac7ffc0ceafc6bc6174",
    "observed": "The range and navigation journeys passed on desktop and phone after integration. The full range and Copy Stats fit through the sidebar transition. The adjacent mobile usage history suite passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone.txt",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/repeat.log"
    ],
    "verdict": "pass",
    "resolution": "Repeat verification after isolating the simulated startup delay in the mobile session recovery test.",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. All six cards align in three columns above the daily bars."
      },
      "desktop/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. All six cards align in three columns above the daily bars."
      },
      "desktop/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. All six cards align in three columns above the daily bars."
      },
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h."
      },
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The controls stay in the top bar. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. All six cards align in three columns above the daily bars."
      },
      "phone/month": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-month.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Default selection needs no extra input.",
        "visual_verdict": "pass",
        "visual": "Last Month is selected and the first card shows two records. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/week": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-week.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. One selection narrows results and reload preserves the choice.",
        "visual_verdict": "pass",
        "visual": "Last Week is selected with one record. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/all": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. All Time is fully visible before the tap or click.",
        "visual_verdict": "pass",
        "visual": "The final segment is selected and three records appear. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      },
      "phone/loading": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. The previous totals disappear during the request.",
        "visual_verdict": "pass",
        "visual": "The centered spinner has clear space below GitHub. The title row and all date labels fit."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. No obsolete chart remains after an empty response.",
        "visual_verdict": "pass",
        "visual": "Zero counts fit the grid. The existing duration formatter shows < 1h. The title row and all date labels fit."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. A failed read leaves the range control available.",
        "visual_verdict": "pass",
        "visual": "The existing fallback appears between GitHub and Workload. The title row and all date labels fit."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The date options remain together below the tabs. Selecting Last Month restores the panel without a separate retry.",
        "visual_verdict": "pass",
        "visual": "Two records replace the fallback. The title row and all date labels fit. The two-column grid fits above the chart, which is further down the page."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop.txt": "6537f95f22286f9795c12f3e5d6e97ce28084316bd4c5758840e8bcef431ef8b",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone.txt": "dc0c9841020db6be305b914abcdcc3854669f17fa1d2226517a81e1b2d6ae3c4",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/repeat.log": "85650d30081420dbfffaf6b26d51b5186c22adc1b8cd63bddcac02074c1c1768",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-month.png": "3575d97cb846a7eabeee86a2bae3bec93c0aeed09a2c979daa9f40934ba09e16",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-week.png": "131b68d2ebfac4437cb0cfacec45fd90360312299d963bdedfe0868cfedbabce",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-all.png": "bf37c59f090de5c75f052b1a8ac94b2323c3cdb7628b9d22409ee24d4a1a0965",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-loading.png": "ba563efb45d142cb1f0759b0272e15c30a7f51ef3c8ba7a7b03960cbd0847498",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-empty.png": "11edd50baa02f41e72fe30219c82e014a4a0ab1de1b72f6c7f5de9c982496faa",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-error.png": "1a747736b91b1a82f6f18c9ff698f61852d4145ec20a77c107c247b602ece7bd",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/desktop-recovered.png": "6ca3ba5d79d1c191e6ab7d79479c0851a3b989995c2f5289c7af2289df66f3e7",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-month.png": "c5ba1cb497cfcb7fe73d3530e1174bc614281201bb0d51ba76ef64019494f530",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-week.png": "af5a71a403fd6f45683acd9e9ac86df348108c04bfe3ed053d6c09d00260fb38",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-all.png": "2fcc5178bff7f2d754f2d44913cf8f5545e97f688469527c3f08579f479c3942",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-loading.png": "0bbf12e128e8ed9a75848f538e9c0d6890ae99a40bca305d16ab6414e739efb8",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-empty.png": "3bc9549ff39f55cc575b5056c14cb6b41bfcd8b35b3327e2d263c11074062d9a",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-error.png": "ff09c14f39da10933563ebec3810a293071cecb15337286e989ef02e83e687da",
      "~/.cache/kdev-control/runs/stats-971b53bd-pr/recovery/phone-recovered.png": "5c310ed736d171bee17515ee678f49eb2449707508991da1d6abc5ec1e213c16"
    }
  }
]
```
