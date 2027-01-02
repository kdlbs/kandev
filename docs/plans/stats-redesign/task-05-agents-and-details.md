---
id: "05-agents-and-details"
specification_version: 1
title: "Add agents and the details panel"
status: done
wave: 3
depends_on:
  - "04-token-usage-page"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-EXPLORE-002
  - REQ-COSTS-USAGE-EXPLORE-003
  - REQ-COSTS-USAGE-EXPLORE-004
acceptance_criteria:
  - AC-COSTS-USAGE-EXPLORE-002.1
  - AC-COSTS-USAGE-EXPLORE-002.3
  - AC-COSTS-USAGE-EXPLORE-002.4
  - AC-COSTS-USAGE-EXPLORE-003.3
  - AC-COSTS-USAGE-EXPLORE-003.4
  - AC-COSTS-USAGE-EXPLORE-003.5
  - AC-COSTS-USAGE-EXPLORE-003.7
  - AC-COSTS-USAGE-EXPLORE-004.1
  - AC-COSTS-USAGE-EXPLORE-004.2
system_design:
  - ../../specs/costs/system-design/token-usage-exploration.md
---

# Task 05: Add agents and the details panel

## Summary

Add the Agents view and filter, and open details beside the page or in a phone sheet. Update the public guide.

## In scope

- Agents view, agent filter, agent names and the chart split by agent.
- Details for every view with lists of tasks and models, and the phone sheet.
- Chart highlight, focus return, Escape, and a text equivalent for the chart.
- `docs/public/usage-history.md` and its coverage entry.

## Out of scope

- Links that open the page with a selected entry.

## Acceptance

- Selecting Claude highlights Claude in the chart and lists its models and tasks for the same filters.
- The details surface works the same with a pointer, a keyboard and touch.
- Totals, chart, table, details and copied text follow both filters.

## UI mocks

UI-02, UI-03, UI-04 and UI-07, as described in [the plan](plan.md#ui-mocks).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/stats/token-usage-page-client.tsx",
    "apps/web/app/stats/token-usage-page-client.test.tsx",
    "apps/web/app/stats/token-usage-table.tsx",
    "apps/web/app/stats/token-usage-details.tsx",
    "apps/web/app/stats/token-usage-chart.tsx",
    "apps/web/app/stats/token-usage-data.ts",
    "apps/web/app/stats/token-usage-data.test.tsx",
    "apps/web/app/stats/token-usage-copy.ts",
    "apps/web/app/stats/token-usage-page-requests.ts",
    "apps/web/app/stats/token-usage-page-view.tsx",
    "apps/web/app/stats/token-usage-metadata.ts",
    "apps/web/app/stats/token-usage-metadata.test.ts",
    "apps/web/app/stats/token-usage-panel.tsx",
    "apps/web/app/stats/token-usage-panel.test.tsx",
    "apps/web/app/stats/usage-agent-names.ts",
    "apps/web/app/stats/usage-agent-names.test.ts",
    "apps/web/e2e/tests/layout/stats-usage-agents.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-agents.spec.ts",
    "apps/web/e2e/helpers/usage-history.ts",
    "apps/web/e2e/helpers/usage-history-browser.ts",
    "apps/web/e2e/helpers/usage-history-native.ts",
    "docs/public/usage-history.md",
    "docs/public/coverage.json",
    "apps/web/src/locales/en/stats.json",
    "apps/web/src/locales/fr/stats.json",
    "apps/web/src/locales/ja/stats.json",
    "apps/web/src/locales/ko/stats.json",
    "apps/web/src/locales/pseudo/stats.json",
    "apps/web/src/locales/pt-pt/stats.json",
    "apps/web/src/locales/zh-cn/stats.json",
    "apps/web/src/locales/zh-hk/stats.json",
    "apps/web/src/locales/zh-tw/stats.json",
    "apps/web/app/stats/token-usage-detail-lists.ts",
    "apps/web/app/stats/token-usage-chart-text.tsx",
    "apps/web/app/stats/token-usage-render.test-helpers.tsx",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "details-requests",
      "ac": [
        "AC-COSTS-USAGE-EXPLORE-003.4",
        "AC-COSTS-USAGE-EXPLORE-003.5",
        "AC-COSTS-USAGE-EXPLORE-003.7"
      ],
      "owner": "05-agents-and-details",
      "setup": "Delayed first response, failed second response, each view",
      "action": "Select one entry, then another; retry; change filter and view",
      "expected": "Only the current entry's lists appear, its own values stay, retry recovers, an unlisted entry closes",
      "check": "Vitest token-usage-panel test",
      "surfaces": []
    },
    {
      "id": "agents-journey",
      "ac": [
        "AC-COSTS-USAGE-EXPLORE-002.1",
        "AC-COSTS-USAGE-EXPLORE-002.3",
        "AC-COSTS-USAGE-EXPLORE-002.4",
        "AC-COSTS-USAGE-EXPLORE-003.3",
        "AC-COSTS-USAGE-EXPLORE-003.4",
        "AC-COSTS-USAGE-EXPLORE-004.1",
        "AC-COSTS-USAGE-EXPLORE-004.2"
      ],
      "owner": "05-agents-and-details",
      "setup": "Real usage from both Codex connection types, Claude and a deleted task, through the usage writer",
      "action": "Open Agents, select Claude, filter by Codex and a provider, copy, close with Escape, and repeat by keyboard and touch",
      "expected": "One Codex row, equal totals across views, highlight and focus return work, the sheet scrolls on its own and the page does not scroll sideways",
      "check": "Managed Playwright agents specs on desktop and phone against the real backend",
      "surfaces": [
        "desktop/agents",
        "desktop/details",
        "phone/agents",
        "phone/details"
      ]
    }
  ]
}
```

## Verification

The most likely failure is a filter that reaches the table but not the chart, details or copied text. Assert all four after one filter change, against the real backend.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/stats)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/layout/stats-usage-agents.spec.ts e2e/tests/layout/stats-usage-history.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/layout/mobile-stats-usage-agents.spec.ts e2e/tests/layout/mobile-stats-usage-history.spec.ts)
git diff --check
```

