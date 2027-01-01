---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-PROFILE-LAYOUT-001
  - REQ-EXECUTORS-PROFILE-LAYOUT-002
  - REQ-EXECUTORS-PROFILE-LAYOUT-003
---

# Executor profile layout System Design

## Purpose and boundaries

This design changes the composition of `ProfileEditPage` and the executors list.
Form state, serialization, save contributors, permissions and routes keep the
contracts in the [profile editor design](profile-editor.md). There is no backend
or saved-data change.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-PROFILE-LAYOUT-001` | [Profile tabs](#profile-tabs), [Rows](#rows) |
| `REQ-EXECUTORS-PROFILE-LAYOUT-002` | [Executors list](#executors-list) |
| `REQ-EXECUTORS-PROFILE-LAYOUT-003` | [Phone composition](#phone-composition) |

## Profile tabs

The page uses `SettingsTabs`, `SettingsTabsList` and `SettingsTabsPanel` with
`useSettingsTab`. Tab IDs are `general`, `environment`, `credentials` and
`advanced`; `general` is the default. The list sits in the header's `tabs` slot,
as the header tabs contract requires.

`useProfileFormState` and the save contributor stay above the tabs. Panels stay
mounted after first use, so drafts and dirty state survive a tab change. A
contributor that loads its baseline when mounted moves above the tabs.

| Tab | Components |
| --- | --- |
| General | `ProfileIdentityGroup`, connection sections, `SpritesSandboxGroup`, Docker and Kubernetes runtime sections, running environments, `ExecutorAccessGroup` |
| Environment | `EnvironmentSetupSection`, `EnvVarsGroup`, `ProfileScriptsGroup` |
| Credentials | `ProfileCredentialsGroups` |
| Advanced | `NetworkPoliciesGroup`, Docker network and storage limits, `McpPolicyGroup`, delete |

`profile-tabs.ts` maps the executor type to its tabs and controls, and each
discovery target to its tab. Search and fragments use that map. Every type that
stores remote credentials, including Local Docker, has a Credentials tab. A
refused save returns its reason with the tab that owns the value, so navigation
never reads translated text.

The create forms keep their card components. Both compositions share the fields,
state and serialization.

## Rows

Simple settings use `SettingsGroup` and `SettingsRow`. The Sprites version is a
segmented choice, resources share one row, and idle behavior is a select whose
description follows the choice. Script rows compare the draft with the default
from the existing script endpoint and open the current editor in place. Specialized
editors keep their components.

The credentials list derives configured agents from the draft. Add agent opens a
searchable list of the others and then the existing agent row in its open state.
An added row stays visible while its draft is empty.

`SPRITES_API_TOKEN` stays in the saved variables. The variables card hides that
row for Sprites profiles and links to General.

## Executors list

Rows reuse `ExecutorProfilesCard` behavior for opening and deletion. Status comes
from the environment setup read model already keyed by profile. Only remote
profiles request it. Needs attention, setup in progress and set up are shown;
otherwise the row has no status.

New profile opens a menu of the current `EXECUTOR_TYPES`, with the same
availability and permission checks and create routes.

## Phone composition

The nearest shipped pattern is the settings header tabs row with direct
navigation, as in the current profile page. The page stays the only vertical
scroll owner. Tabs occupy one scrollable row under the title. A row with more
than one control moves its controls under the label. New profile and Add agent use
an inset bottom drawer because they are short, temporary choices. Visible
controls stay 28 to 32 pixels high inside 44-pixel targets.

## Failure and recovery

A failed setup-status read leaves rows usable without a status. An unknown tab in
the URL selects General. A failed save keeps drafts on every tab.

## Related decisions

- [Start the agent when an environment script fails](../../../decisions/2026-12-30-continue-after-environment-script-failure.md)

## Implementation plans

- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
