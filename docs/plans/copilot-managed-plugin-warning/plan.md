---
created: 2026-11-30
status: done
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Fix plan for repeated Copilot maintenance warnings

## Overview

Copilot retries organization-managed plugin refreshes while a session is idle.
When it reports the marketplace failure as ACP text, Kandev creates an assistant
message. Show one muted status row for this warning throughout the session.
[GitHub issue #5596](https://github.com/kdlbs/kandev/issues/5596)

The Agents system owns the fix because its ACP adapter translates provider
events. The session service stores the first occurrence, and chat renders it.
[Requirements](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-008-copilot-managed-plugin-refresh-warnings)
· [System design](../../specs/agents/system-design/acp-session-events.md#copilot-managed-plugin-refresh-warnings)

## Evidence

- The issue reports six persisted assistant replies and six completed turns.
  It identifies a native warning with the type `managed_plugins` and an ACP
  text update with no message ID.
- The existing filter suppresses two routine `Info` formats. The marketplace
  failure reaches ordinary assistant-text conversion in `adapter_updates.go`.
  [PR #5559](https://github.com/kdlbs/kandev/pull/5559)
- A temporary Go test replayed two synthetic ACP frames into the idle Copilot
  adapter. Both became ordinary `message_chunk` events.
- A second test sent the normalized text through the canonical inbox with no
  active turn. The projector wrote a `message` row, created one turn, and made
  the session unread.
- Both tests ran on `17bcc4d07434`, one commit after the reported `21b1716bb8`.
  The temporary tests were removed.
- The notification gateway subscribes to `TurnCompleted` for **Agent turn
  finished**. The issue reports zero actual notification deliveries.

## Scope

The repair covers live Copilot ACP warnings for the reported non-blocking
marketplace failure. It covers the first delivery, retries, and reconnection on
desktop and phone.

Excluded work includes historical transcript cleanup, the two routine `Info`
filters, and broader ACP notice capability support. The standard notice work
order owns that capability.
[Standard ACP notices](../acp-schema-1-28-adoption/task-04-provider-notices.md)

## Technical approach

1. Match the reported warning in the Copilot dialect before assistant activity
   or turn processing. Use a sanitized warning from the affected CLI to pin the
   classifier test.
2. Commit the first warning time on the Kandev session with the delivery
   cursor. Key the notice by session and warning type.
3. Send the first committed value to subscribed session views. Read it on
   session hydration. Use the existing transcript status placement helper to
   show the row. Exclude it from the unread divider.

The message table requires a turn foreign key. The session timestamp gives the
warning a durable place in sessions with empty history. One nullable column
also keeps the value independent of writes that replace session metadata.

## ASCII UI preview

**UI-01. Copilot session transcript after two idle marketplace retries**

The reported timeline shows a new assistant entry at each retry.

```text
Agent    Here is the current progress.
         -------- New --------
Agent    Warning: Managed plugin refresh failed.
Agent    Warning: Managed plugin refresh failed.
```

The fixed timeline shows the warning at its first occurrence.

```text
Agent    Here is the current progress.
 (i)     Copilot could not refresh your organization's plugins.
         It will continue with the current setup.
```

Desktop and phone share the row. On a phone, the text wraps within the existing
transcript scroller. The composer remains the primary control. Use the inline
Copilot interruption status as the styling precedent. The row uses plain text.
The preview covers criteria `008.1` through `008.3`.

## Tests

| Surface | Evidence |
| --- | --- |
| ACP adapter | The repeated idle frame goes through the warning path. Chunks with a message ID, other providers, and other warnings follow normal conversion. |
| Delivery and persistence | The first event commits a session timestamp and its cursor. Rollback, replay, competing deliveries, reconnect, and pruning preserve one occurrence. |
| Lifecycle and notifications | An idle warning leaves the turn count at zero. An active-turn warning leaves that turn open. The warning emits zero notification-triggering events. |
| Session view | Session update and hydration use the same first timestamp. The divider skips the notice and still marks a subsequent reply. |
| Desktop and phone | Playwright exercises mock Copilot. It checks one muted row, reload, no unread indicator, and a normal reply after the warning. |

## Work orders

- [x] [Task 01. Show the Copilot warning once](task-01-show-warning-once.md) (done)

## Verification results

The temporary reproductions failed at the expected assertions on the base
revision. The fix now routes the verified warning as a session-scoped event,
commits the first timestamp with the delivery cursor, and renders one local row.
The focused ACP adapter, lifecycle, SQLite projection, and orchestrator tests
pass. The web unit tests, typecheck, localization check, specification catalog,
specification linter, public-doc validation, and SQL guard pass. Playwright
passed for desktop and phone, including the check that two idle warnings add no
turn or unread marker and that the next prompt produces its own reply and turn.
Review follow-up retained callback-before-projection ordering for ordinary
events, made the warning's first-write result authoritative, added marker-gated
receipt retirement, tightened the warning classifier, reconciled the session
snapshot after subscription readiness, and placed the row chronologically
before activity grouping.

## Risks

- Synthetic replay proves the routing defect. Validate the exact match
  literals against a sanitized capture from the affected Copilot release.
- The design treats different remote error details within this continuation
  warning as the same condition. The row uses a localized summary.
- A late WebSocket update or old HTTP response can arrive after reconnect.
  Session hydration and live updates need one stable first occurrence. The
  client keeps the earliest committed timestamp when both arrive.
