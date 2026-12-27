---
id: "01-add-maki-acp-agent"
specification_version: 1
title: "Add the Maki ACP agent"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MAKI-ACP-001
  - REQ-AGENTS-MAKI-ACP-002
  - REQ-AGENTS-MAKI-ACP-003
acceptance_criteria:
  - AC-AGENTS-MAKI-ACP-001.1
  - AC-AGENTS-MAKI-ACP-001.2
  - AC-AGENTS-MAKI-ACP-002.1
  - AC-AGENTS-MAKI-ACP-002.2
  - AC-AGENTS-MAKI-ACP-002.3
  - AC-AGENTS-MAKI-ACP-002.4
  - AC-AGENTS-MAKI-ACP-003.1
  - AC-AGENTS-MAKI-ACP-003.2
  - AC-AGENTS-MAKI-ACP-003.3
  - AC-AGENTS-MAKI-ACP-003.4
  - AC-AGENTS-MAKI-ACP-003.5
system_design:
  - ../../specs/agents/system-design/maki-acp-agent.md
---

# Task 01: Add the Maki ACP Agent

## Summary

Add `agents.MakiACP`, register it, allow its probe, and document it. A host
with Maki is then detected, signed in, launched over ACP and passthrough, and
resumed without a custom agent definition.

## In scope

- `maki_acp.go`, logos, the registry entry, and the probe allowlist entry.
- The shared ACP agent matrix and coverage lists, and Maki-specific tests.
- The Maki section in `docs/public/agents-and-profiles.md`.

## Out of scope

- ACP adapter and frontend changes, passthrough MCP, and Windows installation.

## Acceptance

1. The Go tests below pass.
2. A live Maki host is detected, runs a task with an approved and a denied tool
   call, uses a Kandev MCP tool, and resumes after a backend restart.
3. The specification and public-docs validators pass.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/maki_acp.go",
    "apps/backend/internal/agent/agents/maki_acp_test.go",
    "apps/backend/internal/agent/agents/logos/maki_light.svg",
    "apps/backend/internal/agent/agents/logos/maki_dark.svg",
    "apps/backend/internal/agent/agents/new_acp_agents_test.go",
    "apps/backend/internal/agent/registry/registry.go",
    "apps/backend/internal/agent/registry/provider_coverage_test.go",
    "apps/backend/internal/agent/registry/runtime_update_coverage_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_config_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "declarations",
      "ac": ["AC-AGENTS-MAKI-ACP-001.1", "AC-AGENTS-MAKI-ACP-001.2", "AC-AGENTS-MAKI-ACP-002.1", "AC-AGENTS-MAKI-ACP-002.3", "AC-AGENTS-MAKI-ACP-002.4", "AC-AGENTS-MAKI-ACP-003.2", "AC-AGENTS-MAKI-ACP-003.3", "AC-AGENTS-MAKI-ACP-003.4", "AC-AGENTS-MAKI-ACP-003.5"],
      "owner": "01-add-maki-acp-agent",
      "setup": "Fake maki and curl executables on PATH",
      "action": "Load the registry, detect Maki, build every command, run the install script, and build a container config",
      "expected": "Every argv, detection result, install outcome, credential target, and session mount matches the requirements",
      "check": "The Go test commands under Verification",
      "surfaces": []
    },
    {
      "id": "live-task",
      "ac": ["AC-AGENTS-MAKI-ACP-001.2", "AC-AGENTS-MAKI-ACP-002.1", "AC-AGENTS-MAKI-ACP-002.2", "AC-AGENTS-MAKI-ACP-002.3", "AC-AGENTS-MAKI-ACP-002.4", "AC-AGENTS-MAKI-ACP-003.1"],
      "owner": "01-add-maki-acp-agent",
      "setup": "A disposable Kandev instance, the real maki binary, and a local stand-in for the model API",
      "action": "Sign in, run a worktree task, approve and deny commands, call a Kandev MCP tool, cancel, restart the backend, continue, and run a passthrough task",
      "expected": "The approved command changes the worktree, the denied one does not run, the conversation continues in the same Maki session, and the passthrough prompt is submitted",
      "check": "Inspect the task page, the worktree, and the requests received by the stand-in",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
cd apps/backend
CGO_ENABLED=1 go test -trimpath -tags fts5 ./internal/agent/agents ./internal/agent/registry \
  ./internal/agent/remoteauth ./internal/agentctl/server/utility
CGO_ENABLED=1 go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'SessionDir'
cd ../..
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
```

## Resume

```json
{
  "progress": "Code, tests, specifications, and public docs are complete. The Go tests and the live macOS task pass.",
  "files": "maki_acp.go and its tests, registry.go, acp_executor.go, the shared agent matrices, and docs/public/agents-and-profiles.md",
  "evidence": "See Results. The live run used a stand-in for the model API, so no provider account was involved.",
  "remaining": "A container or remote executor task, a real provider sign-in, and a manual check by a maintainer or contributor.",
  "next": "Run one Docker executor task with Copy auth files selected, then promote the requirement and design."
}
```

## Results

The commands in Verification pass on macOS arm64. They also pass on Linux
x86_64 as root. The Linux run covers the registry, remoteauth, agentctl
utility, and lifecycle `SessionDir` commands. The PR description lists seven
baseline failures: four in `runtime/lifecycle`, two in `backendapp`, and one in
`runtime/agentctl/launcher`. The verification commands do not run `backendapp`
or `launcher`. The lifecycle command runs only the `SessionDir` tests, so the
four lifecycle failures are not covered by it unless they are in that set.

The shadowed-install test skips as root. It passes when the test binary runs as
an unprivileged user, because the installer then skips the read-only stale
directory.

Live checks on macOS arm64 with Maki 0.8.2 and a local stand-in for the model
API:

- Kandev detected Maki, created a profile from the probed model and mode, and
  showed the logo.
- A worktree task asked before `touch demo.txt`. Approve created the file. Deny
  returned a rejection to the model and ran nothing.
- Maki loaded and called Kandev's `list_workspaces_kandev` MCP tool.
- Cancel stopped the turn. A model change and plan mode applied in the session.
- After a backend restart the next prompt carried the full conversation and the
  changed model, in the same Maki session file.
- A passthrough task with the prompt `help` ran as
  `maki --model <model> -- help`, and resumed with `-c` after a restart.
- Without a provider, the profile page asked for a login. Its terminal ran
  `maki auth login`, and a saved key cleared the warning.
- The install script placed the official build in the first writable PATH
  directory. A failed release lookup made it exit with an error.
- In Linux arm64 containers, Maki read a sign-in seeded by
  `SeedAgentSessionDir` through the session mount. A second container resumed
  the session of the first. This used `docker run`, not the Docker executor.
