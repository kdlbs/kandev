---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-SETTINGS-001
  - REQ-PLUGINS-SETTINGS-002
  - REQ-PLUGINS-SETTINGS-003
  - REQ-PLUGINS-SETTINGS-004
  - REQ-PLUGINS-SETTINGS-005
  - REQ-PLUGINS-SETTINGS-006
  - REQ-PLUGINS-SETTINGS-007
  - REQ-PLUGINS-SETTINGS-008
---

# Plugin settings experience design

The plugin system owns what an installed plugin can contribute, who can see it, and how the host loads it. The UI system owns the reusable [settings composition](../../ui/system-design/settings-composition.md).

| Requirement | Design |
| --- | --- |
| `REQ-PLUGINS-SETTINGS-001` | [Contribution and access](#contribution-and-access) |
| `REQ-PLUGINS-SETTINGS-002` | [Discovery and shortcut targets](#discovery-and-shortcut-targets) |
| `REQ-PLUGINS-SETTINGS-003` | [Shared detail layout](#shared-detail-layout) |
| `REQ-PLUGINS-SETTINGS-004` | [First-time defaults](#first-time-defaults) |
| `REQ-PLUGINS-SETTINGS-005` | [Voice Mode](#voice-mode) |
| `REQ-PLUGINS-SETTINGS-006` | [Installation form presentation](#installation-form-presentation) |
| `REQ-PLUGINS-SETTINGS-007` | [Workspace connection links](#workspace-connection-links) |
| `REQ-PLUGINS-SETTINGS-008` | [Plugin setup panels](#plugin-setup-panels) |

## Contribution and access

Mount `plugin-personal-settings` with the existing owner-filtered `PluginSlot` on the standard `PluginDetail`. A plugin opts in through `registerComponent`. Keep `plugin-settings` inside the existing admin condition. Preserve settings route replacement and the host shortcut editor on replacement routes.

Pass the personal contribution its owner ID, installation status, administrator visibility, and a shortcut-link function scoped to declared binding IDs. Return no link for an undeclared binding. The same target builder serves search and the plugin's link. Registry generations and teardown already own registration lifetime. The existing plugin and configuration HTTP permissions still authorize every request.

The decision to use an explicit personal contribution is recorded in [Personal plugin settings](../../../decisions/2026-12-04-personal-plugin-settings.md).

## Discovery and shortcut targets

Extend the existing `useSettingsDiscovery` and `resolveSettingsDiscovery` pipeline with records from the shared installed-plugin store. Use the same records the viewer can open in Plugins. Reuse the existing list loader when the store is cold. Settings search and the command palette consume the same resolved targets.

Use the plugin name as the page result and its description as search text. Derive shortcut results from the declared plugin entries that `PluginShortcutsCard` already renders. The shortcut editor registers one namespaced target per existing binding identity. Use the normal Settings target request to scroll and focus an already mounted row, including when a link changes only the fragment. Leave core shortcut precedence and per-user override keys as defined in the [shortcut settings design](plugin-shortcut-settings.md).

Plugin records contain descriptive metadata and binding labels. Discovery does not load installation config or depend on a plugin's bundle completing startup. Keep results for disabled or errored installations while they have a detail page. Remove results when the shared store removes the record. A stale fragment falls back to the existing detail or not-found state.

## Shared detail layout

Use `SettingsPageHeader`, the existing breadcrumb, and the bounded column from Task Behavior. Use the native 24px group gap, one 16px inset, and divided rows. Present installation state alongside its controls or in Details. Keep the existing error diagnostic near the heading. Preserve trust cues at install time and their detail page information.

Place personal groups and shortcuts before installation fields by default. An administrator can see the same host form inside the owner’s personal contribution when it mounts the optional installation form ref. Unmounting restores the standalone editor. The host retains draft, masking, and save ownership. Suppress the field group when the schema has no fields. Keep provider-specific setup, capability reviews, and lifecycle actions reachable at their existing role boundaries. Put read-only package information in a keyboard-accessible **Details** disclosure.

Export the existing `SettingsRow` presentation through `host.ui` with the label, description, control, ID, and switch hit area props it needs. Keep host draft and target registration props private. Authors pair it with the existing `SettingsSection`. The host styles both components so structural geometry does not depend on a plugin's stylesheet. Update the frontend SDK contract, exact-consumer coverage, and the author guide together.

On phones, stack long fields inside the normal Settings scroll pane. Keep options, help, administrative sections, and package details reachable. The native Settings index is the phone entry point. The direct plugin page uses its breadcrumb and inherited safe-area insets.

## First-time defaults

Keep `hasUnsavedRequiredDefaults` as setup state in `usePluginConfigForm`. Derive `isDirty` solely from editable values and their loaded baseline. Derive **Save defaults** eligibility from the setup state, loaded config, successful validation, and absence of edits. When a blank required field prevents saving, the field's own validation provides the next action.

Render the setup action within Installation settings. It calls the same save function as the existing route contributor. Share one in-flight save guard. Apply the server result and clear setup state on success. Keep existing secret masking, error notices, restart behavior, and baseline recovery on refresh failure. Navigating away from an untouched form makes no request. Discarding user edits returns to setup state when the installation still requires defaults.

## Voice Mode

The `kdlbs/kandev-plugin-voice` worktree owns voice copy and controls. Its `ui/src/index.tsx` selects one slot at initialization. The new host's `SettingsRow` export and personal slot ship together. When that export is present, register the personal contribution. On earlier supported hosts, register the legacy slot and use the same semantic controls with minimal structural styles. Keep the SDK pins and the existing host floor while the optional path passes compatibility checks.

Render the main enable switch, Dictation, and Voice conversations with host sections and rows. Use a single disclosure for Advanced. The existing language, voice, mode, auto-send, and model values keep their meanings. Use the existing capability detection and relay check to decide which help to show. Voice conversations groups OpenAI setup and the connection test. The shared key stays visible and optional installation overrides live under Advanced. On earlier hosts a setup note directs administrators to the standalone fields. Treat connection results from the current voice flow as the evidence of provider availability.

Use the existing language adapter for all copy. Give the plugin description a short explanation that includes microphone dictation and OpenAI conversations so those words work in search. Replace the stale shortcut instruction with its destination. On touch, report the existing tap behavior without writing a fallback over `hold`.

Voice already saves preferences immediately via per-user `host.storage` at `instance/global`, key `voice-mode`. Keep that store, values, subscription, and rollback flow. Identify this save behavior once in the personal section. Host configuration and shortcuts continue to use their existing save rules. This preserves the dedicated plugin behavior after the former stock Voice setting moved out of Kandev.

## Installation form presentation

The shared form owns labels, field controls, draft state, and the default
layout. The root of `config_schema` can carry this optional presentation
annotation.

```yaml
x-kandev-settings:
  order: [warn_threshold, high_threshold, command]
  advanced: [command]
```

`order` is a list of declared property names in display order. Append fields
that are absent from this list in the parser's existing order. `advanced`
identifies optional fields for the disclosure. Ignore malformed values, unknown
names, and repeated names. Keep required fields with the main fields.
Parse the annotation in `apps/web/lib/plugins/config-schema.ts`. Render the two
groups from the same fields and draft in `PluginConfigForm`. Use a native
`details` and `summary` with the host's disclosure styling. Keep it inline so
the normal settings pane owns scrolling and the route save controls stay in
their established location. Preserve validation and show save feedback in
the route save area when Advanced is collapsed.

The schema validator reads `required` and `properties`. The presentation
annotation changes neither. Keep configuration keys, required defaults, masked
secret handling, reload and reset, and saved values in the existing form and
service. Older hosts ignore the annotation and render the same controls in one
list. Keep each plugin's host version floor. Document the two lists and their
fallback in the manifest reference.

Slack needs field ordering and Session Cost needs the same disclosure. Shared
presentation metadata uses the existing editor and its save transaction.
Separate editors would each need to own validation, secret masking, and
discard. Hardcoded plugin names would tie host presentation to a few packages.

## Workspace connection links

Use the reactive `usePluginRegistry` reader on `PluginDetail` to find
`getIntegrationSettings()` registrations owned by the active installation.
Render a direct action near the top of the standard detail. A single link is
enough for one registration. When there are several, include each provider's
label in its link. Use `/settings/integrations/<id>`, the existing alias that
resolves the active workspace, the first available workspace, or the Workspaces
list. Keep authorization at the workspace route and data APIs. The link needs
no connection health request.

Render from the live registry so a link disappears with its contribution
on disable, failure, or uninstall.
Bitbucket already registers its workspace integration. Its package, connection
editor, and repository transport continue to use their existing entry points.

## Plugin setup panels

The plugins' administrator contributions keep using `plugin-settings`. Each
panel uses its current request, persistence, and error path.

- **Slack** keeps the status contribution immediately before the host form.
  Show one short setup guide link when needed. Put token-scope help with the
  corresponding fields. Use the existing status payload to show **Test
  authentication** when stored credentials are configured and **Scan now** in
  browser-session mode. Retain the recent activity and connection error
  feedback as secondary content. The manifest orders the app tokens first and
  marks the browser-session fields advanced.
- **Provider Usage** uses the existing provider list and discovery result to
  select the primary action. Keep the rescan available when discovery reports an
  empty list or a retryable failure. Show **Refresh usage** when the current
  list has entries. Retain the existing custom editor and manifest fallback.
- **GitHub Status** uses `SettingsSection` and `SettingsRow` where the host
  exposes both. Keep the labeled, usable fallback on the supported older host.
  The existing settings webhook writes instance state, so the control remains
  an administrator action.
- **Session Cost** marks the command override advanced and puts the two
  thresholds first through the manifest annotation. Its toolbar and backend
  need no new controls.

Use the existing phone Settings route and a single scroll pane. Links,
disclosures, switch rows, and primary setup actions have real 44px touch targets.
The host and plugin slots provide the same actions for desktop and phone, with
wrapped or stacked controls when the available width requires it.

## Compatibility

| Consumer | Expected behavior | Evidence |
| --- | --- | --- |
| Existing `plugin-settings` contributor | Administrator sees it on its owner's detail | Host fixture with a legacy contribution |
| Existing custom detail route | Route content and host shortcuts stay reachable | Dynamic route and shortcut tests |
| New personal contributor | Member sees only personal controls and authorized detail | Authenticated packaged fixture |
| Voice on existing host | Existing admin slot and settings values remain usable | Voice bundle smoke with legacy host UI |
| Voice on updated host | One personal panel and host-styled rows | Real Voice package on desktop and phone with CSS loaded and blocked |
| Old and new plugin manifests | Flat fields on earlier hosts. Optional fields group on the updated host. | Packaged Slack and Session Cost checks |
| Workspace integration registration | Owner's link opens the native settings route while the contribution is active | Bitbucket and an owner-isolation fixture |
| GitHub Status | One admin switch with the same stored value on either host presentation | Bundle and packaged phone checks |

Credential lookup, persistence keys, dispatch, and transport keep their current
contracts. The new manifest annotation affects display only.
