---
id: "02-acp"
specification_version: 1
title: "Prove shared ACP replacement with Claude"
status: done
wave: 2
depends_on: ["01-recover"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.2
  - AC-AGENTS-MCP-APPLY-001.3
  - AC-AGENTS-MCP-APPLY-001.6
  - AC-AGENTS-MCP-APPLY-001.7
  - AC-AGENTS-MCP-APPLY-002.6
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Prove shared ACP replacement with Claude

## Summary

Use the actual Claude ACP bridge for the first non-Codex update. Reuse the retained provider protocol.

## In scope

- Test a pinned bridge with a local model endpoint and isolated state. Exercise negotiated resume and load with replay suppression.
- Implement support, readiness, recorded activity and configuration acknowledgement. Keep unsupported combinations out of both status and preparation.
- Check the active scope, native history, deferred discovery and startup instructions before accepting. Keep the turn boundary across two saves.

## Out of scope

Changing provider selection, broadening grants or treating a connection as proof of tools.

## Acceptance

- A real Claude session adds and removes Configuration. Two saves can occur without an intervening prompt. The managed Codex case still passes.
- Active work defers replacement. A second chat in the same directory cannot replace the original.
- No duplicate history, extra model call, workflow transition or loss of workspace connections.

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
  "apps/backend/internal/agentctl/server/process/manager.go",
  "apps/backend/internal/agentctl/server/process/provider_workloads.go",
  "apps/backend/internal/agentctl/server/process/probe/probe.go",
  "apps/backend/internal/agentctl/server/process/probe/provider.go",
  "apps/backend/internal/agentctl/server/process/probe/provider_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/provider_replacement.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/provider_replacement_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement.go",
  "apps/backend/internal/agent/agents/claude_acp.go",
  "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json"
],"scenarios":[
  {"id": "claude-catalog", "ac": ["AC-AGENTS-MCP-APPLY-001.3", "AC-AGENTS-MCP-APPLY-001.7", "AC-AGENTS-MCP-APPLY-002.6"], "owner": "02-acp", "setup": "Complete a Claude turn, then create a newer decoy chat", "action": "Enable Configuration, ask for tools, then make two saves before the next prompt", "expected": "The model receives the correct tools on the original thread. Refresh sends no model call.", "check": "TestProviderReplacementClaude inspects the installed inventory and provider requests", "surfaces": []},
  {"id": "settle", "ac": ["AC-AGENTS-MCP-APPLY-001.2", "AC-AGENTS-MCP-APPLY-001.6"], "owner": "02-acp", "setup": "Keep a tool, question, permission or child active with an independent PTY and preview open", "action": "Save, close the panel and settle the blocker", "expected": "One automatic update after settlement. PTY, preview and editor remain usable.", "check": "TestProviderReplacementClaude checks child completion and existing connections", "surfaces": []},
  {"id": "replay", "ac": ["AC-AGENTS-MCP-APPLY-001.3", "AC-AGENTS-MCP-APPLY-001.7"], "owner": "02-acp", "setup": "Negotiate resume, load-only and method-missing peers", "action": "Restore each named conversation with late notifications", "expected": "No duplicate messages or completion. A timeout cannot trigger fallback.", "check": "TestProviderReplacementACP checks the adapter event stream", "surfaces": []}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
export KANDEV_CODEX_MCP_CONFORMANCE_BIN="${KANDEV_CODEX_MCP_CONFORMANCE_BIN:?set the pinned Codex binary}"
export KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE="${KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE:?set the absolute path to the isolated npm cache}"
npx --cache "$KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE" --yes --prefer-offline --prefix "$KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE" @agentclientprotocol/claude-agent-acp@0.109.0 --version
(cd apps/backend && go test -v -race -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/api -run 'TestLoadSession|TestProviderReplacement(Claude|ACP|ManagedCodexConformance)')
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

01-recover

## Risks

Deferred discovery may lack an authoritative completion event. Obtain a bridge observation before enabling automatic application.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

```json
[
  {"id": "claude-catalog", "attempt": 1, "verdict": "fail", "observed": "The provider could chat but the original ACP path could not acknowledge the new configuration.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "pre-fix", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/claude-red3.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/claude-red3.log": "71505d4204d71684a5122850b4c47e1a6f16b2ff7f55f37303b307b00da0d751"}},
  {"id": "claude-catalog", "attempt": 2, "verdict": "pass", "observed": "The managed Linux ACP v1 bridge acknowledged the settings. A newer transcript did not change the resumed conversation. Model requests contained Configuration after enable and Diagnostics after removal. The receipt marked the inventory unverified.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "1b4294304519927d79cdfc041327748cd956db844018f6cffbaecc3e0cdb3baa", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log": "322bdb6a8150cece6720e6c7c071909693226ffb59ff50708ef36e30153e7672", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log": "94dc7cf461efab967b8a572b0edcefde613beab8ccba3087d38780d35fef3f26", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log": "ccb167eee2c0f87b307de5bad70d594589c0b99bb7d16ac410332861fe703948"}, "resolution": "The managed Linux ACP v1 bridge acknowledged the settings. A newer transcript did not change the resumed conversation. Model requests contained Configuration after enable and Diagnostics after removal. The receipt marked the inventory unverified."},
  {"id": "settle", "attempt": 1, "verdict": "pass", "observed": "The coordinator waited for busy sessions and left unsupported sessions pending. The native Codex test retained its editor, terminal and preview during both replacements.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "1b4294304519927d79cdfc041327748cd956db844018f6cffbaecc3e0cdb3baa", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/mixed-new.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log": "322bdb6a8150cece6720e6c7c071909693226ffb59ff50708ef36e30153e7672", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/mixed-new.log": "89d9ad5dcbda6f1643d7a180b83a1d1a96692ce15b7e53fb75489e801423dbb2"}},
  {"id": "replay", "attempt": 1, "verdict": "pass", "observed": "ACP load tests passed for named resume, missing methods, rejected resumes and queued replay. Readiness cannot override a missing capability.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "1b4294304519927d79cdfc041327748cd956db844018f6cffbaecc3e0cdb3baa", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log": "322bdb6a8150cece6720e6c7c071909693226ffb59ff50708ef36e30153e7672"}}
]
```
