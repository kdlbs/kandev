---
id: "05-preview-wire"
specification_version: 1
title: "Complete the beta.9 SDK client"
status: in_progress
wave: 3
depends_on: ["03-v1-generator"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-V2-005", "REQ-AGENTS-ACP-SESSION-EVENTS-010", "REQ-AGENTS-SESSION-AUTHENTICATION-002"]
acceptance_criteria: ["AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-ACP-SESSION-EVENTS-010.2", "AC-AGENTS-ACP-SESSION-EVENTS-010.3", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2"]
system_design: ["../../specs/agents/system-design/acp-session-events.md", "../../specs/agents/system-design/acp-v2-preview.md", "../../specs/agents/system-design/session-authentication-recovery.md"]
---

# Complete the beta.9 SDK client

## Summary

Round-trip fixtures and send authorized requests to mock peers only.

## In scope

Record pass or failure for each FORK.md section 1–11, including the consumer-side probes. Compare property types, references, nullability, constraints, union tags and required fields with the prior pin. Compare the exported Go API including generated identifiers, interfaces, aliases and struct fields. Keep API diff evidence in Results.

Keep this commit group in the single fork PR. Update FORK.md and run focused SDK tests here. Verify the [eleven fork guarantees](compatibility.md#fork-checklist) with the complete S4 candidate and Kandev branch before either merge.

Refresh artifacts and hashes. Cover all method directions, capability round trips, initial arrays, custom config, status callbacks, titles, options, session deletion and tool cancellation. Test nil handlers before parsing and invalid accounts for subscribers.

## Out of scope

Kandev deletion, cancellation controls and an agent implementation.

## Acceptance

- Every checklist item passes and each source or wire difference is explained. Unapproved removals block adoption.
- Typed operations preserve wire fields, missing callbacks are silent and cancellation acceptance remains distinct from completion.

## Scenarios

```json
{"version": 1, "inputs": ["docs/plans/acp-schema-upgrade/audit.md", "docs/plans/acp-schema-upgrade/compatibility.md"], "scenarios": [{"id": "preview-wire", "ac": ["AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-ACP-SESSION-EVENTS-010.2", "AC-AGENTS-ACP-SESSION-EVENTS-010.3", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2"], "owner": "05-preview-wire", "setup": "Beta.1 and beta.9 synthetic peers with and without optional capabilities. Compare old and candidate Go packages with the same toolchain, including the generator output.", "action": "Round-trip fixtures and send authorized requests to mock peers only.", "expected": "Typed operations preserve wire fields, missing callbacks are silent and cancellation acceptance remains distinct from completion. Every checklist item passes and each source or wire difference is explained. Unapproved removals block adoption.", "check": "(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)\n(cd ../kdlbs-acp-go-sdk && go test -trimpath -count=1 ./... && cd cmd/generate && go test -trimpath -count=1 ./internal/emit -run \"^TestGenerator_ForkCompatibility$\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)
(cd ../kdlbs-acp-go-sdk && go test -trimpath -count=1 ./... && cd cmd/generate && go test -trimpath -count=1 ./internal/emit -run "^TestGenerator_ForkCompatibility$")
```

## Files likely touched

- `docs/plans/acp-schema-upgrade/compatibility.md`
- `../kdlbs-acp-go-sdk/FORK.md`
- `../kdlbs-acp-go-sdk/schema/v2/README.md`
- `../kdlbs-acp-go-sdk/schema/v2/meta.json`
- `../kdlbs-acp-go-sdk/schema/v2/schema.json`
- `../kdlbs-acp-go-sdk/experimental/v2/client.go`
- `../kdlbs-acp-go-sdk/experimental/v2/types.go`
- `../kdlbs-acp-go-sdk/experimental/v2/dispatch.go`
- `../kdlbs-acp-go-sdk/experimental/v2/config.go`
- `../kdlbs-acp-go-sdk/experimental/v2/wire_test.go`

## Dependencies

SDK PR, group S3. Requires 03-v1-generator.

## Risks

Never target real sessions in destructive operation tests.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

SDK `d8f5fe1`. Beta.9 client, callbacks and strict fallback pass the SDK suite.

The `experimental/v2` comparison of `6e5770a2bfe2` with `d8f5fe1` lists 46 compatible changes and two incompatible ones: `UsageUpdate.Size` and `UsageUpdate.Used` became `Optional[uint64]`.

Open: reviewers have not approved these source changes, and the [fork checklist](compatibility.md#fork-checklist) has no per-row record.
