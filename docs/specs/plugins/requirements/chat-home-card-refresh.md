---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Cards that update on a schedule

## Overview

A person says "update this every morning" or "check this every 30 minutes", and the card keeps
itself current with no window open. It extends [the card kit](chat-home-card-kit.md).

Task data in a card is already live and needs no schedule. A schedule is for content an agent must
produce, such as a summary, which the card keeps as saved data.

## Requirements

### REQ-PLUGINS-CARDREFRESH-001: Schedule an update

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-001.1:** When asked, chat shall schedule a live card that shows saved
  data, either every 30 to 1440 minutes or daily at a time of day. An interval below 30 minutes
  shall return a clear error that 30 minutes is the shortest interval. It shall refuse a card that
  shows no saved data and say task lists are already live.
- **AC-PLUGINS-CARDREFRESH-001.2:** At each due time the server shall ask the chat that set the
  schedule to update the card, with no window open and no extra Allow. Missed times shall lead to
  one update, not many. The update shall run in that same chat.
- **AC-PLUGINS-CARDREFRESH-001.3:** A daily schedule shall use the explicit timezone argument when
  supplied, otherwise the latest valid user timezone received with the card state read, otherwise
  the server timezone. The tool result shall name the timezone used; when the server zone has no
  resolvable name, it shall report a UTC offset, using `UTC` for zero offset. Daily times shall
  follow the user's wall clock across daylight saving changes.

### REQ-PLUGINS-CARDREFRESH-002: See and control it

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-002.1:** The card shall show how often it updates, when it last updated
  and when it updates next, and offer Pause, Resume and Stop updates, on desktop and phone. For a
  daily schedule, the displayed daily time and next time shall use the browser timezone and the
  same next occurrence.
- **AC-PLUGINS-CARDREFRESH-002.2:** A removed card shall not update. Undo of the removal shall
  resume its schedule. Editing or undoing a card version shall keep it.

### REQ-PLUGINS-CARDREFRESH-003: Bounded cost and failure

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-003.1:** A person shall have at most 3 scheduled cards per workspace,
  one update at a time per card, and no update shall start while its chat is busy.
- **AC-PLUGINS-CARDREFRESH-003.2:** A failed update shall keep the old content and say it failed.
  Three failures in a row shall pause the schedule. A chat that is definitely gone or refuses
  access shall pause it at once. Other errors while checking a chat shall leave the schedule
  unchanged and retry on the next tick. After a scheduled message is sent, no update shall be
  counted while the chat is RUNNING or STARTING; count no_update once the chat is idle after a
  short grace period, or at 60 minutes after sending at the latest. Persist the sent marker before
  sending so a restart never sends the same scheduled message twice.

## Out of scope

"Update now", weekdays or cron text, notifications, history of runs, a separate agent or model for
updates, editing a schedule in the card (ask chat), and refreshing task data.
