---
id: 01-trim-tool-metadata
title: Trim MCP discovery metadata
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-MCP-DISCOVERY-002
  - REQ-AGENTS-AGENT-RICH-OUTPUT-002
  - REQ-AGENTS-AGENT-RICH-OUTPUT-003
  - REQ-TASKS-MCP-CREATE-TASK-PROFILE-VALIDATION-001
acceptance_criteria:
  - AC-AGENTS-MCP-DISCOVERY-002.2
  - AC-AGENTS-AGENT-RICH-OUTPUT-002.2
  - AC-AGENTS-AGENT-RICH-OUTPUT-002.10
  - AC-AGENTS-AGENT-RICH-OUTPUT-003.11
  - AC-TASKS-MCP-CREATE-TASK-PROFILE-VALIDATION-001.4
system_design:
  - ../../specs/agents/system-design/mcp-tool-discovery-guidance.md
  - ../../specs/agents/system-design/agent-rich-output.md
  - ../../specs/tasks/system-design/mcp-create-task-agent-profile-validation.md
---

# Trim MCP discovery metadata

## Scope

Shorten the seven largest Core tool descriptions from the reproduction.
Generate the Rich Output discovery schema without example annotations.
Retain the typed examples for validation and update the authoring guide and
agent prompts. Keep registrations, input fields, and validation rules.
Provider budgets and fallback behavior are outside this work.

## Acceptance

- The shortened descriptions preserve the rules needed to call each tool.
- The generated Rich Output schema carries the closed component contracts.
  The separate examples pass backend and web validation.
- The Antigravity ACP replay exposes all Core tools and invokes the mock
  task creation and user question tools.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server ./internal/sysprompt)
pnpm --dir apps --filter @kandev/web rich-output:check
pnpm --dir apps --filter @kandev/web test scripts/generate-rich-output-catalog.test.ts lib/rich-output
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

Replay the registered definitions with `acpdbg` and a loopback mock endpoint.
Read the tool inventory from Antigravity's generation metadata and check the
mock wire traffic for completed calls.

## Results

The backend tests, generator check, 161 web tests, and documentation checks
passed. The eight changed tool definitions retain their argument constraints,
output schemas, and tool annotations. The generated examples pass the
backend validator.

The full mock catalog shrank from 73,755 to 56,814 bytes. On Antigravity CLI
1.5.15 with 35 workspace skills, the replay exposed all 48 Core tools, up
from 46. Task creation and user questions reached the mock server. Rich
Output still fell outside this session's budget.
