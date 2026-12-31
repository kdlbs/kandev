---
id: "06-step-attribution"
specification_version: 1
title: "Put saved usage on its workflow step"
status: in_progress
wave: 3
depends_on: ["02-selected-usage", "05-bounded-collection"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.4
  - AC-COSTS-USAGE-CONSISTENCY-001.7
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 06-step-attribution: Put saved usage on its workflow step

## Summary

Carry negotiated message times in ownership claims, match winning claims to recorded turns, and store an exact step split beside each published aggregate. Use the split in task breakdowns and workspace workflow statistics.

## In scope

The summary and scenarios below, with focused tests.

## Out of scope

Historical import behavior, native ledger repair, new provider parsers and live user installations.

## Acceptance

- All owned scenarios pass on SQLite and disposable PostgreSQL where storage changes.
- Totals, deduplication, authorization and erasure match existing full generations.
- Older Host and plugin combinations fail safely without losing saved usage.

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
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/usage_ownership_proto.go",
    "pluginsdk/usage_ownership_validation.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_step_split_test.go",
    "apps/backend/internal/task/service/service_usage.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts",
    "docs/plans/workflow-usage-consistency/plugin-inputs.md"
  ],
  "scenarios": [
    {
      "id": "step-split",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.4",
        "AC-COSTS-USAGE-CONSISTENCY-001.7"
      ],
      "owner": "06-step-attribution",
      "setup": "One session across two steps and a revisit; task moved during a turn; undated, out-of-turn and merged usage; native metric winning selection; SQLite and PostgreSQL",
      "action": "Publish, advance the step, append usage, replay, transfer and erase; read task and workspace reports",
      "expected": "Usage lands on the stamped step and known visit; earlier step amounts stay fixed after advancing; unproved usage is Unattributed; splits equal totals to the cent fraction stored; no split is used for a native winner",
      "check": "TestUsageStepSplit on both database engines",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "step-split-ui",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.7"
      ],
      "owner": "06-step-attribution",
      "setup": "Published plugin usage for a running task in Analysis, with no native usage",
      "action": "Open Workflow usage, publish more usage, move to the next step and publish again",
      "expected": "Analysis shows its cost and keeps it; the next step shows only new cost; rows plus Unattributed equal the total",
      "check": "Workflow usage desktop and mobile specs; UI review",
      "surfaces": [
        "desktop/step-cost",
        "phone/step-cost"
      ]
    }
  ]
}
```

## Verification

Run from core root. Use synthetic data, private provider homes and disposable
PostgreSQL, never a production DSN. Repeat storage cases with
KANDEV_TEST_POSTGRES_DSN set; a skipped PostgreSQL case is not passing proof.
Named tests that do not exist yet are planned. Record sibling plugin revision,
dirty diff and source hashes. Apply the TDD test-value gate.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/task/service ./internal/task/stepusage ./internal/plugins -run 'Test.*(UsageStepSplit|WorkflowUsage|UsageOwnership)')
(cd pluginsdk && go test ./... -run 'Test.*UsageOwnership')
(cd ../kdlbs-kandev-plugin-session-cost-main && go test ./server/... -run 'Test.*Ownership')
(cd ../kdlbs-kandev-plugin-session-cost-main/reader-rs && cargo test --locked)
(cd apps/web && pnpm e2e:run -- --project=chromium e2e/tests/chat/workflow-usage.spec.ts)
(cd apps/web && pnpm e2e:run -- --project=mobile-chrome e2e/tests/chat/mobile-workflow-usage.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go`
- `pluginsdk/usage_ownership.go`
- `pluginsdk/usage_ownership_proto.go`
- `pluginsdk/usage_ownership_validation.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin.proto`
- `apps/backend/internal/plugins/host_usage_ownership.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_step_split_test.go`
- `apps/backend/internal/task/service/service_usage.go`
- `apps/backend/internal/task/stepusage/measure.go`
- `apps/web/e2e/tests/chat/workflow-usage.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts`
- `docs/plans/workflow-usage-consistency/plugin-inputs.md`

Plugin-owned paths and revision requirements: [plugin inputs](plugin-inputs.md).

## Dependencies

02-selected-usage, 05-bounded-collection

## Risks

Agent clocks or missing message times can leave usage Unattributed. Do not widen turn
boundaries to hide this; record the affected provider.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/costs/requirements/workflow-usage-consistency.md),
[design](../../specs/costs/system-design/workflow-usage-consistency.md) and existing
ownership tests. No subagents authorized.

## Resume

```json
{
  "progress": "A saved day reaches its step when all turns of the session on that day carry it.",
  "files": "apps/backend/internal/analytics/repository/sqlite/workflow_usage_attribution.go and workflow_usage_selection.go.",
  "evidence": "Attribution tests passed on SQLite and PostgreSQL 18.",
  "remaining": "Message times and the split table for days that span steps.",
  "next": "Add negotiated message times to the ownership claim with the order 05 contract change."
}
```

## Results

Stage one is implemented in core: `workflow_usage_attribution.go` assigns a saved day to
a step when every turn of the session on that day carries it. Task breakdowns and
workspace workflow statistics use the same rule.
`TestSavedPluginUsageReachesTheStepInReportAndStatistics` passes on SQLite and
PostgreSQL 18.

A day that spans steps stays Unattributed. Dividing it needs message times in the
ownership claim, which is a Host contract change. No scenario of this order is complete.

Job 2B source update: negotiated claim occurrence times feed an additive split
table keyed by scope, collector and item revision. `TestUsageStepSplit` plus
`TestOwnershipSplitCostAllocationUsesLargestRemainderStableOrder` cover step and
visit attribution, fixed earlier step values, undated/out-of-turn/merged ranges,
native-winner exclusion, largest-remainder cost allocation and erasure cleanup.
SQLite passes; PostgreSQL repeats require a DSN.
