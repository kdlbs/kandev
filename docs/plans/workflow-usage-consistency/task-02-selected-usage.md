---
id: "02-selected-usage"
specification_version: 1
title: "Reconcile saved usage in task and workflow views"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.4
  - AC-COSTS-USAGE-CONSISTENCY-001.5
  - AC-COSTS-USAGE-CONSISTENCY-001.6
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 02-selected-usage: Reconcile saved usage in task and workflow views

## Summary

Reuse canonical per-metric contribution selection for display summaries and workflow reports. Preserve raw native APIs, correction semantics, time/turn evidence, and off-path native coverage. Add missingness, coverage and publication invalidation through the consuming views.

## In scope

The boundary and scenarios below, plus corresponding localization and focused tests.

## Out of scope

Historical import, native ledger repair, live user installations and unrelated settings.

## Acceptance

- All owned scenarios pass against current source and linked contracts.
- No duplicated usage, implicit opt-in migration or unsafe scope expansion.
- Visible outcomes use shared data and accessible desktop/phone surfaces.

## ASCII UI preview

UI-01: Desktop plus menu and panel (AC .1)
```text
[Conversation] [Workflow usage] [+]
                              Plan
                              Workflow usage
                              ...
```
Workflow usage remains selectable when already open: focus one panel. It also
opens an empty report. Place it next to Plan; spacing and icons are illustrative.

UI-02: Desktop saved usage states (AC .3-.6)
```text
Conversation | Workflow                  [Close]
Est. cost $1.22       Tokens 1.2M         Saved
Analysis             $1.22
Unattributed         $0.00
[Full breakdown]

Live estimate $1.30   Saving...
Last saved $1.22      Waiting for publication
Last saved $1.22      Could not update [Retry]
Live estimate $1.30   Tracking off; not saved
No measurement       Unavailable
Measured zero        $0.00
```
Alternative states, not simultaneous rows. Keep source/coverage visible; an
unknown step is not zero. Partial known totals retain the existing partial marker.

UI-03: Phone entry and full-height report (AC .1, .5)
```text
Task actions
[Usage]
  Conversation | Workflow
  [Full breakdown]

[Back] Workflow usage
Whole task, all time
Est. cost       $1.22
Tokens          1.2M
Agent time      3m 36s
Turns           3
Analysis        $1.22
Unattributed    $0.00
```
Reuse PhoneTaskNavigation, Usage drawer and MobileWorkflowUsage. Keep the header
fixed, body as the single vertical scroll owner, safe-area clearance and 44px
touch actions. Close the entry drawer before opening the full-height view.
Empty, preparing, partial and retry states use the same hierarchy. Returning to
desktop preserves its layout. These structural choices are required; copy and
amounts are illustrative and must be localized.

