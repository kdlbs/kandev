---
status: draft
system: ui
requirements:
  - REQ-UI-WORKSPACE-APPS-001
  - REQ-UI-WORKSPACE-APPS-002
  - REQ-UI-WORKSPACE-APPS-003
  - REQ-UI-WORKSPACE-APPS-004
---

# Workspace apps system design

## Purpose and boundaries

UI owns the reusable shell and Home selection. Workspace storage supplies
authorized choices. Domain services continue to enforce access and run jobs.
The existing [listing preference](task-listing-display-preferences.md)
applies *inside* the Kanban start destination. Its per-user startup enum
retains its meaning. Workspace Home chooses the app above that decision.

## Registration and scope

REQ-UI-WORKSPACE-APPS-001 and REQ-UI-WORKSPACE-APPS-003 use a small ordered
list in apps/web/lib/navigation/workspace-apps.ts. Each declaration supplies
stable id, translation key, start destination (existing route kind and href
builder), owned destination/sidebar IDs, settings page and target references,
command and shortcut IDs, eligibility and default-on rule. The resolved
record includes enabled. Reference existing handlers, icons and lazy routes
by their current identifiers. Keep components and loaders in place. Core
owns reserved paths and Home, Settings, picker, task detail, chat and errors.
App start links must resolve inside their registered route family. Reject
duplicate IDs, core collisions and unsafe links before mounting a contribution.

Built-ins use kanban and office. A future full plugin can map its installed
identity and registered routes, settings, slots and bindings into the same
record under a plugin-scoped ID. Obtain management metadata independently
of loading its UI. Existing plugin registrations alone confer no app status.
No new SDK, loader, event bus or executable server metadata in this change.

Use **workspace switches shared by members**. An install-only switch cannot
give one team a blank workspace while another uses a board. A second writable
global switch adds competing state. Installation availability remains a hard
ceiling (including features.office). Most contributed settings retain their
existing installation or user scope. Only visibility and Home are workspace
configuration. Never interpret visibility as authorization.

| Workspace | Eligible by default | Explicit off |
| --- | --- | --- |
| Ordinary | Kanban | Core Home |
| Office binding with runtime available | Office | Core Home |
| Office binding without runtime | Kanban under existing degradation rule | Core Home if Kanban off |

Keep existing families exclusive for these built-ins. An unbound workspace
cannot start Office without setup and Office workflows are excluded from
ordinary boards. Turning Office off must not silently expose a board. Retain
the existing install-level create Office workspace entry for permitted setup
when the runtime exists. Keep setup separate from opening an off workspace.
Offer a Home selector only when multiple eligible apps are on. With one,
show the derived choice. With none, render core Home. Never mutate the
Office binding or create a workflow on toggle.

## Persistence and consistency

Add one nullable workspace column app_preferences (JSON encoded with the
repository's portable text conventions, additive migration on supported
databases). Shape is an object containing enabled (sparse app ID to boolean)
and optional home (app ID). Null and missing keys inherit defaults. Decode
once into the workspace model. Transport the same object through WorkspaceDTO,
list/detail, workspace events, boot workspace items and web Workspace type.
An old client omitting it leaves it unchanged. Keep old data readable after
rollback. Return unknown stored IDs unchanged on reads and ignore them for eligibility. Reject a patch naming an unknown ID in enabled or home, even if stored. Send only changed keys and merge them without disturbing unknown entries. Log malformed persisted data
by workspace ID and use defaults with a repair warning.

Extend the existing internal workspace update with optional changes to
individual switches and home plus expected updated timestamp. Authorize
through Service.UpdateWorkspace and require workspace configuration rights
for any preference change, including combined updates. Validate changed IDs,
types and eligibility server-side. Merge against the authorized current row,
check the resulting explicit Home is on when newly selected, and atomically
write via UpdateWorkspaceFields with the timestamp predicate. Preserve a
dormant Home on disable. A deliberate later selection supersedes it.
Return fresh state via WorkspaceUpdated. No external API expansion.
Keep server built-in eligibility and web projection aligned with shared
input/output examples covering every row above and missing values.