## Files likely touched

- The scenario inputs above, and the new files named in scope.

## Dependencies

[Task 04](task-04-token-usage-page.md).

## Risks

- Reports share a small number of analytics slots. Details must load after the page and stop when the selection changes.
- A removed agent has no stored name and shows its ID.

## Parallelism

`sequential`

## Inputs

- Details, Phone composition and Accessibility in the [Exploration design](../../specs/costs/system-design/token-usage-exploration.md).
- `UsageDetails` and `usageRowLabel`: content to reuse for sources and coverage.
- `buildTokenUsageCopySummary`: add the agent filter.
- `workflow-usage-filters.tsx`: the phone filter drawer pattern.
- `AvailableAgent` in `lib/types/http-agents.ts`: display names.

## Results

```json
[
  {
    "id": "details-requests",
    "observed": "The final statistics Vitest suite passed the details request lifecycle checks: delayed responses, request fencing, retry recovery, and switching filters/views without stale task or model lists.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log"
    ],
    "attempt": 1,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "c43ceb0ed0bb33c29c1fe05df1d5c7c9d0fc86c4063356252b57751ca8046bf6",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log": "b8f0f065bd201cfb5f89a843bd0335161518d6c5304e30d2b6d448a7a339ff36"
    }
  },
  {
    "id": "agents-journey",
    "observed": "The real-backend desktop and phone agent journeys passed. Codex connection variants reconcile into one row; Claude selection, provider filters, copied text, keyboard Escape, phone sheet scrolling and focus return are covered. Compared UI-02, UI-03, UI-04 and UI-07. The approved mocks are at /home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/mocks/stats-redesign/ (ui-01.png through ui-07.png and mocks.html); they remain outside the repository. The criterion requiring token breakdown categories takes precedence over the collapsed mock sample, and failed agent Models used requests have their own Retry.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log"
    ],
    "review": {
      "desktop/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent filters, model counts, totals, chart and breakdown remain visible in one page view.",
        "visual_verdict": "pass",
        "visual": "The desktop layout keeps the chart and table beside the details panel with readable labels."
      },
      "desktop/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Details place Models used, Most expensive tasks and the complete token breakdown in the shared panel.",
        "visual_verdict": "pass",
        "visual": "The selected agent details stay aligned beside the chart and table; source coverage remains available below."
      },
      "phone/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Agents view remains visible beneath a focused bottom sheet with a close control.",
        "visual_verdict": "pass",
        "visual": "The phone sheet has a clear header and contained scroll area while preserving page context."
      },
      "phone/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail sheet exposes the selected agent’s values and returns focus on close.",
        "visual_verdict": "pass",
        "visual": "The sheet’s spacing and touch controls match the phone composition in UI-04."
      }
    },
    "attempt": 1,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "c43ceb0ed0bb33c29c1fe05df1d5c7c9d0fc86c4063356252b57751ca8046bf6",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log": "e527ae2b5ee31e2c83770fd6229551acf58cee2f35af35d00d6b3a10f4cfbb8a",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log": "284f4117b522fb356f0efed2848c57bcb6fd40ca60e54890b3dffede5335e276",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png": "4e6b705f4004d509488630018f3926186dff78f12860d1d91f95aca4dae5d328",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png": "8867973fe90f500cbc72196defc684106cf8411e267ae2525b9bb1c8e7fe4fd8"
    }
  },
  {
    "id": "details-requests",
    "attempt": 2,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "75ac9b21f5f3e96e7ef3c7b271d2e505cc9acaa759542cbe2b90e245d658d3b2",
    "observed": "Reused the final web statistics log from 05:13Z after the details request lifecycle inputs. The suite passed 170 tests across 20 files, including delayed response fencing, retry recovery and filter/view switching without stale task or model lists.",
    "resolution": "Refreshed the passing implementation receipt against the amended approved plan and current work-order inputs; retained the prior attempts and used fresh or verified current evidence as stated above.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log": "b8f0f065bd201cfb5f89a843bd0335161518d6c5304e30d2b6d448a7a339ff36"
    },
    "verdict": "pass"
  },
  {
    "id": "agents-journey",
    "attempt": 2,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "75ac9b21f5f3e96e7ef3c7b271d2e505cc9acaa759542cbe2b90e245d658d3b2",
    "observed": "Reused final desktop and phone E2E logs from 05:30Z and current agent captures; they postdate the browser/native usage helper changes. Desktop passed 20 tests and phone passed 14 on the real-backend journeys. Agent grouping, aligned filters and details, keyboard Escape, phone sheet scrolling and focus return passed; the screenshots match UI-02, UI-03, UI-04 and UI-07. The approved mocks remain outside the repository at /home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/mocks/stats-redesign/.",
    "resolution": "Refreshed the passing implementation receipt against the amended approved plan and current work-order inputs; retained the prior attempts and used fresh or verified current evidence as stated above.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log": "e527ae2b5ee31e2c83770fd6229551acf58cee2f35af35d00d6b3a10f4cfbb8a",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log": "284f4117b522fb356f0efed2848c57bcb6fd40ca60e54890b3dffede5335e276",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png": "4e6b705f4004d509488630018f3926186dff78f12860d1d91f95aca4dae5d328",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png": "8867973fe90f500cbc72196defc684106cf8411e267ae2525b9bb1c8e7fe4fd8"
    },
    "verdict": "pass",
    "review": {
      "desktop/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent filters, model counts, totals, chart and breakdown remain visible in one page view.",
        "visual_verdict": "pass",
        "visual": "The desktop layout keeps the chart and table beside the details panel with readable labels."
      },
      "desktop/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Details place Models used, Most expensive tasks and the complete token breakdown in the shared panel.",
        "visual_verdict": "pass",
        "visual": "The selected agent details stay aligned beside the chart and table; source coverage remains available below."
      },
      "phone/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Agents view remains visible beneath a focused bottom sheet with a close control.",
        "visual_verdict": "pass",
        "visual": "The phone sheet has a clear header and contained scroll area while preserving page context."
      },
      "phone/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/agents-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail sheet exposes the selected agent’s values and returns focus on close.",
        "visual_verdict": "pass",
        "visual": "The sheet’s spacing and touch controls match the phone composition in UI-04."
      }
    }
  },
  {
    "id": "details-requests",
    "attempt": 3,
    "revision": "86d5c79086a2aef7c57e9b2e02617b1e3de74dec + working tree",
    "digest": "93c29985ee54c529457c99c53615aa6c8c0368a3f34f079172b4cc302e6aac3e",
    "observed": "The statistics Vitest run passed 183 tests, including detail lists, their retry and Escape handling.",
    "resolution": "Quality review after implementation changed the inputs, so this receipt uses fresh runs.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/web-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/web-vitest.log": "d550a36ee08e4bb129398baec67281bb90afec871eae0fb0401f82aee691fc8b"
    },
    "verdict": "pass"
  },
  {
    "id": "agents-journey",
    "attempt": 3,
    "revision": "86d5c79086a2aef7c57e9b2e02617b1e3de74dec + working tree",
    "digest": "93c29985ee54c529457c99c53615aa6c8c0368a3f34f079172b4cc302e6aac3e",
    "observed": "Desktop statistics E2E passed 18 tests plus 3 retention journeys, and phone E2E passed 14. The agents specs used the real backend. Views were compared with UI-03 and UI-04.",
    "resolution": "Quality review after implementation changed the inputs, so this receipt uses fresh runs.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/mobile-e2e.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-agents-sel.png": "a050a4530e7d8a825b4cae02160e5b81dfb75fc53d38dc34ee71f745fe15d634",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-models-sel.png": "323bef6c0be7b2ded81f8592665734d87e7a9a9a95fc9c7bf7d5c604c39b9c50",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-p-sheet.png": "317bd058035eef48908f24874233b41a15fe0f0bc6e9d4acf2870223e1ebbabb",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/x-agents-p.png": "f86616c10ac156de35efb4adaf50a201b28ea09f4e3159bfc4e3837fa5e687f2",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-e2e.log": "d9ec0afd631e591c82ee2cadc0853a5e29210be8c39fe055ab073737dcbad0b5",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/mobile-e2e.log": "29babc513232f627d9ca42fbe324ea46f21d816afbf9b2d2acc7e7c08d1f64ed"
    },
    "verdict": "pass",
    "review": {
      "desktop/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-agents-sel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agents show their model count beside the name.",
        "visual_verdict": "pass",
        "visual": "The chart splits by agent and highlights the selection, as in UI-03."
      },
      "desktop/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-models-sel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cost and shares lead; sources stay behind a disclosure.",
        "visual_verdict": "pass",
        "visual": "The panel stands beside chart and table and covers neither."
      },
      "phone/agents": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/x-agents-p.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each row shows name, models, tokens, cache share, cost and share.",
        "visual_verdict": "pass",
        "visual": "Rows are flat and touch sized."
      },
      "phone/details": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-p-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet has the same content as the panel.",
        "visual_verdict": "pass",
        "visual": "It scrolls on its own and keeps a visible close button."
      }
    }
  }
]
```
