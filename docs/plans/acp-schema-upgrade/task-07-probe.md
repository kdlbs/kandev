---
id: "07-probe"
specification_version: 1
title: "Limit options discovery to eligible probes"
status: done
wave: 7
depends_on: ["11-reported-cost"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-010"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-010.2"]
system_design: ["../../specs/agents/system-design/acp-session-events.md"]
---

# Limit options discovery to eligible probes

## Summary

Record v1 utility calls and compare returned choices.

## In scope

Gate configuration-only probes on support, known config discovery and no setup dependency. Send only cwd, supported directories and optional target ID. Fall back for missing data or method-not-found.

## Out of scope

v2 utility discovery.

## Acceptance

- Eligible discovery creates no session. Setup-dependent probes retain credential and selection checks. Auth and transport failures propagate.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/utility/acp_executor.go", "apps/backend/internal/agentctl/server/utility/acp_probe_capabilities_test.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "probe", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-010.2"], "owner": "07-probe", "setup": "Simple, legacy, requested mode/model, ZCode and failed probe fixtures.", "action": "Record v1 utility calls and compare returned choices.", "expected": "Eligible discovery creates no session. Setup-dependent probes retain credential and selection checks. Auth and transport failures propagate.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/utility -run \"Probe|ZCode|Options\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/utility -run "Probe|ZCode|Options")
```

## Files likely touched

- `apps/backend/internal/agentctl/server/utility/acp_executor.go`
- `apps/backend/internal/agentctl/server/utility/acp_probe_capabilities_test.go`

## Dependencies

Kandev PR, group E. Requires 11-reported-cost.

## Risks

A generic shortcut loses model-dependent options.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Review found two probe failures. A failed `session/options` call ended discovery, and an answer without modes hid them. Both now open a session as before. A complete answer opens none.
