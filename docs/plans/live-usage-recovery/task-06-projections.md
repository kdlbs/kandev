---
id: "06-projections"
specification_version: 1
title: "Source selection and workflow readback"
status: done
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
    ".changelog/pr-6031.json",
    "apps/backend/cmd/usage-reconcile/main.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/office/costs/budgets.go",
    "apps/backend/internal/office/models/models.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/usage_recovery.go",
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/usage_recovery.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/native_usage_binding.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_live_acceptance_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_overlay.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_read.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_recovery_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_unique.go",
    "apps/backend/internal/task/repository/sqlite/usage_recovery_store.go",
    "apps/backend/internal/task/repository/sqlite/usage_spend.go",
    "apps/backend/internal/task/repository/sqlite/usage_totals.go",
    "apps/backend/internal/task/repository/sqlite/usage_write_staging.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts",
    "docs/decisions/2026-12-19-accepted-usage.md",
    "docs/public/coverage.json",
    "docs/public/index.md",
    "docs/public/meta.json",
    "docs/public/usage-reconciliation.md",
    "docs/specs/costs/requirements/conversation-usage.md",
    "docs/specs/costs/system-design/conversation-usage.md"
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
      "check": "TestLiveUsageSourceSelection and TestLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats via the Go command below. Retain sanitized output and independent before/after state.",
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
      "check": "Run TestLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats plus both managed Playwright commands below and compare captures to independent database and API readback. Review simplicity and visual quality separately.",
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

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the hashed green runs.

```json
[
  {
    "id": "sources",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 06-projections/sources",
    "observed": "Selected source and integrated workflow/preview/import/reconcile/Office/Stats proof was incomplete; mocked usage responses did not prove backend readback.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt",
      "docs/plans/live-usage-recovery/evidence/task06-red-base.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c",
      "docs/plans/live-usage-recovery/evidence/task06-red-base.txt": "d436a820bdb6ff89761737498068f2deb1e0bea24a77566f5091a950db2d042a"
    },
    "verdict": "fail"
  },
  {
    "id": "sources",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "b4a2fa509cba49a7ce39a122c1c38b1277becfaa33acda69cea40d56ecfdfd3e",
    "observed": "TestLiveUsageSourceSelection and the new TestLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats passed: plugin import, native acceptance and retention, Office obligation/key-spend, reconciliation apply/undo, workflow/task/session totals, Office budget period, and selected canonical Stats facts all matched.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated.txt",
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated-postgres.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated.txt": "bb9e017f773c940f445e042fc6f1b540b6caf5398f3c74088d1fa47740e54b38",
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated-postgres.txt": "f7c6e0110a9be1ca36a2334793e040b11163d923d6067db13ee35261f2496338"
    },
    "verdict": "pass",
    "resolution": "Add non-mocked integrated SQLite proof over task, analytics, Office and reconcile repositories, then verify selected canonical Stats and budget/task reads before and after repair/undo."
  },
  {
    "id": "workflow",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 06-projections/workflow",
    "observed": "Workflow scenario relied on response mocks without integrated Office/Stats/reconcile proof and lacked review-correction captures.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt",
      "docs/plans/live-usage-recovery/evidence/task06-red-base.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c",
      "docs/plans/live-usage-recovery/evidence/task06-red-base.txt": "d436a820bdb6ff89761737498068f2deb1e0bea24a77566f5091a950db2d042a"
    },
    "verdict": "fail"
  },
  {
    "id": "workflow",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "b4a2fa509cba49a7ce39a122c1c38b1277becfaa33acda69cea40d56ecfdfd3e",
    "observed": "Desktop chromium and mobile-chrome Playwright journeys passed with loading, partial, and refreshed captures; the integrated Go test verified workflow step, session, task, Office budget and selected Stats totals against accepted data, and review verdicts cover every desktop and phone surface.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task06-desktop-e2e.txt",
      "docs/plans/live-usage-recovery/evidence/task06-mobile-e2e.txt",
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task06-desktop-e2e.txt": "a89036ca56f984f946e07a9ef1d1c256d4b96f892fbe9abbd59580fe89ff6161",
      "docs/plans/live-usage-recovery/evidence/task06-mobile-e2e.txt": "f45516908de9b1ed87c3d04f12eabf3961784dde44ee920b408511a8af7a38c3",
      "docs/plans/live-usage-recovery/evidence/task06-sources-integrated.txt": "bb9e017f773c940f445e042fc6f1b540b6caf5398f3c74088d1fa47740e54b38",
      "docs/plans/live-usage-recovery/evidence/task06-desktop-loading.png": "5db97051af8fbd0a6eeacb8a5c7151916d9153190c5128ede032b05aabc6d714",
      "docs/plans/live-usage-recovery/evidence/task06-desktop-partial.png": "639573c8dcb1a47e6c17ea12627a43367426e06b3ad7e25aeabf558f1eaf2811",
      "docs/plans/live-usage-recovery/evidence/task06-desktop-refreshed.png": "2afe7c8a8542ee300790cb5469e4e4a9b0ca829bd9c6abea0c11a8d8576fb194",
      "docs/plans/live-usage-recovery/evidence/task06-phone-loading.png": "b44dfe69c4d708a7a64fc539344128b35b68cb30c528e9c3a49d4e1fc69d5e55",
      "docs/plans/live-usage-recovery/evidence/task06-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/task06-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7"
    },
    "verdict": "pass",
    "resolution": "Run both managed Playwright journeys with fresh captures, add integrated workflow/preview/import/reconcile/Office/Stats proof, and review each surface separately.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover keeps one usage control and shows the existing pending message while the first read is held.",
        "visual_verdict": "pass",
        "visual": "Desktop loading state is legible with stable spacing and no clipped text."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-desktop-partial.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial pricing keeps one popover and surfaces the known partial status without extra actions.",
        "visual_verdict": "pass",
        "visual": "Desktop partial totals and turn summary remain aligned and readable."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The refreshed view reuses the same popover and shows committed estimated cost without a partial warning.",
        "visual_verdict": "pass",
        "visual": "Desktop refreshed totals render cleanly after reload."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The mobile drawer keeps the usage trigger at touch size and shows the existing pending message.",
        "visual_verdict": "pass",
        "visual": "Phone loading drawer fits the viewport with readable status text."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-phone-partial.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial pricing reuses the drawer and keeps all content reachable by touch.",
        "visual_verdict": "pass",
        "visual": "Phone partial totals are readable without horizontal overflow."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The refreshed drawer keeps one close path and shows committed estimated cost after reload.",
        "visual_verdict": "pass",
        "visual": "Phone refreshed totals fit the viewport with no horizontal overflow."
      }
    }
  }
]
```
