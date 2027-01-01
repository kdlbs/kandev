---
id: "04-attachments"
specification_version: 1
title: "Refresh project and launch attachments"
status: in_progress
wave: 3
depends_on: ["02-acp"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.7
  - AC-AGENTS-MCP-APPLY-002.1
  - AC-AGENTS-MCP-APPLY-002.4
  - AC-AGENTS-MCP-APPLY-002.5
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Refresh project and launch attachments

## Summary

Prove the project and launch paths with Pi, Cursor and Muse. Test the effective catalog after the native provider reads the new settings.

## In scope

- Prepare only the owned generation entries for the exact workspace and provider. Verify the digest against the current selection.
- Reject an unsafe shared write before retirement. Preserve unrelated edits during rollback and prevent secrets from reaching shared files.
- Ensure an old project delivery record cannot satisfy a new generation.

## Out of scope

Changing user project settings, workspace policy or sibling providers.

## Acceptance

- The target installs only authorized tools. Removing Configuration invalidates the prior route.
- Other sessions, user entries and unrelated servers survive both success and failure.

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
  "apps/backend/internal/agent/runtime/lifecycle/manager_project_mcp.go",
  "apps/backend/internal/agent/runtime/lifecycle/project_mcp_files.go",
  "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go",
  "apps/backend/internal/agentctl/server/process/provider_activation.go",
  "apps/backend/internal/agentctl/server/process/project_mcp_files.go",
  "apps/backend/internal/agentctl/server/process/project_mcp_delivery.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp.go",
  "apps/backend/internal/agentctl/server/api/provider_attachment_test.go",
  "apps/backend/internal/agentctl/server/process/provider_project.go",
  "apps/backend/internal/agentctl/server/process/provider_project_test.go",
  "apps/backend/internal/common/passthroughconfig/replacement.go",
  "apps/backend/internal/agent/agents/pi_acp.go",
  "apps/backend/internal/agent/agents/cursor_acp.go",
  "apps/backend/internal/agent/agents/muse_acp.go"
],"scenarios":[
  {"id": "owned-config", "ac": ["AC-AGENTS-MCP-APPLY-001.7", "AC-AGENTS-MCP-APPLY-002.1", "AC-AGENTS-MCP-APPLY-002.4"], "owner": "04-attachments", "setup": "Run each native reader beside a sibling with separate grants", "action": "Add and remove Configuration and attempt a call through the old route", "expected": "Only the intended provider changes. The retired call fails before effects.", "check": "TestProviderReplacementAttachment inspects provider tools, file diffs and backend effects", "surfaces": []},
  {"id": "collision", "ac": ["AC-AGENTS-MCP-APPLY-002.5", "AC-AGENTS-MCP-APPLY-002.1"], "owner": "04-attachments", "setup": "Introduce a stale digest or competing edit during launch", "action": "Attempt replacement, fail launch and recover", "expected": "No unrelated overwrite, secret in project files or acceptance of stale evidence", "check": "TestProviderReplacementAttachment checks on-disk readback, policy and the receipt", "surfaces": []}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
export KANDEV_PI_MCP_CONFORMANCE_BIN="${KANDEV_PI_MCP_CONFORMANCE_BIN:?set the absolute directory with pi-acp and pi}"
(cd apps/backend && go test -v -race -count=1 ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/agent/runtime/lifecycle -run 'TestProviderReplacementAttachment|TestProjectMCP|TestCursorMCP')
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

02-acp

## Risks

A provider may use a shared configuration location. Require isolation before publishing an attachment.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

Cursor 2026.10.19 advertised named load and HTTP over ACP v1. Its native CLI in an isolated
workspace read the environment reference, authenticated the tool list request and listed
Configuration. After removal, only the new core route received requests. The CLI reported
Configuration absent. This test used explicit approval in a temporary home.

On Linux, signed-in Cursor 2026.12.15 protected its process environment and kept its
worker and TypeScript server running. When Cursor did not exit on stdin closure,
retirement used the full 60-second request deadline. The regression tests cover ownership,
the service process tree, a live command and time to record termination.

A real Cursor chat in a trusted temporary project kept its native ID and remembered a word
across two replacements. The MCP tool lists changed from Diagnostics to Configuration
and back. Cursor invoked `list_shared_prompts_kandev` once with one-time test approval
and returned the code from the isolated fixture. The tool was absent before and after.
An earlier open-ended reply repeated the old list. Verify the catalog and an exact tool call.

Pi ACP 0.0.35 advertised named load with HTTP and SSE disabled. In a trusted temporary
workspace, Pi 1.10.0 listed Configuration with a generation-specific credential and dropped
it on removal. TestProviderReplacementAttachmentPi resumed the same chat twice using
the real ACP bridge and a local model. Each model request contained the expected server
list. Neither restart sent a prompt. The original question appeared once after both restarts.

The project tests cover user entries, conflicting endpoints, package removal and rollback.
The process manager and API cross-compiled for macOS arm64 and Windows amd64. Native
process checks ran on Linux. Native macOS and Windows runs still need verification.
The Muse 0.11.0 bridge exited before initialization because its
separate CLI was absent. Its launch path remains open.
