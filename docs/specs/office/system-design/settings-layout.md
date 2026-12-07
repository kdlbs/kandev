---
status: current
system: office
requirements:
  - REQ-OFFICE-SETTINGS-LAYOUT-001
  - REQ-OFFICE-SETTINGS-LAYOUT-002
  - REQ-OFFICE-SETTINGS-LAYOUT-003
---

# Office settings layout

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-SETTINGS-LAYOUT-001` | [Preferences and routing](#preferences-and-routing) |
| `REQ-OFFICE-SETTINGS-LAYOUT-002` | [Routines](#routines) |
| `REQ-OFFICE-SETTINGS-LAYOUT-003` | [Projects and agents](#projects-and-agents) |

## Preferences and routing

Use `SettingsGroup` and `SettingsRow` where `SettingsContent` now builds its own headings and cards.
Use one main scroll region. Keep separate mutation ownership for the workspace record, local settings, and repository sync.
Under Configuration and sync, label filesystem sync, Git checkout operations, scheduled repository sync, and export by their effect.
Reuse `ConfigSection`, `GitSection`, and `OfficeConfigSyncSection` for their actual editors and actions.
Keep approval settings, recovery, danger controls, and their save or confirmation behavior.

`ProviderRoutingPage` keeps its default tier, provider order, and fallback controls in view.
Access role and event overrides through a labeled panel. Show its full fields when open.
Keep `useRoutingSave` and its contributor mounted so opening or closing the panel does not save, drop, or duplicate the draft.
Show the effective provider mapping and errors near their controls, including when fallback is off.
On phones use an inset sheet for quick choices and a full-height surface for the override form.
An invalid field in the override form exposes a direct action that opens and focuses it.

## Routines

`RoutineDetailView` owns the draft and writes through the existing handler.
Lead with the routine name, assignee, schedule or trigger, and next run. Use the existing schedule-state and next-run data.
Keep saved state distinct from an edit to the trigger. Keep the existing Run now gate and save confirmation.
Use If a run is already active and If a run was missed as labels.
Put the match condition for active runs in the help text. The server matches by routine and fingerprint.
Keep a custom cron expression, time zone, catch-up limit, and validation reachable.
Phone fields stack and long selected values wrap within their control.

## Projects and agents

Move `ProjectTasksSection` before `ProjectReposSection` and `ProjectExecutorSection`.
Keep the existing project route and repository picker. Keep task opening and project edit actions available by touch.

`AgentConfigurationTab` uses grouped rows for identity and execution.
Use one short summary of effective capabilities and a link to the current Permissions route.
If access to the target is denied, retain readable effective capability information in configuration.
Keep the existing editable values, role restrictions, and budget feedback.
On phones, use the existing agent route navigation and a one-column form.

## Related contracts

- [Settings composition](../../ui/system-design/settings-composition.md)
- [Manual save](../../ui/system-design/settings-manual-save.md)
- [Routine schedule state](routine-schedule-state.md)
- [Routine catch-up](../requirements/routine-catch-up.md)
- [Office routing](../requirements/routing.md)
