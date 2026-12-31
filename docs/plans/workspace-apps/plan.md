---
created: 2026-12-29
status: implemented
requirements:
  - REQ-UI-WORKSPACE-APPS-001
  - REQ-UI-WORKSPACE-APPS-002
  - REQ-UI-WORKSPACE-APPS-003
  - REQ-UI-WORKSPACE-APPS-004
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
legacy_specs: []
---

# Implementation plan for workspace apps

## Overview

[Requirements](../../specs/ui/requirements/workspace-apps.md) · [System design](../../specs/ui/system-design/workspace-apps.md)

Deliver five independently shippable PRs in order. Each leaves a working
workspace. Keep switches and recovery in core from the first configurable release.
Publication is deferred to the assigned PR step.

## Scope

Include workspace preferences, shell, settings discovery, both built-ins
and existing Quick Chat on desktop and phone. Exclude extraction, new plugin
APIs and background lifecycle changes. Preserve current defaults and data.

## Technical approach

### PR 1A · One Home resolver

- Characterize existing outcomes before changing any consumer. Route the full task 01 inventory through the pure Home policy and register only Kanban. Preserve Office behavior. No UI, preference or storage changes.

### PR 1B · Kanban switch

- Add nullable app_preferences, conditional patch through updateWorkspaceAction and httpUpdateWorkspace, DTO/event projection and authorized workspace Save. Keep legacy Office routing operational through its existing mode check. Use the Kanban registration from 1A. Reject unknown app IDs in changes and preserve existing unknown keys on reads and unrelated saves.
- Resolve Home before board effects and both Tasks boot calls. Keep shared context and a usable empty PageShell with picker, Settings and a single Start a chat action opening Quick Chat. Keep previous chats accessible from the launcher on desktop and phone.
- Apply active ownership to the resolver and every navigation surface. Filter startup and board shortcut settings and discovery by readable union in their current locations until the Settings slice. Preserve direct details and core creation.

### PR 2 · Quick Chat on empty Home

- Fill the existing core Home body using QuickChatSetup and the single useQuickChatModal owner. Share draft and acceptance handling. Show up to three recent workspace chats and retain access to older sessions. Use selectable profiles and route permitted users to agent setup.
- Retain the workspace picker, isolate Home drafts from launcher drafts across switches and handle no workspace, profile failures and phone keyboard focus. Compare cold startup requests and JavaScript sizes against 1B with Kanban on and off.

### PR 3 · Apps settings and discovery

- Build dynamic Apps rows beside SETTINGS_MENU_SECTIONS and the matching resolveSettingsDiscovery projection. Keep the workspace switch independent. Link to eligible workspaces and the existing Workflow and Startup Page settings from each core app page.
- Use the same app catalogue for navigation and discovery. Keep small plugins in Plugins and distinguish an unavailable workspace catalogue from an empty one.

### PR 4 · Office registration

- Declare Office with the existing runtime ceiling and binding. Replace the legacy mode branch in navigation with resolved app ownership. Keep domain type checks for workflow identity, deletion and service calls.
- Gate addOfficeRouteState, OfficeRoutes, setup, workspace hooks and cross-links. Preserve authorized identifier lookup. Link from the host settings index to existing workspace forms.

## First slice estimate and decision

1A inventories 22 web source paths plus tests and fixtures. Expect roughly
25–35 files including characterization tests. Risk centres on inconsistent
legacy intents, selection cookies and history. Proceed only with a passing
baseline. 1B retains the higher storage and boot risk, with roughly 45–60
files expected including locales. Its input list includes unchanged consumers
for regression checks. Keep the switch together with recovery and boot guards.

Home depends only on 1B. Settings follows Home and Office follows Settings.
Use the existing design system and the supplied layout references S1 and S3
for 1B, S2 for Home and S4 for Settings. Check both themes at 1440x900,
1024x768 and 390x844 including pseudo-localization. Keep captures external.

## ASCII UI preview


These are navigation paths and required states only. The coordinator owns
visual layout, positioning, scrolling and responsive details. Retain the
existing desktop shell and phone sheet, localized controls and focus return.

### UI-01 · Kanban switch

AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2, AC-UI-WORKSPACE-APPS-001.3

```text
Desktop sidebar | Phone menu -> Workspace settings -> Kanban [On/Off] -> Save
Home -> eligible start or Start a chat | Task link -> task
```

Required layout states for desktop and phone include default, Off, interim Home, saved sidebar, picker, read-only, save conflict, cold start and task return.

### UI-02 · Apps settings and discovery

AC-UI-WORKSPACE-APPS-002.1, AC-UI-WORKSPACE-APPS-002.2

