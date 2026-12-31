---
created: 2026-12-31
status: deferred
requirements:
  - REQ-PLUGINS-CARDISO-001
  - REQ-PLUGINS-CARDISO-002
  - REQ-PLUGINS-CARDISO-003
  - REQ-PLUGINS-CARDISO-004
system_design:
  - ../../specs/plugins/system-design/chat-home-card-isolation.md
legacy_specs: []
---

# Implementation plan · Card chats run isolated

## Overview

Read the [requirements](../../specs/plugins/requirements/chat-home-card-isolation.md), [design](../../specs/plugins/system-design/chat-home-card-isolation.md) and [decision](../../decisions/2026-12-31-card-chats-run-isolated.md). No implementation is authorized by this file. The four orders ship together: tasks 01 to 03 alone remove card tools with no way to start a card chat.

## Work orders

- [ ] [Task 01 · Marker, setting and admission](task-01-admission.md)
- [ ] [Task 02 · Reach check](task-02-reach-check.md)
- [ ] [Task 03 · Action list and previews](task-03-restrictions.md)
- [ ] [Task 04 · Composer, opt-out and journeys](task-04-composer.md)

Tasks 02 and 03 can follow 01 in either order. One writer per checkout.

## Risks

- A missed way out of the container. Tasks 03 and 04 end with an independent security review and a real Docker trial.
- Docker Desktop was not tested. Run the reach trial on a Mac before release; if the container reaches loopback, card chats there need sign-in.
- Existing card browser tests author from a host chat; they need the opt-out in their fixture.

## ASCII UI preview

Reuse the composer toolbar, environment chooser, alert dialog and settings switch. Order and states are required; spacing is illustrative.

### UI-01: Card chat setup, desktop and phone

```text
+-- New chat ------------------------------------------+
| [ What card do you want on Home?                   ] |
| Home card                                     ( ON ) |
| The agent runs in Docker, apart from Kandev. A card  |
| you allow is still code that runs in your browser    |
| with your access.                                    |
| [+] [Attach] [Env v]                  Agent v   [>]  |
+------------------------------------------------------+
```

The switch row and toolbar are the same on phone; the row is at least 44px high.
With the switch off, only its label row shows, beside the existing toolbar.

### UI-02: Blocked, desktop and phone

```text
| [ draft kept                                       ] |
| Home card                                     ( ON ) |
| ! Home card chats run in Docker. Set up a Docker     |
|   environment first.                                 |
|   [Set up Docker]  [Build on this computer]          |
| [+] [Attach] [Env v]                  Agent v   [>x] |
+------------------------------------------------------+
```

Phone stacks the two buttons at full width.

### UI-03: Opt-out confirmation

```text
+-- Build cards on this computer? ---------------------+
| The agent will run on this computer. It could allow  |
| its own card, read Kandev's data and act as you.     |
| You can turn this back on in Settings.               |
|                      [Cancel]  [Use this computer]   |
+------------------------------------------------------+
```
