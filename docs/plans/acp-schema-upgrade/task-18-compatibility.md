---
id: "18-compatibility"
specification_version: 1
title: "Freeze the current ACP compatibility baseline"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-012"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-012.1", "AC-AGENTS-ACP-SESSION-EVENTS-012.2", "AC-AGENTS-ACP-SESSION-EVENTS-012.3"]
system_design: ["../../specs/agents/system-design/acp-session-events.md"]
---

# Freeze the current ACP compatibility baseline

## Summary

Replay twice on the old pin, inject a known mismatch in a temporary test copy and demonstrate that ordinary backend CI detects it. Record the source revision, agent versions and fixture manifest.

## In scope

At 6e5770a2bfe2 capture deterministic golden events, outbound frames and outcomes for the [corpus and all eleven fork guarantees](compatibility.md). Add TestACPCompatibility cases to the normal backend test packages. Validate the registry inventory and CI path filters, including go.mod and go.sum changes. Keep raw logs, secrets and mutable npx downloads out of CI.

## Difference policy

The original reference permits zero differences. Later exceptions require exact fixture ID, before and after results, reason, linked work order and explicit review approval in Results. Use the [review list](compatibility.md#comparing-pins). CI must detect candidate output changes even if the same PR edits a golden file. Verify the manifest against the recorded group A digest in this PR and against the merge base on later upgrades.

## Out of scope

Production behavior, SDK updates, running third-party packages in CI or collecting private transcripts.

## Acceptance

- Repeated runs are identical. An unexplained change fails CI. Typed fallback retires the first process and starts one clean v1 peer. Unsupported peers receive no new optional methods.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "docs/plans/acp-schema-upgrade/compatibility.md", "apps/backend/internal/agentctl/server/adapter/transport/compatibility/compatibility_test.go", "apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/corpus.json", "apps/backend/internal/agentctl/server/acp/client_extension_notification_test.go", "apps/backend/internal/agentctl/server/process/acp_preview_test.go", "apps/backend/internal/agent/runtime/lifecycle/acp_preview.go", "apps/backend/internal/agent/registry/registry.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/replay_fixture_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_queue_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/backpressure_test.go", "apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/baseline.json", ".github/workflows/backend-tests.yml", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "compatibility", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-012.1", "AC-AGENTS-ACP-SESSION-EVENTS-012.2", "AC-AGENTS-ACP-SESSION-EVENTS-012.3"], "owner": "18-compatibility", "setup": "A clean checkout at the current pin with synthetic old and new wire forms, existing sanitized provider fixtures and a scripted process that accepts v2, selects v1, returns a legacy envelope or fails ambiguously.", "action": "Replay twice on the old pin, inject a known mismatch in a temporary test copy and demonstrate that ordinary backend CI detects it. Record the source revision, agent versions and fixture manifest.", "expected": "Repeated runs are identical. An unexplained change fails CI. Typed fallback retires the first process and starts one clean v1 peer. Unsupported peers receive no new optional methods.", "check": "(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `docs/plans/acp-schema-upgrade/compatibility.md`
- `apps/backend/internal/agentctl/server/adapter/transport/compatibility/compatibility_test.go`
- `apps/backend/internal/agentctl/server/acp/client_extension_notification_test.go`
- `apps/backend/internal/agentctl/server/process/acp_preview_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview.go`
- `apps/backend/internal/agent/registry/registry.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/replay_fixture_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_queue_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/backpressure_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/baseline.json`
- `.github/workflows/backend-tests.yml`

## Dependencies

Kandev PR, group A. Start on the baseline revision.

## Risks

Golden data can hide regressions if rewritten. Require reviewed case-specific exceptions and preserve the original baseline. Require immutable group A reference evidence before group C.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

See the [recorded baseline](compatibility.md#recorded-baseline). It was captured after the first consumer upgrade, by running the same test against an export of `d21a0236f1` on the original pin, so it does not depend on candidate code. The four approved cases await review in the PR. `v1-messages` records a later main change (#6448) that normalizes image blocks for delivery. The test pins the recorded digests and also compares both frozen files with their merge-base copies, so changing an adapter and its golden in one PR still fails.
