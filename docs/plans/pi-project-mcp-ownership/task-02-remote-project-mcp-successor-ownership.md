---
id: "02-remote-project-mcp-successor-ownership"
title: "Allow remote project MCP successor ownership advance"
status: complete
wave: 2
depends_on:
  - "01-fence-project-mcp-ownership"
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-PREP-005
acceptance_criteria:
  - AC-AGENTS-MCP-PREP-005.1
  - AC-AGENTS-MCP-PREP-005.2
  - AC-AGENTS-MCP-PREP-005.3
  - AC-AGENTS-MCP-PREP-005.4
system_design:
  - ../../specs/agents/system-design/agent-mcp-preparation.md
---

# Task 02: Allow remote project MCP successor ownership advance

## Summary

Bring remote agentctl project MCP preparation in line with the local project
MCP ownership fence. A replacement workflow-step execution in a shared task
container must be able to advance a known, unchanged Kandev-owned
`.pi/mcp.json` generation while predecessor cleanup remains safe and
user-modified files still fail closed.

## In scope

- Add an opt-in owned-generation advance option to the remote passthrough
  registry without changing generic conflict behavior.
- Use the option for project MCP preparation in agentctl.
- Retain predecessor cleanup claims on advance and keep user-modified or
  unknown files untouched with an ownership conflict.
- Add registry and two-manager regression tests for successor advancement,
  predecessor cleanup, merged user files, and user edits.

## Out of scope

- Changing generic passthrough conflict semantics for non-project callers.
- Changing local lifecycle project MCP ownership or persistence.
- Reworking atomic file replacement race handling outside this change.

## Acceptance

- A second manager sharing one workspace can prepare generation 1 for the
  same project MCP file after a first manager prepared it, and the file
  contains the successor endpoint.
- Predecessor cleanup leaves the successor file present; successor cleanup
  removes a Kandev-owned file after the final claim is released.
- A user-modified or user-owned merge file remains untouched and is never
  deleted; modifying an owned file produces an ownership conflict.
- Generic `Prepare` callers keep rejecting conflicting sibling generations.

## Verification

```bash
(cd apps/backend && LC_ALL=C CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 ./internal/common/passthroughconfig)
(cd apps/backend && LC_ALL=C CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 -run 'TestProjectMCPFilesOwner|TestBuiltinMCPInstanceProjectAndPassthroughTargetsUseScopedURL' ./internal/agentctl/server/process)
(cd apps/backend && LC_ALL=C CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 -race ./internal/common/passthroughconfig)
(cd apps/backend && LC_ALL=C CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 -race -run 'TestProjectMCPFilesOwner|TestBuiltinMCPInstanceProjectAndPassthroughTargetsUseScopedURL' ./internal/agentctl/server/process)
```

## Files likely touched

- `apps/backend/internal/common/passthroughconfig/registry.go`
- `apps/backend/internal/common/passthroughconfig/registry_test.go`
- `apps/backend/internal/agentctl/server/process/project_mcp_files.go`
- `apps/backend/internal/agentctl/server/process/project_mcp_files_test.go`

## Dependencies

Task 01 established the project MCP ownership contract and local successor
semantics.

## Risks

- A single project file exposes only one current Kandev endpoint, so the newest
  materialized generation is authoritative while older processes retain the
  configuration they loaded at startup.
- The check-then-rename replacement window in the shared registry is
  pre-existing and unchanged by owned advancement.

## Inputs

- [REQ-AGENTS-MCP-PREP-005](../../specs/agents/requirements/agent-mcp-preparation.md)
- [Agent MCP preparation system design](../../specs/agents/system-design/agent-mcp-preparation.md)
- [Task 01: Fence shared project MCP ownership](task-01-fence-project-mcp-ownership.md)

## Results

Implemented `PrepareOptions{AllowOwnedAdvance}` and `PrepareWithOptions` in the
passthrough registry, enabled owned advancement for agentctl project MCP
preparation, and added registry and two-manager regression coverage. Focused
package tests and race runs pass.
