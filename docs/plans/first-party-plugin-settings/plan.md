---
created: 2026-12-05
status: implemented
requirements:
  - REQ-PLUGINS-SETTINGS-006
  - REQ-PLUGINS-SETTINGS-007
  - REQ-PLUGINS-SETTINGS-008
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
legacy_specs: []
---

# Simplify first-party plugin settings

## Scope

Continue the [settings audit](../../audits/settings-usability/README.md#official-catalog-plugins)
on the standard installation page. Give Slack and Session Cost optional
advanced fields in the shared form. Make the next action clear for Slack,
Provider Usage, and Bitbucket. Simplify the existing GitHub Status switch.
The [plugin settings requirements](../../specs/plugins/requirements/plugin-settings-experience.md)
own the desktop, phone, and compatibility outcomes.

Use the existing installation credential, permission, and persistence paths.
Provider accounts, release publication, Voice Mode, and other package
changes are outside this batch.

## Delivery order

| Work order | PR repository | Depends on | Status |
| --- | --- | --- | --- |
| [01 Shared form and connection links](task-01-shared-plugin-setup.md) | `kdlbs/kandev` | None | Done |
| [02 Slack](task-02-slack.md) | `kdlbs/kandev-plugin-slack` | 01 for grouped fields | Done |
| [03 Provider Usage](task-03-provider-usage.md) | `kdlbs/kandev-plugin-provider-usage` | None | Done |
| [04 GitHub Status](task-04-github-status.md) | `kdlbs/kandev-plugin-github-status` | None | Done |
| [05 Session Cost](task-05-session-cost.md) | `kdlbs/kandev-plugin-session-cost` | 01 for grouped fields | Done |

Use one PR per repository against its default branch. The Kandev PR includes
the Bitbucket connection link and can use the existing Bitbucket package for
evidence. Link it from the Slack and Session Cost PRs so readers can see which
host build provides the grouped fields. Keep the older host's flat form
covered during the package smoke.

Work orders 03 and 04 can proceed in parallel with 01. They touch different
repositories and package artifacts. Shared browser checks run in the Kandev
worktree. Once 01's form supports the presentation hint, work orders 02 and
05 can implement their manifests independently of the remaining host checks.

The Kandev worktree is `../kandev-settings-followup` on
`feat/plugin-settings-followup`, based on `4f9da7c5666a`. The four plugin
repositories are attached to the task. Use `master` for Slack and `main` for
the other three. Read each repository's scoped instructions and packaging tool
pin before changes.

## Approach

Kandev owns the schema presentation hint and the existing owner-scoped
integration registry. Reuse its settings form, workspace route, and
disclosures. Each plugin owns its labels, action hierarchy, and package.
The [system design](../../specs/plugins/system-design/plugin-settings-experience.md#installation-form-presentation)
specifies the metadata and fallback. Document it in the manifest reference
alongside the shared form and native link.

## ASCII UI preview

These are reading-order sketches. Use the existing Settings typography and
bounded column. Both viewports use one Settings scroll pane. The existing
header and save controls stay in their own chrome. On phones, controls wrap
or stack and each link, disclosure, and primary action has a 44px active
target. The **Details** disclosure and administrative actions follow below.

### UI-01 · Bitbucket connection

Entry is **Settings > Plugins > Bitbucket**. The first action reaches that
plugin's existing **Workspaces > Integrations** connection form.

```text
Current                         Proposed
Bitbucket                       Bitbucket
Repository transport            [Open workspace connection]
> Details                       Repository transport
                                > Details
```

The phone link is a full row or touch-sized button in the same position. An
absent workspace follows the existing workspace route fallback. The host
mobile fixture verifies link placement, touch, destination, and lifecycle
under `AC-PLUGINS-SETTINGS-007.1–2`.

### UI-02 · Slack setup

Entry is **Settings > Plugins > Slack** on a fresh install.

```text
Current                         Proposed
Slack connection                Slack connection    Setup needed
Token and scope instructions    [Slack setup guide]
[Test authentication]           Installation settings
[Scan now]                        App-level token [               ]
Installation settings             Bot token       [               ]
  App and fallback tokens         Triage agent and task choices
  Polling and task choices      > Advanced
```

In the configured state put **Test authentication** next to status. Show
**Scan now** when browser-session mode is active. Opening Advanced reveals
the fallback fields and their help. The earlier host displays those fields
inline. The phone stacks token labels and full-width inputs. Check the
packaged empty, configured, and polling states for
`AC-PLUGINS-SETTINGS-006.1–2` and `AC-PLUGINS-SETTINGS-008.1`.

### UI-03 · Provider Usage actions

Entry is **Settings > Plugins > Provider Usage** after discovery completes.

```text
Current empty                   Proposed empty
Detected providers              Detected providers
[Rescan] [Refresh usage]        No providers detected
No providers detected           [Rescan providers]

Proposed with providers
Detected providers    [Refresh usage] [Rescan providers]
> Provider
```

Phone actions wrap below the status. Keep **Rescan providers** reachable
after a discovery error. The initial fetch and a requested rescan show
their in-progress state. The packaged check covers
`AC-PLUGINS-SETTINGS-008.2`.

### UI-04 · GitHub Status notifications

Entry is **Settings > Plugins > GitHub Status** as an administrator.

```text
Notifications
  Notify on status changes                       [On]
  Show a toast when GitHub degrades or recovers.
```

The switch remains usable on a phone via the host row's touch target. In
the save error state keep its feedback next to the row. The UI test checks
the host and fallback paths, and the packaged check covers
`AC-PLUGINS-SETTINGS-008.3`.

### UI-05 · Session Cost thresholds

Entry is **Settings > Plugins > Session Cost** as an administrator.

```text
Installation settings
  Warning threshold (USD)     [       ]
  High-cost threshold (USD)   [       ]
  > Advanced
    tokscale command          [       ]  (expanded)
```

On phones stack labels over fields. The earlier host renders the command in
the same flat form. The packaged check covers `AC-PLUGINS-SETTINGS-006.3`
and an advanced edit saved and reopened.

## Verification

Run the targeted checks in each work order. The shared form uses a fixture to
exercise recognized and malformed hints and verify a single save path. The
owner-scoped connection links use the normal workspace settings route.

Reuse the packaged Voice test's upload pattern in one opt-in mobile
Playwright spec for the first-party packages. Give each package case its own
environment variable so it can run with only that package present. For PR
evidence, capture matching before-and-after views on desktop and phone using
disposable data. Use a fixture response for configured or connected provider states.
Record versions, commands, and results in the work orders before opening
the matching PRs.

## Results

The shared desktop scenario and six mobile scenarios passed. The mobile
run combined the fixture route and all five package cases in one worker
using `--no-build` after the desktop run built the host. The fixture
recheck used its Settings link for navigation and verified the registered
workspace and the disabled state.

The baseline capture used the shared-settings build at `efc2f7674b5d`
and the released plugin archives. The updated capture used the follow-up
host and locally verified plugin packages. Bitbucket used the same
0.6.0 archive in both captures. Both runs used synthetic workspace and
provider state at matching desktop and Pixel 5 viewport sizes.
