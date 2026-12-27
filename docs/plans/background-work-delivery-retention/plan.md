---
created: 2026-12-26
status: implemented
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-001
  - REQ-PLATFORM-DELIVERY-RETENTION-005
  - REQ-PLATFORM-DELIVERY-RETENTION-006
system_design:
  - ../../specs/platform/system-design/delivery-stream-storage.md
  - ../../specs/platform/system-design/backend-agent-delivery-retention.md
legacy_specs: []
---

# Fix plan for background work delivery retention

## Overview

Compact projected `background_work_updated` payloads after the grace period, and
stop descriptive `session_models` and `mcp_attachment` fields from pinning a
stream. [GitHub issue #6202](https://github.com/kdlbs/kandev/issues/6202) reports
about 1 GB of growth per day in one session.

The code violates `AC-PLATFORM-DELIVERY-RETENTION-001.1` and
`AC-PLATFORM-DELIVERY-RETENTION-005.7`. The requirements stay unchanged.

## Root cause

Two independent gates protect these payloads:

1. `background_work_updated` is missing from
   `agentDeliveryRetentionControlTypesSQL` and `retentionEventPayloadSupported`.
2. `agentDeliveryPayloadAccountingProven` calls `models.HasAccountingEvidence`,
   which matches key names. Descriptive fields match, no usage row can prove
   them, and the payload stays protected:

| Payload | Matching keys |
| --- | --- |
| `background_work_updated`, and `tool_update` with `normalized.background_work` | `capabilities.attributable_usage` |
| `session_models` | `model_id`, `current_model_id`, `usage_multiplier`, catalog binding `model` |
| `mcp_attachment` | `estimated_tokens`, `tool_token_estimator`, tool schema properties such as `model` |

Receipts retire as a contiguous prefix. One early `session_models` or
`mcp_attachment` payload therefore holds every later receipt in the stream.
The existing control fixture uses events without these fields, so it passes.

## Evidence

A temporary SQLite test projected one event per case and ran one retention batch
26 hours later, on `2d07ee808dc9`:

| Payload | Current code | Patch in the issue | This plan |
| --- | --- | --- | --- |
| `background_work_updated` | kept | removed | removed |
| `tool_update` with the capability flag | kept | removed | removed |
| `session_models` with models and `config_options` | kept | removed | removed |
| `session_models` with `config_baseline_candidate` | kept | kept | removed |
| `session_models` with `original_config_candidate` | kept | kept | removed |
| `mcp_attachment` with evidence | kept | kept | removed |
| `mcp_attachment` with an attempt | kept | kept | removed |
| Each of the three event types with a root `usage` object | kept | kept | kept |

With the trial change applied, the existing tests matching
`Retention|Accounting|Cleanup|Payload` passed in both affected packages. The
trial code was reverted. PostgreSQL was covered during implementation.

## Scope

### In scope

- The type lists and accounting detection for the payloads above.
- `background_work_output` chunks, which the ACP v1 Claude shell follower emits
  every few seconds, and a warning when their append fails.
- Regression coverage on SQLite and PostgreSQL.

### Out of scope

- Repeated output on the wire and in the agentctl journal. Retention bounds the
  stored copies; the grace period still holds about an hour of them.
- Event types the design protects, such as `response_attempt_reset`.
- Physical file reclamation, which follows the existing maintenance contract.

## Technical approach

- Add `background_work_updated` to both type lists, as
  [the foreground idle fix](../delivery-foreground-idle-retention/plan.md) did.
- Add `attributable_usage` to `accountingAttributionOnlyKeys`. This covers
  `tool_update` as well.
- Add one map from event type to descriptive root fields in
  `agent_delivery_retention_accounting.go`. Remove those fields from a copy of the
  payload before evidence detection and envelope parsing. The stored payload and
  its hash inputs stay unchanged.

Type-scoped root fields are the simplest safe option. Exempting `model_id` or
`estimated_tokens` globally could hide real usage in other events. Skipping the
check for whole event types could drop a `usage` object.

`background_work_output` is missing from the same two lists, so one chunk stops
receipt retirement for its stream. Add it to the output type list. The
orchestrator appends each chunk to the workload record, which keeps the last
200 KiB.

The preview, the locked batch and compaction share this function, so they stay in
agreement. The change needs no schema, index, configuration or wire update.
[Design](../../specs/platform/system-design/delivery-stream-storage.md#accounting-evidence-in-control-payloads).

## Tests

| Criteria | Evidence |
| --- | --- |
| `AC-PLATFORM-DELIVERY-RETENTION-001.1`, `005.7`, `006.6` | `TestDeliveryRetentionControlPrefix` with realistic control payloads |
| `AC-PLATFORM-DELIVERY-RETENTION-001.2` | `TestDeliveryRetentionDescriptiveFieldsKeepUsageProtected`, `TestDeliveryRetentionDescriptiveFieldsAreTypeScoped`, `TestAccountingGuardTreatsAttributableUsageAsCapability` |

## Work orders

- [x] [Task 01: Compact background work and descriptive control payloads](task-01-compact-control-payloads.md)
- [x] [Task 02: Compact background work output chunks](task-02-compact-output-chunks.md)

## Verification results

The extended fixture failed before the change on SQLite and PostgreSQL 16: the
preview counted 4 of 13 receipts and stopped before `session_models`. After the
change these checks passed:

- The focused control and usage protection tests, with `-race`, on both engines.
- The broader retention, accounting, cleanup and payload tests on SQLite.
- `sqlguard` and the race-enabled store conformance suite for all 45 stores on
  both engines. Conformance ran in parallel shards because one process
  did not finish in about ten minutes on the shared host.

Output chunks were added afterwards. The extended fixture counted 12 of 14
receipts before that change on both engines. After it, the focused tests with
`-race`, the broader retention tests, `sqlguard`, changed-file lint, the
orchestrator background work tests and store conformance passed.

## Risks

- Another protected event can still stop receipt retirement later in a stream.
  Payload cleanup does not depend on the prefix, so the reported growth still ends.
- After upgrade the backlog drains within the normal row, byte and time limits.
  SQLite reuses the freed pages; the file shrinks only after compaction.
