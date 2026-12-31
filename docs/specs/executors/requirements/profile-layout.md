---
status: draft
system: executors
created: 2026-12-30
owners:
  - kandev
---

# Executor profile layout requirements

## Overview

The profile page is one long page in which rarely used controls have the same
weight as failures. This contract groups the page and the executors list by
purpose. The executor system owns it because the grouping follows the meaning of
its settings. [Profile editing](profile-editor.md) keeps save, permission and
navigation behavior. The
[header tabs contract](../../ui/requirements/settings-header-tabs.md) owns tab
interaction.

## Requirements

### REQ-EXECUTORS-PROFILE-LAYOUT-001: Grouped profile page

**Intent:** Users find a setting by its purpose and see problems first.

#### Acceptance criteria

- **AC-EXECUTORS-PROFILE-LAYOUT-001.1:** Every built-in executor profile shall
  group its applicable controls under General, Environment, Credentials and
  Advanced. A tab without applicable controls shall be omitted. No existing
  control shall be lost.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.2:** General shall hold name, connection,
  provider resources, running environments and access. Environment shall hold
  environment setup, variables and scripts. Credentials shall hold Git and agent
  sign-in. Advanced shall hold network rules, MCP policy and profile deletion.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.3:** When environment setup needs attention,
  its tab shall show a marker with an accessible name, and the failure shall be
  the first content of that tab.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.4:** Edits on several tabs shall be saved or
  discarded together. A tab with unsaved edits shall be identifiable. When a
  save is refused because of a value on another tab, the page shall open it.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.5:** Existing links and settings search
  targets shall open the tab that contains their control.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.6:** The Sprites API token shall appear once,
  under General. Variables shall state where it is set.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.7:** Scripts shall be shown as rows that
  state whether the default, a custom or no script is used. The editor shall
  open on request.
- **AC-EXECUTORS-PROFILE-LAYOUT-001.8:** Credentials shall list only agents with
  configured credentials, state how many others have none, and offer Add agent
  to configure any of them.

### REQ-EXECUTORS-PROFILE-LAYOUT-002: Executors list

**Intent:** Existing profiles and their problems come before creation.

#### Acceptance criteria

- **AC-EXECUTORS-PROFILE-LAYOUT-002.1:** The list shall show each profile as one
  row with its name, type and a status when Kandev knows one. An unknown status
  shall not be shown as ready.
- **AC-EXECUTORS-PROFILE-LAYOUT-002.2:** New profile shall offer every executor
  type with its description and existing availability and permission limits.
- **AC-EXECUTORS-PROFILE-LAYOUT-002.3:** SSH connections and Executor policy
  shall stay reachable from the list.
- **AC-EXECUTORS-PROFILE-LAYOUT-002.4:** Opening and deleting a profile shall
  keep their separate keyboard and touch actions.

### REQ-EXECUTORS-PROFILE-LAYOUT-003: Access on desktop and phone

**Intent:** The same settings work on every supported screen.

#### Acceptance criteria

- **AC-EXECUTORS-PROFILE-LAYOUT-003.1:** Phone users shall reach every control
  without page-level horizontal overflow. Rows shall place wide controls below
  their label. Touch targets shall measure at least 44 pixels.
- **AC-EXECUTORS-PROFILE-LAYOUT-003.2:** New copy shall be localized in every
  supported language.

## Out of scope

- New executor settings, permissions or saved-data changes.
- Plugin executor profile pages and SSH connection pages.
- Changes to the profile creation forms.

## Implementation plans

- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
