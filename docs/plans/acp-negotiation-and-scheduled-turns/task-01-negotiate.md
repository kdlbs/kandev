---
id: "01-negotiate"
specification_version: 1
title: "Negotiate ACP on local task connections"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-V2-001
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
acceptance_criteria:
  - AC-AGENTS-ACP-V2-001.2
  - AC-AGENTS-ACP-V2-001.3
---

# Task 01: Negotiate ACP on local task connections

## Summary

Remove qualifiedACPV2Version and selection-driven binary rewrites. Verify the result at the consuming connection.

## In scope

Remove qualifiedACPV2Version and selection-driven binary rewrites. Preserve launch exclusions, v1 client capabilities, MCP, diagnostics and restore. Update the public preview scope.

## Out of scope

Remote launches, new flags, new scheduling services and historical import.

## Acceptance

- Offer v2 without changing executable or optional features. Disabled and excluded paths remain unchanged.
- Restart once only on validated legacy evidence. Retire the first lease and preserve conversation identity. Fail other errors without retry.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview.go",
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agentctl/server/process/acp_preview.go",
    "apps/backend/internal/agentctl/server/process/acp_preview_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go",
    "docs/public/agents-and-profiles.md",
    "docs/public/configuration.md",
    "docs/specs/agents/requirements/acp-v2-preview.md",
    "docs/specs/agents/system-design/acp-v2-preview.md"
  ],
  "scenarios": [
    {
      "id": "selection",
      "ac": [
        "AC-AGENTS-ACP-V2-001.2"
      ],
      "owner": "01-negotiate",
      "setup": "Enable preview for cold, promoted and restored managed and native task launches",
      "action": "Use unknown IDs, updated bridges and a valid v2 peer",
      "expected": "Offer v2 without changing executable or optional features. Disabled and excluded paths remain unchanged",
      "check": "TestLocalACPSelection",
      "surfaces": []
    },
    {
      "id": "fallback",
      "ac": [
        "AC-AGENTS-ACP-V2-001.3"
      ],
      "owner": "01-negotiate",
      "setup": "Prepare legacy, v1-shaped, invalid, auth and disconnected peers",
      "action": "Initialize before opening a session",
      "expected": "Restart once only on validated legacy evidence. Retire the first lease and preserve conversation identity. Fail other errors without retry",
      "check": "TestLegacyRestart",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Match each scenario above to its named check and record independent readback. A skipped fixture cannot establish support.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acpv2)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/acp_preview.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agentctl/server/process/acp_preview.go`
- `apps/backend/internal/agentctl/server/process/acp_preview_test.go`
- `docs/public/agents-and-profiles.md`
- `docs/public/configuration.md`

## Dependencies

None.

## Risks

Some peers echo v2 with a legacy envelope. Test both reply shape and process count.

## Parallelism

sequential

## Inputs

Use the linked design sections on launch admission, negotiation and recovery.

## Results

```json
[
  {
    "id": "selection",
    "attempt": 1,
    "observed": "Local ACP task launches with the preview enabled offer v2 regardless of agent name, distribution, or release while preserving the chosen executable and excluded paths. TestLocalACPSelection and TestLocalACPV2KeepsChosenNativeExecutable passed, together with targeted lifecycle/process/acpv2/scheduled suites, public docs, and spec validation.",
    "revision": "fb1cf346e54f099f073a27f18b6ac8b151fad99f+uncommitted-working-tree",
    "digest": "6ffb0bed0c8fda03f2843794dfd63bde3aed9a05672139c990562309b9c3845d",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/task01-verification.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/spec-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/task01-verification.log": "460ac8807bd35da55c316989e95eef0612c8e6b7e684759d25cf03a933603e1f",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log": "4b5c0b476d496188a568a1d1580c376535253b7424075bc8a34a2153a015f0a5",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log": "b29b9d98325962b617361bf93c1c912077313e2652a35d52123712f9d8f80872",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/spec-validation.log": "4513755ec784841b9c01f2aff3fb5b083b35f8f23c998f72402f270cb2d6ffd4"
    }
  },
  {
    "id": "fallback",
    "attempt": 1,
    "observed": "Legacy, v1, invalid, auth and disconnected peer coverage passed. TestLegacyRestart and TestLegacyRestartReplacesLaunchScopedPluginLease prove one fresh v1 fallback, retirement of the first launch-scoped plugin lease and preserved conversation identity. Fallback environment restoration now preserves the pre-injection user configuration and removes the retired plugin bootstrap when fresh preparation fails (TestOpenCodePluginFallbackEnvironmentRestoresBaseConfiguration). The real OpenCode 2.5.1 packaged scheduled-turn test passed through the fresh v1 fallback process. The fallback test now compares decoded bootstrap paths on every platform.",
    "revision": "fb1cf346e54f099f073a27f18b6ac8b151fad99f+uncommitted-working-tree",
    "digest": "6ffb0bed0c8fda03f2843794dfd63bde3aed9a05672139c990562309b9c3845d",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/task01-verification.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/real-opencode-e2e.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-round3-plugin.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/ci5935-rerun.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/ci5935-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/task01-verification.log": "460ac8807bd35da55c316989e95eef0612c8e6b7e684759d25cf03a933603e1f",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log": "4b5c0b476d496188a568a1d1580c376535253b7424075bc8a34a2153a015f0a5",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/real-opencode-e2e.log": "ec74f0c4849f188cf5725b87e6873171897a12adceddd193e79283c34f83fa51",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log": "b29b9d98325962b617361bf93c1c912077313e2652a35d52123712f9d8f80872",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-round3-plugin.log": "51833489c6702d86a617635671b67c064b31b6d5b3bb97c6f91ee686155fb433",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/ci5935-rerun.log": "0dfe33cc6af590b6784f942e9172b9657d6fbfc21cfca1d89e1d4b75a4db39e7",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/ci5935-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
