---
id: "01-codex-provider-replacement"
specification_version: 1
title: "Qualify Codex App Server 0.179.0"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.2
  - AC-AGENTS-MCP-APPLY-001.7
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Task 01: Qualify Codex App Server 0.179.0

## Summary

Qualify the new managed Codex App Server version before it becomes the default.
The adapter admits exact qualified versions for live task MCP package changes.

## Acceptance

- The 0.179.0 native conformance fixture preserves the conversation and applies
  two successive task MCP changes without making a second model call.
- The managed default supports provider replacement, and an unqualified patch
  version remains ineligible.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement_test.go",
    "apps/backend/internal/agentctl/server/api/provider_conformance_test.go"
  ],
  "scenarios": [
    {"id":"native-codex-provider-replacement","ac":["AC-AGENTS-MCP-APPLY-001.2","AC-AGENTS-MCP-APPLY-001.7"],"owner":"01-codex-provider-replacement","setup":"Stage the exact managed Codex binary and use the local model fixture and isolated provider home.","action":"Apply two successive task MCP changes and check the managed pin against the qualified versions.","expected":"The same idle native conversation receives both changes without a new model turn while unqualified versions stay unsupported.","check":"Native provider replacement conformance and managed default admission regression","surfaces":[]}
  ]
}
```

## Verification

Set `KANDEV_CODEX_MCP_CONFORMANCE_BIN` to the native binary from
`@openai/codex@0.179.0` and verify its version before invoking the fixture.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/codexappserver)
(cd apps/backend && go test -trimpath -tags fts5 -timeout 120s -count=1 -v -run '^TestProviderReplacementManagedCodexConformance$' ./internal/agentctl/server/api)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement_test.go`

## Dependencies

None.

## Parallelism

`sequential`

## Results

Before the admission change, the native fixture timed out waiting for safe
replacement and the managed-default regression identified 0.179.0 as
unqualified. With the exact version admitted, all three trial fixture runs
passed. The transport package and a fresh native fixture run on the final
source also passed. The release guard tests the actual managed default and
keeps unqualified patch versions outside the allowlist.

```json
[
  {
    "id": "native-codex-provider-replacement",
    "attempt": 1,
    "revision": "f6251ca702041dfbbb44f864a29d43240a07bb10-dirty",
    "digest": "c96f676a8c7d6c6abdf2e5a4350e247bad35fcff4cfa20323c1149e77eeabdec",
    "evidence": [
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-red.log",
      "~/.cache/kdev-control/runs/pr6072-fixup/default-red.log",
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-trial.log",
      "~/.cache/kdev-control/runs/pr6072-fixup/adapter-green.log",
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-green.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-red.log": "7974681ccd9510524716e608684c7ba60c048a4d9e8f66eb806f7596ff13fd8d",
      "~/.cache/kdev-control/runs/pr6072-fixup/default-red.log": "fa81d4d931644db815d85dd3834259162f772b2ff76fb0cf203c5141c9be2c68",
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-trial.log": "d4db5415f148724e45b7b38ca1c11a4b0cff844d1141476a4bcea994987cf8f9",
      "~/.cache/kdev-control/runs/pr6072-fixup/adapter-green.log": "226fa7fce9460b189da8a573e68eefc428793afd78fceafa3cae4c7a784730fe",
      "~/.cache/kdev-control/runs/pr6072-fixup/provider-green.log": "e87cbce083708dcca109f3d7eccb67c5cbf8cd909df2476dbcddf481a11185c7"
    },
    "verdict": "pass",
    "observed": "The 0.179.0 binary passed three native conformance runs with the trial admission change and one on the final source. The transport suite and managed-default regression passed. The fixture preserved the native thread, terminal, preview and editor connection across two package changes with one model call."
  }
]
```
