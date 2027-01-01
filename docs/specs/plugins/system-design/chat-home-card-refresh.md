---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CARDREFRESH-001
  - REQ-PLUGINS-CARDREFRESH-002
  - REQ-PLUGINS-CARDREFRESH-003
---

# Cards that update on a schedule

Requirements: [card refresh](../requirements/chat-home-card-refresh.md). Paths are relative to
`apps/`. All of it exists only when `features.workbench` is on.

## What needs refreshing

Task data does not. `OpenTasksHandle` (`web/lib/plugins/host-data.ts`) reads again on task and
session events (`web/lib/ws/handlers/tasks.ts`). Saved data changes reach the browser through
`NotifyChatCardChange`. So a refresh is one agent turn that writes saved data.

The `summary` starter is a live task count with no saved data, so it needs no schedule. A morning
summary written by the agent is a custom card whose text comes from `useSaved`. No new starter: the
refusal says "show the content from useSaved first", and the agent edits the card.

## What runs it

Automations are not reused: a run creates an ordinary task, and only a Home chat
(`AuthorAccess.Authorize`) may write card data. The server instead sends a prompt to the chat that
set the schedule, through the plugin messenger (`backendapp/adapters_plugin_messenger.go`), which
already starts or resumes an idle chat. A 60 second ticker in the plugins package finds due cards.

Pi Roam has no user-facing card schedule. Its persisted jobs (`src/things/jobs.ts`) retry without
end; here a late start also runs once, but failures stop after three.

## User steps

1. In a Home chat: "Make a card with a summary of open work and update it every morning."
2. The agent makes the card, then sets the schedule. No extra Allow.
3. The card footer reads "Updates daily at 08:00 · Updated 07:59" in the browser's timezone.
4. At 08:00 the chat gets a "Scheduled update" message, the agent writes, the card changes.
5. The card's "..." menu holds "Pause updates", "Resume updates" and "Stop updates". When paused
   by the person or after failures, the footer also offers inline "Resume"; it is hidden for
   `chat_gone`. To change the time, ask in chat.

## Contract

### Tool `set_home_card_refresh_kandev`

| Argument | Type | Rule |
| --- | --- | --- |
| `id` | string, required | live Home card id from `list_home_cards_kandev` |
| `everyMinutes` | integer | 30 to 1440 |
| `dailyAt` | string | `HH:MM`, 24 hour |
| `timezone` | string | IANA name, only with `dailyAt`; default is the latest valid user timezone read from the card state, then the server's zone |
| `instruction` | string | 1 to 500 characters: what to update |
| `off` | boolean | true removes the schedule |

Without `off`, exactly one of `everyMinutes` and `dailyAt`, plus `instruction`, are required. The
call replaces any schedule and clears pause and failures, including `chat_gone`. An interval below
30 minutes returns a clear error that 30 minutes is the shortest interval. It is refused for a card
that is not live, whose compiled module does not name `useSaved`, or that would be the fourth
schedule after schedules for removed cards are dropped. For a daily schedule, an explicit
`timezone` wins over the saved default timezone and the server timezone is the last fallback. The
result is the card list, as other card tools return it, and names the timezone used for a daily
schedule. If the server's zone has no resolvable name, the schedule stores a UTC offset such as
`UTC+01:00`; zero offset is stored as `UTC`, never the generic `Local` label.

Tool description: "Update a Home card on a schedule (every N minutes, or daily). The card must show
its content from useSaved. Task lists are already live and need no schedule. off:true stops it."

### Stored data

`refresh.json` beside `cards.json` in the card owner's directory, written the same atomic way and
guarded by `CardStore.mu`. It is separate so the card journal does not change. The latest validated
user timezone from a card state read is stored as `defaultTimezone`; the file is written only when
that value changes. Kandev has no general user timezone setting today, so the web client includes
`timezone=<IANA name>` on the existing card state read.

```json
{"version":1,"owner":{},"defaultTimezone":"Europe/Lisbon","cards":{"<cardId>":{
  "everyMinutes":0,"dailyAt":"08:00","timezone":"Europe/Lisbon","instruction":"...",
  "taskId":"...","sessionId":"...","nextAt":"RFC3339","sentAt":null,"updatedAt":null,
  "paused":false,"pauseReason":"","failures":0,"error":""}}}
```

`owner` is the same value as in `cards.json`. `pauseReason` is `user`, `failures` or `chat_gone`.
`error` is `send` or `no_update`. A missing file means no schedules. An unreadable file is logged
once and that owner's schedules do not run; cards still load.

### Card state

Each card in the state gains an optional `refresh`:
`{everyMinutes?, dailyAt?, timezone?, nextAt, updatedAt?, running, paused, pauseReason?, error?}`.
Instruction and chat ids are not sent to the browser.

### Browser route

