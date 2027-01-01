---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Cards that update on a schedule

## Overview

A person says "update this every morning" or "check this every 10 minutes", and the card keeps
itself current with no window open. It extends [the card kit](chat-home-card-kit.md).

Task data in a card is already live and needs no schedule. A schedule is for content an agent must
produce, such as a summary, which the card keeps as saved data.

## Requirements

### REQ-PLUGINS-CARDREFRESH-001: Schedule an update

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-001.1:** When asked, chat shall schedule a live card that shows saved
  data, either every 10 to 1440 minutes or daily at a time of day. It shall refuse a card that shows
  no saved data and say task lists are already live.
- **AC-PLUGINS-CARDREFRESH-001.2:** At each due time the server shall ask the chat that set the
  schedule to update the card, with no window open. Missed times shall lead to one update, not many.

### REQ-PLUGINS-CARDREFRESH-002: See and control it

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-002.1:** The card shall show how often it updates, when it last updated
  and when it updates next, and offer Pause, Resume and Stop updates, on desktop and phone.
- **AC-PLUGINS-CARDREFRESH-002.2:** A removed card shall not update. Undo of the removal shall
  resume its schedule. Editing or undoing a card version shall keep it.

### REQ-PLUGINS-CARDREFRESH-003: Bounded cost and failure

#### Acceptance criteria

- **AC-PLUGINS-CARDREFRESH-003.1:** A person shall have at most 3 scheduled cards per workspace, a
  card at most 48 updates a day and one at a time, and no update shall start while its chat is busy.
- **AC-PLUGINS-CARDREFRESH-003.2:** A failed update shall keep the old content and say it failed.
  Three failures in a row shall pause the schedule. A deleted chat shall pause it at once.

## Out of scope

"Update now", weekdays or cron text, notifications, history of runs, a separate agent or model for
updates, editing a schedule in the card (ask chat), and refreshing task data.
