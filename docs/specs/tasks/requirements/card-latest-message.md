---
status: draft
system: tasks
created: 2026-12-30
owners:
  - kandev
---

# Latest Message on Task Cards Requirements

## Overview

A task card shows that an agent runs or waits, but not what it said. This capability
adds the agent's latest message to the card, so that a person with several running
agents can decide which task to open. It is experimental and sits behind the
installation-wide toggle **Latest message on task cards**
(`features.cardLatestMessage`), off by default. The toggle is a starting place: the
option can move to a normal display setting, become the default, or be removed.

## Terminology

- **Latest message:** the newest text an agent addressed to the user in one of the
  task's sessions, or its newest question.
- **Preview:** a short plain-text version of the latest message.
- **Message strip:** the colored area at the bottom of a card with the status, the age
  of the message and the preview.

## Requirements

### REQ-TASKS-CARD-LATEST-MESSAGE-001: A card shows what its agent said last

**Intent:** Let a person see from the board what each agent said and whether it waits
for them, without opening one task after another.

**User story:** As someone who runs several agents, I want each card to show the
agent's latest message and whose move it is, so that I open the task that needs me
first.

#### Acceptance criteria

- **AC-TASKS-CARD-LATEST-MESSAGE-001.1:** While the toggle is off, cards shall look as
  before, and the system shall neither derive a preview nor return a stored one.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.2:** While the toggle is on, a card whose task has
  a latest message shall show the message strip with a written status, the age of the
  message and up to two lines of the preview. The strip shall take the place of the
  task description. A card without a latest message shall stay as before.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.3:** Tool calls, thinking, status rows, subagent
  output and the user's own messages shall not count as a latest message. With several
  sessions the newest message shall win, except that a session waiting for an answer
  goes first. While a question is open, it shall be shown instead of the text around it.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.4:** A new, edited or deleted message and a removed
  session shall update the card in every open client without a reload.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.5:** Existing tasks shall show their latest message
  after the toggle is turned on, and again after a backend restart, without a new
  message.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.6:** The preview shall be plain text of at most 160
  characters, without Markdown marks, and values that look like credentials shall be
  masked.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.7:** The status in the strip shall follow the same
  precedence as the card's status icon. A finished turn shall read as waiting for the
  user. An unacknowledged error shall replace only that status. Color shall never be
  the only signal.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.8:** The strip shall work on the desktop board, the
  phone board, the drag copy and in multi-select mode. It shall stay inside the card,
  and activating it shall do what activating the card does.
- **AC-TASKS-CARD-LATEST-MESSAGE-001.9:** An agent that streams a long answer shall not
  cause a stored task update for every part of it.

## Out of scope

- **A personal or workspace setting.** The toggle applies to the installation.
- **The list view, pipeline view, sidebar and task switcher.** They do not change.
- **Reading or answering the whole message on the card.** Opening the task does that.
- **A summary written by a model.** The preview is the agent's own text.
