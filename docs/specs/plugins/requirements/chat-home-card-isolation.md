---
status: draft
system: plugins
created: 2026-12-31
owners:
  - kandev
---

# Card chats run isolated

## Overview

A person approves a Home card with Allow. That approval is only worth something if the agent that wrote the card cannot give it itself. Today the chat runs on the computer by default. With sign-in off, any local process can call the Allow route. With sign-in on, a process running as the same operating system user can write a session into the database. The user decided on 31 December 2026 that agents that build cards run isolated by default. This amends [live views from chat](chat-plugins.md) and [several cards](chat-home-cards.md).

## Terminology

- **Card chat:** an ordinary quick chat that the person started to build or change Home cards.
- **Isolated:** the chat's agent runs in a Docker container, on this machine or a remote Docker host, and cannot use Kandev's browser routes.
- **Opt-out:** the person's saved choice to build cards without isolation.

## Requirements

### REQ-PLUGINS-CARDISO-001: Card tools need an isolated card chat

**Intent:** Keep the approval in the person's hands.

#### Acceptance criteria

- **AC-PLUGINS-CARDISO-001.1:** While there is no opt-out, the system shall offer card tools only in a card chat whose agent is isolated, and shall check this again on every card tool call.
- **AC-PLUGINS-CARDISO-001.2:** With sign-in off, the system shall treat a container as isolated only after it has checked, before the agent starts, that the container cannot connect to Kandev. An unknown result counts as reachable.
- **AC-PLUGINS-CARDISO-001.3:** A request for a card chat on any other executor shall be refused with a reason. The system shall never start a card chat on the computer as a fallback, including on retry and resume.
- **AC-PLUGINS-CARDISO-001.4:** A chat that is not a card chat shall keep its current executors and tools, except that it has no card tools. Its agent shall be told to ask the person to start a card chat.

### REQ-PLUGINS-CARDISO-002: A card chat cannot reach around its container

**Intent:** A container is not enough if the chat's own tools or previews act for the person.

#### Acceptance criteria

- **AC-PLUGINS-CARDISO-002.1:** A card chat shall offer only the card tools, asking the person a question and naming the chat. The server shall refuse every other Kandev action from it, including creating, starting or messaging tasks and sessions, canvases, plugin tools and attaching sources. Configured MCP servers shall not be attached.
- **AC-PLUGINS-CARDISO-002.2:** Kandev shall not show pages served by a card chat's container: port preview, port tunnel, editor proxy and HTML preview shall be refused with a reason.
- **AC-PLUGINS-CARDISO-002.3:** A card chat shall mount no host folder for writing and no Docker socket. Folder sources shall be unavailable with the existing Docker reason.

### REQ-PLUGINS-CARDISO-003: The person can start, fix and opt out

**Intent:** Isolation by default must not become a dead end.

#### Acceptance criteria

- **AC-PLUGINS-CARDISO-003.1:** The person shall start a card chat from the Home chat setup on desktop and phone with one labelled control that leaves the composer toolbar on one row at 320px. With it on, the environment choices shall be Docker ones only, and the chat shall work without a repository.
- **AC-PLUGINS-CARDISO-003.2:** When no isolated environment can be used, Send shall be blocked, the draft kept, and the reason and next step shown. A failure found at start shall keep the opening message with Retry and Edit.
- **AC-PLUGINS-CARDISO-003.3:** The person shall be able to opt out, after a warning that the agent could then allow its own card, and turn isolation back on in Settings. With the opt-out, card tools behave as before this change. No agent tool shall read or change this setting, and no environment the person merely chose or used last shall count as opting out.
- **AC-PLUGINS-CARDISO-003.4:** A card chat shall not change the environment remembered for ordinary chats.
- **AC-PLUGINS-CARDISO-003.5:** The control, reasons and warning shall work with keyboard and screen reader, use at least 44px touch targets on phones, cause no horizontal scrolling at 320px and be localized.

### REQ-PLUGINS-CARDISO-004: Upgrade and wording

**Intent:** Keep existing work and promise no more than is true.

#### Acceptance criteria

- **AC-PLUGINS-CARDISO-004.1:** After an upgrade, cards stay live with their approvals, history and Undo. A new card chat can change them. Older chats keep their history and environment and lose card tools.
- **AC-PLUGINS-CARDISO-004.2:** Product text shall say that isolation keeps the building agent apart from Kandev, and that an allowed card is trusted code running in the browser with the person's access. It shall not call the card safe or sandboxed.

## Out of scope

- Protection from other agents. A task agent on this computer can still use Kandev's API, and a canvas or preview that any other agent publishes still runs as Kandev in the browser.
- A sandbox for card code.
- Kubernetes, sprites, SSH and plugin executors as card environments.
- Container or kernel escapes, and a Docker daemon or image the person has chosen that is already hostile.
- A reverse proxy or port forward the person runs in front of Kandev without sign-in.
