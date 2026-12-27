---
id: "01-compact-control-payloads"
specification_version: 1
title: "Compact background work and descriptive control payloads"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-001
  - REQ-PLATFORM-DELIVERY-RETENTION-005
  - REQ-PLATFORM-DELIVERY-RETENTION-006
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-001.1
  - AC-PLATFORM-DELIVERY-RETENTION-001.2
  - AC-PLATFORM-DELIVERY-RETENTION-005.7
  - AC-PLATFORM-DELIVERY-RETENTION-006.6
system_design:
  - ../../specs/platform/system-design/delivery-stream-storage.md
---

# Task 01: Compact background work and descriptive control payloads

## Summary

Make projected `background_work_updated` payloads eligible for retention. Limit
accounting detection so that model catalogs, MCP diagnostics and the workload
capability flag no longer count as recorded usage.

## In scope

- Add `background_work_updated` to `agentDeliveryRetentionControlTypesSQL` and
  `retentionEventPayloadSupported`.
- Add `attributable_usage` to `accountingAttributionOnlyKeys`.
- Exclude the root fields listed in the
  [design](../../specs/platform/system-design/delivery-stream-storage.md#accounting-evidence-in-control-payloads)
  from detection for `session_models` and `mcp_attachment`.

## Out of scope

- Changes to event production, the agentctl journal or other protected types.

## Acceptance

1. A stream with realistic background work, model catalog and MCP payloads
   compacts and retires fully, and the preview reports the same count.
2. A payload of each type with a root `usage` object and no matching usage row
   stays protected.
3. Replay, conflict, restart and protected-boundary tests pass with the
   extended fixture.

## Test sequence

1. In `seedRetentionControls`, add a `background_work_updated` event before the
   final `message_chunk`. Keep `session_models` at index 4, which the boundary
   test uses. Populate these payloads:
   - `session_models`: models, `current_model_id`, and a catalog binding in
     `config_options`, `config_baseline_candidate` and `original_config_candidate`.
   - `mcp_attachment`: evidence and an attempt, both with a tool that has
     `estimated_tokens` and a schema property named `model`.
   - `background_work_updated`: workload output.
2. Add a `tool_update` with `normalized.background_work.capabilities` to the same
   fixture.
3. Add `TestDeliveryRetentionDescriptiveFieldsKeepUsageProtected` in a new file
   for the `usage` cases.
4. Run `TestDeliveryRetentionControlPrefix` and confirm that it fails because the
   preview stops before `session_models`.
5. Implement the change and run every command below.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/models/accounting_guard.go","apps/backend/internal/task/models/accounting_guard_test.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_accounting.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_descriptive_fields_test.go"],"scenarios":[{"id":"compact-controls","ac":["AC-PLATFORM-DELIVERY-RETENTION-001.1","AC-PLATFORM-DELIVERY-RETENTION-005.7","AC-PLATFORM-DELIVERY-RETENTION-006.6"],"owner":"01-compact-control-payloads","setup":"project realistic control payloads on SQLite and PostgreSQL","action":"run one retention batch after the replay window","expected":"every payload and receipt is removed and canonical content is unchanged","check":"TestDeliveryRetentionControl suite","surfaces":[]},{"id":"protect-usage","ac":["AC-PLATFORM-DELIVERY-RETENTION-001.2"],"owner":"01-compact-control-payloads","setup":"project the three event types with a root usage object and no usage row","action":"run one retention batch after the replay window","expected":"each payload stays stored and counts as an accounting skip","check":"TestDeliveryRetentionDescriptiveFieldsKeepUsageProtected","surfaces":[]}]}
```

## Verification

The PostgreSQL cases need an isolated test DSN. Without one they are skipped and
must be confirmed in CI. The commands are independent and can run in parallel.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/repository/sqlite -run '^TestDeliveryRetention(Control|DescriptiveFields)' -count=1 -timeout=10m)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/models -run 'Retention|Accounting|Cleanup|Payload' -count=1 -timeout=10m)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1 -timeout=10m)
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/models/accounting_guard.go`
- `apps/backend/internal/task/models/accounting_guard_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_accounting.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_descriptive_fields_test.go`

## Dependencies

None.

## Risks

- `accountingAttributionOnlyKeys` also affects cleanup snapshots. The key names a
  capability there too, and nested values stay checked.

## Parallelism

`sequential`

## Inputs

- [Retention requirements](../../specs/platform/requirements/backend-agent-delivery-retention.md).
- [Stream storage design](../../specs/platform/system-design/delivery-stream-storage.md#background-work-notifications).
- [Foreground idle precedent](../delivery-foreground-idle-retention/task-01-retire-foreground-idle.md).

## Results

RED: before the production change, `TestDeliveryRetentionControlPrefix` counted 4
of 13 receipts on SQLite and PostgreSQL 16. The background work usage case also
failed, because the unsupported type never reached the accounting check. GREEN:
the same cases passed after the change.

`sqlguard`, the broader SQLite tests, changed-file lint and the store conformance
suite on both engines also passed.

Review added tests for type scoping, tool updates, preview counts, the capability
flag and workload records. They passed on both engines. Removing the type scope
or the flag exemption made the matching tests fail.

```json
[{"id": "compact-controls", "attempt": 1, "revision": "2d07ee808dc9 plus the uncommitted change", "digest": "bf749551da385c6369372f18f21a49000d72050dc97c61c33a43e6b10033a303", "observed": "All 13 control and output receipts retired on SQLite and PostgreSQL with canonical content unchanged; replay, boundary and restart tests passed", "evidence": ["~/.cache/kdev-control/runs/issue-6202/focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/focused.log": "311933480d1ff515de13587f410532c5a6cbdbb985412a09251ee17b348abd8f"}, "verdict": "pass"}, {"id": "protect-usage", "attempt": 1, "revision": "2d07ee808dc9 plus the uncommitted change", "digest": "bf749551da385c6369372f18f21a49000d72050dc97c61c33a43e6b10033a303", "observed": "Each of the three event types with a root usage object kept its payload on both engines and counted as an accounting skip", "evidence": ["~/.cache/kdev-control/runs/issue-6202/focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/focused.log": "311933480d1ff515de13587f410532c5a6cbdbb985412a09251ee17b348abd8f"}, "verdict": "pass"}, {"id": "compact-controls", "attempt": 2, "revision": "2d07ee808dc9 plus the uncommitted change after review", "digest": "bf74680dc10b619034d70d3cc5508a61c30b82d1abcddd84d100dc4d04c23d50", "observed": "All 13 receipts retired on both engines; canonical messages, session metadata, and the workload and run records were unchanged", "evidence": ["~/.cache/kdev-control/runs/issue-6202/focused-review.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/focused-review.log": "8dbaa89e5742faabd420ea61e756e79f5944511f4b7c00ad910ac6721b47a4ec"}, "verdict": "pass", "resolution": "Attempt 1 passed; review extended the test inputs, so the checks were repeated on the new inputs"}, {"id": "protect-usage", "attempt": 2, "revision": "2d07ee808dc9 plus the uncommitted change after review", "digest": "bf74680dc10b619034d70d3cc5508a61c30b82d1abcddd84d100dc4d04c23d50", "observed": "Usage in four event types and misplaced descriptive fields stayed protected on both engines; the preview reported zero candidates", "evidence": ["~/.cache/kdev-control/runs/issue-6202/focused-review.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/focused-review.log": "8dbaa89e5742faabd420ea61e756e79f5944511f4b7c00ad910ac6721b47a4ec"}, "verdict": "pass", "resolution": "Attempt 1 passed; review extended the test inputs, so the checks were repeated on the new inputs"}, {"id": "compact-controls", "attempt": 3, "revision": "4d4084cd3195 plus the output chunk change", "digest": "a41c624c2aff2c5f6d876f62919dfd5f393630c1ff5eea1f9296fb086a873be5", "observed": "All 14 control and output receipts retired on SQLite and PostgreSQL with canonical content unchanged", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "The output chunk change edited shared inputs, so the checks were repeated on them"}, {"id": "protect-usage", "attempt": 3, "revision": "4d4084cd3195 plus the output chunk change", "digest": "a41c624c2aff2c5f6d876f62919dfd5f393630c1ff5eea1f9296fb086a873be5", "observed": "Usage in five event types and misplaced descriptive fields stayed protected on both engines", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "The output chunk change edited shared inputs, so the checks were repeated on them"}, {"id": "compact-controls", "attempt": 4, "revision": "406b7d1a859d plus the design wording change", "digest": "96d69e2cae7144c3dc5e126c17ce8da8b6256b7b066797dae168cebee98076c7", "observed": "All 14 control and output receipts retired on SQLite and PostgreSQL with canonical content unchanged", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "Only the design wording about event bus ordering changed; no code changed since the recorded run"}, {"id": "protect-usage", "attempt": 4, "revision": "406b7d1a859d plus the design wording change", "digest": "96d69e2cae7144c3dc5e126c17ce8da8b6256b7b066797dae168cebee98076c7", "observed": "Usage in five event types and misplaced descriptive fields stayed protected on both engines", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "Only the design wording about event bus ordering changed; no code changed since the recorded run"}]
```
