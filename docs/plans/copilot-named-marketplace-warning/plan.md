---
created: 2026-12-09
status: implemented
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Recognize the Copilot plugin preparation warning prefix

## Overview

Route the Copilot ACP preparation warning to the status row introduced in
PR #5606. Reuse the
[existing requirement](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-008-copilot-managed-plugin-refresh-warnings)
and [session warning design](../../specs/agents/system-design/acp-session-events.md#copilot-managed-plugin-refresh-warnings).

## Evidence

A focused adapter test reproduced the problem with the prefix alone, with an
inline detail, and with multiple detail lines. All three updates became
`message_chunk` before the fix. The adapter required the full continuation
sentence and applied additional checks to the details.

## Technical approach

Match `Warning: Some plugins required by your organization admin could not be prepared`
at the start of the trimmed chunk. The prefix is sufficient. The classifier
keeps the existing Copilot, message ID, and session ownership checks. It also
keeps compatibility with the earlier warning formats.

The existing session event carries the warning type without copying the
provider text. The existing projection shows one row per session.

## Tests

Use generic detail text in the adapter regression and the mock Copilot
fixture. The adapter regression covers criteria 008.1, 008.3, and 008.4.
The existing desktop and phone scenarios cover criteria 008.1 through 008.4.

## Work orders

- [x] [Task 01. Match the Copilot warning prefix](task-01-recognize-named-marketplace-warning.md)

## Verification results

The regression test failed at the expected assertions before the prefix change.
The Go tests, lint, and desktop and phone scenarios passed after the change.
See the [work order](task-01-recognize-named-marketplace-warning.md#results)
for verification results.

## Risks

The prefix rule classifies the entire chunk as a warning. A chunk with a
message ID or a prefix that starts later uses normal handling.
