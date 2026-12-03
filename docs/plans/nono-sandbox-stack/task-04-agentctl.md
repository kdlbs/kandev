---
id: "04-agentctl"
title: "Own sandboxed processes in agentctl"
status: done
wave: 4
depends_on:
  - "03-policy"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-003
acceptance_criteria:
  - AC-AGENTS-SANDBOX-003.1
  - AC-AGENTS-SANDBOX-003.2
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Own sandboxed processes in agentctl

## Scope

Carry the authenticated helper configuration, private artifact verification,
ACP and native process ownership, scoped MCP route shape, and startup
receipts. Preserve the current helper's credential policy. Managed host
admission and dynamic connectivity use the helper in later layers.

## Verification

Run the agentctl API, process, utility, and configuration tests under the race
detector. Verify the backend client, platform ownership helpers, and generic
wrapper compatibility. Run the exact packaged-provider ownership test when
its verified artifact is available.

## Results

The focused helper, client, ownership, MCP, and wrapper race checks passed.
The packaged Nono ownership test and delegated cgroup test passed. The same three Git capture and two
LSP bridge failures reproduced on independent checkouts of this layer and
current main. The helper scope tests passed separately from those cases.
