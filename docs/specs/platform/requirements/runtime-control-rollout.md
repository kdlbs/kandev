---
status: draft
system: platform
created: 2026-12-29
owners:
  - kandev
---

# Production defaults and permanent installation controls

## Overview

Administrators should be able to find persistent installation policy separately from experiments. A promotion changes the production fallback after restart. A permanent control continues to enforce an installation choice across upgrades.

## Requirements

### REQ-PLATFORM-ROLLOUT-001: Inbox availability

**Intent** Keep Inbox opt-in in production while its list and actions are redesigned.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-001.1:** After a fresh start or upgrade without an override, production users shall not see Inbox, and its routes shall be unavailable. Development and E2E shall remain enabled. An administrator shall be able to enable it with a restart. When enabled, Office may stay disabled, a question shall be answered once across reload, and failed tasks, history and unanswered questions shall work without GitHub. Connected users shall also see authorized PR attention. Missing or failing GitHub access shall never block answers.
- **AC-PLATFORM-ROLLOUT-001.2:** A saved opt-in shall survive an upgrade. While Inbox is off, by default or by a saved choice, its routes shall be disabled without removing conversation history or existing merge metadata, new Inbox merges shall stop, and MCP results shall omit unanswered additions. Enabled duplicate merging shall preserve the original question. An explicit environment choice shall take priority and lock edits. Reset without that lock shall restore the profile on restart.

### REQ-PLATFORM-ROLLOUT-002: Integrated Control follows Coordinator

**Intent** One installation choice controls coordinator conversations and their cross-workspace navigation. This replaces the withdrawn standalone promotion proposal.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-002.1:** After restart, the running Coordinator level alone shall determine Integrated Control availability. Disabled shall hide the destination and deny integrated deep links without integrated reads. Proposals, Control, Autonomy and Measured autonomy shall enable it. Pending edits shall have no effect before restart. Production and development shall retain Disabled and E2E shall retain Autonomy.
- **AC-PLATFORM-ROLLOUT-002.2:** On upgrade, the former navigation setting shall disappear from Settings and feature discovery. Both values from either legacy override source shall be inert, including false. A stale write shall fail. Losing access to the Providers view shall leave chat wait notices and existing work intact.
- **AC-PLATFORM-ROLLOUT-002.3:** Desktop and phone users shall retain [authorized navigation](../../ui/requirements/integrated-control-navigation.md), original conversation identity, session drafts and selections without starting an agent. Kanban overview shall remain independent at every level, with its picker entry available from two readable Kanban workspaces and its direct minimum-workspaces state below that threshold.

### REQ-PLATFORM-ROLLOUT-003: Permanent controls

**Intent** Extend the [operator configuration toggles](feature-toggles.md) contract for installation policy.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-003.1:** Administrators shall find Authentication & users, SSH Connection Manager and Canvases once each under System installation controls, outside Feature Toggles, on desktop and phone. Each control shall provide risk, running and requested values, lock source, reset and restart guidance in its row details. A pending restart or a lock shall stay visible in the closed row. Failed saves shall preserve running values and allow retry. Unauthorized changes shall fail.
- **AC-PLATFORM-ROLLOUT-003.2:** Canvases and SSH shall remain on by default in all profiles. Existing environment locks and saved choices shall survive upgrade independently. After restart, disabling Canvases shall block canvas tools and applications. Disabling SSH shall block remote launch and recovery while retaining local conversion. Re-enabling one shall leave the other unchanged.
- **AC-PLATFORM-ROLLOUT-003.3:** Authentication shall remain off by default in every profile. Enabling it shall explain first-admin ownership and shared host credentials. After confirmation and restart on an unconfigured installation, the first administrator shall inherit existing workspaces and secrets. Later restarts shall preserve ownership and require sign-in without repeating setup. Explicit environment locks and saved choices shall survive upgrade.
- **AC-PLATFORM-ROLLOUT-003.4:** Disabling authentication shall warn that anyone who can reach the installation can access it after restart. Saving an effective Auth change, including Reset, shall require confirmation before any write. Cancellation shall discard the Auth edit, preserve other drafts and leave access unchanged. Organizations shall stay experimental and require authentication. Invalid changes and resets from either settings page or direct requests, including changes lacking required local SSO authority, shall leave saved policy unchanged. A permitted disable and re-enable shall retain ownership.

### REQ-PLATFORM-ROLLOUT-004: Usage retention rollout

**Intent** Prevent unintended collection or inflated bills during the production transition.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-004.1:** The production default shall follow the [Costs rollout](../../costs/requirements/workflow-usage-consistency.md). Explicit installation and plugin opt-outs shall survive upgrade. Installation opt-out shall preserve ordinary native accounting and prevent new retained collection and import.
- **AC-PLATFORM-ROLLOUT-004.2:** With retention enabled, overlapping eligible native and plugin evidence shall count once per metric after import, retry and restart. Missing transcripts shall remain unavailable. Upgrade shall never start historical plugin import automatically. Task deletion shall preserve retained accounting and workspace deletion shall erase it even while disabled.

### REQ-PLATFORM-ROLLOUT-005: One routing choice

**Intent** Use the routing choice to govern context-aware classification for dynamic attempts.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-005.1:** With dynamic routing enabled, eligible unmatched dynamic diagnostics shall use contextual classification even after a former keyword opt-out. Known errors, ambiguous evidence and post-result safety restrictions shall retain their existing priority. With routing off, no former override shall activate the classifier.
- **AC-PLATFORM-ROLLOUT-005.2:** Fixed attempts and non-routing recovery shall follow the previous classifier-off policy with either routing setting. Shared circuit admission remains governed by routing. The old keyword setting shall disappear from settings and feature discovery and reject updates.

### REQ-PLATFORM-ROLLOUT-006: Queued input during Claude turns

**Intent** Withdraw the two optional concurrent delivery behaviors while retaining background accounting.

#### Acceptance criteria

- **AC-PLATFORM-ROLLOUT-006.1:** During a running Claude turn, ordinary input including attachments shall queue in submission order even after foreground yield or a queueing advertisement. Reject direct concurrent dispatch. After normal completion drain once. Stop and cancellation shall respect existing queue policy. A settled session with detached jobs shall remain promptable.
- **AC-PLATFORM-ROLLOUT-006.2:** Neither retired experiment shall appear in feature discovery or Settings or accept writes. Old opt-ins shall have no effect. Desktop and phone clients shall retain busy, cancel, queue and background inspection behavior through reconnect. Legacy steering eligibility shall remain false or absent as in the disabled state.

## Exclusions

No other flags, pricing rules, authorization expansion, forced collection, or removal of administrator opt-outs.

## Implementation plans

[Runtime control rollout](../../../plans/runtime-control-rollout/plan.md)
