---
status: draft
system: ui
created: 2026-12-29
owners:
  - kandev
---

# Workspace apps requirements

## Overview

UI owns the shared contract for choosing Home and exposing app navigation.
A workspace can use Kandev for direct task links and chat without a board or
Office. Core continues to own tasks, workflows, sessions, agents, executors
and permissions. An app is a collection of screens with a start destination.
A plugin may instead supply individual tools.

## Requirements

### REQ-UI-WORKSPACE-APPS-001: Workspace visibility and Home

**Intent:** Let a workspace configurator simplify the workspace for its members.

#### Acceptance criteria

- **AC-UI-WORKSPACE-APPS-001.1:** Without edits, existing workspaces shall retain their current Home, listing, startup, first-run and navigation behavior. A configurator shall be able to save app switches and a preferred enabled Home per workspace. Reload and a second member shall see the saved choice. A viewer without configuration rights shall see read-only controls. A failed or conflicting save shall preserve the last confirmed state and retain the draft for retry. Unknown app IDs in submitted changes shall be rejected without losing previously stored entries.
- **AC-UI-WORKSPACE-APPS-001.2:** Turning Kanban off shall remove board, pipeline, task listings including Threads, board creation actions, associated settings, palette commands and shortcuts from desktop and phone in that workspace. Home, brand, workspace switches, returns, stale listing links and unknown paths shall resolve to the selected eligible app, then the workspace default if enabled, then the first enabled app, otherwise an empty core workspace. No automatic switch to another workspace or disabled screen shall occur.
- **AC-UI-WORKSPACE-APPS-001.3:** With Kanban off, authorized task and session links shall still open the requested content. Existing Quick Chats shall remain reachable from Home or navigation, including on phone. Core workflows, plugin tools, task creation through existing authorized interfaces and running sessions shall remain usable. Re-enabling shall restore saved preferences and existing work without recreating it.
- **AC-UI-WORKSPACE-APPS-001.4:** The workspace app switches and chat-built Home cards shall ship off behind `features.workbench`. While off, every workspace shall show its normal Kanban or Office screens, settings shall show no app switches or Apps group, saved switches, cards and card start pages shall be ignored but kept, a request to change a switch shall be refused, and chats shall not be offered card tools. Turning it on shall restore the saved choices.

### REQ-UI-WORKSPACE-APPS-002: Discoverable settings and recovery

**Intent:** Keep settings discoverable once and make recovery independent of app health.

#### Acceptance criteria

- **AC-UI-WORKSPACE-APPS-002.1:** Settings shall show one Apps row per full app enabled in any readable workspace, even while visiting another workspace. It shall omit the group when empty and retain small plugins under Plugins. Search and an optional app header link shall reach the same authorized settings as the menu. The Kanban page shall show each readable enabled workspace once, with the current workspace first and the remainder alphabetical. Each row shall link to existing Workflows and workspace Apps settings when authorized. A separate Preferences row shall link to the existing Startup Page setting.
- **AC-UI-WORKSPACE-APPS-002.2:** Core workspace settings shall list switched-off apps as Off and permit reactivation even with no Apps group. A failing app page shall leave the Settings frame usable and offer retry. An app that is off everywhere shall link to workspace recovery. A disabled app's saved values shall survive. Losing access to the last qualifying workspace shall remove its app entries and search hits without disclosing other workspaces.

### REQ-UI-WORKSPACE-APPS-003: Office availability

**Intent:** Preserve the installation's Office prerequisites and workspace bindings.

#### Acceptance criteria

- **AC-UI-WORKSPACE-APPS-003.1:** Existing Office installs shall retain setup, dashboard and nested navigation when eligible. When unavailable at installation level, Office shall remain inaccessible even with saved preferences. A workspace switch-off shall suppress Office navigation, setup redirects, commands and settings contributions there while preserving other workspaces, task links and Office data. Re-enabling shall restore access subject to existing permissions.

### REQ-UI-WORKSPACE-APPS-004: Home without apps

**Intent:** Give users a useful starting point even with no apps.

#### Acceptance criteria

- **AC-UI-WORKSPACE-APPS-004.1:** With no enabled app, desktop Home shall retain the sidebar and workspace picker and present a centred Quick Chat composer. Phone shall expose equivalent navigation and a keyboard-usable composer. Home shall offer up to three recent chats for reopening and retain access to older chats. Sending shall start one ordinary Quick Chat in the selected workspace. Home drafts shall survive navigation independently for each user and workspace and stay separate from the launcher draft. Failure shall retain text and attachments for retry. Repeated submission or a lost reply shall create only one chat and opening message. A submission left before it was confirmed shall appear in Recent and never open by itself. The wait for a reply shall be bounded, after which the draft is kept and Retry reuses the same creation identity.
- **AC-UI-WORKSPACE-APPS-004.2:** Without a usable profile, Home shall show progress while loading agents and offer retry on failure. A failed refresh shall keep a usable composer. With no configured agent it shall offer “Connect an agent” to existing agent setup or explain missing permission. Returning after configuration shall expose the composer. With no readable workspace it shall offer permitted workspace selection or creation and prevent sending. A fresh installation with the default Kanban workspace shall keep the existing desktop onboarding and phone board.

## Out of scope

App extraction, new plugin distribution or permission models, changing task
creation rules, shutting down background services and a separate blank mode.
