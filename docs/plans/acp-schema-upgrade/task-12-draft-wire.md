---
id: "12-draft-wire"
specification_version: 1
title: "Decode the draft model usage update independently"
status: done
wave: 4
depends_on: ["05-preview-wire"]
plan: "plan.md"
requirements: ["REQ-COSTS-TOKEN-USAGE-006"]
acceptance_criteria: ["AC-COSTS-TOKEN-USAGE-006.1", "AC-COSTS-TOKEN-USAGE-006.4"]
system_design: ["../../specs/costs/system-design/token-usage.md"]
---

# Decode the draft model usage update independently

## Summary

Pass token_usage through the callback and ordering reader fixtures.

## In scope

Keep this commit group in the single fork PR. Update FORK.md and run focused SDK tests here. Verify the [eleven fork guarantees](compatibility.md#fork-checklist) with the complete S4 candidate and Kandev branch before either merge.

Pin draft provenance separately to 5ae7a2a5. Preserve raw unknown variants. Include the decoder in the complete SDK branch adopted in C. Kandev intake remains off until F. Keep beta.9 and v1 metadata independent.

## Out of scope

cumulativeUsage and v1 draft negotiation.

## Acceptance

- Valid usage has a typed draft variant. Malformed variants never interrupt delivery. No new v1 capability is advertised.

## Scenarios

```json
{"version": 1, "inputs": ["docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "draft-wire", "ac": ["AC-COSTS-TOKEN-USAGE-006.1", "AC-COSTS-TOKEN-USAGE-006.4"], "owner": "12-draft-wire", "setup": "Valid, null model, partial, future shape, overflow and malformed frames followed by a valid update and response.", "action": "Pass token_usage through the callback and ordering reader fixtures.", "expected": "Valid usage has a typed draft variant. Malformed variants never interrupt delivery. No new v1 capability is advertised.", "check": "(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)
```

## Files likely touched

- `../kdlbs-acp-go-sdk/FORK.md`
- `../kdlbs-acp-go-sdk/experimental/v2/updates.go`
- `../kdlbs-acp-go-sdk/experimental/v2/session_updates.go`
- `../kdlbs-acp-go-sdk/experimental/v2/client_updates_test.go`

## Dependencies

SDK PR, group S4. Requires 05-preview-wire.

## Risks

Verify disabled consumer intake leaves context and reported spend intact.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

SDK `d8f5fe1`. The decoder accepted all 7,038 real reports found in local logs, which were not copied. An unknown extra field still turns the report into an unknown update. This is deliberate.
