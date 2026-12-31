---
status: draft
system: agents
created: 2026-12-30
owners:
  - kandev
---

# Agent readiness overview requirements

## Overview

Users can see which agents work now and which need sign-in, with one clear
action for each. Settings, first-run setup and Start Task present the same
readiness result. The agent system owns this contract because it interprets
provider sign-in evidence. [Agent setup readiness](agent-setup-readiness.md)
continues to own the evidence, checks and sign-in flow.

## Terms

- **Ready**: The latest result shows no setup blocker. An agent type that has
  no sign-in check counts as Ready when it is installed.
- **Sign-in needed**: The latest result explicitly reports missing or rejected
  sign-in for the agent on the Kandev server.
- **Other**: Installed or configured agents in any remaining state, such as
  first check in progress, unable to verify, failed or not installed.

## Requirements

### REQ-AGENTS-READINESS-OVERVIEW-001: One readiness result per agent

**Intent:** An agent never shows two conflicting or duplicate states.

#### Acceptance criteria

- **AC-AGENTS-READINESS-OVERVIEW-001.1:** Settings and first-run setup shall
  place each installed or configured agent in exactly one group, in this order: **Ready**, **Sign in to use**,
  **Other agents**. Empty groups shall be hidden. Agents shall keep their
  existing relative order inside a group.
- **AC-AGENTS-READINESS-OVERVIEW-001.2:** An agent that needs sign-in shall
  show one **Sign in** button and no other sign-in badge, lock or message.
  Every agent type with missing sign-in shall use this button, which shall open
  that agent's existing sign-in surface or host terminal. A Ready agent shall
  show no sign-in status. An agent in Other shall show one short reason and
  shall never be described as Ready.
- **AC-AGENTS-READINESS-OVERVIEW-001.3:** During a repeated check the agent
  shall keep its group and show progress. A failed check shall keep the last
  group, say that the check failed and offer **Check again**.
- **AC-AGENTS-READINESS-OVERVIEW-001.4:** After a confirmed sign-in the agent
  shall move to Ready without a page reload. While sign-in is in progress, an
  open sign-in surface shall stay open and keep its state when the agent changes
  group. The surface closes when its sign-in completes. The change shall be
  announced to assistive technology, and focus shall move to the same agent's
  next available control.
- **AC-AGENTS-READINESS-OVERVIEW-001.5:** Users who cannot manage the Kandev
  server shall see "Ask an administrator to sign in" in place of **Sign in**.
- **AC-AGENTS-READINESS-OVERVIEW-001.6:** The sign-in surface shall state that
  the login belongs to the Kandev server. Rows and task drafts shall not repeat
  that location.
- **AC-AGENTS-READINESS-OVERVIEW-001.7:** On phones the same groups, states and
  actions shall be available without horizontal page scrolling. Touch targets
  shall measure at least 44px. Copy shall be localized in every shipped locale.

### REQ-AGENTS-READINESS-OVERVIEW-002: Compact Agents settings

**Intent:** The page shows what matters first and keeps rare actions one step away.

#### Acceptance criteria

- **AC-AGENTS-READINESS-OVERVIEW-002.1:** Each agent row shall show its logo,
  name, profile count, applicable action, its row actions and an expand
  control. On narrow phones the profile count shall give way before the name
  truncates. MCP support shall appear in Runtime details. The Configured badge
  shall be removed.
- **AC-AGENTS-READINESS-OVERVIEW-002.2:** Without a stored preference, Ready
  agents shall start expanded and all other agents collapsed. A stored choice
  shall win in every group and shall remain per agent and per browser.
- **AC-AGENTS-READINESS-OVERVIEW-002.3:** The agent row shall show a button for
  every applicable action among Runtime details, Update agent and Check
  sign-in. The update button shall indicate an available update visually and in
  its accessible name. A narrow row with more than Runtime details shall show
  the buttons on a second line. Reinstall and Antigravity setup guidance shall stay visible.
- **AC-AGENTS-READINESS-OVERVIEW-002.4:** An expanded agent shall list its
  profiles followed by **New profile**. An agent without profiles shall offer
  **Setup profile** in the row, or in the expanded area while sign-in is needed.
  Existing disabled reasons shall remain visible.
- **AC-AGENTS-READINESS-OVERVIEW-002.5:** Each profile row shall show its name
  and one quiet summary line with the saved model, fallback policy and mode.
  Duplicate and Delete shall be visible buttons on the row at every width.
  Reordering, links, Disabled state and delete confirmation shall keep their
  behavior.