Full combined preview: [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/dto/step_usage_availability_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_native.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_preference.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_preference_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_attribution.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_metric_applicability_integration_test.go",
    "apps/web/lib/utils/workflow-usage.test.ts",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/backend/internal/task/service/service_usage.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/backend/internal/task/stepusage/evidence.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_canonical.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/task/handlers/task_usage_handlers.go",
    "apps/backend/internal/task/service/service_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection_test.go",
    "apps/web/hooks/domains/session/use-conversation-usage.ts",
    "apps/web/hooks/domains/session/use-workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.ts",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_quality.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_selection.go",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_generation.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_publication.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/task/dto/step_usage.go",
    "apps/backend/internal/task/dto/usage_totals.go",
    "apps/backend/internal/task/models/usage_totals.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/task/stepusage/input.go",
    "apps/backend/internal/task/stepusage/report.go",
    "apps/web/components/task/dockview-add-panel-items.tsx",
    "apps/web/components/task/mobile/phone-task-navigation.tsx",
    "apps/web/components/task/usage/conversation-usage-charts.tsx",
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/lib/api/domains/conversation-usage-api.test.ts",
    "apps/web/lib/api/domains/conversation-usage-api.ts",
    "apps/web/lib/types/conversation-usage.ts",
    "apps/web/lib/types/workflow-usage.ts",
    "apps/web/lib/utils/conversation-usage.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection.go",
    "apps/web/e2e/tests/chat/native-workflow-usage-fixture.ts",
    "apps/web/e2e/tests/layout/stats-workflows.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-workflows.spec.ts",
    "apps/web/e2e/helpers/usage-history-startup.ts"
  ],
  "scenarios": [
    {
      "id": "agent-and-plugin",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.4",
        "AC-COSTS-USAGE-CONSISTENCY-001.5"
      ],
      "owner": "02-selected-usage",
      "setup": "One proven transcript with native and plugin usage: equal tokens with reported cost, native fewer tokens, active turn, no native cost, zero native tokens, zero native cost with positive tokens, zero from both sources, different model labels, different provider labels, native usage outside the plugin window",
      "action": "Publish in both orders, finish the active turn, rebuild an existing projection; query both database engines",
      "expected": "Totals follow the design table, including agent-reported usage winning during an active turn; a native zero never hides a positive plugin amount; zero from both stays zero; label differences never double count; reported cost replaces a first-turn estimate when the turn ends; disjoint usage stays additive; Stats and task totals agree",
      "check": "TestSelectedWorkflowUsage agent-and-plugin cases plus existing TestUsageHistorySegments cases",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "selection-safety",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.4",
        "AC-COSTS-USAGE-CONSISTENCY-001.6"
      ],
      "owner": "02-selected-usage",
      "setup": "Native and plugin observations covering same work; distinct token/cost winners; corrections, deletion, transfer and erasure; on/off",
      "action": "Publish replacements, replay duplicates, change scope and filter; query both database engines",
      "expected": "Selected totals counted once; step plus Unattributed reconciles; native ledger unchanged; denied scopes hidden; undated usage absent from dated charts",
      "check": "TestReadSelectedTaskWorkflowUsagePublishedPlugin in workflow_usage_selection_test.go, task service integration tests; repeat on disposable PostgreSQL using KANDEV_TEST_POSTGRES_DSN",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "coverage-ui",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.4",
        "AC-COSTS-USAGE-CONSISTENCY-001.5",
        "AC-COSTS-USAGE-CONSISTENCY-001.6"
      ],
      "owner": "02-selected-usage",
      "setup": "Known zero, no events with work, partial measurement, pending publication and native-only task",
      "action": "Open Conversation/Workflow; publish update while open without reloading, republish unchanged, fail refresh, reconnect, switch tasks during response",
      "expected": "Correct availability and coverage; open views refetch after publication commit and show the new amount; unchanged publication emits no event; latest authorized publication converges; retained known values on failure",
      "check": "Workflow usage desktop/mobile specs and conversation-usage-display.test.tsx; UI review",
      "surfaces": [
        "desktop/coverage",
        "desktop/retry",
        "phone/coverage",
        "phone/retry"
      ]
    }
  ]
}
```

## Verification

Run from core root. In a fresh workspace install dependencies once with
`(cd apps && pnpm install --frozen-lockfile)`. Managed E2E must rebuild affected
inputs; do not reuse stale binaries. Use synthetic data, private provider homes,
loopback services and disposable PostgreSQL, never a production DSN. Repeat
storage cases with KANDEV_TEST_POSTGRES_DSN set to that disposable database;
a skipped PostgreSQL case is not passing proof. Read scoped instructions and
TDD test-value gate before extending tests. Newly named tests below are planned,
not existing proof. Existing tests should be extended where sufficient.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/stepusage ./internal/task/service ./internal/analytics/repository/sqlite -run 'Test.*(SelectedWorkflowUsage|WorkflowUsage|TaskWorkflowUsage|UsageCoverage|UsageHistorySegments|UsageHistoryAgentReported|SavedPluginUsage|SelectedUsage|SelectionRule)')
(cd apps/web && pnpm exec vitest run components/task/chat/conversation-usage-display.test.tsx lib/utils/workflow-usage.test.ts)
(cd apps/web && pnpm e2e:run -- --project=chromium e2e/tests/chat/workflow-usage.spec.ts)
(cd apps/web && pnpm e2e:run -- --project=mobile-chrome e2e/tests/chat/mobile-workflow-usage.spec.ts)
git diff --check
```

