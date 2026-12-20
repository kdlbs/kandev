---
id: "05-inventory"
specification_version: 1
title: "Cover the provider registry"
status: pending
wave: 4
depends_on: ["03-v2", "04-attachments"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.4
  - AC-AGENTS-MCP-APPLY-001.5
  - AC-AGENTS-MCP-APPLY-001.7
  - AC-AGENTS-MCP-APPLY-002.6
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Cover the provider registry

## Summary

Apply the verified transport paths to every registered MCP provider. Use the actual runtime identity for dynamic agents and custom profiles.

## In scope

- Compare the fixture cases to Registry.LoadDefaults. Map each provider to its supported transports, delivery method and precise blockers.
- Run isolated native probes for each remaining row. Implement missing exact-ID restore, activity and inventory observations per provider where available.
- Keep each runtime pending until it negotiates native restore and complete configuration delivery. Retest the managed pins when they change.

## Out of scope

Using the last chat as an identity, enabling an entire protocol by name or assigning MCP support to plain terminals.

## Acceptance

- A new registration without a disposition fails coverage. Every enabled combination has a native case for both package changes.
- A provider without exact resume or configuration acknowledgement keeps its current session usable. A stopped session stays stopped.
- Report each blocked runtime separately. Keep incomplete coverage open where real provider tests remain unrun.

## Scenarios

```json
{"version":1,"inputs":[
  "apps/backend/internal/agentctl/server/api/provider_replacement.go",
  "apps/backend/internal/agentctl/server/api/provider_preparation.go",
  "apps/backend/internal/agentctl/server/api/provider_activation.go",
  "apps/backend/internal/agentctl/server/adapter/adapter.go",
  "apps/backend/internal/agentctl/server/adapter/provider_replacement.go",
  "apps/backend/internal/agentctl/server/api/provider_conformance_test.go",
  "apps/backend/internal/agentctl/server/api/provider_acp_conformance_test.go",
  "apps/backend/internal/agent/registry/registry.go",
  "apps/backend/internal/agent/registry/provider_coverage_test.go",
  "apps/backend/internal/agentctl/server/api/provider_inventory_test.go",
  "apps/backend/internal/agent/agents/agent.go",
  "apps/backend/internal/agent/agents/gemini.go",
  "apps/backend/internal/agent/agents/auggie.go",
  "apps/backend/internal/agent/agents/codex_app_server.go",
  "apps/backend/internal/agent/agents/dynamic.go",
  "apps/backend/internal/agent/agents/tui_agent.go",
  "apps/backend/internal/agent/agents/passthrough.go",
  "apps/backend/internal/agent/agents/amp_acp.go",
  "apps/backend/internal/agent/agents/antigravity_acp.go",
  "apps/backend/internal/agent/agents/claude_acp.go",
  "apps/backend/internal/agent/agents/codex_acp.go",
  "apps/backend/internal/agent/agents/copilot_acp.go",
  "apps/backend/internal/agent/agents/cursor_acp.go",
  "apps/backend/internal/agent/agents/custom_acp.go",
  "apps/backend/internal/agent/agents/devin_acp.go",
  "apps/backend/internal/agent/agents/droid_acp.go",
  "apps/backend/internal/agent/agents/freehand_acp.go",
  "apps/backend/internal/agent/agents/goose_acp.go",
  "apps/backend/internal/agent/agents/grok_acp.go",
  "apps/backend/internal/agent/agents/hermes_acp.go",
  "apps/backend/internal/agent/agents/iflow_acp.go",
  "apps/backend/internal/agent/agents/kilocode_acp.go",
  "apps/backend/internal/agent/agents/kimi_acp.go",
  "apps/backend/internal/agent/agents/kiro_acp.go",
  "apps/backend/internal/agent/agents/minimax_acp.go",
  "apps/backend/internal/agent/agents/muse_acp.go",
  "apps/backend/internal/agent/agents/omp_acp.go",
  "apps/backend/internal/agent/agents/opencode_acp.go",
  "apps/backend/internal/agent/agents/pi_acp.go",
  "apps/backend/internal/agent/agents/qoder_acp.go",
  "apps/backend/internal/agent/agents/qwen_acp.go",
  "apps/backend/internal/agent/agents/trae_acp.go",
  "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
  "apps/backend/internal/agentctl/server/process/antigravity_mcp_inventory.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/provider_replacement.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement.go"
],"scenarios":[
  {"id": "inventory", "ac": ["AC-AGENTS-MCP-APPLY-001.7", "AC-AGENTS-MCP-APPLY-002.6"], "owner": "05-inventory", "setup": "Provide isolated binaries for each provider in the matrix and a decoy chat", "action": "Resolve each profile, change packages twice and resume by ID", "expected": "Each enabled case retains the right history, exact tools, instructions and model call count", "check": "TestProviderCoverage compares the registry and TestProviderReplacementInventory records each native result by version and protocol", "surfaces": []},
  {"id": "unsafe", "ac": ["AC-AGENTS-MCP-APPLY-001.4", "AC-AGENTS-MCP-APPLY-001.5"], "owner": "05-inventory", "setup": "Use a stopped session, unknown version, name collision, disabled recovery and latest-only command", "action": "Save packages and poll status repeatedly", "expected": "No provider starts for stopped sessions. Unsupported live providers remain pending without retry loops.", "check": "TestProviderReplacementInventory checks the start count and saved reason", "surfaces": []}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
export KANDEV_MCP_PROVIDER_FIXTURES="${KANDEV_MCP_PROVIDER_FIXTURES:?set the isolated native fixture directory}"
(cd apps/backend && go test -v -race -count=1 ./internal/agent/registry ./internal/agentctl/server/api -run 'TestProviderCoverage|TestProviderReplacementInventory')
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

03-v2, 04-attachments

## Risks

Unavailable binaries and missing test accounts can look like missing capabilities. Record them as unverified. Never substitute mock success.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

TestProviderReplacementInventory accounts for every default registry entry and fails if a new entry
lacks a disposition. The native tests use a local model. They exercise Codex app-server on Linux
and the managed Claude ACP v1 and v2 paths. Pi also passed with a trusted project and local model. Do not infer native coverage for other entries.

The v1 handshake advertised resume on Codex ACP 2.14.1 and both OpenCode releases. Copilot 1.0.116,
Gemini 0.71.1 and Pi 0.0.35 advertised load without resume. No verified inventory reader was available
for those paths. See orders 03 and 04 for v2 and project attachment results.
Kandev disables recovery for Gemini, Droid and iFlow. Auggie 0.36.0 advertised load. Hermes exited while preparing an isolated runtime. The other unverified agents in the registry
test lack an isolated native conformance run. ZCode joined the registry with the main update. The ACP adapters check negotiated native restore and delivery at runtime.
