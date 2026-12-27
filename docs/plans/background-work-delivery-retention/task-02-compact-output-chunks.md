---
id: "02-compact-output-chunks"
specification_version: 1
title: "Compact background work output chunks"
status: done
wave: 2
depends_on: ["01-compact-control-payloads"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-001
  - REQ-PLATFORM-DELIVERY-RETENTION-005
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-001.1
  - AC-PLATFORM-DELIVERY-RETENTION-001.2
  - AC-PLATFORM-DELIVERY-RETENTION-005.7
system_design:
  - ../../specs/platform/system-design/delivery-stream-storage.md
---

# Task 02: Compact background work output chunks

## Summary

Make projected `background_work_output` payloads eligible for retention, so
that output chunks expire and no longer stop receipt retirement.

## In scope

- Add the type to `agentDeliveryRetentionOutputTypesSQL` and
  `retentionEventPayloadSupported`.
- Log a failed workload output append.

## Out of scope

- Chunk size, poll cadence and the workload output limit.

## Acceptance

1. A stream with an output chunk compacts and retires fully. The chunk text can
   contain accounting key names.
2. An output event with a root `usage` object and no usage row stays protected.
3. The workload record is unchanged by retention.

## Test sequence

1. Add an output chunk to `seedRetentionControls` and to the usage protection
   test. Run the tests and confirm that the control prefix test fails.
2. Apply the change and run the verification commands.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/event_handlers_background_work.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_descriptive_fields_test.go"],"scenarios":[{"id":"compact-output","ac":["AC-PLATFORM-DELIVERY-RETENTION-001.1","AC-PLATFORM-DELIVERY-RETENTION-005.7"],"owner":"02-compact-output-chunks","setup":"project an output chunk that quotes usage JSON on SQLite and PostgreSQL","action":"run one retention batch after the replay window","expected":"the chunk payload and receipt are removed and the workload record is unchanged","check":"TestDeliveryRetentionControl suite","surfaces":[]},{"id":"protect-output-usage","ac":["AC-PLATFORM-DELIVERY-RETENTION-001.2"],"owner":"02-compact-output-chunks","setup":"project an output event with a root usage object and no usage row","action":"run one retention batch after the replay window","expected":"the payload stays stored and counts as an accounting skip","check":"TestDeliveryRetentionDescriptiveFieldsKeepUsageProtected","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite -run 'DeliveryRetention(Control|Descriptive)|DescriptiveFields|RetentionControl' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Results

RED: with the output chunk in the fixture, the preview counted 12 of 14 receipts
on SQLite and PostgreSQL 16. GREEN: all 14 retired after the change.

```json
[{"id": "compact-output", "attempt": 1, "revision": "4d4084cd3195 plus the output chunk change", "digest": "8b8a732ee0823e8af19f6e3b2f4c21b169dc784f14c9197aee1263884d34e9e8", "observed": "The quoted-usage output chunk and its receipt were removed on both engines; the workload record was unchanged", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass"}, {"id": "protect-output-usage", "attempt": 1, "revision": "4d4084cd3195 plus the output chunk change", "digest": "8b8a732ee0823e8af19f6e3b2f4c21b169dc784f14c9197aee1263884d34e9e8", "observed": "An output event with a root usage object kept its payload on both engines and counted as an accounting skip", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass"}, {"id": "compact-output", "attempt": 2, "revision": "406b7d1a859d plus the design wording change", "digest": "c3df5367b599918fc5a274a8b617568ba40a61d91e61f181b981ea3c29ab2238", "observed": "The quoted-usage output chunk and its receipt were removed on both engines; the workload record was unchanged", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "Only the design wording about event bus ordering changed; no code changed since the recorded run"}, {"id": "protect-output-usage", "attempt": 2, "revision": "406b7d1a859d plus the design wording change", "digest": "c3df5367b599918fc5a274a8b617568ba40a61d91e61f181b981ea3c29ab2238", "observed": "An output event with a root usage object kept its payload on both engines and counted as an accounting skip", "evidence": ["~/.cache/kdev-control/runs/issue-6202/output-focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6202/output-focused.log": "37a11034f220b58f04888e01638de28d710d48ba2135b5e179e31312741cb42b"}, "verdict": "pass", "resolution": "Only the design wording about event bus ordering changed; no code changed since the recorded run"}]
```
