---
created: 2026-12-14
status: done
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Show each Copilot connector warning once

## Overview

[Issue #5878](https://github.com/kdlbs/kandev/issues/5878) captures Copilot CLI
1.0.125 sending a root warning immediately followed by its ID-less text before
`session/new` returns. On `db1f69dc0648`, a temporary Go overlay replayed the
pair through the adapter. The assistant chunk escaped before binding and the
notice appeared after binding. The text-only control produced one chunk.

`qualifyCopilotNativeWarning` constructs a generic notice but returns an empty
echo for `managed_connectors_unavailable`. The ordered worker therefore has
nothing to compare with the next update. Returning the original message for
this category in a temporary overlay gave one notice and zero chunks. The
control and targeted skill-budget and structured advisory tests passed.

## Scope and technical approach

Follow [provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
and the [binding design](../../specs/agents/system-design/acp-session-events.md#startup-binding-and-echo-consumption).
Keep the generic receipt key. Reuse the one-shot candidate only for an accepted
pair. Exclude historical cleanup, provider configuration, storage changes,
other categories and chat component changes.

## ASCII UI preview

UI-01. Task chat after startup and reload, desktop and phone.
The scrolling transcript keeps its existing controls and wraps the full provider
text within the phone width. Text below is abbreviated. The single warning
before the reply is required by 003.5, 003.8 and 003.13.

```text
Before                            After
Assistant  Warning: Connected...  [!] Connected Connectors could not be loaded...
[!] Connected Connectors...       Assistant  Fixture ready.
Assistant  Fixture ready.
```

## Tests and work orders

[01. Pair the connector warning](task-01-pair-connector-warning.md) is done and
has no dependencies. `TestObservedCopilotConnectorWarningPair` covers the
startup pair, qualification keeps the generic notice while consuming the exact
echo, and both browser projects verify receipt replay and UI-01. See the
[results](task-01-pair-connector-warning.md#results) and
[commands](task-01-pair-connector-warning.md#verification).

## Risks

Matching by text alone could hide genuine replies. Treat mismatches and
unsubscribed text as normal input. A second equal advisory has its own receipt.

## Verification results

The focused adapter, mock-agent, and SQLite projection tests pass, and the full
ACP adapter package remains green. The backend build, changed-package Go lint,
web typecheck and Oxlint, specification catalog and linter, and `git diff
--check` pass. Playwright passed on desktop and phone. The captured pair stays
silent before binding, then publishes one warning with the original title and no
assistant echo. The connector row precedes the skill-budget row and setup reply,
survives reload, adds no turn or unread activity, wraps on phone without
overflow, and a later reply remains normal.

## Open questions

None.
