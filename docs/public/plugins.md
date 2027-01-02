---
title: "Plugins"
description: "Install and manage kandev plugins: supervised Go backends, optional native UI bundles, and isolated web apps for experimental canvases."
status: experimental
---

# Plugins

Plugins extend kandev without forking core. A managed plugin ships a **Go
backend** that kandev spawns and supervises as a subprocess over a strict typed
gRPC protocol. It can also ship a **native frontend bundle** that kandev loads
into the SPA. The experimental canvas system also uses plugin manifests for
isolated static web apps that can omit the backend. This page covers what
plugins are, how to install and manage them, and the current security posture.
To discover and install plugins from the in-app catalog, see the [Plugin
marketplace](plugins-marketplace.md). For building a plugin, see [Authoring a
plugin](plugins-authoring.md). For the manifest schema, see [Plugin manifest
reference](plugins-manifest.md).

See [Agent-authored Canvases](canvases.md) for the isolated web-app lifecycle.
These apps run inside a sandboxed iframe and do not join the native plugin UI
surface.

Plugins are an operator-level, instance-wide capability, there is no
per-user plugin access. Installing a plugin requires an administrator when
authentication is enabled. They ship in the base product with no feature flag
to turn on: **Settings > Plugins** is always available in the sidebar. Because
loaded plugin code runs with backend privileges, install only plugins you
trust, see [Security posture](#security-posture).

This operator-level rule applies to installed plugin records. Agent-authored
canvas instances use task or workspace scope and the human review described in
[Agent-authored Canvases](canvases.md).

## Quick path

1. Open **Settings > Plugins**.
2. Install from the marketplace, a URL, or a local tarball.
3. Let the installer verify package integrity before it extracts or spawns the plugin; review the install result before enabling it.
4. Disable or uninstall a plugin when it is no longer trusted or needed.

For color themes, open **Settings > Plugins > Themes**. Select **Install**
or **Remove** on a card, then choose your colors in
[Appearance](appearance.md#browse-and-manage-themes).

## How it works

![Plugin runtime lifecycle: Kandev installs, verifies, extracts, and supervises a plugin subprocess; bus events and external webhooks reach it, it calls the Host API, and the SPA can optionally load its native UI bundle.](../screenshots/plugin-architecture.svg)

[Open full-size SVG diagram][plugin-runtime-diagram]

[plugin-runtime-diagram]: ../../docs/screenshots/plugin-architecture.svg

Kandev owns the whole process lifecycle: it extracts the package, spawns the
binary, completes the go-plugin handshake, health-checks it (`Ping` every
30s), and restarts it on crash or repeated health-check failure (backoff,
max 5 attempts). There is no separate operator-managed plugin process to run
or babysit; install a package and kandev does the rest.

A native UI bundle can register a nav item that renders as a top-level
sidebar entry or, when it declares itself part of the Integrations section,
alongside kandev's first-party integration links in the main sidebar's
**Integrations** section: expect new entries to appear there once such a
plugin is installed and active. Bundles can also inject components into
host-defined slots, including **actions in the chat composer**. A bundle can also declare
**keybindings** (user-overridable on the installed plugin's detail page at
**Settings > Plugins > `<plugin>`**, with core shortcuts always winning on a
conflict) and open host-owned **modal windows** from anywhere in its code: see
[Authoring a plugin](plugins-authoring.md) for both. Shortcut overrides are
personal to each user; plugin configuration and lifecycle controls remain
administrator-only.

### Global Status contributions

Native UI bundles can also add compact, live status UI on every hosted route:

```js
function StatusContribution({ slotProps }) {
  return host.jsx(
    "span",
    null,
    `${slotProps.presentation}: ${slotProps.activeTaskId ?? "no task"}`,
  );
}

registry.registerComponent("app-status-bar-left", StatusContribution);
registry.registerComponent("app-status-bar-right", StatusContribution);
```

Each registration is one opaque item in Kandev's 24 px desktop/tablet status bar
and phone Status drawer. The slot chooses its default side; users can Cmd/Ctrl plus
mouse-drag items across the desktop spacer, and Kandev preserves their order in
backend user settings. Phone shows the saved left sequence followed by the right
sequence, with no drag ordering. `slotProps` includes
`placement`, `presentation`, `density`, `pathname`, `activeWorkspaceId`,
`activeTaskId`, and `activeSessionId`. Only one presentation mounts at once;
adapt each contribution for both compact bar and touch-friendly drawer use.
Kandev does not inspect or reorder children inside a contribution, and disabled
plugins return to their saved position when re-enabled.
Full-bleed routes that opt out of host topbar chrome own their Status trigger.

## Home cards from chat

> [!EXPERIMENTAL]
> Home cards from chat require the `features.workbench` feature flag. It is off
> by default and requires an administrator and a Kandev restart to enable.

An administrator can enable **Workspace apps and Home cards** under
**Settings > System > Feature Toggles**, then restart Kandev. The environment
setting is `KANDEV_FEATURES_WORKBENCH=true`. With the flag on, Home cards are
available in a workspace where Kanban is switched off.

Ask an agent in that workspace's Home chat to make something you want to keep,
such as a saved checklist or notes, a live task board, or a task summary.

Cards can combine these built-in controls and views:

- Read open tasks and workflows. With **Allow**, a card can also create or move
  tasks after a button click. Cards show pending and error states for task
  actions. A move can start the task's agent when its target workflow step is
  configured to do so.
- Take and save input with text, multi-line text, number, and date fields,
  checkboxes, selects, and switches. Cards can group fields in forms and show
  buttons, confirmation buttons, progress, lists, charts, tables, tabs, and
  empty states.
- Render formatted Markdown. Raw HTML and images are disabled; only HTTP and
  HTTPS links are clickable.
- Import a local CSV, JSON, TXT, or Markdown file up to 256 KiB. The browser
  reads the text locally; the file is not uploaded. Export a text, CSV, or JSON
  file up to 1 MiB, or copy up to 128 KiB of plain text, after a button click.
  Rejected types and size limits, or failed reads, downloads, and copies, show
  an error in the card.
- Send a message of up to 2,000 characters to the chat that created the card.
  This needs **Allow**, a button click, and at least ten seconds between sends
  from that card. Missing, busy, or rate-limited chats show an error.

Each card can save up to 32 keys and 256 KiB of JSON values. Saved data survives
reloads and card edits, updates in other open Kandev tabs, and stays with a
removed card while it can be restored. A failed save stays on screen and shows
an error.

Saved data is deleted when the card is removed from the journal.

The same person's originating Home chat can ask the agent to read or update a
live card's saved values. These data changes do not replace the card's code and
the originating chat can undo its latest data change.

Home shows up to six cards at once. Use **Move up** or **Move down** in a card's
menu to reorder them. A card with a page can be hidden from Home and shown there
again from its page; the page stays available. A workspace can keep up to 20
active card records, including cards with pages. **Undo** can step back through
up to five earlier card versions.

**Remove** takes a card off Home, and Undo can restore it. These actions do not
reverse task changes the card has already made. A live card can be opened larger
on desktop or opened as a page with its own address and sidebar entry. The card
menu also has **Open chat** for the chat that made it.

A clean checked update is tested in an open Kandev window before it replaces
the live version. If the new code fails to load or render, the prior version
stays live and the card offers retry and, when available, **Open chat**.
Kandev records a sanitized runtime error that the agent can inspect when asked
to review that card.

The first card check on an installation needs an internet connection to
download its compiler; that request carries no user, workspace, or project
data.

An installation administrator with workspace access manages cards, and a card
can go live only while the installation has one person. Cards run as trusted
code in your Kandev window. They are not sandboxed and run with your access.
**Undo** changes which code loads and cannot reverse actions already taken.

Cards can schedule updates to saved content, such as a summary. Ask the Home
chat for an interval of 30 to 1,440 minutes or a daily time. At most three
cards can be scheduled in a workspace.

A scheduled update runs in the chat that set it, even with no Kandev window
open. The card shows its status and offers **Pause updates**, **Resume
updates**, and **Stop updates**. Task lists are already live and do not need a
schedule; three failed updates pause a schedule.

## Use plugins on a phone

In task chat or an active Quick Chat, tap **More actions** next to the send
button to use a plugin such as Voice. You can close the sheet and open it
again to stop a recording.

For other plugin controls, open the hamburger menu and select **Plugins**.
On a task, a plugin's task toolbar takes the place of its workspace toolbar,
so shared status controls appear once. Workspace-only controls, sidebar actions,
and plugin pages remain available. Desktop keeps its separate toolbar locations.

## Installing a plugin

The easiest way to install is from the in-app catalog: **Settings > Plugins >
Browse**, then **Install** on a card (see the [Plugin
marketplace](plugins-marketplace.md)). To install a plugin that is not in a
configured catalog, open **Settings > Plugins** and click **Install plugin**.
You can install from a URL (kandev downloads the tarball) or by uploading a
`.tar.gz` file directly. No credentials are ever shown or copied; installing a
plugin has nothing to reveal, unlike a webhook-secret/API-key registration
flow.

For URL installs, Kandev waits for the package download and install result
before replying. The package download has a 60-second limit. The server's
configured write timeout applies to the final response after the install
pipeline completes.

![The Install plugin dialog with From URL and Upload file tabs and a drag-and-drop area for a .tar.gz package.](../screenshots/plugin-install-dialog.png)

The same operations are available over HTTP:

```bash
# Install from a URL
curl -X POST http://localhost:38429/api/plugins/install \
  -H 'Content-Type: application/json' \
  -d '{"url": "https://example.com/acme-tools-1.0.0.tar.gz"}'

# Install by uploading a local tarball
curl -X POST http://localhost:38429/api/plugins/install \
  -F "package=@acme-tools-1.0.0.tar.gz"
```

Either path runs the same pipeline:

1. Verify `checksums.txt` covers every other file in the tarball and every
   hash matches (always enforced).
2. Parse and validate `manifest.yaml` **before any code runs**: schema, `id`
   pattern, the `categories` and UI-surface enums, and that
   `runtime.executables` contains an entry for the host's OS/arch.
3. Extract to `~/.kandev/plugins/<id>/<version>/` and record the installation
   in `~/.kandev/plugins/<id>.yml`.
4. Spawn the platform-matched binary and complete the go-plugin handshake.
   Status is `registered` while this is pending, `active` once the
   handshake succeeds, or `error` if spawn/handshake fails (the operator can
   retry via **Enable**). The record keeps a bounded, single-line diagnostic
   and its failure timestamp so the reason is visible in Settings > Plugins.
   Before persistence, credential-like values such as PATs, bearer tokens,
   labeled secrets/API keys, and the host home path are redacted; plugin stdout
   is not stored verbatim.
5. Once the new version is confirmed running, delete the plugin's older
   extracted versions, keeping the version now running plus the one it
   replaced as a rollback target (see "Version retention on disk"). This step
   is skipped entirely when the install or the spawn fails, and a deletion that
   fails is logged without failing the install. Skipping it is not the same as
   deleting nothing: an install that extracted successfully but could not be
   recorded is rolled back, which removes that one new version directory and
   restarts the previous one.

A successful install that failed to spawn returns HTTP 201 with a
`warning` field rather than failing outright. The package is installed,
just not yet running.

Once installed, the plugin appears in the list with its category, a status
badge (`active`), and **Disable** and **Uninstall** actions. Selecting the row
anywhere opens that plugin's own settings page; a `Setup required` badge marks
a plugin whose manifest declares a required setting that has no value yet.

The Installed tab also gives you an overview of automatic updates, installed
versions, available updates, and per-plugin controls. **Install plugin** sits
beside the list heading. **Sync** and **Check for updates** share a compact
toolbar, with the automatic-update preference and plugin list below. On phones,
the secondary actions wrap below the heading and retain touch-sized targets:

![Settings > Plugins showing the compact install, sync, and update toolbar, automatic updates, and divided plugin rows with enable, disable, uninstall, and settings controls.](../screenshots/plugin-settings.png)

<details>
<summary>Filesystem sideload and synchronization</summary>

## Filesystem sideload and Sync

Besides install-by-URL/upload, an operator with shell access to the host can
place plugin content directly under `~/.kandev/plugins/` without going
through the install endpoint. The **Sync** button in Settings > Plugins (and
`POST /api/plugins/sync`) reconciles kandev's registry with what is actually
on disk:

- **A dropped directory** (`~/.kandev/plugins/<id>/<version>/manifest.yaml`)
  placed manually with no existing record is validated and registered
  with status **`disabled`**, never auto-enabled. Directory sideloads skip
  the checksum/integrity gate the URL/upload pipeline runs, so an operator
  must explicitly inspect and enable one. If more than one version
  directory exists for the same unregistered id, the lexically greatest
  version is registered and the others are reported as skipped.
- **A dropped tarball** (any `*.tar.gz` sitting directly in
  `~/.kandev/plugins/`) is run through the same verified install pipeline
  `POST /api/plugins/install` uses. On success the tarball file is deleted;
  on failure it is left in place and the failure is reported.
- **A missing install** (a registered record whose `install_path` no
  longer exists on disk) is stopped (if running) and marked `error`.

At boot, kandev runs only the directory-sideload and missing-install steps
(never the tarball-install step), as part of resuming plugins that were
already active. This is conservative by design: starting up never spawns a
binary an operator hasn't explicitly approved via install or Sync.

</details>

## Enable, disable, uninstall

- **Disable** stops the subprocess and removes the plugin's managed agent
  conversations. Config and other state are preserved; no events or webhooks
  are delivered while disabled.
- **Enable** respawns the subprocess and re-completes the handshake. It is also
  the manual recovery action for an `error` plugin; the Settings row and detail
  page show the last failure diagnostic when one is available. A successful
  retry clears the diagnostic, while a failed retry re-reads the plugin record
  so the row/detail immediately shows the replacement reason and keeps the
  plugin in `error`.
- **Uninstall** stops the subprocess and deletes the plugin's package,
  registration record, and all persisted state; there is no grace period.

When a plugin is in `error`, its declared events remain buffered in the bounded
100-event/5-minute ring buffer. If that buffer overflows, kandev drops the
oldest event and emits at most one warning per plugin per minute, reporting the
number of drops accumulated since the previous warning instead of writing one
log line per dropped event.

## Per-plugin settings

A plugin can declare `config_schema` in its manifest, generating a settings
form at **Settings > Plugins > `<plugin>`** (also `GET /api/plugins/{id}/config`
and `PATCH /api/plugins/{id}`). Fields marked `secret: true` or
`format: "password"` (for example a GitHub PAT) are never returned in
cleartext to the operator UI. Reads show a masked placeholder, and
resubmitting the form unchanged leaves the stored secret alone. The plugin
process itself receives the real values via the `GetConfig` Host RPC.
Expand **Advanced** when the plugin groups optional installation fields there.
Saving config **restarts the running plugin** so it re-reads its config.
`<id>.config.yml` on disk is written with mode `0600` and may hold vault
references rather than cleartext for secret fields.

![A plugin's settings page: a schema-driven form with a masked API-token field, a toggle, and a text field, above a Manifest card showing the plugin's id, version, declared author, and capabilities.](../screenshots/plugin-settings-page.png)

A plugin can also render its own UI inline on this page. Personal preferences
use the member-visible `plugin-personal-settings` slot, which appears before
shortcuts and installation settings; administrator controls and package health
use the legacy `plugin-settings` slot above the form. Both are owner-scoped, so
a plugin's card only ever appears on its own settings page. See [supported named
slots](plugins-authoring.md#supported-named-slots) in the authoring guide.

For an active plugin that provides workspace integration settings, choose
**Open workspace connection** to open its form in your current workspace.

### Repository transport

Plugin repository clone URLs require HTTPS by default. Kandev rejects plain
HTTP unless an administrator enables **Allow insecure HTTP clone URLs** for the
plugin at **Settings > Plugins > `<plugin>`**. The switch is
administrator-only, defaults off, and appears only for installed plugins that
declare `repository_providers`.

When enabled, Kandev accepts `http://` repository hosts and clone URLs from
that plugin only when both are credential-free, contain no query or fragment,
and share the same exact `scheme://host[:port]` origin. HTTPS stays required
for other plugins and for built-in providers.

Disabling the switch fails closed immediately. Kandev revokes the plugin's
active HTTP Git credential leases, and later HTTP clones, refreshes, and
credential requests are rejected. Repositories already using HTTPS are
unaffected, and saved repository metadata is not deleted.

**Security warning:** Git credentials and access tokens travel in cleartext
over HTTP. Use a TLS reverse proxy for production.

<details>
<summary>Storage and security details</summary>

## On-disk layout

```
~/.kandev/plugins/
├── <id>.yml                    # registration record (status, install_path, last_error, last_error_at, ...)
├── <id>.config.yml             # operator-editable config (PATCH /api/plugins/{id})
└── <id>/
    ├── <version>/              # extracted package (InstallPath)
    │   ├── manifest.yaml
    │   ├── server/plugin-<goos>-<goarch>[.exe]
    │   └── ui/bundle.js         # optional
    └── data/                    # KANDEV_PLUGIN_DATA_DIR; shared across versions
```

</details>

Each `<id>.yml` registration record stores the installed package metadata and
host-managed runtime fields, including `last_error` and `last_error_at`. The
diagnostic fields are empty until a runtime failure is recorded and are cleared
after successful recovery.

### Version retention on disk

Two extracted versions is the steady state for a plugin that runs: the one
currently running and the one it replaced, which is what a failed upgrade falls
back to. Older versions are deleted once a newer one is confirmed running,
either right after the install that superseded them or at the next backend
start. The retained count is fixed and not configurable.

It is a steady state rather than a hard cap, because the cleanup is
conservative and never insists. Kandev deletes a version directory only after
confirming that the plugin's process is up, so a plugin that is disabled,
errored, or was never started keeps every version it has, and a deletion that
fails leaves that version in place until the next attempt. It never
touches `data/`, a directory whose name does not match the version declared by
the `manifest.yaml` inside it, or anything outside `~/.kandev/plugins/<id>/`.
Because an upgrade previously left its predecessor behind forever, an instance
that has been auto-updating for a long time can reclaim a substantial amount of
disk on its first restart after upgrading to this version.

## Security posture

- **Auth is the spawn relationship.** Kandev spawns the plugin subprocess
  itself over a unix domain socket (macOS/Linux) or loopback TCP (Windows),
  never a routable network address, and secures it in both cases with the
  go-plugin handshake plus AutoMTLS. There is no `api_key`, `webhook_secret`,
  or HMAC signing anywhere in the contract.
- **Capability-based access control.** A plugin can only call the Host RPCs
  it declared in its manifest: `state` gates the state RPCs, `secrets` gates
  the plugin-owned secret RPCs, and each read-only data accessor (tasks,
  sessions, workspaces, workflows, agent profiles, repositories) is gated
  individually via `api_read:<resource>`. Task create/update and message send
  are independently gated by `api_write:tasks` and `api_write:messages` and
  use Kandev's first-party service paths. `agent_conversation` separately gates
  plugin-owned hidden agent sessions and their Ensure, Dispatch, and Delete
  lifecycle. An undeclared capability returns
  gRPC `PermissionDenied` with a message naming the missing capability,
  checked before the handler runs. `GetConfig` and `EmitEvent` are the only
  ungated RPCs: a plugin can always read its own config (secrets included)
  and emit events.
- **Native UI plugins run in-origin with full app-store access.** This is an
  accepted tradeoff, not an oversight: a plugin bundle shares the kandev
  React instance and Zustand store so it can build UI indistinguishable from
  first-party pages. In v1 only **active, operator-installed** plugins load;
  a failing bundle or `initialize` is caught and never breaks boot; slot
  components render behind error boundaries. Hard sandboxing (a worker or
  realm boundary) is explicit future work: see below.
- **Isolated web apps use a sandboxed iframe boundary.** Kandev serves their
  packaged files same-origin with the host and trusts the source with the
  viewing user's ordinary browser authority, including cookies, storage, and
  host DOM access. Kandev protocol routes still expose only the reviewed
  capabilities and exact HTTPS network origins declared for the canvas. There
  is no injected JavaScript API. See [Security and trust](security.md#isolated-web-applications).
- **Package integrity is always checked.** Kandev verifies the SHA-256
  checksums in `checksums.txt` before installing a package.
- **Curated marketplace, no auto-install.** The [Plugin
  marketplace](plugins-marketplace.md) adds one-click install from a catalog,
  but the official source is PR-curated (a plugin appears only after a
  maintainer approves it), install is always an explicit operator action, and
  updates require an explicit click: there is no automatic discovery or
  background install. kandev collects no download or usage telemetry.

Related: [Authoring a plugin](plugins-authoring.md), [Plugin manifest
reference](plugins-manifest.md), and [Extending Kandev](extending-kandev.md).

## Group working files in Changes

Open **Changes** in a task. If an enabled plugin provides a view, use
**Working files** to choose it. On a phone, open **Views** and tap
**Changes** first. The picker shows which plugin owns each view.

A view can group files within each repository's staged and unstaged lists.
Search, diffs and Git actions still work in Kandev. Choose **Default** to
return to your usual flat or tree layout. This browser remembers your choice
for your account and workspace.

If the view becomes unavailable, Changes shows the default list. Use
**Restore default** to clear the saved choice, or keep it to resume the
view when the plugin works again.

Only install plugins you trust. To create a view in your own repository,
start with the [working files example](plugins-authoring.md#group-working-files-in-changes).

## Preview files with a plugin

A compatible viewer automatically loads a workspace file when you open it in
the file panel. If several viewers match, select one with
**Open with**. Text files keep their editor, and switching to a viewer preserves
unsaved text. If the editor read fails, Kandev can open a matching installed
viewer. This lets viewers open files above the 10 MiB limit for **Open as text**.

Plugin settings include **External file previews** for the current user and
workspace. **Ask** is the default. **Preview once** permits one selected file
revision. **Allow** permits authorized external regular files without a prompt;
**Deny** blocks them. Repository symlinks that resolve outside the selected root
also use this policy. Remote paths refer to the selected executor, not the
Kandev server. Updating or replacing a plugin resets the setting to Ask.

Download and Open as text remain explicit host actions. They use the existing
file reader and its 10 MiB limit, independently of plugin preview permission.

Whole-file viewers support up to 64 MiB. Viewers that load portions on demand
support files up to 1 GiB. If the file changes or the reader expires after
five idle minutes, select **Retry preview**. The STL viewer also limits geometry to one
million triangles. Close or switch files to release preview resources. STL has
no unit information: dimensions and grid spacing use model units. Native plugins remain trusted code; the preview setting
does not isolate a plugin from the host.

The file-viewer API and standalone STL package are currently development work.
Use a host release that includes the contract before installing a published viewer.

File viewers also render rich-output `FilePreview` cards in chat through the
same registration and permission checks. See the [authoring guide](plugins-authoring.md#reuse-viewers-in-rich-file-previews) for the agent payload and lifecycle.

## Data-only themes

Theme packages use `distribution.kind: theme` and declare palette variants,
without a runtime or executable contributions. See [Theme package reference](themes-authoring.md)
and [Appearance and themes](appearance.md) for the format and import flow.
