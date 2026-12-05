---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-SETTINGS-001
  - REQ-PLUGINS-SETTINGS-002
  - REQ-PLUGINS-SETTINGS-003
  - REQ-PLUGINS-SETTINGS-004
  - REQ-PLUGINS-SETTINGS-005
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

Place personal groups and shortcuts before installation fields. Suppress the field group when the schema has no fields. Keep provider-specific setup, capability reviews, and lifecycle actions reachable at their existing role boundaries. Put read-only package information in a keyboard-accessible **Details** disclosure.

Export the existing `SettingsRow` presentation through `host.ui` with the label, description, control, ID, and switch hit area props it needs. Keep host draft and target registration props private. Authors pair it with the existing `SettingsSection`. The host styles both components so structural geometry does not depend on a plugin's stylesheet. Update the frontend SDK contract, exact-consumer coverage, and the author guide together.

On phones, stack long fields inside the normal Settings scroll pane. Keep options, help, administrative sections, and package details reachable. The native Settings index is the phone entry point. The direct plugin page uses its breadcrumb and inherited safe-area insets.

## First-time defaults

Keep `hasUnsavedRequiredDefaults` as setup state in `usePluginConfigForm`. Derive `isDirty` solely from editable values and their loaded baseline. Derive **Save defaults** eligibility from the setup state, loaded config, successful validation, and absence of edits. When a blank required field prevents saving, the field's own validation provides the next action.

Render the setup action within Installation settings. It calls the same save function as the existing route contributor. Share one in-flight save guard. Apply the server result and clear setup state on success. Keep existing secret masking, error notices, restart behavior, and baseline recovery on refresh failure. Navigating away from an untouched form makes no request. Discarding user edits returns to setup state when the installation still requires defaults.

## Voice Mode

The `kdlbs/kandev-plugin-voice` worktree owns voice copy and controls. Its `ui/src/index.tsx` selects one slot at initialization. The new host's `SettingsRow` export and personal slot ship together. When that export is present, register the personal contribution. On earlier supported hosts, register the legacy slot and use the same semantic controls with minimal structural styles. Keep the SDK pins and the existing host floor while the optional path passes compatibility checks.

Render the main enable switch, Dictation, and Voice conversations with host sections and rows. Use a single disclosure for Advanced. The existing language, voice, mode, auto-send, and model values keep their meanings. Use the existing capability detection and relay check to decide which help to show. A Realtime setup note directs users to their administrator or the installation fields. Treat connection results from the current voice flow as the evidence of provider availability.

Use the existing language adapter for all copy. Give the plugin description a short explanation that includes microphone dictation and OpenAI conversations so those words work in search. Replace the stale shortcut instruction with its destination. On touch, report the existing tap behavior without writing a fallback over `hold`.

Voice already saves preferences immediately via per-user `host.storage` at `instance/global`, key `voice-mode`. Keep that store, values, subscription, and rollback flow. Identify this save behavior once in the personal section. Host configuration and shortcuts continue to use their existing save rules. This preserves the dedicated plugin behavior after the former stock Voice setting moved out of Kandev.

## Compatibility

| Consumer | Expected behavior | Evidence |
| --- | --- | --- |
| Existing `plugin-settings` contributor | Administrator sees it on its owner's detail | Host fixture with a legacy contribution |
| Existing custom detail route | Route content and host shortcuts stay reachable | Dynamic route and shortcut tests |
| New personal contributor | Member sees only personal controls and authorized detail | Authenticated packaged fixture |
| Voice on existing host | Existing admin slot and settings values remain usable | Voice bundle smoke with legacy host UI |
| Voice on updated host | One personal panel and host-styled rows | Real Voice package on desktop and phone with CSS loaded and blocked |

No package manifest schema, credential lookup, persistence key, dispatch, or transport changes are required.
