---
id: "01-protect-usage"
specification_version: 1
title: "Permanent usage preservation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 01: Permanent usage preservation

## Summary

Protect historical accounting even when collection is paused. Constrain the existing reducers and candidate checks to allowlisted fields.

## In scope

Constrain the existing reducers and candidate checks to allowlisted fields. Test native rows, retained projections, legacy backfill and per-event attribution with matching costs across different models. Exercise the real offline and scheduled owners on disposable SQLite fixtures.

Apply the design’s accounting guard before candidate credit and inside the mutation transaction. Preserve protected paths in result and normalized bodies, skip linked chunks on rejection and require matching durable usage proof for delivery pruning. Exercise existing owner APIs here and repeat the same accounting oracle against the integrated run in Task 03.

## Out of scope

Changing price rules or usage collection.

## Acceptance

- Cleanup must preserve every recorded event, original session and turn attribution, provider, model, time, token breakdown, reported totals, cost, currency or unit, pricing inputs and completeness. Authorized all-time totals and daily, workspace, session and model breakdowns must match the same source set exactly, without loss or double counting.
- The service must skip protected or ambiguous data, preserve conversation text, attachments, task and session identities, summaries and accounting sources, and explain aggregate skip reasons without exposing content.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/tool_payload_retention.go",
    "apps/backend/internal/system/toolretention/scan.go",
    "apps/backend/internal/system/dataretention/scan_messages.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_schema.go",
    "apps/backend/internal/maintenance/execute.go",
    "apps/backend/internal/system/cleanup/usage_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go",
    "apps/backend/internal/task/models/tool_payload_retention_test.go",
    "apps/backend/internal/task/models/accounting_guard.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_accounting.go",
    "apps/backend/internal/system/cleanup/usage_fixture_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/models/cleanup_snapshot_retention.go",
    "apps/backend/internal/task/models/turn_changes.go",
    "apps/backend/internal/task/changes/history_compaction_test.go",
    "apps/backend/internal/task/repository/turn_changes.go",
    "apps/backend/internal/task/repository/sqlite/turn_change_preservation_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_accounting_shape_test.go"
  ],
  "scenarios": [
    {
      "id": "protect-usage-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1"
      ],
      "owner": "01-protect-usage",
      "setup": "Native and imported usage, mixed models, unknown cost, cached and reasoning tokens, revisions and a task with no retained copy",
      "action": "Exercise each reducer twice with usage history enabled, disabled and mid-backfill, then restart and finish backfill",
      "expected": "Cleanup shall preserve every recorded event, original session and turn attribution, provider, model, time, token breakdown, reported totals, cost, currency or unit, pricing inputs and completeness. Authorized all-time totals and daily, workspace, session and model breakdowns shall match the same source set exactly, without loss or double counting.",
      "check": "TestAccountingParity with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "protect-usage-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2"
      ],
      "owner": "01-protect-usage",
      "setup": "Active, queued, awaiting input, recently resumed and archived tasks, a pending capture and a payload carrying unrecognized accounting evidence",
      "action": "Change eligibility after analysis and process manual, scheduled and offline batches",
      "expected": "The service shall skip protected or ambiguous data, preserve conversation text, attachments, task and session identities, summaries and accounting sources, and explain aggregate skip reasons without exposing content.",
      "check": "TestProtectedCandidates with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "protected-evidence",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2"
      ],
      "owner": "01-protect-usage",
      "setup": "A nested usage-bearing result, missing projection receipt and unrelated safe output",
      "action": "Run both reducers and delivery retirement with history off, then backfill",
      "expected": "Only safe output changes. Compare protected JSON paths and native events exactly, including missing and null fields.",
      "check": "TestProtectedCandidates",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk: A task cascade removes billing events or a metadata rewrite destroys the only unimported evidence. Capture the before and after rows, stage journal, restart and duplicate-request observations. Use synthetic data only.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1 — Native and imported usage, mixed models, unknown cost, cached and reasoning tokens, revisions and a task with no retained copy. Exercise each reducer twice with usage history enabled, disabled and mid-backfill, then restart and finish backfill. Cleanup shall preserve every recorded event, original session and turn attribution, provider, model, time, token breakdown, reported totals, cost, currency or unit, pricing inputs and completeness. Authorized all-time totals and daily, workspace, session and model breakdowns shall match the same source set exactly, without loss or double counting. Proof via TestAccountingParity with reopened SQLite state, API result and exact before/after record comparison.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2 — Active, queued, awaiting input, recently resumed and archived tasks, a pending capture and a payload carrying unrecognized accounting evidence. Change eligibility after analysis and process manual, scheduled and offline batches. The service shall skip protected or ambiguous data, preserve conversation text, attachments, task and session identities, summaries and accounting sources, and explain aggregate skip reasons without exposing content. Proof via TestProtectedCandidates with reopened SQLite state, API result and exact before/after record comparison.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2 — A nested usage-bearing result, missing projection receipt and unrelated safe output. Run both reducers and delivery retirement with history off, then backfill. Only safe output changes. Compare protected JSON paths and native events exactly, including missing and null fields. Proof via TestProtectedCandidates.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention ./internal/system/database ./internal/maintenance)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/sqlite ./internal/task/changes ./internal/system ./internal/system/backups ./internal/backendapp ./cmd/kandev)
```

## Files likely touched

- `apps/backend/internal/task/models/tool_payload_retention.go`
- `apps/backend/internal/system/toolretention/scan.go`
- `apps/backend/internal/system/dataretention/scan_messages.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_schema.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_schema.go`
- `apps/backend/internal/maintenance/execute.go`
- `apps/backend/internal/system/cleanup/usage_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go`
- `apps/backend/internal/task/models/tool_payload_retention_test.go`

## Dependencies

None

## Risks

A task cascade removes billing events or a metadata rewrite destroys the only unimported evidence.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "Permanent usage preservation". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[{"id":"protect-usage-1","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"Fresh full cleanup, model, delivery-retention and accounting-guard suites passed after the review fixes, including TestAccountingParity with reopened SQLite state and exact before/after usage parity across native/imported usage, mixed models, costs, cached/reasoning tokens, revisions and the no-retained-copy task. The new accounting shape and acronym handling checks also passed.","digest":"fa18c6c4f97d1e78f8fc05cd0bb7616c7486337f556061c2f2973056c1431b1c","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}},{"id":"protect-usage-2","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"TestProtectedCandidates and the delivery-retention suites passed with protection for active/ambiguous tasks, recent payloads, unrecognized accounting evidence and APIUsage-style nested evidence keys; accounting envelope-shape rejection returned explicit errors. Full cleanup and model suites exited 0.","digest":"fa18c6c4f97d1e78f8fc05cd0bb7616c7486337f556061c2f2973056c1431b1c","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}},{"id":"protected-evidence","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"Reducer and delivery-retirement preservation tests passed for nested usage-bearing results, missing projection receipts, APIUsage acronym keys and unrelated safe outputs, including the new accounting-envelope rejection cases and snapshot usage-evidence retention tests.","digest":"fa18c6c4f97d1e78f8fc05cd0bb7616c7486337f556061c2f2973056c1431b1c","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}}]
```

