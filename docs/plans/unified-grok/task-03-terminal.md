---
id: "03-terminal"
specification_version: 1
title: "Launch isolated Grok terminals"
status: done
wave: 2
depends_on: ["01-runtime"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-003
acceptance_criteria:
  - AC-AGENTS-GROK-003.2
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Launch isolated Grok terminals

## Summary

The selected model and tools reach the terminal. Only explicit approval sets the flag. Existing files survive conflicts and cleanup.

## In scope

Implement the exclusive local materialization contract in manager_passthrough.go and passthrough_mcp_ownership.go. Require verified isolated worktree ownership, fail closed before generic overwrite or skip, and refuse remote PreparePassthrough. Verify TOML environment expansion using synthetic credentials, no plaintext on disk, safe cleanup and preservation of replacements. Test PermissionKeyGrokAlwaysApprove with PassthroughOnly and ACPEquivalent across chat, inference and terminal launches.

Implement the project strategy and permission flag. Inspect argv, attached tools and cleanup on success, failed start, concurrent use and user edits. Use the linked design and expand scenario inputs for any additional touched files before collecting proof.

## Out of scope

Automatic upgrades, copying secrets and unrelated provider behavior.

## Acceptance

- The selected model and tools reach the terminal. Only explicit approval sets the flag. Existing files survive conflicts and cleanup.
- Exercise the failure and recovery case described under Risks.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/agent.go",
    "apps/backend/internal/agent/agents/grok_acp.go",
    "apps/backend/internal/agent/agents/grok_acp_test.go",
    "apps/backend/internal/agent/mcpconfig/passthrough.go",
    "apps/backend/internal/agent/mcpconfig/passthrough_grok.go",
    "apps/backend/internal/agent/mcpconfig/passthrough_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/command.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough_mcpfiles_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_file_identity_unix.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_file_identity_windows.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_grok.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_grok_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_mcp_ownership.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_remote_mcp.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "docs/decisions/0014-passthrough-mcp-injection-strategies.md"
  ],
  "scenarios": [
    {
      "id": "terminal",
      "ac": [
        "AC-AGENTS-GROK-003.2"
      ],
      "owner": "03-terminal",
      "setup": "Use temporary worktrees, a recording CLI and a fixture MCP endpoint.",
      "action": "Implement the project strategy and permission flag. Inspect argv, attached tools and cleanup on success, failed start, concurrent use and user edits. Implement the exclusive local materialization contract in manager_passthrough.go and passthrough_mcp_ownership.go. Require verified isolated worktree ownership, fail closed before generic overwrite or skip, and refuse remote PreparePassthrough. Verify TOML environment expansion using synthetic credentials, no plaintext on disk, safe cleanup and preservation of replacements. Test PermissionKeyGrokAlwaysApprove with PassthroughOnly and ACPEquivalent across chat, inference and terminal launches.",
      "expected": "The selected model and tools reach the terminal. Only explicit approval sets the flag. Existing files survive conflicts and cleanup.",
      "check": "(cd apps/backend && go test -trimpath -run 'Grok' ./internal/agent/agents ./internal/agent/mcpconfig ./internal/agent/runtime/lifecycle) Retain assertion output at the nonvisual Go boundary.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Use temporary worktrees, a recording CLI and a fixture MCP endpoint. Implement the project strategy and permission flag. Inspect argv, attached tools and cleanup on success, failed start, concurrent use and user edits. The selected model and tools reach the terminal. Only explicit approval sets the flag. Existing files survive conflicts and cleanup. Preserve evidence of both outcomes including the failure described below.

```bash
(cd apps/backend && go test -trimpath -run 'Grok' ./internal/agent/agents ./internal/agent/mcpconfig ./internal/agent/runtime/lifecycle)
```

## Files likely touched

- `apps/backend/internal/agent/agents/grok_acp.go`
- `apps/backend/internal/agent/agents/grok_acp_test.go`
- `apps/backend/internal/agent/mcpconfig/passthrough.go`
- `apps/backend/internal/agent/mcpconfig/passthrough_test.go`
- `apps/backend/internal/agent/agents/agent.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_passthrough.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_passthrough_mcpfiles_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/passthrough_mcp_ownership.go`
- `apps/backend/internal/agent/runtime/lifecycle/passthrough_remote_mcp.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`

## Dependencies

01-runtime

## Risks

A shared checkout can leak credentials. Compare file bytes before and after, reject symlinks and check for secret values.

## Parallelism

sequential

## Inputs

Use the linked design, the scenario fixtures and existing adjacent tests.

## Results

Implemented in `passthrough_grok.go`, `passthrough_grok_test.go`, `mcpconfig/passthrough_grok.go`, `manager_passthrough.go`, `passthrough_mcp_ownership.go`, and `grok_acp.go`. All listed backend packages passed in `task03-full.log` (including `internal/agent/agents`, `internal/agent/mcpconfig`, and `internal/agent/runtime/lifecycle`), and Task 05 E2E verified both the fail-closed non-worktree refusal and isolated worktree `.grok/config.toml` creation without literal secrets (approval off and `--always-approve` on).

```json
[
  {
    "id": "terminal",
    "attempt": 1,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "133c3b9f4d93d386f11d5cf5ac60fadfdf3c1cd81161dbba107a619c80642f4c",
    "observed": "Focused Grok agent, MCP config and lifecycle regressions passed, including explicit approval, project files, ownership conflicts and cleanup. The earlier isolated CLI check observed expansion of synthetic HTTP headers and stdio environment values.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log": "05b0b6e67b9b8c3dfae4b34bde6b87663c5239e1fd240d9b9f3d44b9a4e0c606"
    }
  },
  {
    "id": "terminal",
    "attempt": 2,
    "revision": "97e2816cd455",
    "digest": "afc36404fefc788801a38f560fea44d42e719b76620f0cfce53e9907385e0c15",
    "observed": "The focused Grok terminal tests passed. Windows now asserts refusal.",
    "verdict": "pass",
    "resolution": "Rechecked after the PR 6282 review fixes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/terminal.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/terminal.log": "de0184de5ffb0e71e1007bf66d30068e0974597055103fff6d14a61de07ebc5d"
    }
  }
]
```