- **AC-AGENTS-READINESS-OVERVIEW-002.6:** The page header shall show **Install
  agents** and one page actions menu containing Agent runtime updates, Options,
  Terminal, Rescan and Add custom agent, subject to existing permissions. The
  menu button shall show the available update count when it is above zero. This
  shall apply on desktop and phone.
- **AC-AGENTS-READINESS-OVERVIEW-002.7:** Every surface opened from a menu
  shall return focus to that menu button when dismissed. Existing links to an
  installed agent or runtime update shall still reach their destinations.

### REQ-AGENTS-READINESS-OVERVIEW-003: Focused first-run agent step

**Intent:** A new user sees which agent they can use now and what to do for another.

#### Acceptance criteria

- **AC-AGENTS-READINESS-OVERVIEW-003.1:** The step shall say that one agent is
  enough to start. **Next** and **Skip** shall keep their existing behavior.
- **AC-AGENTS-READINESS-OVERVIEW-003.2:** A Ready row shall show the current
  start model. Activating it shall expand the existing model selector and CLI
  passthrough setting. Model discovery shall still start on expansion only.
- **AC-AGENTS-READINESS-OVERVIEW-003.3:** A row that needs sign-in shall not
  expand or show model controls. After confirmed sign-in, the model controls
  shall become available in the same visit, and unsaved edits to other agents
  shall remain.
- **AC-AGENTS-READINESS-OVERVIEW-003.4:** Agents and tools that are not
  installed shall sit in a collapsed **Install more agents** section. The
  section shall start open, titled **Install an agent**, when no agent is
  installed. An installation started
  there shall keep its row visible through its first sign-in check. The agent shall then move to its readiness
  group.

### REQ-AGENTS-READINESS-OVERVIEW-004: Sign-in beside Start task

**Intent:** The user sees the blocker where they are about to act.

#### Acceptance criteria

- **AC-AGENTS-READINESS-OVERVIEW-004.1:** When the selected profile and
  executor qualify for host sign-in, the dialog footer shall say that the named
  agent is not signed in and show one **Sign in** button. This applies to every
  agent whose missing sign-in Kandev reports. The closed agent selector shall
  show no separate sign-in warning.
- **AC-AGENTS-READINESS-OVERVIEW-004.2:** The message shall take the place of
  the supporting workspace hint until sign-in is confirmed. A notice about the
  selected executor's source shall remain visible. On compact phone viewports the
  workspace hint may remain in the scrolling form.
- **AC-AGENTS-READINESS-OVERVIEW-004.3:** **Start task** shall keep its own
  enabled rules. Sign-in shall never submit the task and shall preserve the draft.
- **AC-AGENTS-READINESS-OVERVIEW-004.4:** On phones the message and button
  shall stay pinned above the footer actions, visible without scrolling. The
  footer actions shall stay reachable, on one row on compact phone viewports.
- **AC-AGENTS-READINESS-OVERVIEW-004.5:** Changing the profile or executor
  shall remove a message that no longer applies and ignore its late results.

## Replaced presentation criteria

When this requirement becomes active, it replaces only the presentation parts
of these criteria. Their other behavior remains.

| Criterion | Replaced part |
| --- | --- |
| AC-AGENTS-SETUP-READINESS-001.1 | Server location in each row |
| AC-AGENTS-CODEX-LOGIN-001.1 | "Sign in with ChatGPT" as the row label. The sign-in surface keeps it. |
| AC-AGENTS-COLLAPSIBLE-AGENT-BLOCKS-001.2, .3 and .7 | Default expansion for agents that are not Ready, and hiding the count when expanded |
| AC-AGENTS-RUNTIME-MANAGER-001.1 | Separate Runtime updates button |
| AC-AGENTS-SETTINGS-PROFILE-LAYOUT-001.1, .2, .4, .6 and .7 | New profile and toolbar placement |
| AC-AGENTS-CONFIGURED-FALLBACK-SUMMARY-001.1 | Pill styling |
| AC-AGENTS-PAGE-OPTIONS-001.1 and AC-AGENTS-HIDE-DISABLED-PROFILES-NAV-001.1 | Toolbar placement of Options |
| AC-AGENTS-AUTH-HINT-001.1 and .2 | Badge tooltip and expanded explanation. The Sign in button carries the detail on hover and focus. |

## Out of scope

- New sign-in methods, provider accounts, or changes to readiness evidence.
- Changes to the sign-in dialogs beyond stating the server location.
- A first-run tour on phones or changes to its later steps.
- Blocking Start task because of sign-in state.
- The agent detail page, install catalog layout and session recovery card.

## Design and delivery

- [System design](../system-design/agent-readiness-overview.md)
- [Implementation package](../../../plans/simplify-agent-sign-in/plan.md)
