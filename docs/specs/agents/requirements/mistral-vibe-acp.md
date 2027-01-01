---
status: active
system: agents
created: 2026-11-30
updated: 2026-11-30
owners:
  - kandev
---

# Mistral Vibe ACP requirements

## Requirements

### REQ-AGENTS-MISTRAL-VIBE-001: Start a custom Vibe ACP session

- **AC-AGENTS-MISTRAL-VIBE-001.1:** An operator who registers `vibe-acp` as a
  custom ACP agent shall be able to start a structured session with its
  selected built-in MCP packages. This applies when Vibe reports its
  implementation name and omits its MCP transport capabilities.

The [built-in MCP package requirements](builtin-mcp-management.md) govern
which packages the session can use.
