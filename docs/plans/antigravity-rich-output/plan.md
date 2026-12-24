---
created: 2026-12-22
status: done
requirements:
  - REQ-AGENTS-AGENT-RICH-OUTPUT-001
  - REQ-AGENTS-AGENT-RICH-OUTPUT-002
system_design:
  - ../../specs/agents/system-design/agent-rich-output.md
legacy_specs: []
---

# Implementation Plan: Restore Antigravity rich output

## Overview

Repair one provider adapter in a single sequential order. The existing
[requirements](../../specs/agents/requirements/agent-rich-output.md) already
cover native rendering, trusted identity and replay.

## Scope

### In scope

Preserve accepted version 2 reports from Antigravity through chat replay, using
backend-owned MCP package provenance for the exact ACP session.

### Out of scope

Historical reconstruction, update-only discovery, new renderers, schema
changes and changes to other agents. Publication is deferred to the assigned PR step.

## Technical approach

The raw opening frame contained three FilePreview elements. The normalized
event was shell_exec and the database stored tool_execute with 21 stdout
bytes. The successful acknowledgement contains no presentation data.
Antigravity falls through to the default dialect, so execute wins in normalize.go.

Register an Antigravity parser in newACPDialect in dialect.go. Use the existing
adapter_tools.go opening override and streams.NewMCPTool to replace the shell
payload before tracking. Preserve default configuration behavior. Keep wrapper
recognition specific to call_mcp_tool and the complete server/tool/arguments
shape. For canonical Kandev servers, corroborate the provider-reported name
against host-injected package names supplied to the exact ACP session. Accept
complete terminal arguments only when they match the tracked server and tool.

| ACP input | Behavior | Proof |
| --- | --- | --- |
| Antigravity complete wrapper and matching backend session provenance | Keep qualified identity and final arguments across updates | Session-provenance lifecycle regression |
| Foreign server with matching tool | Preserve foreign namespace, no native report | Negative fixture |
| Missing fields, ordinary execute or title alone | Retain default handling | Negative fixtures |
| Cursor and Grok | Keep existing dialects and late promotion | Existing ACP tests |

## ASCII UI preview

UI-01. Completed task chat on desktop and phone, live and after reload
(AC-AGENTS-AGENT-RICH-OUTPUT-001.13, .17, .18 and 002.6).

```text
Before                         After
> MCP Tool                     Remote failure mockups
  Rich output accepted.        [Prepare failure image]
                               [Controller failure image]
                               [Remote failure image]
Assistant reply                Assistant reply
```

One standalone report preserves the supplied order. Titles are illustrative.
Phone cards fit the transcript width and scroll with the chat. Each opens the
existing file viewer. Pending activity and failed calls retain existing states.

## Tests

TestAntigravityMCPRichOutput and
TestAntigravityBuiltinMCPProvenanceFollowsSessionDelivery in
dialect_antigravity_test.go cover AC-AGENTS-AGENT-RICH-OUTPUT-001.1, .13 and
002.9 through adapter events and session transitions.

## E2E tests

UI-01 uses builtin-rich-output.spec.ts on chromium and
mobile-builtin-rich-output.spec.ts on mobile-chrome for 001.13, .17, .18,
002.6 and .9. These exercise the same canonical identity with two images and
a table. The adapter fixture carries the three original image positions.

## Work orders

- [x] [Task 01: Preserve Antigravity MCP calls](task-01-preserve-mcp.md)

## Verification results

The adapter regression reproduced the shell_exec fallback and a partial-argument
update gap before the correction. The backend now checks host-injected package
provenance for the exact Antigravity session and refreshes arguments from a
matching complete terminal wrapper. Cursor and Grok controls pass. Desktop and
emulated phone Playwright checks passed live and after reload using the
built-in report fixture. See the work order for exact evidence. Live Antigravity
was not exercised.

## Risks

A provider-reported built-in name must remain bound to host-owned package
delivery for that exact session. A completion update could erase accepted
input. Verify both boundaries locally before broad CI.
