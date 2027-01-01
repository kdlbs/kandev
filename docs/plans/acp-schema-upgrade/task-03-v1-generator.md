---
id: "03-v1-generator"
specification_version: 1
title: "Regenerate compatible v1 bindings"
status: in_progress
wave: 2
depends_on: ["01-usage-wire", "18-compatibility"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-010", "REQ-AGENTS-SESSION-AUTHENTICATION-002", "REQ-AGENTS-SESSION-AUTHENTICATION-001"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"]
system_design: ["../../specs/agents/system-design/acp-session-events.md", "../../specs/agents/system-design/session-authentication-recovery.md"]
---

# Regenerate compatible v1 bindings

## Summary

Generate v1.39.1 twice and compare outputs. Run both Go modules and examples.

## In scope

Record pass or failure for each FORK.md section 1–11, including the consumer-side probes. Compare property types, references, nullability, constraints, union tags and required fields with the prior pin. Compare the exported Go API including generated identifiers, interfaces, aliases and struct fields. Keep API diff evidence in Results.

Keep this commit group in the single fork PR. Update FORK.md and run focused SDK tests here. Verify the [eleven fork guarantees](compatibility.md#fork-checklist) with the complete S4 candidate and Kandev branch before either merge.

Generate legacy PromptResponse.Usage *Usage with its optional usage JSON field and retain IdleStateUpdate.Usage. Mirror LegacyModels generation and extend TestGenerator_ForkCompatibility in cmd/generate/internal/emit/features_test.go with type and tag assertions. Exercise missing and populated legacy fields plus file plans. Enforce reserved tags before fallback. Keep extension interfaces optional and known advisories silent when unsubscribed. Preserve prompt usage and model shims, file plans, vendor dispatch and bounded queues. Refresh stable and draft artifacts with the documented target.

## Out of scope

Enabling new draft features.

## Acceptance

- Every checklist item passes and each source or wire difference is explained. Unapproved removals block adoption.
- No invalid Type access, no required new callbacks, no generation drift. Invalid boolean strings fail and bad accounts do not poison a snapshot.

## Scenarios

```json
{"version": 1, "inputs": ["docs/plans/acp-schema-upgrade/audit.md", "docs/plans/acp-schema-upgrade/compatibility.md"], "scenarios": [{"id": "v1-generator", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"], "owner": "03-v1-generator", "setup": "Legacy clients, auth subscribers, omitted and unknown string tags, false and a boolean-tagged string. Compare old and candidate Go packages with the same toolchain, including the generator output.", "action": "Generate v1.39.1 twice and compare outputs. Run both Go modules and examples.", "expected": "No invalid Type access, no required new callbacks, no generation drift. Invalid boolean strings fail and bad accounts do not poison a snapshot. Every checklist item passes and each source or wire difference is explained. Unapproved removals block adoption.", "check": "(cd ../kdlbs-acp-go-sdk && make update-schema SCHEMA_VERSION=1.39.1 && before=$(sha256sum *_gen.go schema/*.json version) && make update-schema SCHEMA_VERSION=1.39.1 && test \"$before\" = \"$(sha256sum *_gen.go schema/*.json version)\")\n(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)\n(cd ../kdlbs-acp-go-sdk && go test -trimpath -count=1 ./... && cd cmd/generate && go test -trimpath -count=1 ./internal/emit -run \"^TestGenerator_ForkCompatibility$\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd ../kdlbs-acp-go-sdk && make update-schema SCHEMA_VERSION=1.39.1 && before=$(sha256sum *_gen.go schema/*.json version) && make update-schema SCHEMA_VERSION=1.39.1 && test "$before" = "$(sha256sum *_gen.go schema/*.json version)")
(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)
(cd ../kdlbs-acp-go-sdk && go test -trimpath -count=1 ./... && cd cmd/generate && go test -trimpath -count=1 ./internal/emit -run "^TestGenerator_ForkCompatibility$")
```

## Files likely touched

- `../kdlbs-acp-go-sdk/cmd/generate/internal/emit/features_test.go`
- `docs/plans/acp-schema-upgrade/compatibility.md`
- `../kdlbs-acp-go-sdk/FORK.md`
- `../kdlbs-acp-go-sdk/cmd/generate/internal/emit/types.go`
- `../kdlbs-acp-go-sdk/cmd/generate/internal/emit/dispatch.go`
- `../kdlbs-acp-go-sdk/schema/version`
- `../kdlbs-acp-go-sdk/types_legacy.go`
- `../kdlbs-acp-go-sdk/protocol_features_test.go`
- `../kdlbs-acp-go-sdk/extensions_test.go`

## Dependencies

SDK PR, group S2. Requires 01-usage-wire, 18-compatibility.

## Risks

An unhandled known notification bypasses the allowlist. Check request direction before silent handling.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

SDK `d8f5fe1`. Regenerating v1.39.1 is byte-identical. The SDK suite, generator suite and examples pass.

The root package comparison of `6e5770a2bfe2` with `d8f5fe1` (`golang.org/x/exp/cmd/apidiff`) lists 148 compatible changes and four incompatible ones: `PlanFile` and `NewPlanUpdateContentFile` are removed, and `Usage.InputTokens` and `Usage.OutputTokens` became `*int`.

Open: reviewers have not approved these source changes, and the [fork checklist](compatibility.md#fork-checklist) has no per-row record.
