---
status: current
system: ui
requirements:
  - REQ-UI-INBOX-TRIAGE-001
  - REQ-UI-INBOX-TRIAGE-002
  - REQ-UI-INBOX-TRIAGE-003
  - REQ-UI-INBOX-TRIAGE-004
  - REQ-UI-INBOX-TRIAGE-005
---

# Inbox Triage System Design

## Purpose and boundaries

One backend read composes the task-owned item types. The page adds the pull
request projection, which keeps its own read because it has separate health,
paging, and provider retry. No source changes its eligibility rules.

This design uses but does not own clarification resolution, permission response,
recovery decisions, failure selection, pull request evidence, message admission,
and the session read cursor.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-INBOX-TRIAGE-001` | [Page](#page), [Phone](#phone) |
| `REQ-UI-INBOX-TRIAGE-002` | [Inbox read](#inbox-read), [Count](#count), [Row actions](#row-actions) |
| `REQ-UI-INBOX-TRIAGE-003` | [Hidden state](#hidden-state) |
| `REQ-UI-INBOX-TRIAGE-004` | [Ask agent to fix](#ask-agent-to-fix), [Keyboard](#keyboard) |
| `REQ-UI-INBOX-TRIAGE-005` | [Updates](#updates) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `internal/inbox` (new) | Composes sources, applies hidden state, serves the read and hide routes, supplies the boot summary |
| Source readers | Existing repository queries for questions, unanswered questions, recovery blocks, and failed tasks. Pending interactions gain a workspace filter |
| `internal/github` attention service | Adds a revision and a fix target to each task, and applies hidden state through a small port |
| Inbox slice and controller (web) | One store entry per workspace. Replaces the Needs-you and Failed slices and controllers |
| Inbox page (web) | Merges both reads into rows, tabs, and count |

The existing clarification, failed, and recovery HTTP routes remain for their
other callers. The feature flag gates the new routes at registration, as it does
the existing ones.

## Data and contracts

### Inbox read

`GET /api/v1/inbox?workspace_id=<id>&view=needs-you|hidden|updates`

```text
{ view, items: [Item], sources: {<kind>: {status: ok|unavailable, has_more}},
  hidden_total, next_wake_at }
Item: { kind, key, revision, group, task_id, task_title, session_id, since,
        hidden: {state, snooze_until} | null, <detail for the kind> }
