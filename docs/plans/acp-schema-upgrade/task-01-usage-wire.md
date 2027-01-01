---
id: "01-usage-wire"
specification_version: 1
title: "Decode independent usage patches"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-V2-005"]
acceptance_criteria: ["AC-AGENTS-ACP-V2-005.1"]
system_design: ["../../specs/agents/system-design/acp-v2-preview.md"]
---

# Decode independent usage patches

## Summary

Round-trip beta.6 usage fixtures through the v2 callback.

## In scope

Keep this commit group in the single fork PR. Update FORK.md and run focused SDK tests here. Verify the [eleven fork guarantees](compatibility.md#fork-checklist) with the complete S4 candidate and Kandev branch before either merge.

Use Optional counts and omit unset fields. Validate each optional field independently. Keep decimal USD, explicit zero, clears and invalid sample status distinct. Test decoder, encoder and callback order.

## Out of scope

Schema repinning. Preserve malformed versus absent cost for the accounting path in 11.

## Acceptance

- Omission, null and zero remain distinct. Bad cost leaves valid counts intact and valid cost survives.

## Scenarios

```json
{"version": 1, "inputs": ["docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "usage-wire", "ac": ["AC-AGENTS-ACP-V2-005.1"], "owner": "01-usage-wire", "setup": "Full 12/100 snapshot followed by used-only, size-only, null, zero, metadata-only and malformed cost frames.", "action": "Round-trip beta.6 usage fixtures through the v2 callback.", "expected": "Omission, null and zero remain distinct. Bad cost leaves valid counts intact and valid cost survives.", "check": "(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)", "surfaces": []}]}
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

SDK PR, group S1. Start on the baseline revision.

## Risks

Changing exported counts requires the group C consumer migration.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

SDK `d8f5fe1`. Counts are optional patches and cost decodes on its own. The SDK suite passes. Unknown extra fields still fail strict decoding.
