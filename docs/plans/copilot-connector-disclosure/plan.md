---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Implementation plan: Copilot connector warning details

## Overview

Keep the warning visible in each affected task without suggesting that the
task has stopped. Agents owns [provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices),
including how users distinguish them from replies.

## Scope

Change only the known Copilot connector warning in task chat. No global
dismissal, connector discovery, provider configuration or receipt changes.

## Technical approach

Follow [session rendering](../../specs/agents/system-design/acp-session-events.md#render-the-session-view).
The existing `session_notice` metadata carries enough information for both
live and saved rows. Keep the comparison in `apps/web/lib/session-notices.ts`
and the localized disclosure in `SessionNoticeMessage`.

| Notice | Presentation | Evidence |
| --- | --- | --- |
| Copilot ACP, exact warning with no details | Muted expandable row | Both browser projects |
| Changed wording, supplied details, other severity, condition or provider | Existing renderer | Predicate controls |
| Unpaired assistant text | Ordinary reply | Existing echo boundary unchanged |

## ASCII UI preview

UI-01: Task chat on desktop and phone, AC 003.5, 003.8 and 003.13-15.

```text
Before: [!] Connected Connectors could not be loaded; existing local ...

Started agent Copilot
[!] Some Copilot connectors are unavailable                 Show details

[!] Some Copilot connectors are unavailable                 Hide details
    | Copilot couldn't load GitHub-managed connectors.
    | Local and self-hosted MCP servers remain available.
    | Copilot didn't report which connectors were affected.
```

The two after states are alternatives for one row. Keep the muted triangle,
visible toggle and inline explanation. Spacing is illustrative. As with the
environment preparation row, the transcript scrolls. Phone text wraps beside
the control; the full header is tappable. No hover requirement or overlay.

## Tests

`lib/session-notices.test.ts` tests `isCopilotConnectorWarning` for the
known shape and near misses (003.14). Keep the original title in API checks.

## E2E tests

Extend `copilot-skill-budget-warning.spec.ts` ("shows one quiet status row
across idle changes and reload", chromium) and
`mobile-copilot-skill-budget-warning.spec.ts` ("wraps, stays readable, and
keeps the updated row after reload", mobile-chrome) for UI-01. Verify task
isolation on desktop and tap geometry on phone.

## Work orders

- [x] [Task 01: Disclose connector details](task-01-connector-details.md)

## Decisions

2026-12-23: The user chose a visible row in each affected task over a
one-time warning. For 003.14-15, check `disclosure` across two tasks and
reload, including disclosure of the missing connector names as unknown.

## Risks

An upstream wording change deliberately restores the full generic warning.
Do not broaden the match to hide future details.

## Verification results

The [work order](task-01-connector-details.md#results) records the passing
matching controls and desktop and phone disclosure journeys.