```

| Kind | Key | Revision | Detail |
| --- | --- | --- | --- |
| `question` | pending id | empty | Existing bundle view |
| `permission` | session id and request id | empty | Existing pending interaction view |
| `recovery` | block id | empty | Reason category |
| `unanswered` | pending id | empty | Existing unanswered view |
| `failed` | task id | selected session id and failure instant | Existing truncated reason |
| `update` | task id | finished session id and newest result message id | Agent name, finish time |

- `workspace_id` is required. An unknown view is a client error.
- Each source is limited to 50 items and reports `has_more`. Sources are read in
  parallel under the existing 10 second limit. A failed source returns
  `unavailable` and no items. Workspace authorization failure fails the request.
- The server orders items and removes a failed task when the same response has a
  visible blocking item for it. If a blocking source is unavailable, the failed
  row stays: a duplicate is safer than a missing item.
- Recovery items join the task to exclude archived tasks.
- `next_wake_at` is the earliest snooze end, so a client that never opened the
  Inbox can refresh at that time.

### Hidden state

New table `inbox_item_sidecar(user_id, workspace_id, item_kind, item_key,
revision, state, snooze_until, updated_at)` with primary key
`(user_id, item_kind, item_key)`. It serves permission, recovery, failed, and
pull request items. Questions and unanswered questions keep
`clarification_inbox_sidecar`, so existing state needs no migration.

- `PUT /api/v1/inbox/hidden` takes `workspace_id`, `kind`, `key`, `revision`,
  `state`, and `duration`. `DELETE` takes the identity only. Both are idempotent.
- The server resolves the item inside the authorized workspace before it writes,
  and answers not found otherwise. Durations are the existing 1h, 4h, and 24h.
  `dismissed` is accepted only for questions and failed tasks.
- An item is hidden when its row matches the current revision and is dismissed or
  its `snooze_until` is later than server time. A stale revision has no effect and
  is replaced by the next write.
- Hidden state is applied before the source limit, so hidden items use no space
  in the page. `hidden_total` counts all of them.

The pull request projection sets `revision` to a digest of its sorted actionable
pull requests: host, owner, repository, number, head commit, and reason codes.
Observation times and stale markers are excluded because every poll changes them.
The digest covers the whole task, also when a page carries only part of its pull
requests. A task with more than 200 of them has no revision and offers no snooze.
Hidden pull request tasks are filtered by the server in both the list
and boot reads, and are returned by the same endpoint with `view=hidden`.

### Count

The count is the number of Needs-you items plus visible pull request tasks. The
page and the sidebar use one selector over the two store entries. Boot state
carries the same bounded summary for each. `has_more` adds a plus sign to the
value. The value never carries a warning: notices for an unavailable source
appear only in the list. Pull request health follows the
[pull request attention design](../../integrations/system-design/inbox-pr-attention.md).

## Control flow

1. Boot state supplies the count and next wake time.
2. The sidebar bridge refreshes both reads on the existing Inbox events, on
   permission and recovery changes, on reconnect, on focus, at the wake time, and
   every 60 seconds while visible. The existing refresh coordinator combines
   bursts. Hide and restore publish no event: the acting client updates at once,
   and the user's other open clients update at their next refresh.
3. The page reads `needs-you`, and reads `updates` and `hidden` for their tabs. A
   response for another workspace or an older request is ignored.

### Page

A column of at most 880px holds the tabs and two groups. `InboxRow` provides the
layout: type icon, title, one detail line, actions, and menu. One small component
per kind fills it. The tab parser maps `failed` to `needs-you`. A pull request
row lists several pull requests under one task and keeps the provider links and
the health notice, which moves above the groups in its compact form.

A simple question uses `useClarificationGroup` to record and submit the option,
so concurrent answers, retries, and outcomes behave as in the full panel. Write
an answer opens that panel in the row.

### Row actions

| Kind | Main action | Menu |
| --- | --- | --- |
| Question | Options, or Answer | Open task, snooze, dismiss |
| Permission | Review: opens `PermissionAnswer` in the row | Open task, snooze |
| Recovery | Open task | Open task, snooze |
| Unanswered | Answer: the existing late answer message | Open task, close, snooze |
| Failed | Open task | Open task, snooze, dismiss |
| Pull request | Ask agent to fix, or Open task | Open task, pull request links, snooze |

Desktop also shows Open task and Close as row buttons. A late answer calls the
existing `late-answer` close route after its message is admitted. If that call
fails, the row stays and retries only the close, never the message.

### Ask agent to fix

The attention response adds `fix_session_id`: the task's primary session, or
empty when there is none or it is completed, failed, or cancelled, because
message admission rejects ended sessions. The button also needs a fixable reason
that is current, not stale.

The client builds one message from the pull requests and reasons. It uses the
admission path of `useLateClarificationMessage`, extracted into a shared hook that
hydrates the session and sends with a stable client message id. The id is kept
per task and revision, so a retry is the same message. The accepted state lives in
memory for that revision. Once the agent runs, the existing eligibility rule
removes the row. The response also carries `fix_session_turn_id`, the session's
latest completed turn. When it changes, the accepted state expires, so a row that
returns with the same reasons offers the action again. An unconfirmed send keeps
its message id.

Before it sends, the client reads the session again and sends only if that session
is still primary. Otherwise it refreshes the row, and the operator selects again.
Late answers may target another session and skip this check.

### Keyboard

The list uses one tab stop with a moving focus. `j`, `k`, and the arrow keys
move, Enter runs the main action, `o` opens the task, and `s` opens the snooze
durations. The handler is on the list element, ignores events from editable
elements, buttons, and open overlays, and is not registered globally. For a
simple question, Enter moves focus to its first option and submits nothing.

### Updates

The query selects non-archived, non-ephemeral tasks with no starting or running
session, whose primary session finished a turn within 14 days and is unread by
the shared `SessionUnreadState` rule. The server removes tasks with a visible
Needs-you item, including a visible pull request row on any page, before it
applies the 50-item limit. If it cannot determine them, the read fails. Without an
active GitHub connection there are no pull request rows to remove.

`POST /api/v1/inbox/updates/read` takes the workspace and up to 50 pairs of
session and message ids. It checks each session against the workspace and calls
`MarkSessionRead`, whose cursor only moves forward. The message id comes from the
list, so later messages stay unread.

`useSessionReadTracking` advances the cursor when the divider, the dot, or the
Inbox feature is on. The divider and dot settings alone control their display.

## Failure and recovery

| Failure | Result |
| --- | --- |
| One source fails | Named inline notice with retry; other items stay; count unmarked |
| Whole read fails | Notice with retry; rows of the other read stay usable, also in Snoozed |
| Hide or restore fails | Row returns with an error |
| Permission already answered | Row leaves after refresh |
| Message is not admitted | Row shows the error and Try again with the same id |
| Updates read fails | Error only on the Updates tab |

## Persistence

The new table is additive for SQLite and PostgreSQL. Rows are deleted with their
workspace, and expired snoozes are deleted when the same user next writes. Disabling the
feature or downgrading leaves the table unused.

## Security

Reads need workspace read access. Hide routes need the same access, and the user
id comes from the request identity. Answering a permission, closing a question,
and sending a message keep their existing authorization. Failure reasons keep
their existing truncation, and source errors are logged but not returned.

## Observability

Log a failed source with its kind, workspace id, and duration. No metric is added.

## Cost

The read runs on Inbox events for each open client. Every source query is bounded
and workspace-scoped. The pending interaction query must filter by workspace
before it resolves current turns. Query plan tests cover that and the updates
query with 10,000 sessions.

## Phone

- **Entry:** Inbox in the phone navigation sheet, with the same count.
- **Exemplar:** the current phone Inbox page and the shared phone actions drawer.
- **Surface:** the page is the only vertical scroll owner. Tabs scroll inside
  their strip. The row menu is a bottom drawer.
- **Controls:** buttons are drawn 32px high with a 44px tap area where space
  allows, sized to their labels, and wrap. One main action is visible per row.

## Verification

Repository tests run on SQLite and PostgreSQL. Handler tests cover authorization,
partial failure, and revisions. Browser journeys cover desktop and phone.

## Related decisions

No new ADR. The feature uses the existing runtime flag and message admission.