The most consequential failure is overlapping native and plugin usage appearing
twice after a concurrent refresh/restart. The selected-usage and installed-flow
fixtures must assert independent readback, not merely a successful response.
Also inspect source eligibility and opt-out side effects. Keep every failure,
record exact commands, test counts, dirty revisions and capture hashes. Run
focused changed-file formatting/lint and the applicable type/build checks before
handoff. Broad CI is supplementary; no required local scenario is deferred.

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/usage_history_segments_native.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_segments_quality.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_segments_selection.go`
- `apps/backend/internal/task/service/service_usage.go`
- `apps/backend/internal/task/stepusage/measure.go`
- `apps/backend/internal/task/stepusage/evidence.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_read.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_canonical.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage.go`
- `apps/backend/internal/task/handlers/task_usage_handlers.go`
- `apps/backend/internal/task/service/service_usage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection_test.go`
- `apps/web/hooks/domains/session/use-conversation-usage.ts`
- `apps/web/hooks/domains/session/use-workflow-usage.ts`
- `apps/web/lib/utils/workflow-usage.ts`
- `apps/web/components/task/chat/conversation-usage-display.tsx`
- `apps/web/components/task/chat/conversation-usage-display.test.tsx`
- `apps/web/e2e/tests/chat/workflow-usage.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts`

## Dependencies

None; independent implementation may start after explicit authorization.

## Risks

Canonical publication can lag admission. Preserve source/coverage instead of
filling gaps with zero. Plugin and core ship separately; exact package proof is
required and missing local prerequisites block affected verification.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/costs/requirements/workflow-usage-consistency.md),
[design](../../specs/costs/system-design/workflow-usage-consistency.md), existing
usage tests and the scenario source list. Add newly discovered inputs before
recording proof. No subagents authorized.

## Resume

```json
{
  "progress": "Task, conversation and workspace workflow views read one published selection. Agent-reported usage wins a session window only when it is complete; otherwise the plugin supplies it. The two are never added.",
  "files": "Selected reader and preference rule in the analytics SQLite package, task service and DTOs, web usage hooks and views, locales.",
  "evidence": "Preference, selection and attribution tests passed on SQLite and PostgreSQL 18. Desktop and phone workflow usage specs and the installed plugin scenario passed after merging main.",
  "remaining": "Filtered and dated parity with the real package, and the reference performance check.",
  "next": "Run the filter, date and performance cases of selection-safety."
}
```

## Results

`TestUsageHistoryAgentReportedAndTranscriptUsageNeverSum` covers the preference table and
fails in every case when the rule is disabled. The selected publication test reads the
same saved cost in the session summary, task workflow and workspace contributor.
The full installed Session Cost scenario, including rebuild and restart, passed on desktop
and phone. Workflow showed the saved $0.02 on the step that ran the turn.
Scenario receipts stay open until the remaining filter, date and performance cases run.

Review follow-up on 2026-12-29: fixed undated attribution, unpriced saved usage,
aggregates that overlap the range start, overlapping unreported turns, cost-only
transcripts, projection rebuild and cutover notification, and the native fallback's
pending state. Analytics, stepusage and persistence tests passed on SQLite and
PostgreSQL 18. Usage E2E passed on phone (the empty case on a focused rerun). On
desktop, seven passed; the `conversation-usage.spec.ts` popover case fails on a
lingering chart tooltip, also with the merge-base popover components.

Job 2B source update: selected summaries and workflow reports keep per-metric
selection, including agent-reported preference for a proven transcript window.
`TestUsageHistoryAgentReportedAndTranscriptUsageNeverSum` and the selected
publication tests pass on SQLite. PostgreSQL repeats (`Test*Postgres`) and the
filtered/dated real-package/performance cases remain open; no PostgreSQL DSN was
available in this worker environment.
