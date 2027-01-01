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
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    "apps/backend/cmd/usage-reconcile/main.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_hostpath_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity_test.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_index.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_reviewed_correction.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_reviewed_correction_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round3_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/office/costs/budgets.go",
    "apps/backend/internal/office/costs/budgets_test.go",
    "apps/backend/internal/office/costs/prelaunch.go",
    "apps/backend/internal/office/models/models.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/office/repository/sqlite/usage_recovery.go",
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/service.go",
    "apps/backend/internal/office/service/usage_recovery.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/native_usage_binding.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_live_acceptance_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/plugins/human_responses_audit_recovery_test.go",
    "apps/backend/internal/task/handlers/task_usage_handlers.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/usage_correction_admission.go",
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
    "apps/backend/internal/task/repository/sqlite/usage_write_staging_postgres_test.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/usage/writer_test.go",
    "apps/web/components/settings/prompts-settings-transfer.test.tsx",
    "apps/web/e2e/scripts/kubernetes-pins.test.ts",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts",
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
(cd apps/web && CI=true pnpm exec vitest run e2e/scripts/kubernetes-pins.test.ts)
python3 .github/scripts/e2e-tests-workflow-contract_test.py
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project chromium tests/chat/live-usage-recovery.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-live-usage-recovery.spec.ts'
git diff --check
```

## Files likely touched

These are the read, invalidation and test paths for this order. The integrated scenario inputs also include every contributor so upstream edits invalidate stale proof.

- `apps/backend/internal/analytics/repository/sqlite/usage_history_selection.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_test.go`
- `apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go`
- `apps/backend/internal/task/usage/writer.go`
- `apps/web/lib/ws/handlers/prompt-usage.ts`
- `.github/scripts/e2e-tests-workflow-contract_test.py`
- `apps/web/e2e/scripts/kubernetes-pins.test.ts`
- `apps/web/e2e/tests/chat/conversation-usage-helpers.ts`
- `apps/web/e2e/tests/chat/live-usage-recovery.spec.ts`
- `apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts`
- `apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts`
- `apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts`
- `apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go`

## Dependencies

01-acceptance, 02-counters, 03-native, 04-office, 05-repair

## Risks

Stats may count both native and imported usage.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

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
  },
  {
    "id": "sources",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "b3456015964a342a6743b48fba7b54ef6aa5d003d4893266044b7db0fb8a5ad5",
    "observed": "Round-2 correction: integrated SQLite and disposable PostgreSQL 16 tests passed with real plugin namespace import/repeat/revision, native acceptance and retention, Office obligation budget effects, reconciliation apply/undo, and selected canonical Stats source assertions after correction.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated-postgres.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated.txt": "76ea86376abd56e5ae0c73685649fd320a840fcbf344e3c324071bb568571baf",
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated-postgres.txt": "ca029d9a4873ed90fa4a9898c658819028db1b44328c35cf34acacc3fc9a33de"
    },
    "verdict": "pass",
    "resolution": "Re-ran the integrated repository proof on both engines after projection, obligation and writer corrections."
  },
  {
    "id": "workflow",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "b3456015964a342a6743b48fba7b54ef6aa5d003d4893266044b7db0fb8a5ad5",
    "observed": "Round-2 correction: simulated desktop/phone Playwright journeys passed and are explicitly labeled simulated with new captures. Separate real host desktop/phone journeys passed a committed mock-agent /with-usage turn with live session.usage_updated invalidation, visible totals before and after reload and no route substitution; the existing real plugin/Stats retention test passed selected native token and plugin cost sources. Integrated SQLite/PostgreSQL readback passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task06-round2-desktop-simulated.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-mobile-simulated.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-desktop-real.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-mobile-real.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-stats-plugin.txt",
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated.txt",
      "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-real.png",
      "docs/plans/live-usage-recovery/evidence/task06-r2-phone-real.png",
      "docs/plans/live-usage-recovery/evidence/task06-r2-stats-plugin.png"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task06-round2-desktop-simulated.txt": "1744a0495dba4aa7969ddc644ec626f6a7c9fd187cd18aa99ea543d45516a251",
      "docs/plans/live-usage-recovery/evidence/task06-round2-mobile-simulated.txt": "5d947bda403c2b2deee7407c146e5d0c6df512e412506a761e8ca3de8e0e51db",
      "docs/plans/live-usage-recovery/evidence/task06-round2-desktop-real.txt": "82a7b3ca4bb357e503b6cee78b91ce17a6d8062c88d003071ea0e834d946b822",
      "docs/plans/live-usage-recovery/evidence/task06-round2-mobile-real.txt": "b6b01b1223110c3c6c37c68938b757f1c93774025f9f1594c4067021a7f902b6",
      "docs/plans/live-usage-recovery/evidence/task06-round2-stats-plugin.txt": "f8b5986e7e31d14a74bfd4ff00f6badf713914208be23e9ed4e6b7a743b0f8b3",
      "docs/plans/live-usage-recovery/evidence/task06-round2-integrated.txt": "76ea86376abd56e5ae0c73685649fd320a840fcbf344e3c324071bb568571baf",
      "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-real.png": "cb767f26db9703347443208dfcd16c6dc25d6fbe17c93267efc98cedb7f3cfef",
      "docs/plans/live-usage-recovery/evidence/task06-r2-phone-real.png": "c6afeec01e374310bf45469d6ffb7c51e5eb445dd181f08f4a9a330459dd844c",
      "docs/plans/live-usage-recovery/evidence/task06-r2-stats-plugin.png": "0b979a75c0fbb6911cbd020ec8f8e276d1e4d8c85ae3a314423c1d96d7d7e707",
      "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-loading.png": "3dc123b9b26d22fbbe5318452156882504dbc54e5a117c1211b93853db6f7959",
      "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-partial.png": "a6a760a9948f7ee22314db1831462d15eae4d0d5b1af8fc5d7d378155fcf5460",
      "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-refreshed.png": "21fbc225f43e7001f3274a9d5a3faeccff6c92c410414cde62cb69b0e2178a2c",
      "docs/plans/live-usage-recovery/evidence/task06-r2-phone-loading.png": "b44dfe69c4d708a7a64fc539344128b35b68cb30c528e9c3a49d4e1fc69d5e55",
      "docs/plans/live-usage-recovery/evidence/task06-r2-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/task06-r2-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7"
    },
    "verdict": "pass",
    "resolution": "Distinguish simulated visual captures from real host proof and verify real API/DB/UI totals, invalidation, plugin/Stats source selection and reload behavior.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated desktop visual: one usage control and the existing pending message while the initial read is held.",
        "visual_verdict": "pass",
        "visual": "Simulated desktop loading popover remains legible with stable spacing and no clipped text."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-partial.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated desktop visual: partial pricing stays in one popover with the known partial status and no extra actions.",
        "visual_verdict": "pass",
        "visual": "Simulated desktop partial totals and turn summary remain aligned and readable."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated desktop visual: refreshed popover reuses the same layout and removes the partial warning after reload.",
        "visual_verdict": "pass",
        "visual": "Simulated desktop refreshed totals render cleanly after reload."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-phone-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated phone visual: mobile drawer keeps the touch-sized usage trigger and pending message.",
        "visual_verdict": "pass",
        "visual": "Simulated phone loading drawer fits the viewport with readable status text."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-phone-partial.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated phone visual: partial pricing reuses the drawer and keeps content reachable by touch.",
        "visual_verdict": "pass",
        "visual": "Simulated phone partial totals are readable without horizontal overflow."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/task06-r2-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Simulated phone visual: refreshed drawer keeps one close path and committed estimated cost after reload.",
        "visual_verdict": "pass",
        "visual": "Simulated phone refreshed totals fit the viewport with no horizontal overflow."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "208a2292bbc6fb2ab4aaf0ad8ee55a7cee43eea8551f3032231e0eab98ae55c4",
    "observed": "The preview/native overlap selects 150 tokens on SQLite and PostgreSQL 16 and 18.6. Independent collectors retained their source behavior. The same preview source passed changed-only and unchanged-read regressions.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-projection.txt": "b4f0343ea84e0957ba7c2094a7041ec2685109930bd536bbfb4b29fa67a4820d",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt": "f092efdfb7cfd763a74ad94d824280c0fb09b763994973571e77b2d479313cbd",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "workflow",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "208a2292bbc6fb2ab4aaf0ad8ee55a7cee43eea8551f3032231e0eab98ae55c4",
    "observed": "Three desktop and three phone journeys passed on the running host, including preview installation, flag isolation, explicit import, two reconciliations, canonical Stats, and conversation reload. Repository integration validated step, task, session, workflow and Office budget totals. The six loading, partial and refreshed captures use simulated responses.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-projection.txt": "b4f0343ea84e0957ba7c2094a7041ec2685109930bd536bbfb4b29fa67a4820d",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "18145351a7bc0ac0be43ca41bdab84dca0a0bb0308a7e5a978fb4ec39aa880b4",
    "observed": "Native and preview sources selected a single contribution. Corrected retained usage published through analytics, including add, move, and undo on both engines.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "workflow",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "18145351a7bc0ac0be43ca41bdab84dca0a0bb0308a7e5a978fb4ec39aa880b4",
    "observed": "The SQLite and PostgreSQL integration exercised plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The previous branch revision supplies the desktop and phone captures and readback. The six status captures used simulated responses.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "120c9c94409a7f1199dd1311b4947d686b84b3e7650fbba58997426c138af605",
    "observed": "Native and preview sources selected a single contribution. Corrected retained usage published through analytics, including add, move, and undo on both engines. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "workflow",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "120c9c94409a7f1199dd1311b4947d686b84b3e7650fbba58997426c138af605",
    "observed": "The SQLite and PostgreSQL integration exercised plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The previous branch revision supplies the desktop and phone captures and readback. The six status captures used simulated responses. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 7,
    "revision": "05ea0a5f29a7 plus Office-disabled wiring guard",
    "digest": "b13401fe5d134a5fea67bca3c2b10039c07f0b0e296c925df48ddba5a22c2cac",
    "observed": "Native and preview sources selected a single contribution. Corrected retained usage published through analytics, including add, move, and undo on both engines. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de"
    },
    "verdict": "pass",
    "resolution": "Rechecked Office-disabled construction and carried forward the prior scenario evidence."
  },
  {
    "id": "workflow",
    "attempt": 7,
    "revision": "05ea0a5f29a7 plus Office-disabled wiring guard",
    "digest": "b13401fe5d134a5fea67bca3c2b10039c07f0b0e296c925df48ddba5a22c2cac",
    "observed": "The SQLite and PostgreSQL integration exercised plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The previous branch revision supplies the desktop and phone captures and readback. The six status captures used simulated responses. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de"
    },
    "verdict": "pass",
    "resolution": "Rechecked Office-disabled construction and carried forward the prior scenario evidence.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 8,
    "revision": "f2e1561c60b0c68c8f6008678c02e218f8dae636",
    "digest": "a08b8fee7191895f72b61a838bcc9a1a783ca6c4a6541037aab2561d8ad9200f",
    "observed": "Native and preview sources selected a single contribution in temporary SQLite after integrating current main. Earlier PostgreSQL and Office retry evidence still applies to the unchanged feature code.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt": "fd43087d37920fe8e60ab34aa42b035e16d4ab4b25e3b4ed5e7038944b2586ed"
    },
    "verdict": "pass",
    "resolution": "Rechecked the focused source, workflow and Office-disabled gates after integrating main and fixing the failing CI assertion."
  },
  {
    "id": "workflow",
    "attempt": 8,
    "revision": "f2e1561c60b0c68c8f6008678c02e218f8dae636",
    "digest": "a08b8fee7191895f72b61a838bcc9a1a783ca6c4a6541037aab2561d8ad9200f",
    "observed": "The SQLite integration passed plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The older PostgreSQL result, mock-agent browser proof and simulated visual captures are carried forward. The workflow build contract accepts the GitHub-SHA version passed to Make and rejects an invalid version.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt": "fd43087d37920fe8e60ab34aa42b035e16d4ab4b25e3b4ed5e7038944b2586ed"
    },
    "verdict": "pass",
    "resolution": "Rechecked the focused source, workflow and Office-disabled gates after integrating main and fixing the failing CI assertion.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 9,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "c3ebaf7c580d84881b261b921cb4eaa00c2a9c2d60c6fcf186ffc40e59a2e47b",
    "observed": "Native and preview sources selected a single contribution in temporary SQLite after integrating current main. Earlier PostgreSQL and Office retry evidence still applies to the unchanged feature code.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt": "fd43087d37920fe8e60ab34aa42b035e16d4ab4b25e3b4ed5e7038944b2586ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the integrated SQLite workflow and source selection with the admission-fence change. Earlier scenario evidence is retained."
  },
  {
    "id": "workflow",
    "attempt": 9,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "c3ebaf7c580d84881b261b921cb4eaa00c2a9c2d60c6fcf186ffc40e59a2e47b",
    "observed": "The SQLite integration passed plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The older PostgreSQL result, mock-agent browser proof and simulated visual captures are carried forward. The workflow build contract accepts the GitHub-SHA version passed to Make and rejects an invalid version.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-kubernetes-build-identity.txt": "fd43087d37920fe8e60ab34aa42b035e16d4ab4b25e3b4ed5e7038944b2586ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the integrated SQLite workflow and source selection with the admission-fence change. Earlier scenario evidence is retained.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  },
  {
    "id": "sources",
    "attempt": 10,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "ce670a971227ac7f7bb478ed19571a27d597cd8d3047f0392e4c87bc61224e10",
    "observed": "Native and preview sources selected a single contribution in temporary SQLite after integrating current main. Earlier PostgreSQL and Office retry evidence still applies to the unchanged feature code.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged startup and usage-admission boundaries. The earlier scenario evidence is retained."
  },
  {
    "id": "workflow",
    "attempt": 10,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "ce670a971227ac7f7bb478ed19571a27d597cd8d3047f0392e4c87bc61224e10",
    "observed": "The SQLite integration passed plugin import, Office delivery, correction, and task, session, workflow and Stats totals. The older PostgreSQL result, mock-agent browser proof and simulated visual captures are carried forward. The workflow build contract accepts the GitHub-SHA version passed to Make and rejects an invalid version.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/continuation-browser.txt": "4551d39e688337deebcddfdf9d2f3cc073c741aec88caada0609c3f8bb8eb3a6",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-readback.json": "1e3b85658b71be0ecc9363cebd76dd90a1b6d437fae655eacd6ad2d347a542c8",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-desktop.png": "2eac6b1f20364a48d1770f340ede54a14437f0120c4f2d8384faa999a867f272",
      "docs/plans/live-usage-recovery/evidence/continuation-preview-stats-phone.png": "e392595f4e64a0c9a6a12e61616e37567052d7b2d1df7cb6b50803438d392319",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png": "eb96ed928a8d773567d125a00bf55f8c9da5075dc06c157ef8387d16a451aa57",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png": "f9a9dfbc4cde1ceca93fc09870522c5a37e60136307476a48402f48bf121b48c",
      "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png": "4b0cd9f6f0959a37d793f68fd42bf7394ee94181a9415d18a45651854309d0a2",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png": "d54cd9aaaa43e19e4bf6fb631b0c234d763b2ededb71ac06ee326fc6c94d0c7f",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png": "3ca0b75ab27f32673d8d53a9b3140fd5b0fdf8dabb33db3a7bc7898eb7c8fb0d",
      "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png": "8ffc5ffb765d0fca2232176c2be17cf5aa2206faa5c359430f97984bea0ea7b7",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged startup and usage-admission boundaries. The earlier scenario evidence is retained.",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The pending text and session heading have clear hierarchy in the anchored popover."
      },
      "desktop/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "Amounts align at the right and the partial notice is legible above the scroll region."
      },
      "desktop/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-desktop-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and breakdown remain aligned, with the longer ledger section scrollable."
      },
      "phone/loading": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-loading.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The pending status and close controls are visible as soon as the panel opens.",
        "visual": "The drawer title, pending text and both dismiss controls fit without clipping."
      },
      "phone/partial": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-partial.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The token count, amount and partial status appear together before the breakdown.",
        "visual": "The turn amount and partial status fit in the drawer and the longer details scroll."
      },
      "phone/refreshed": {
        "capture": "docs/plans/live-usage-recovery/evidence/continuation-phone-refreshed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The estimated cost and token total are visible at the top after reload.",
        "visual": "The estimate and token amount remain visible at the top of the scrollable drawer."
      }
    }
  }
]
```
