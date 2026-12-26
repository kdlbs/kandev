---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-AGENT-RICH-OUTPUT-001
system_design:
  - ../../specs/agents/system-design/agent-rich-output.md
legacy_specs: []
---

# Preserve Codex rich output

## Overview

Restore inline rich output when a Codex MCP tool starts with an update frame.
Preserve the validated tool identity and arguments for the completion frame.

## Work orders

- [x] [Task 02: Preserve Codex update-first rich output](task-02-codex-rich-output.md)

## Rich-output regression

The observed Codex call starts with tool_call_update, kind execute, an explicit
is_mcp_tool_call marker, and complete server/tool/arguments. Completion carries
only rawOutput. Raw logs show accepted FilePreview arguments, while normalized
frames and persisted messages contain shell_exec with an empty command. Existing
Codex MCP tests start with tool_call and do not cover this sequence. Preserve MCP
identity from the first update through completion; do not infer identity from
titles or repair historical rows from logs. Reuse active AC-AGENTS-AGENT-RICH-OUTPUT-001.1
and .13 rather than inventing a new requirement.

UI-03, desktop and phone, restores the existing inline rich-output composition:

```text
Before: [Terminal: show_rich_output_kandev >]
After:  Disk usage banner mockups
        [ Image FilePreview               ]
```

Phone retains one contained column, the existing preview preference, touch
viewer, and transcript scroll owner. No new UI controls or styles are proposed.
Task 02 owns focused adapter tests and desktop/phone rich-output replay checks.

## Verification results

Focused ACP tests, 15 renderer tests, and managed Chromium desktop and phone
tests passed. The browser cases verify inline rendering, reload, image viewer
interaction and a missing preview alongside a valid image. PR fixup verified
that the browser is subscribed before the fixture starts and checked the tool
error before and after reload on both viewports. The focused ACP run also
covered ordinary shell execution and independent sessions reusing a wire ID.