Place app management on workspace Overview within the existing form. Use the existing workspace Save flow and [ADR 0046](../../../decisions/0046-settings-route-save-coordinator.md).
Render confirmed navigation until success. On conflict refetch and let the
editor reapply against current values. On failure retain edits with retry.
Ignore stale workspace responses after switching. Refresh readable workspace
state on reconnect or access change, discard revoked records, and recalculate
both active navigation and the settings union. Never fetch hidden tenants to
compute visibility. Record boot errors and failed saves with route, workspace
and app IDs through existing logging, excluding settings and chat content.

## Home and boot

REQ-UI-WORKSPACE-APPS-001 uses one pure destination resolver for boot
consumers, brand, palette, picker, settings exits, task back/removal and
phone. Keep the caller's intent explicit. Bare startup may resume a task.
Explicit Home, palette, scoped overview, unscoped overview and a supplied
return target have distinct legacy outcomes. Preserve explicit href overrides,
workspace encoding, navigation history and plugin precedence. The resolver
selects a destination and callers perform navigation. A board-specific
view change can still build a board URL directly. Keep auth, setup, explicit detail, other core and registered plugin
matches ahead of Home. Preserve /t/:id, /tasks/:id and session parameters.
For disabled listing URLs carrying a task ID route directly to that task
with its session hint. Resolve a session-only hint through authorized session
metadata or show unavailable if no owner can be established. Never infer
ownership from an unrelated recent task.

1. Resolve the target against readable workspaces before evaluating apps.
   Honor valid explicit IDs including the Tasks workspace alias, then scoped
   selection, saved workspace and existing family fallback. Reject inaccessible
   explicit targets without reading their data. Preserve Office-family cookie
   precedence for Office URLs. While unresolved hold core chrome, then offer
   retry on failure. An empty successful list goes to workspace setup.
2. Keep an eligible explicit route. Replace a disabled route or invalid
   return with the workspace Home, dropping stale app hints. Resolve Home
   by enabled saved ID, enabled family default, then first enabled registration
   in stable order. Render core Home directly at root when empty. Compare
   normalized targets before replacing. Unknown URLs retain plugin precedence
   and existing Home fallback. Do not write preferences during resolution.
3. Inside Kanban only, preserve bare-root last_task, explicit overview,
   workflow/graph focus and Threads/list restoration rules. Keep the existing
   board onboarding marker and phone suppression. Off never runs that dialog
   or marks onboarding complete. Keep core setup and agent setup reachable.
4. Split shared workspace/settings reads ahead of useKanbanRouteBootstrap
   for client-only entry. Gate route components before effects. On server
   boot preserve workspace, settings, repositories, workflow context and
   Quick Chat. For Home, Threads and unknown paths, include the existing board
   snapshots when Kanban is enabled, including when its switch has never been
   set. Give plugins authorized workflow and step metadata in a separate
   projection so task creation also works when the available board snapshot
   belongs to a different workflow. With Kanban off, load the steps without
   task workflow coverage or board data. A warm plugin route can load missing
   context for its active workspace. Creation steps are independent of
   board snapshot readiness. Guard both calls to
   tasksPageBootData before list queries. Preserve task detail hydration,
   including its kanban slice. Ignore late board data for inactive selections.
5. Filter default sections, saved sidebar nodes, shortcut editor, phone
   menu and palette from the same active IDs. Suppress empty groups without
   rewriting saved layouts or bindings. Guard invocation as well as display.
   Board, pipeline, list, Threads, archive, sidebar task views and board New
   Task belong to Kanban. Filter board overview inputs to enabled readable
   boards and require two. Keep integrations, core search, agents, projects,
   inbox independent of Office, chat, settings and unrelated tools subject
   to their own permissions. Retain task-level workflow actions.
   The expanded default desktop sidebar keeps its Quick Chat and Quick
   terminal utilities below the picker and above Home when Kanban is off.
   Saved layouts retain ownership of their sidebar actions. Interim Home
   uses the shared phone button target and the standard desktop face.

## Settings and failures

REQ-UI-WORKSPACE-APPS-002 uses the union of enabled IDs across the complete
readable workspace list. Active navigation always uses just its own workspace.
Add one dynamic Apps group in the core menu. Generate its rows and
resolveSettingsDiscovery entries from the same authorized page references.
Index localized page and section labels, aliases and focus targets, deduplicate
by canonical href and target. Small plugins retain /settings/plugins/:id
and declared shortcut targets. A full app has only one menu owner.
Header links use a host helper returning the same authorized href or nothing.

