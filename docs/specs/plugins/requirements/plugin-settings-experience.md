---
status: active
system: plugins
created: 2026-12-04
owners:
  - kandev
---

# Plugin settings experience

Users should be able to find a plugin's settings and change personal preferences from its detail page. Administrators need a clear place to configure the installation. Voice Mode is the first plugin to use the personal settings section.

## Requirements

### REQ-PLUGINS-SETTINGS-001: Personal settings access

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-001.1:** A member who can open an active plugin's detail page shall be able to use its explicitly contributed personal preferences. The contribution shall appear only on its owner's standard detail page.
- **AC-PLUGINS-SETTINGS-001.2:** Installation settings, legacy settings contributions, and management actions shall retain their authorization. Disabling a plugin shall remove its personal contribution and keep its declared shortcut editor available.
- **AC-PLUGINS-SETTINGS-001.3:** A Voice Mode preference change shall persist under the caller's existing identity. A second user's preferences and the installation settings shall retain their values.

### REQ-PLUGINS-SETTINGS-002: Plugin discovery

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-002.1:** Desktop and phone settings search shall find a visible installed plugin by its displayed name and description. Search shall use the same permission to open the result as the Plugins list.
- **AC-PLUGINS-SETTINGS-002.2:** Searching for a declared plugin shortcut shall open the plugin detail and reveal its shortcut editor. The Voice Mode page shall link directly to the dictation shortcut.
- **AC-PLUGINS-SETTINGS-002.3:** Uninstalling a plugin shall remove its name and shortcuts from search. Disabled plugins shall remain discoverable for inspection and shortcut editing.

### REQ-PLUGINS-SETTINGS-003: Plugin detail composition

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-003.1:** The standard plugin detail shall have one page title and description. By default, the body shall present available personal settings, shortcuts, and applicable installation settings in that order. Installation status shall be distinct from personal switches.
- **AC-PLUGINS-SETTINGS-003.2:** A plugin without editable installation fields shall omit the empty form. Package version, repository, and manifest shall remain reachable under **Details**. An active failure shall remain visible near the page heading.
- **AC-PLUGINS-SETTINGS-003.3:** On a wide viewport, standard plugin forms shall fit within 64rem. Phone controls shall fit the settings pane with one vertical scroll owner. Phone and coarse-pointer controls shall have at least 44px active targets.

### REQ-PLUGINS-SETTINGS-004: First-time defaults

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-004.1:** Opening a plugin with valid required defaults that have yet to be stored shall show **Save defaults**. Opening or leaving that page shall cause no write or unsaved-changes prompt.
- **AC-PLUGINS-SETTINGS-004.2:** Saving defaults shall use the existing validation and storage flow. A successful save shall clear the setup action. An error shall allow retry. User edits shall continue to use the route's Save changes and Reset actions.

### REQ-PLUGINS-SETTINGS-005: Voice Mode layout

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-005.1:** Voice Mode shall show its personal enable switch followed by **Dictation** and **Voice conversations**. Language, recording controls, send-after-dictation behavior, and voice shall be available without expanding advanced settings.
- **AC-PLUGINS-SETTINGS-005.2:** Advanced settings shall contain the engine and model choices. The Whisper model shall appear when the selected engine can use it. Optional technical help shall stay beside the field it explains.
- **AC-PLUGINS-SETTINGS-005.3:** Touch shall show the effective tap-to-start and tap-to-stop behavior. Viewing that state shall preserve the stored desktop recording preference. An unavailable microphone or server dictation mode shall have actionable help beside the affected group.
- **AC-PLUGINS-SETTINGS-005.4:** If the plugin stylesheet fails, labeled controls, headings, and row spacing shall remain usable. A supported older host shall still render the plugin's settings through the existing installation settings contribution.

### REQ-PLUGINS-SETTINGS-006: Installation form priorities

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-006.1:** An administrator shall see the installation fields needed for normal setup first. A plugin that marks optional fields as advanced shall show one collapsed **Advanced** disclosure after the main fields. Required fields shall remain visible.
- **AC-PLUGINS-SETTINGS-006.2:** Opening or closing Advanced shall preserve values, dirty state, and the normal form actions. Installation fields and their help shall remain reachable by keyboard and touch. Packages without presentation hints and hosts without disclosure support shall continue to show every field.
- **AC-PLUGINS-SETTINGS-006.3:** Session Cost shall show the warning threshold followed by the high-cost threshold. Its command override shall be available in Advanced with the existing default and units.
- **AC-PLUGINS-SETTINGS-006.4:** An administrator may see the installation form inside the owning plugin's personal settings. The host shall render the form once, preserve unsaved changes and restore the standard card when the inline target is absent. Other users shall receive no form target.

### REQ-PLUGINS-SETTINGS-007: Workspace connection entry point

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-007.1:** A standard plugin detail shall link to the workspace connection settings contributed by that installation. Bitbucket shall reach its existing connection form in the active workspace. Without an active workspace, the link shall use the existing workspace selection or creation path.
- **AC-PLUGINS-SETTINGS-007.2:** The link shall respect the existing route access and plugin lifecycle. Users shall be able to follow it with keyboard or touch. Credentials, repository transport, and installation actions shall keep their current scopes.

### REQ-PLUGINS-SETTINGS-008: Plugin setup and status controls

#### Acceptance criteria

- **AC-PLUGINS-SETTINGS-008.1:** Slack shall show connection status, a setup guide link, and the app-level and bot token fields together in reading order. An administrator shall be able to test stored credentials when configured, and scan manually in browser-session mode. Browser-session fields shall be available in Advanced.
- **AC-PLUGINS-SETTINGS-008.2:** When Provider Usage finds no providers, its primary action shall rescan providers. When the list has providers, an administrator shall be able to refresh usage and rescan. Loading and errors shall explain the current state without obscuring retry.
- **AC-PLUGINS-SETTINGS-008.3:** GitHub Status shall present the installation-wide notification preference as one labeled switch with short help. Changes and failures shall use the current save and feedback behavior.

## Scope

This capability covers the standard plugin detail, installed-plugin search, Voice Mode, and the installation setup of Slack, Provider Usage, GitHub Status, Session Cost, and workspace integrations such as Bitbucket. Provider authentication, recording, model execution, and configuration persistence use their current behavior. Other plugins can adopt the personal setting contribution in their own releases.

Shortcut identity and confirmation rules remain governed by [Plugin shortcut settings](plugin-shortcut-settings.md).
