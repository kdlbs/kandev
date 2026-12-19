---
id: "06-projections"
specification_version: 1
title: "Source selection and workflow readback"
status: pending
wave: 6
depends_on: ["01-acceptance","02-counters","03-native","04-office","05-repair"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
  - REQ-COSTS-CONVERSATION-USAGE-006
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.5
  - AC-COSTS-CONVERSATION-USAGE-005.4
  - AC-COSTS-CONVERSATION-USAGE-006.2
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 06: Source selection and workflow readback

## Summary

Integrate corrected effective reads and invalidation with existing analytics and conversation surfaces. Exercise the installed preview in an isolated host with synthetic files. Keep flag transitions and collector revisions independent.

## In scope

- Toggle flags independently, import explicitly, rerun reconciliation, change one source and revoke access.
- Run absent plugin, installed preview with history off, enabled collection without import, explicit import and repeat reconciliation. Interrupt, resume, repair and reload.

## Out of scope

No changes to layout, plugin packaging or release. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- One selected source per coverage group. No fabricated native rows. Unchanged payload reads zero. Changed source alone refreshed. Known partial cost and erasure fences survive.
- Inspect live composer when installed and built-in usage throughout. Inspect original step, session, task, workflow, Stats and budget totals against accepted events. Capture loading, partial pricing and refreshed totals on both viewports.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_atomicity_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_deadlock_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migration_postgres_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/new_session_usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex_test.go",
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/office/repository/sqlite/costs_test.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/budgets.go",
    "apps/backend/internal/office/repository/sqlite/cost_event_contract_postgres_test.go",
    "apps/backend/internal/office/repository/sqlite/costs_window_postgres_test.go",
    "apps/backend/internal/office/repository/sqlite/budget_claims_postgres_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/cmd/usage-reconcile/main.go",
    "docs/public/usage-reconciliation.md",
    "apps/backend/internal/analytics/repository/sqlite/usage_history.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_contributions.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_publication.go",
    "docs/public/index.md",
    "docs/public/meta.json",
    "docs/public/coverage.json",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_selection.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/web/lib/ws/handlers/prompt-usage.ts",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "sources",
      "owner": "06-projections",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.5"
      ],
      "setup": "Seed overlapping native and Tokscale observations plus child replay, missing prices and closed history",
      "action": "Toggle flags independently, import explicitly, rerun reconciliation, change one source and revoke access",
      "expected": "One selected source per coverage group. No fabricated native rows. Unchanged payload reads zero. Changed source alone refreshed. Known partial cost and erasure fences survive.",
      "check": "TestLiveUsageSourceSelection via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated"
    },
    {
      "id": "workflow",
      "owner": "06-projections",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.5",
        "AC-COSTS-CONVERSATION-USAGE-005.4",
        "AC-COSTS-CONVERSATION-USAGE-006.2"
      ],
      "setup": "Isolated Feature workflow with OpenCode implementation, Codex review, correction, renewed PR and Office budget",
      "action": "Run absent plugin, installed preview with history off, enabled collection without import, explicit import and repeat reconciliation. Interrupt, resume, repair and reload",
      "expected": "Inspect live composer when installed and built-in usage throughout. Inspect original step, session, task, workflow, Stats and budget totals against accepted events. Capture loading, partial pricing and refreshed totals on both viewports.",
      "check": "Run both managed Playwright commands below and compare captures to independent database and API readback. Review simplicity and visual quality separately.",
      "surfaces": [
        "desktop/loading",
        "desktop/partial",
        "desktop/refreshed",
        "phone/loading",
        "phone/partial",
        "phone/refreshed"
      ],
      "risk": "standard",
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Use one shared transcript and inspect selected contributions after restart.
Delay the initial usage fetch to capture the existing loading message, provide
partial pricing, then reload after successful delivery to capture refreshed
numeric totals. Check Office pending and retry through backend logs and receipt
readback. No Office delivery badge or recovered label is required. Verify
session.usage_updated invalidation for the affected sessions. Compare existing
visible totals with API and database reads, using scoped readback for dimensions
that have no separate view.

Use 1440x900 and 390x844 with temporary config and synthetic provider roots. Verify Session Cost v0.11.0-preview.1 (5a575f8) loads before claiming installed coverage. Record versions, selected source IDs as opaque handles and totals before and after each action.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/analytics/repository/sqlite -run 'TestLiveUsageSourceSelection|TestUsageOwnership')
(cd apps && pnpm install --frozen-lockfile)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project chromium tests/chat/live-usage-recovery.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-live-usage-recovery.spec.ts'
git diff --check
```

## Files likely touched

These are the read, invalidation and test paths for this order. The integrated scenario inputs also include every contributor so upstream edits invalidate stale proof.

- `apps/backend/internal/analytics/repository/sqlite/usage_history_selection.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go`
- `apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go`
- `apps/backend/internal/task/usage/writer.go`
- `apps/web/lib/ws/handlers/prompt-usage.ts`
- `apps/web/e2e/tests/chat/conversation-usage-helpers.ts`
- `apps/web/e2e/tests/chat/live-usage-recovery.spec.ts`
- `apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts`

## Dependencies

01-acceptance, 02-counters, 03-native, 04-office, 05-repair

## Risks

Stats may count both native and imported usage.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Existing source selection and invalidation integration verified with `TestLiveUsageSourceSelection`; added desktop and phone E2E specs and helper stages for loading, partial pricing and refreshed totals.
- `go test -trimpath -tags fts5 -count=1 -run 'TestLiveUsageSourceSelection|TestUsageOwnership' ./internal/analytics/repository/sqlite` passed.
- Managed Playwright journeys passed after rebuilding prebuilt backend artifacts: `scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project chromium tests/chat/live-usage-recovery.spec.ts'` (1 passed) and the `mobile-chrome` `tests/chat/mobile-live-usage-recovery.spec.ts` run (1 passed). Captures cover loading, partial pricing and refreshed totals on both viewports; no native rendering files changed.