The existing `GET /api/plugins/chat-card/v1/state` accepts `timezone=<IANA name>`. It validates the
value and stores it as the owner's latest default timezone only when it changes. `POST
/api/plugins/chat-card/v1/refresh` takes `{workspaceId, id, action}`, action `pause`, `resume` or
`stop`. Same viewer check as the other card mutations. Reply is the card state. Resume is refused
with a clear error for `chat_gone`; set the schedule again from a chat to clear that reason. Pause
preserves `chat_gone` and `failures` reasons.

### The ticker

For each schedule, under the lock:

1. Card id gone from the journal: delete the schedule. Card removed or with a pending change: skip.
2. If `sentAt` is set, never send again for that marker. Check the stored chat and session. A
   deleted or archived chat, or owner access loss, pauses with `chat_gone`. If the workspace opens
   Kanban or Office instead of Home, skip without changing the schedule; try again when Home cards
   are visible. Any other check error is logged and retried on the next tick without changing the
   schedule. After 60 minutes, count `no_update`
   and clear `sentAt` even if the chat is still busy. Before then, count `no_update` only when the
   chat is idle and at least 2 minutes have passed since sending; while `RUNNING` or `STARTING`, keep
   waiting.
3. With no `sentAt`, paused or before `nextAt`: skip.
4. Authorize the stored task and session and require the same owner and `requireSolo`. A deleted or
   archived chat, or owner access loss, pauses with `chat_gone`; a workspace that hides Home cards
   is skipped without changing the schedule. Any other check error is logged and retried on the
   next tick without changing the schedule.
5. Chat `RUNNING` or `STARTING`: skip, try next tick. Never queue behind the person.
6. Set and persist `sentAt`, set `nextAt` from now, then send. Persisting the marker before sending
   prevents a restart from sending the same scheduled message twice.

Then send outside the lock in an owned, cancellable goroutine, because a prompt can block while the
agent writes through the same store. A send error counts a failure `send`, clears `sentAt`, and sets
`nextAt` to the next try after that failure. A `no_update` failure also moves `nextAt` forward from
the failure time.

Any successful `change_home_card_data_kandev` on a scheduled card sets `updatedAt`, clears `sentAt`,
`failures` and `error`. Browser edits do not. Three failures set `paused` with `failures`.

Message (English, not translated, source `card-refresh`):

```text
Scheduled update of Home card "<title>" (id <id>) at <RFC3339>.
<instruction>
Read it with read_home_card_data_kandev, then write with change_home_card_data_kandev.
Write even if nothing changed. Do not create, change or remove cards or tasks.
```

## Layout

Inside `PanelBody`, under a live card: a block with a top border, `pt-2` and `text-xs
text-muted-foreground`. The footer is one wrapping status line, with status parts separated by a
middle dot. When paused by the person or after failures, the footer also shows an inline `Resume`
button; its phone touch target is 44px. It is not shown for `chat_gone`. The card's "..." menu holds
"Pause updates", "Resume updates" and "Stop updates"; for `chat_gone` it offers only "Stop updates".
Menu actions use the touch target size on phones. Because the footer is in `PanelBody`, Home, the
phone full view and the card page show it. The "Open larger" dialog does not. The phone Home row is
unchanged.

Status text: "Updates every {{count}} min" or "Updates every {{count}} h" with "Updated {{time}}";
"Updates daily at {{time}}" with "Updated {{time}}"; an interval that has never run uses "First
update {{time}}"; "Updating now"; "Updates paused" with inline "Resume"; "Last update failed" with
"Next try {{time}}"; "Paused after 3 failed updates" with inline "Resume"; and "The chat that
updated this card is gone. Ask a chat to set it up again." The inline action text is "Resume" for
person-paused and failure-paused schedules only. Menu actions read "Pause updates", "Resume updates"
and "Stop updates". Daily and next-try times use `nextAt` formatted in the browser's zone.

## Edge cases

- Server was off: one update on the next tick.
- Agent waits on a permission or a question: no write, so `no_update` once the chat is idle after
  the 2-minute grace period, or after 60 minutes at the latest.
- A transient error while checking the chat is logged and retried on the next tick without changing
  the schedule. Only a definitely missing chat or refused access pauses it with `chat_gone`.
- Person asks in the same chat to update the card: counts as an update.
- "Undo that" after a scheduled update reverses that update (the existing one-step data undo).
- Card edited so it no longer uses `useSaved`: updates run but nothing shows. Accepted; Stop works.
- Runs add to the chat's history. This is the main cost besides the turns themselves.

## Tests

Go, with a fake clock, fake sender and fake authorizer: every rule of the tool and ticker, the DST
day for `dailyAt`, timezone precedence and validation, restart from file without a duplicate send,
three failures, chat gone versus transient check error, busy chat, slow updates, removed then undone
card, clean shutdown, and that a write during a blocking send does not deadlock. Run the new Go
package tests with `-race` as well. Web: footer states, actions, phone targets. Browser: schedule from
chat, see footer, pause, reload, resume, stop. No test waits for a real tick; one manual 30 minute
run in a throwaway instance covers that.
