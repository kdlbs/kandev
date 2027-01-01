---
created: 2026-12-04
status: implemented
requirements:
  - REQ-PLUGINS-SETTINGS-001
  - REQ-PLUGINS-SETTINGS-002
  - REQ-PLUGINS-SETTINGS-003
  - REQ-PLUGINS-SETTINGS-004
  - REQ-PLUGINS-SETTINGS-005
  - REQ-UI-SETTINGS-COMPOSITION-001
  - REQ-UI-SETTINGS-COMPOSITION-004
  - REQ-UI-SETTINGS-HEADER-ACTIONS-001
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
  - ../../specs/ui/system-design/settings-composition.md
  - ../../specs/ui/system-design/settings-header-actions.md
legacy_specs: []
---

# Implement the settings audit priorities

## Scope

Implement the four priorities in the [QA audit](../../audits/settings-usability/README.md). Kandev owns the common plugin detail, search, first-time defaults, native headings, and Configuration Chat placement. The attached `kdlbs/kandev-plugin-voice` worktree owns the Voice Mode content and bundle.

This delivery covers the audited Voice preferences and the named host improvements. The audit's other plugin-specific setup and copy recommendations remain a separate batch. Publication and external service setup are outside this delivery.

## Approach and order

Build the standard plugin detail and authoring contract first. Add shortcut destinations and discovery next. Then use both from Voice Mode. Finish shared form defaults and native settings in separate work orders. The implementation sequence below keeps concurrent changes to the plugin detail out of the same work order boundary.

| Work order | Result | Dependencies | Status |
| --- | --- | --- | --- |
| [01](task-01-plugin-detail.md) | Shared plugin detail, personal contribution, and host row | None | Done |
| [02](task-02-plugin-discovery.md) | Installed-plugin search and direct shortcut links | 01 | Done |
| [03](task-03-plugin-defaults.md) | First-time Save defaults action | 01 | Done |
| [04](task-04-voice-mode.md) | Voice Mode on the new host and its supported older hosts | 01, 02 | Done |
| [05](task-05-native-headings.md) | One heading per native settings section | None | Done |
| [06](task-06-configuration-chat.md) | Configuration Chat in the phone header | None | Done |

### Compatibility and risks

- The new plugin slot is opt-in. The legacy slot remains admin-only. Auth tests cover a member and administrator on the same plugin fixture.
- Voice selects the supported slot once at initialization. Validate its exact pinned SDKs and its existing host floor. Use a packaged Voice build for integration evidence on the updated host.
- The original screenshot's load failure remains unconfirmed. Verify that structural settings layout survives a blocked Voice stylesheet. Also exercise cold load and same-tab activation with the stylesheet available.
- Required defaults still need an explicit save. The first-time action goes through the existing save path and keeps credentials masked.
- The phone header change keeps the existing chat overlay and Save coordinator. Verify the overlay with an actual unsaved settings draft.

## ASCII UI preview

### UI-01 · Voice Mode and shared plugin detail

Entry is Settings > Plugins > Voice Mode. The desktop form is bounded to 64rem. On the phone, the header stays above one vertical settings scroll region. Sections and labels show order. Width and control values are illustrative.

```text
Desktop
Settings / Plugins / Voice Mode

Voice Mode
Dictate with your microphone or talk to agents with OpenAI Realtime.

Your preferences                         [Voice features on]
Dictation
  Language                              [Browser language v]
  Start and stop recording               [Press to start/stop v]
  Send after dictation                   [Off]
  Edit dictation shortcut
Voice conversations
  Voice                                 [Marin v]
> Advanced
Installation settings                    Admin only, when present
> Details                                Package and installation status

Phone
[< Plugins] Voice Mode                  [Chat] [Close]
----------------------------------------------------
Voice Mode
Your preferences                         [On]
Dictation
  Language
  [Browser language                              v]
  Tap to start or stop recording.
  Send after dictation                    [Off]
  Edit dictation shortcut
Voice conversations
  Voice
  [Marin                                         v]
> Advanced
Installation settings                     Admin only
> Details
```

The host preview applies to `AC-PLUGINS-SETTINGS-001.1–2` and `AC-PLUGINS-SETTINGS-003.1–3`. The real Voice package verifies the control order, role visibility, touch hit areas, and blocked stylesheet under `AC-PLUGINS-SETTINGS-005.1–4`.

### UI-02 · Search and shortcut destination

```text
Search settings   [dictation       ]
  Start or stop dictation in the focused composer
  Plugins / Voice Mode

Opening the result reveals the editable shortcut row.
```

Desktop and phone use their existing search entry points. Search and the direct Voice link must land on the same row. This covers `AC-PLUGINS-SETTINGS-002.1–3`.

### UI-03 · Required defaults on first open

```text
Installation settings
  Numbers format                     [Inline v]
  Time format                         [Relative v]
  Save the displayed defaults to finish setup.  [Save defaults]
```

The action stacks under its explanation on a phone. An actual edit presents the standard route Save changes action. This covers `AC-PLUGINS-SETTINGS-004.1–2`.

### UI-04 · Native settings headings

```text
Appearance
  [ Theme and display rows ]
Settings Menu
  [ Menu choices ]

Data & Logs                           [Database | Logs]
Database
  [ Database stats and maintenance ]
History compaction
  [ Schedule and status ]
Backups
  [ Backup list and actions ]
```

Group content keeps its existing navigation and save behavior. Phone tabs stay in their own row. This applies the existing settings composition criteria in work order 05.

### UI-05 · Phone Settings header and Configuration Chat

```text
[< Settings]  Provider Usage        [Chat] [Close]
-------------------------------------------------
Provider tab labels
[ Provider name                               v ]

Chat open
       [Reset] [Save changes]         If a draft exists
       +---------------------------------------+
       | Configuration Chat            [Close] |
       |                Existing conversation |
       +---------------------------------------+
```

The launcher is in the header outside the settings scroll region. The existing overlay keeps one internal scroll region and its Save area. Work order 06 verifies the three `AC-UI-SETTINGS-HEADER-ACTIONS-001` criteria.

## Verification

Each work order names its unit and browser targets. Run the package, role, desktop, and phone checks in the stated order. Record results in the work orders before changing their status. The plugin authoring boundary also requires the public docs and SDK contract checks in work order 01.

The [plugin design](../../specs/plugins/system-design/plugin-settings-experience.md) and [header design](../../specs/ui/system-design/settings-header-actions.md) own durable behavior. Keep the existing audit as the evidence for the current layout.
