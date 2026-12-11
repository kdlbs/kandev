---
status: current
system: workspaces
requirements:
  - REQ-WORKSPACES-CREATION-002
---

# Kanban workspace creation entry

## Route and form

`WorkspaceCreateItems` sends **New kanban workspace** to
`/settings/workspaces?new=1` through the host's `onNavigate` callback. The app
navigation picker and workspace settings switcher both use this item.
[Shared workspace picker](../../../../apps/web/components/workspaces/workspace-picker-content.tsx)

With Office enabled, **New office workspace** opens `/office/setup?mode=new`.
With Office disabled, the **Add workspace** menu item opens the workspace list.

`WorkspacesPageClient` reads `new=1` through `useSearchParams` on entry and
when the query changes on the mounted page. It sets `isAdding` to true and
removes the flag with `router.replace` using `scroll: false`. Replace the
entry only if the live URL still points to Workspaces with the flag set.
The live pathname is normalized for the optional trailing slash that the SPA
route resolver accepts. Preserve other query parameters and the fragment.
Replacing the entry keeps the prior page as the Back destination.
[Workspaces page](../../../../apps/web/app/settings/workspace/workspaces-page-client.tsx)

The page's **Add Workspace** button also opens the form. Submitting the form
passes the name to `createWorkspaceAction`. Cancel and successful submission
close the form. Back and Forward between already-consumed entries also show the
closed list, even when the path and query do not change. A failed request leaves
the form open with the entered name.
[Workspace creation publication](workspace-settings-updates.md#successful-creation-publication)

## Desktop and phone

Desktop users can start from the sidebar picker or the workspace settings
switcher. On a phone, the app navigation drawer and settings switcher use the
shared bottom-sheet menu. The selection dismisses the menu and opens the
inline form above the workspace list. The Settings content area owns vertical
scrolling, including while the keyboard is open. The form presents its
labelled field, Cancel button, and Add Workspace submit button.
[Mobile navigation design](../../ui/system-design/unified-mobile-navigation.md)

## Requirement mapping

| Criteria | Design |
| --- | --- |
| `AC-WORKSPACES-CREATION-002.1` | Shared picker action and reactive form opening |
| `AC-WORKSPACES-CREATION-002.2` | Plain list route and local button |
| `AC-WORKSPACES-CREATION-002.3` | History replacement and form close actions |

Workspace selection follows the active workspace contract. [Office mode decision](../../../decisions/2026-08-15-office-mode-follows-active-workspace.md)