```text
Desktop Settings tree | Phone settings list -> Apps -> app page
Search / header -> same target | No enabled apps -> group absent
```

Required layout states for desktop and phone include one or several apps, no group, search focus, inactive here, revoked access, broken page, Off and reactivation.

### UI-03 · Office registration

AC-UI-WORKSPACE-APPS-003.1

```text
Desktop sidebar | Phone menu -> Office [enabled] -> dashboard or setup
Off -> core Home | Task identifier -> core detail
```

Required layout states for desktop and phone include dashboard, setup, nested page, Off, runtime unavailable, stale task link and workspace switch.

### UI-04 · Quick Chat on empty Home

AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2

```text
Desktop sidebar + picker | Phone menu -> picker
Home -> centred Quick Chat + recent chats -> session | No profile -> Connect an agent
```

Required layout states for desktop and phone include loading, empty workspace, no agent, restricted setup, centred composer, keyboard open, sending, retry and accepted session.

## Tests

Proposed case names below are scoped to each order. Tests exercise underlying
logic. Browser scenarios prove the visible outcomes. Update inputs if the
implementation changes file ownership. Run changed-file checks per VERIFICATION.md
and the scoped guides. Check backend persistence with TestWorkspaceApps in
the three packages named in task 02 and Office boot with TestOfficeApps in
task 05. Broad regression jobs to verify at publication are backend-tests.yml,
frontend-tests.yml and e2e-tests.yml. No CI result is assumed.

- AC-UI-WORKSPACE-APPS-001.1 — `apps/web/lib/navigation/workspace-home.test.ts`, case `defaults` and `apps/web/lib/startup-page.test.ts`, case `fallback` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.1 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `save` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.2 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `routes` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.3 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `detail` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-002.1 — `apps/web/lib/settings-discovery/search.test.ts`, case `discover` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-002.2 — `apps/web/lib/settings-discovery/search.test.ts`, case `recover` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-003.1 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `office` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-004.1 — `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`, case `send` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-004.2 — `apps/web/hooks/domains/settings/agent-list-resource.test.ts`, case `connect` for the underlying selection or state transition.
## E2E tests

Relative to apps/web/e2e, run managed host tests with the shared lock in
each order. Use the existing test-base fixture. Check keyboard navigation,
focus recovery, translations, narrow overflow and independent state readback.

- AC-UI-WORKSPACE-APPS-001.1 — existing `tests/settings/startup-page.spec.ts` (chromium) and `tests/settings/mobile-startup-page.spec.ts` (mobile-chrome), before and after 1A.
- AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2, AC-UI-WORKSPACE-APPS-001.3 — `tests/settings/workspace-apps-kanban.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-kanban.spec.ts` (mobile-chrome), cases save, routes, detail, history.
- AC-UI-WORKSPACE-APPS-002.1, AC-UI-WORKSPACE-APPS-002.2 — `tests/settings/workspace-apps-settings.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-settings.spec.ts` (mobile-chrome), cases discover, recover.
- AC-UI-WORKSPACE-APPS-003.1 — `tests/settings/workspace-apps-office.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-office.spec.ts` (mobile-chrome), cases office.
- AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2 — `tests/settings/workspace-apps-home.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-home.spec.ts` (mobile-chrome), cases send, connect.

## Work orders

- [x] [Task 01 · One Home resolver](task-01-resolver.md)
- [x] [Task 02 · Kanban switch](task-02-kanban.md)
- [x] [Task 03 · Quick Chat on empty Home](task-03-home.md)
- [x] [Task 04 · Apps settings and discovery](task-04-settings.md)
- [x] [Task 05 · Office registration](task-05-office.md)

## Verification results

Task 01 passed the before-and-after focused and managed startup checks. See
[its results](task-01-resolver.md#results). Task 02 passed workspace
preference, navigation, task detail and Quick Chat verification. See
[its results](task-02-kanban.md#results). The review replay covers the shared boot changes, plugin creation and
workspace version round-tripping. The visual replay covers the enabled and
disabled navigation, all settings save states and the direct-link return.
Task 03 passed the Quick Chat, retry, draft isolation, access and startup
checks. See [its results](task-03-home.md#results). Task 05 passed Office
switch, boot, Settings > Apps and route checks. See
[its results](task-05-office.md#results). Task 04 completed its Settings
discovery and recovery matrix; [its results](task-04-settings.md#results)
record the browser checks, screenshots and reload-then-retry regression.

## Risks

- Boot and warm navigation can disagree, especially after a workspace switch.
- Shared visibility can leak unreadable workspaces or strand users after an app failure.
- Board data and task detail share state. Blanket cleanup could break running sessions or plugin creation.
