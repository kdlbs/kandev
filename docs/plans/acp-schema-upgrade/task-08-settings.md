---
id: "08-settings"
specification_version: 1
title: "Apply explicit settings once"
status: done
wave: 8
depends_on: ["07-probe"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-010"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-010.3"]
system_design: ["../../specs/agents/system-design/acp-session-events.md"]
---

# Apply explicit settings once

## Summary

Count initial values and later lifecycle setter calls, then select speed in the existing UI.

## In scope

Map explicit launch inputs to unique supported IDs. Verify the setup response before suppressing setters. Refresh uncertain state and reconcile valid mismatches once. Verify the existing speed selector and unknown categories.

## Out of scope

New settings UI or implicit resume defaults.

## Acceptance

- Confirmed values are sent once. Restored settings survive unless explicitly overridden. Speed is selectable with provider labels.

## ASCII UI preview

Existing desktop and phone selector, with illustrative provider values.

```text
Speed  [Standard v]
        Standard
        Fast
```

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_configuration.go", "apps/web/components/model-config-selector-chat.test.tsx", "apps/web/components/model-config-selector.test.tsx", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "settings", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-010.3"], "owner": "08-settings", "setup": "New, load and resume fixtures with restored choices, false, duplicate IDs and unsupported peers.", "action": "Count initial values and later lifecycle setter calls, then select speed in the existing UI.", "expected": "Confirmed values are sent once. Restored settings survive unless explicitly overridden. Speed is selectable with provider labels.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run \"Config|Mode|Model|Resume\")\n(cd apps/web && pnpm exec vitest run components/model-config-selector-chat.test.tsx components/model-config-selector.test.tsx)", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run "Config|Mode|Model|Resume")
(cd apps/web && pnpm exec vitest run components/model-config-selector-chat.test.tsx components/model-config-selector.test.tsx)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_configuration.go`
- `apps/web/components/model-config-selector-chat.test.tsx`

## Dependencies

Kandev PR, group E. Requires 07-probe.

## Risks

Retrying setup can create a second session.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Initial settings are **omitted**. In one run per agent, Claude Agent ACP 0.120.1 needed 0.23 to 0.55 s for the extra `session/options` request, while each setter took 0.01 to 0.12 s. Codex ACP 2.18.0 setters took at most 0.01 s. Sending the values early would slow Claude launches. The lifecycle setters remain the only path, so restored settings are unaffected. The existing selector already handles the speed category, and a web test now covers it.
