---
id: "03-v2"
specification_version: 1
title: "Support negotiated ACP v2"
status: done
wave: 3
depends_on: ["02-acp"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.7
  - AC-AGENTS-MCP-APPLY-002.5
  - AC-AGENTS-MCP-APPLY-002.6
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Support negotiated ACP v2

## Summary

Prove exact resume through the v2 replay boundary. Start with a real provider that negotiates v2.

## In scope

- Verify the actual negotiation. Track native turn timing and background snapshots through replay and subsequent saves.
- Check configuration acknowledgement and label the tool inventory unverified. Keep fresh evidence scoped to the current session, generation and protocol.

## Out of scope

Assuming that a v1 result proves v2 support or requiring a provider to change protocol.

## Acceptance

- Replay finishes before acceptance and no replayed event submits work.
- Stale catalog, unfinished work and wrong ID cases cannot produce Applied.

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
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go"
],"scenarios":[
  {"id": "v2-replay", "ac": ["AC-AGENTS-MCP-APPLY-001.7", "AC-AGENTS-MCP-APPLY-002.6"], "owner": "03-v2", "setup": "Use a real v2 session with history and a delayed replay boundary", "action": "Resume twice with opposite selections", "expected": "Same session, no extra turns and both server lists match and the model receives the expected tools", "check": "TestProviderReplacementV2 checks replay order, native ID and model requests", "surfaces": []},
  {"id": "v2-stale", "ac": ["AC-AGENTS-MCP-APPLY-002.5"], "owner": "03-v2", "setup": "Replay an unresolved background item and present obsolete catalog evidence", "action": "Check readiness independently of the background display setting and validate catalog ownership", "expected": "No early retirement or false acceptance. A failed candidate has no effect authority.", "check": "TestProviderReplacementReplayRetainsActivityWithoutDisplay checks replay. TestBuiltinGenerationAcceptanceCAS rejects ambiguous catalog evidence.", "surfaces": []}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
export KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE="${KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE:?set the isolated Claude ACP npm cache}"
(cd apps/backend && go test -v -race -count=1 ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/api -run 'TestProviderReplacement(V2|Replay|Claude)')
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

02-acp

## Risks

Protocol fallback can conceal untested v2 behavior. Fail the positive case when v2 was not negotiated.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

```json
[
  {"id": "v2-replay", "attempt": 1, "verdict": "pass", "observed": "The native Claude bridge negotiated v2. Each restore kept the original conversation and made no model call. The wire test waited for replay before confirming the setup.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "4fe0285396c691c8109900fb5fcea333bce76c4523e68027913570b972cb979e", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log": "322bdb6a8150cece6720e6c7c071909693226ffb59ff50708ef36e30153e7672", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log": "94dc7cf461efab967b8a572b0edcefde613beab8ccba3087d38780d35fef3f26", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log": "ccb167eee2c0f87b307de5bad70d594589c0b99bb7d16ac410332861fe703948"}},
  {"id": "v2-stale", "attempt": 1, "verdict": "pass", "observed": "An outstanding workload in replay blocked readiness even with display disabled. A stale catalog or wrong native ID could not authorize a new scope.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "4fe0285396c691c8109900fb5fcea333bce76c4523e68027913570b972cb979e", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/race-new.log": "322bdb6a8150cece6720e6c7c071909693226ffb59ff50708ef36e30153e7672", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/native2.log": "94dc7cf461efab967b8a572b0edcefde613beab8ccba3087d38780d35fef3f26", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recheck.log": "ccb167eee2c0f87b307de5bad70d594589c0b99bb7d16ac410332861fe703948"}}
]
```
