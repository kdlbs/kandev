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
3. The card footer reads "Updates daily at 08:00", "Not updated yet", "Next 08:00".
4. At 08:00 the chat gets a "Scheduled update" message, the agent writes, the card changes.
5. Pause, Resume and Stop updates are in the footer. To change the time, ask in chat.

## Contract

### Tool `set_home_card_refresh_kandev`

| Argument | Type | Rule |
| --- | --- | --- |
| `id` | string, required | live Home card id from `list_home_cards_kandev` |
| `everyMinutes` | integer | 10 to 1440 |
| `dailyAt` | string | `HH:MM`, 24 hour |
| `timezone` | string | IANA name, only with `dailyAt`; default is the server's zone |
| `instruction` | string | 1 to 500 characters: what to update |
| `off` | boolean | true removes the schedule |

Without `off`, exactly one of `everyMinutes` and `dailyAt`, plus `instruction`, are required. The
call replaces any schedule and clears pause and failures. It is refused for a card that is not live,
whose compiled module does not name `useSaved`, or that would be the fourth schedule. The result is
the card list, as other card tools return it.

Tool description: "Update a Home card on a schedule (every N minutes, or daily). The card must show
its content from useSaved. Task lists are already live and need no schedule. off:true stops it."

### Stored data

`refresh.json` beside `cards.json` in the card owner's directory, written the same atomic way and
guarded by `CardStore.mu`. It is separate so the card journal does not change.

```json
{"version":1,"owner":{},"cards":{"<cardId>":{
  "everyMinutes":0,"dailyAt":"08:00","timezone":"Europe/Lisbon","instruction":"...",
  "taskId":"...","sessionId":"...","nextAt":"RFC3339","sentAt":null,"updatedAt":null,
  "paused":false,"pauseReason":"","failures":0,"error":"","day":"2027-01-01","runs":0}}}
```

`owner` is the same value as in `cards.json`. `pauseReason` is `user`, `failures` or `chat_gone`.
`error` is `send` or `no_update`. A missing file means no schedules. An unreadable file is logged
once and that owner's schedules do not run; cards still load.

### Card state

Each card in the state gains an optional `refresh`:
`{everyMinutes?, dailyAt?, timezone?, nextAt, updatedAt?, running, paused, pauseReason?, error?,
limitReached?}`. Instruction and chat ids are not sent to the browser.

### Browser route

`POST /api/plugins/chat-card/v1/refresh` with `{workspaceId, id, action}`, action `pause`,
`resume` or `stop`. Same viewer check as the other card mutations. Reply is the card state.

### The ticker

For each schedule, under the lock:

1. Card id gone from the journal: delete the schedule. Card removed or with a pending change: skip.
2. `sentAt` set: after 15 minutes count a failure `no_update` and clear it. Otherwise skip.
3. Paused or before `nextAt`: skip.
4. 48 runs already today (in the schedule's zone): skip until tomorrow.
5. Authorize the stored task and session and require the same owner, and `requireSolo`. A refusal
   pauses with `chat_gone`.
6. Chat `RUNNING` or `STARTING`: skip, try next tick. Never queue behind the person.
7. Set `sentAt`, set `nextAt` from now, add one run, save.

Then send outside the lock, in its own goroutine, because a prompt can block while the agent writes
through the same store. A send error counts a failure `send` and clears `sentAt`.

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

Inside `PanelBody`, under a live card: a block with a top border, `pt-2`, `gap-2`, `text-xs
text-muted-foreground`. One wrapping line: how often, last updated, next. A second line only for
paused or failed. Then a wrapping row of `Button variant="ghost" size="sm"`: Pause or Resume, and
Stop updates. With `useTouchTargets()` the buttons are `min-h-11`. Because it is in `PanelBody`,
Home, the phone full view and the card page show it. The "Open larger" dialog does not. The phone
Home row is unchanged.

Text: "Updates every {{count}} min", "Updates daily at {{time}}", "Last updated {{time}}",
"Not updated yet", "Next {{time}}", "Updating", "Paused", "Last update failed",
"Paused after 3 failed updates", "The chat that updates this card is gone. Ask a chat to set it
again.", "Daily limit reached", "Pause", "Resume", "Stop updates". Times use the browser's zone.

## Edge cases

- Server was off: one update on the next tick.
- Agent waits on a permission or a question: no write, so `no_update` after 15 minutes.
- Person asks in the same chat to update the card: counts as an update.
- "Undo that" after a scheduled update reverses that update (the existing one-step data undo).
- Card edited so it no longer uses `useSaved`: updates run but nothing shows. Accepted; Stop works.
- Runs add to the chat's history. This is the main cost besides the turns themselves.

## Tests

Go, with a fake clock, fake sender and fake authorizer: every rule of the tool and ticker, the DST
day for `dailyAt`, restart from file, three failures, chat gone, busy chat, 48 cap, removed then
undone card, and that a write during a blocking send does not deadlock. Web: footer states,
actions, phone targets. Browser: schedule from chat, see footer, pause, reload, resume, stop.
No test waits for a real tick; one manual 10 minute run in a throwaway instance covers that.