Keep the per-workspace app list, switches and Home in
/settings/workspaces/:id, including Off entries even when Apps disappears.
Show unavailable prerequisites separately from Off. Core owns the frame,
Save, switches and a link back to management outside lazy imports and error
boundaries. On module failure offer retry in the Settings frame. A stale app settings
URL with no enabled workspace shows one recovery action without mounting its
content. On permission loss clear inaccessible results and close that
content. Protect unsaved edits through the settings coordinator.

Use /settings/apps/kanban as the core index for Kanban settings. The Workspaces
card shows one row per readable enabled workspace, with the current workspace
first and the rest sorted by name. Workflows uses the workspace read grant and
Manage apps uses the workspace configure grant. Both link to existing workspace
settings. Stack the two controls below the workspace name on phone and use the
standard touch targets. A Preferences card links to Appearance's existing
Startup Page target. Search resolves these links to their canonical settings.
The Settings boot catalogue distinguishes a failed read from an authorized
empty read. The empty page links to an Apps section the user can configure,
preferring the current workspace. If none are available it opens the workspace
list. The failed page offers retry. Desktop and phone use the same Settings menu
projection. Keep general shortcut editing canonical with app-specific rows
filtered by the union. For Office use /settings/apps/office
as a host index linking to eligible workspace configuration. Keep existing
Office workspace settings, sync and export in their workspace context via
links to the existing pages. Never duplicate forms. If the current workspace
is off, show eligible workspace links without silently changing selection.

## Office and empty Home

REQ-UI-WORKSPACE-APPS-003 gates Office boot before onboarding and dashboard
reads, OfficeRoutes before setup effects, and sidebar collection hooks,
badges, commands and phone navigation before subscription. Resolve the
target binding before checking its switch, including an explicit workspaceId
on cold boot. Never skip an off target to open another Office workspace.
When off, send UUID task links to core detail and resolve human identifiers
with the existing authorized lookup before navigating. Preserve ordinary
unavailable behavior for missing access or unavailable lookup. Keep the
install flag authoritative for APIs and runtime services.

Off also stops new Office agent work for that workspace. Scheduled, manual and
webhook routine fires, heartbeats and periodic recovery sweeps start nothing.
Queued and running work finishes and saved data stays. Missed schedule slots are
never caught up. The server reads the saved switch and starts nothing when the
read fails. [Task 05](../../../plans/workspace-apps/task-05-office.md) lists each
starter.

Keep Quick Chat history independent of Kanban task views. The core launcher
must expose existing sessions while the board is off. Derive up to three
recent entries from authorized sessions in the active workspace and open
each by its existing session ID. Sort by last activity and preserve the session
order for ties. Keep the full history accessible through
the launcher even when setup is unavailable.

REQ-UI-WORKSPACE-APPS-004 fills the core Home body using the existing
QuickChatSetup and the single Quick Chat controller. Share the existing
draft machinery with a distinct Home key per workspace and user for both
content and pending receipts. Reuse profile selectability, environment, opening payload,
creation identity and pending lock. Mount one
setup view at a time. Respect explicit selections, the last used profile and
the workspace default. If none applies, preselect a sole selectable profile
on Home. Otherwise Send opens the picker and keeps the draft intact.
Submit the prompt and attachments with the Quick Chat start request.
The server owns delivery even after the tab closes. Neither the response
nor a status lookup may send the message again. Open the accepted session
only while the same Home is active and the start has not been dismissed.
A submission left before confirmation lands in Recent without opening. Bound
the Home reply wait; after a timeout keep the draft and reuse the same
creation identity on Retry. On ambiguous failure reconcile the creation ID
before retry. Switch draft
keys on workspace change and prevent late opens in another workspace.
After successful profile enumeration with no selectable profile link to
/settings/agents/browse if permitted. Refetch on return. Distinguish loading,
failure, permissions and missing workspace. Preserve keyboard focus, readable
status, phone sheet dismissal and composer access above the software keyboard.
