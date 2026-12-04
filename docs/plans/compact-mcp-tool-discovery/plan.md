---
created: 2026-11-30
status: complete
requirements:
  - REQ-AGENTS-MCP-DISCOVERY-002
  - REQ-AGENTS-AGENT-RICH-OUTPUT-002
  - REQ-AGENTS-AGENT-RICH-OUTPUT-003
  - REQ-TASKS-MCP-CREATE-TASK-PROFILE-VALIDATION-001
system_design:
  - ../../specs/agents/system-design/mcp-tool-discovery-guidance.md
  - ../../specs/agents/system-design/agent-rich-output.md
  - ../../specs/tasks/system-design/mcp-create-task-agent-profile-validation.md
---

# Compact MCP tool discovery

Antigravity ACP can omit large MCP definitions when its shared customization
budget fills. Reduce repeated Core descriptions and move Rich Output examples
out of the advertised schema. Preserve the tool argument and validation
contracts. [Upstream issue](https://github.com/google-antigravity/antigravity-cli/issues/1530)

The [work order](task-01-trim-tool-metadata.md) covers the descriptions,
generated schema, authoring guidance, and verification. Check the catalog
export alongside the backend tool and prompt tests. Replay the updated
definitions through ACP with the workspace skills loaded. The count can vary
with agent versions, skills, and extra servers.
