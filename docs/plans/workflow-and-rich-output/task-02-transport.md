---
id: "02-transport"
specification_version: 1
title: "Preserve MCP activity across transports"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001
acceptance_criteria:
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4
system_design:
  - ../../specs/agents/system-design/rich-output-publication.md
---

# Task 02: Preserve MCP activity across transports

## Summary

Share verified MCP interpretation before execute fallback. Replay sanitized
frames through each applicable real adapter and preserve provider trust rules.

## In scope

Follow the linked design for the cases below. Start by reproducing the first
failure with a focused regression. Extend existing fixtures where possible.

Export the verified interpreter from acp for the existing acpv2 importer.
Keep native mapping typed. Enumerate Registry.LoadDefaults with the native
option off and on, cross-check factory-selected transports, and fail uncovered
pairs. Include explicit no-echo controls. Review each dialect before editing.

## Out of scope

No changes to catalog validation or publication ownership.

## Acceptance

- Verified calls keep provider, tool, arguments and terminal outcome without empty shell activity.
- No retired or foreign frame promotes a built-in or mutates a successor. Real commands stay shells.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/codex_mcp_update_first_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity_mcp_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp_conformance_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/mcp_conformance_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/testdata/mcp.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_mcp_provenance.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/mcp_conformance_test.go",
    "apps/backend/internal/agent/registry/registry.go",
    "apps/backend/internal/agent/registry/mcp_conformance_test.go",
    "apps/backend/internal/agentctl/server/adapter/factory.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go"
  ],
  "scenarios": [
    {
      "id": "update-first",
      "ac": ["AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4"],
      "owner": "02-transport",
      "setup": "Shared provider corpus from plan matrix including Codex marked execute",
      "action": "Replay call-first, update-first, split input and result-only completion on each supported path",
      "expected": "Verified calls keep provider, tool, arguments and terminal outcome without empty shell activity.",
      "check": "TestMCPConformance checks registry coverage and matching v1, v2 and native projections. TestCodexMCPUpdateFirstRichOutput keeps the original regression.",
      "surfaces": []
    },
    {
      "id": "isolation",
      "ac": ["AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4"],
      "owner": "02-transport",
      "setup": "Two sessions reuse an ID with a retired generation and untrusted lookalikes",
      "action": "Interleave cancel, replacement, late completion, genuine shell and foreign calls",
      "expected": "No retired or foreign frame promotes a built-in or mutates a successor. Real commands stay shells.",
      "check": "TestMCPConformance negative fixtures and retirement checks",
      "surfaces": []
    }
  ]
}
```

## Verification

An execute fallback can erase the opening arguments. Compare normalized events at start and completion, including an output-only final frame.
Record command output and the observed invariant for each scenario. Include
new and changed inputs before collecting receipts. This order verifies protocol projection without a rendered layout. The publication order owns integrated chat checks.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/registry ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agentctl/server/adapter/transport/shared -run 'TestMCPConformance|TestCodexMCP|TestCodexExecuteWithoutMCPMarkerRemainsShellExecution|TestMCPCompletionAfterForegroundTurnUsesCapturedIdentity|TestApplyNativeMCPKeepsResultWhenFailedWithoutError' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/codex_mcp_update_first_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity_mcp_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp_conformance_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/mcp_conformance_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/shared/testdata/mcp.json`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_mcp_provenance.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/mcp_conformance_test.go`
- `apps/backend/internal/agent/registry/registry.go`
- `apps/backend/internal/agent/registry/mcp_conformance_test.go`
- `apps/backend/internal/agentctl/server/adapter/factory.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`

## Dependencies

None

## Risks

An execute fallback can erase the opening arguments. Compare normalized events at start and completion, including an output-only final frame.

## Parallelism

parallel-safe

## Inputs

[Requirement](../../specs/agents/requirements/rich-output-publication.md) and [design](../../specs/agents/system-design/rich-output-publication.md). See scenario inputs for the code and tests.

## Results

```json
[
  {
    "id": "update-first",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "b8ce381ac87cc6f4174da8f5b9e84be23d60499683c70f3286371d5b1812c1e9",
    "observed": "The initial ACP v2 fixture produced shell_exec. After sharing the ACP parser the Codex marked execute retained the tool and arguments on its result-only update. Registry, ACP v1, ACP v2 and native MCP conformance tests passed on the working tree.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt": "b6e65cd290d756aa3ee41596937591340b8e1460a02745a6a9e324846096d57b"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "b8ce381ac87cc6f4174da8f5b9e84be23d60499683c70f3286371d5b1812c1e9",
    "observed": "Retirement and generation checks discarded late frames. The same ID in a second session did not acquire MCP provenance. The Antigravity and Codex negative controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt": "b6e65cd290d756aa3ee41596937591340b8e1460a02745a6a9e324846096d57b"
    },
    "verdict": "pass"
  },
  {
    "id": "update-first",
    "attempt": 2,
    "resolution": "Reran the focused transport command after clarifying the mobile Office presentation in the shared design.",
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "da001e89affb08bd278dcd2ba3ee764fd775fce3561c5759a267fb865358d6e4",
    "observed": "Repeated the transport suite after the Office layout design change. The initial ACP v2 fixture produced shell_exec. After sharing the ACP parser the Codex marked execute retained the tool and arguments on its result-only update. Registry, ACP v1, ACP v2 and native MCP conformance tests passed on the working tree.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log": "a306461e58d60d31124d1e99758e3b0dfd3b2b5c3af3301cd3308436b10f0173"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 2,
    "resolution": "Reran the focused transport command after clarifying the mobile Office presentation in the shared design.",
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "da001e89affb08bd278dcd2ba3ee764fd775fce3561c5759a267fb865358d6e4",
    "observed": "Repeated the transport suite after the Office layout design change. Retirement and generation checks discarded late frames. The same ID in a second session did not acquire MCP provenance. The Antigravity and Codex negative controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log": "a306461e58d60d31124d1e99758e3b0dfd3b2b5c3af3301cd3308436b10f0173"
    },
    "verdict": "pass"
  },
  {
    "id": "update-first",
    "attempt": 3,
    "resolution": "Reran transport conformance after the shared publication design changed.",
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "643e52b71ce1ce049a2bb493dcf21ad1a1d64f76c20a77d16631c05cb8d64dd2",
    "observed": "Registry inventory, ACP v1, ACP v2 and native conformance passed on rerun including the Codex update-first and result-only case.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-transports.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-transports.txt": "4201152e840fd735a974e45d66e688dda5476c2872da6dd681a46b2e5dcd5dc7",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log": "a306461e58d60d31124d1e99758e3b0dfd3b2b5c3af3301cd3308436b10f0173"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 3,
    "resolution": "Reran transport conformance after the shared publication design changed.",
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "643e52b71ce1ce049a2bb493dcf21ad1a1d64f76c20a77d16631c05cb8d64dd2",
    "observed": "The Codex retirement, session isolation and unmarked shell controls passed on the updated design inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-transports.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-transports.txt": "4201152e840fd735a974e45d66e688dda5476c2872da6dd681a46b2e5dcd5dc7",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/transport-final.log": "a306461e58d60d31124d1e99758e3b0dfd3b2b5c3af3301cd3308436b10f0173"
    },
    "verdict": "pass"
  },
  {
    "id": "update-first",
    "attempt": 4,
    "resolution": "Added the rebased Maki ACP entry to the registry disposition inventory, then reran registry and ACP v1/v2/native conformance tests.",
    "revision": "0d0a690d75756f251a9f974e74e52e6001ccc8e8",
    "digest": "4e362108ba80fe0df8db042fc51110bd26e7f36a677d1c24af36e51e10da8c04",
    "observed": "The rebased provider inventory includes Maki ACP as no-echo-required. Registry, ACP v1, ACP v2 and native conformance tests all pass.",
    "evidence": ["/root/.cache/kdev-control/runs/77417147/pr-transports.txt"],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-transports.txt": "8d0b74c1600239299c701dfa877526116222e1b555319cbb829c43034d833c65"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 4,
    "resolution": "Added the rebased Maki ACP entry to the registry disposition inventory, then reran registry and ACP v1/v2/native conformance tests.",
    "revision": "0d0a690d75756f251a9f974e74e52e6001ccc8e8",
    "digest": "4e362108ba80fe0df8db042fc51110bd26e7f36a677d1c24af36e51e10da8c04",
    "observed": "Transport conformance passes on the rebased tree with registry inventory current; provider/session isolation coverage remains green.",
    "evidence": ["/root/.cache/kdev-control/runs/77417147/pr-transports.txt"],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-transports.txt": "8d0b74c1600239299c701dfa877526116222e1b555319cbb829c43034d833c65"
    },
    "verdict": "pass"
  },
  {
    "id": "update-first",
    "attempt": 5,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "d95c5d5aba15e17ede8dbd7fe3269e1cd9fa3a6ebce7179e91523818839cef30",
    "observed": "Registry, ACP v1, ACP v2, Codex app-server and shared MCP conformance tests passed, including the Codex update-first and result-only projection case.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log": "818cd3373589e4f12d19f9f0a29e55e9973b3a0a62da38d8da7f193e33a6230c"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 5,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "d95c5d5aba15e17ede8dbd7fe3269e1cd9fa3a6ebce7179e91523818839cef30",
    "observed": "Transport retirement, session isolation and unmarked shell-execution negative-control tests passed across the focused registry and ACP suites.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log": "818cd3373589e4f12d19f9f0a29e55e9973b3a0a62da38d8da7f193e33a6230c"
    },
    "verdict": "pass"
  },
  {
    "id": "update-first",
    "attempt": 6,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "955b977e55ca7eec1cbc49e1bf200cfe249bbd1f7fa213e8a449b2404f9692fd",
    "observed": "Registry, ACP v1/v2 and Codex transport tests pass, including failed MCP results with null errors and delayed background completion identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log": "d93db838c67828579afd3549adbf8f9fed85b26b843e32ad0fd80df924e48b4e",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 6,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "955b977e55ca7eec1cbc49e1bf200cfe249bbd1f7fa213e8a449b2404f9692fd",
    "observed": "Transport retirement, session isolation and unmarked-execution negative controls pass across the focused registry and ACP suites.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task02-transport-go.log": "d93db838c67828579afd3549adbf8f9fed85b26b843e32ad0fd80df924e48b4e",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c"
    },
    "verdict": "pass"
  }
]
```
