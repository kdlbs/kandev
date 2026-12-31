---
status: draft
system: tasks
requirements:
  - REQ-TASKS-CARD-LATEST-MESSAGE-001
created: 2026-12-30
owners:
  - kandev
---

# Latest Message on Task Cards System Design

## Purpose and boundaries

The board does not subscribe to sessions for its cards. The preview therefore travels in
the [task status summary](../../platform/system-design/bounded-task-status-delivery.md),
which already reaches every card live and survives a restart. The transcript stays the
only source of the message. The preview can be derived again at any time.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-CARD-LATEST-MESSAGE-001` | [Components and responsibilities](#components-and-responsibilities), [Data and contracts](#data-and-contracts), [Failure and recovery](#failure-and-recovery), [Phone composition](#phone-composition) |

## Components and responsibilities

- `statussummary.LatestMessageFromSource` decides whether a message counts and builds its
  preview. The live path and the database path both use it, so they agree.
- `statussummary.SelectLatestMessage` picks one message from those of each session. A
  session with a pending question or permission request goes first. While a question is
  pending, it wins over newer text, because an agent often introduces a question with a
  sentence that is stored right after it.
- The projector keeps the newest message and the newest question of each session. An event
  can only move a session forward or rewrite a message it holds. When a message it holds
  is deleted or stops qualifying, it reads the sessions again, because only the database
  knows the message before it.
- `Repository.LoadTaskStatusSummaryLatestMessages` reads the newest candidates of each
  session through the existing `idx_messages_prompt_user_order` index, eight rows at
  first and pages of 64 only for a session whose newest rows do not count. Eight rows
  hold a bundle of questions and the text around it.
- The task service compares stored previews with the messages when a task list or board
  loads, and publishes a new revision for the ones that differ. This is what fills the
  cards after the toggle is turned on.
- `KanbanCardLatestMessage` draws the strip. `KanbanCardShell` and the drag copy decide
  through `useCardLatestMessage` whether there is one, and then leave out the description
  and the card's height limit.
- `describeTaskCardStatus` names the state that the status icon shows. Icon and text use
  the same options, so there is one precedence and not two.
  `resolveLatestMessageStatus` adds the states in which a card shows no icon.

## Data and contracts

The task status summary has an optional `latest_message`:

| Field | Meaning | Bound |
| --- | --- | --- |
| `session_id`, `message_id` | The source message | Constant |
| `created_at` | When the message was created | Constant |
| `preview` | Plain text of its beginning | 160 characters |

The first 8 KiB of a message are the only input. System content, HTML comments, Markdown
marks and control characters are removed, credential-shaped values are masked, and code
blocks are left out unless the message has nothing else.

## Toggle

`features.cardLatestMessage` (`KANDEV_FEATURES_CARD_LATEST_MESSAGE`) is off in every
profile and needs a restart. While it is off:

- the projector has no loader, ignores messages for this field and stores no preview;
- the repository reads no messages for it, and removes a preview that an earlier run
  stored from the summaries it returns;
- the web app draws no strip, even for a summary it loaded before.

Removing the feature means deleting these files, the field and the toggle. No table or
column is left behind.

## Failure and recovery

A failed read keeps the stored preview, does not block other summary fields and is tried
again with the next event. A rejected write reads the sessions again before the next
attempt. A repair that loses to a newer revision reads the message once more, so an older
preview never replaces a newer one.

## Write volume

Streamed text changes a message many times. A preview that only moves forward or grows
waits for the same 1.5 second hold as the unread dot, and a change outside the first 160
characters is no change at all. A message that disappears is published at once.

## Persistence

No migration. The field is part of the stored summary JSON.

## Security

The preview goes to the audience of the task status summary, who can already open the
task. It is not part of the fields that canvases and plugins receive. Credential masking
uses `securityutil.SanitizeCredentialsUnbounded` and runs before the text is cut, so half
a credential cannot slip through. It also looks at the text without Markdown marks and
invisible characters, and again at each line once its inline marks are gone, so formatting
cannot carry a credential past it.

## Phone composition

The phone board uses the same card. The strip keeps the text sizes of the card, wraps
long words and stays inside the card's width. It has no control of its own: a tap opens
the task, which is the place to read the whole message. No hover is needed for anything
that matters.

## Observability

No new logs or metrics. A failed read appears as a warning of the status projection.
