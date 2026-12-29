---
created: 2026-12-29
status: draft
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

[Audit of main](audit.md) · [Requirements](../../specs/ui/requirements/workspace-apps.md) · [System design](../../specs/ui/system-design/workspace-apps.md)

Deliver four independently shippable PRs in order. Each leaves a working
workspace. Keep switches and recovery in core from the first release.
Publication is deferred to the assigned PR step. This assignment ends with
the local design commit.

## Scope

Include workspace preferences, shell, settings discovery, both built-ins
and existing Quick Chat on desktop and phone. Exclude extraction, new plugin
APIs and background lifecycle changes. Preserve current defaults and data.

## Technical approach

### PR 1 · Kanban switch and workspace Home

- Add nullable app_preferences, conditional patch through updateWorkspaceAction and httpUpdateWorkspace, DTO/event projection and authorized workspace Save. Keep legacy Office routing operational through its existing mode check. Register only Kanban now.
- Resolve Home before board effects and both Tasks boot calls. Keep shared context and a usable empty PageShell with picker, Settings and normal global Quick Chat entry. Reuse that same Home body in slice 4.
- Apply active ownership to all navigation paths in the audit. Filter startup and board shortcut settings and discovery by readable union in their current locations until slice 2. Preserve direct details and core creation.

### PR 2 · Apps settings and discovery

- Build dynamic Apps rows beside SETTINGS_MENU_SECTIONS and the matching resolveSettingsDiscovery projection. Keep the workspace switch independent. Move the startup card, contributor and target to the canonical Kanban page and redirect old focus links. Update startup-page helpers and tests.
- Share href resolution with headers and existing plugin targets. Isolate lazy app failures inside core. Exercise a second full app via test data only.

### PR 3 · Office registration

- Declare Office with the existing runtime ceiling and binding. Replace the legacy mode branch in navigation with resolved app ownership. Keep domain type checks for workflow identity, deletion and service calls.
- Gate addOfficeRouteState, OfficeRoutes, setup, workspace hooks and cross-links. Preserve authorized identifier lookup. Link from the host settings index to existing workspace forms.

### PR 4 · Quick Chat on empty Home

- Fill the existing core Home body using QuickChatSetup and the single useQuickChatModal owner. Share draft and acceptance handling. Use selectable profiles and route permitted users to agent setup.
- Retain the workspace picker, isolate drafts across switches and handle no workspace, profile failures and phone keyboard focus.

## First slice estimate and decision

Budget **about 60–70 files**, high regression risk. The inventory includes
roughly ten backend files for storage, patch and boot, around 37 web files
for routing, workspace Save and consumers, nine locale files and at least
seven tests or fixtures. This is a planning estimate, not a measured diff.
PR 1 is the exception to the small-PR goal. Proceed with it as one vertical
release because a visible switch without boot guards, task exits or recovery
would strand users. Review persistence, resolver and consumers in separate
commits. If the upgrade fixture or task-session regression cannot pass,
hold the switch until that boundary works. No extraction prerequisite emerged.

## ASCII UI preview

These are navigation paths and required states only. The coordinator owns
visual layout, positioning, scrolling and responsive details. Retain the
existing desktop shell and phone sheet, localized controls and focus return.

### UI-01 · Kanban switch and workspace Home

AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2, AC-UI-WORKSPACE-APPS-001.3

```text
Desktop sidebar | Phone menu -> Workspace settings -> Kanban [On/Off] -> Save
Home -> eligible start or empty shell | Task link -> task
```

Coordinator layout states for desktop and phone include default, Off, empty shell, saved sidebar, picker, read-only, save conflict, cold start and task return.

### UI-02 · Apps settings and discovery

AC-UI-WORKSPACE-APPS-002.1, AC-UI-WORKSPACE-APPS-002.2

```text
Desktop Settings tree | Phone settings list -> Apps -> app page
Search / header -> same target | No enabled apps -> group absent
```

Coordinator layout states for desktop and phone include one or several apps, no group, search focus, inactive here, revoked access, broken page, Off and reactivation.

### UI-03 · Office registration

AC-UI-WORKSPACE-APPS-003.1

```text
Desktop sidebar | Phone menu -> Office [enabled] -> dashboard or setup
Off -> core Home | Task identifier -> core detail
```

Coordinator layout states for desktop and phone include dashboard, setup, nested page, Off, runtime unavailable, stale task link and workspace switch.

### UI-04 · Quick Chat on empty Home

AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2

```text
Desktop sidebar + picker | Phone menu -> picker
Home -> centred Quick Chat -> session | No profile -> Connect an agent
```

Coordinator layout states for desktop and phone include loading, empty workspace, no agent, restricted setup, centred composer, keyboard open, sending, retry and accepted session.

## Tests

Proposed case names below are scoped to each order. Tests exercise underlying
logic. Browser scenarios prove the visible outcomes. Update inputs if the
implementation changes file ownership. Run changed-file checks per VERIFICATION.md
and the scoped guides. Check backend persistence with TestWorkspaceApps in
the three packages named in task 01 and Office boot with TestOfficeApps in
task 03. Broad regression jobs to verify at publication are backend-tests.yml,
frontend-tests.yml and e2e-tests.yml. No CI result is assumed.

- AC-UI-WORKSPACE-APPS-001.1 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `defaults` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.1 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `save` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.2 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `routes` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-001.3 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `detail` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-002.1 — `apps/web/lib/settings-discovery/search.test.ts`, case `discover` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-002.2 — `apps/web/lib/settings-discovery/search.test.ts`, case `recover` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-003.1 — `apps/web/lib/navigation/workspace-apps.test.ts`, case `office` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-004.1 — `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`, case `send` for the underlying selection or state transition.
- AC-UI-WORKSPACE-APPS-004.2 — `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`, case `connect` for the underlying selection or state transition.
## E2E tests

Relative to apps/web/e2e, run managed host tests with the shared lock in
each order. Use the existing test-base fixture. Check keyboard navigation,
focus recovery, translations, narrow overflow and independent state readback.

- AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2, AC-UI-WORKSPACE-APPS-001.3 — `tests/settings/workspace-apps-kanban.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-kanban.spec.ts` (mobile-chrome), cases defaults, save, routes, detail.
- AC-UI-WORKSPACE-APPS-002.1, AC-UI-WORKSPACE-APPS-002.2 — `tests/settings/workspace-apps-settings.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-settings.spec.ts` (mobile-chrome), cases discover, recover.
- AC-UI-WORKSPACE-APPS-003.1 — `tests/settings/workspace-apps-office.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-office.spec.ts` (mobile-chrome), cases office.
- AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2 — `tests/settings/workspace-apps-home.spec.ts` (chromium), `tests/settings/mobile-workspace-apps-home.spec.ts` (mobile-chrome), cases send, connect.
## Work orders

- [ ] [Task 01 · Kanban switch and workspace Home](task-01-kanban.md)
- [ ] [Task 02 · Apps settings and discovery](task-02-settings.md)
- [ ] [Task 03 · Office registration](task-03-office.md)
- [ ] [Task 04 · Quick Chat on empty Home](task-04-home.md)
## Verification results

Pending.

## Risks

- Boot and warm navigation can disagree, especially after a workspace switch.
- Shared visibility can leak unreadable workspaces or strand users after an app failure.
- Board data and task detail share state. Blanket cleanup could break running sessions or plugin creation.
