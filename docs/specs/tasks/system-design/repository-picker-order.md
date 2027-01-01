---
status: current
system: tasks
updated: 2026-12-19
requirements:
  - REQ-TASKS-REPO-ORDER-001
  - REQ-TASKS-REPO-ORDER-002
---

# Repository order in task pickers

## Purpose and boundaries

Tasks owns the read model because history spans saved task creation and subsequent source attachment.
Keep the [mixed selection](mixed-repository-selection.md) and [attachment](attach-workspace-sources.md)
contracts for identity, eligibility and submission. The preference changes display order only.

| Requirement | Design sections |
| --- | --- |
| REQ-TASKS-REPO-ORDER-001 | [Personal history](#personal-history), [Identity](#identity) |
| REQ-TASKS-REPO-ORDER-002 | [Preference](#preference), [Ordering](#ordering), [Interaction and recovery](#interaction-and-recovery) |

## Personal history

Add a private, uncached HTTP read at
`GET /api/v1/workspaces/:id/repositories/usage` in `RepositoryHandlers`.
Return `{"usage":[{"repository_id":"r1","task_count":3,"last_used_at":"2026-12-01T10:00:00Z"}]}`.
Use UTC RFC 3339 timestamps. Omit zero counts. Return no task details, user IDs, clone URLs or paths.
Keep personal data out of shared repository entities, broadcasts and boot caches.

Require a nonempty workspace and `authorizeWorkspaceID` before the query.
Use `authn.IdentityFromContext` and the standard workspace denial response.
Reject missing identities and blank real user IDs. Never accept an actor parameter.
The task insert in `repository/sqlite/task.go` stores `workflowCreator(ctx)` in
`tasks.executor_actor_user_id`. Match this creation attribution to the caller.
For synthetic single-user requests match the empty actor only. This includes legacy local records.
Real accounts must skip unattributed history, including records from before authentication.
A collaborator adding a repository to my task changes my saved set. My edits to someone else's task do not add to my history.

Use a parameterized read through the task repository on SQLite and PostgreSQL.
Join `tasks`, `task_repositories` and live `repositories`, constraining both workspace columns.
Exclude ephemeral tasks. Retain archived tasks. Use current associations across all workflows.
Reduce each task and repository to its earliest current `task_repositories.created_at`.
Group those pairs by repository for count and latest date. Compare dates as instants.
Stream association times in task order and reduce them in Go so both engines return native timestamps. Avoid one query per option.
A complete association replacement creates fresh rows in `prepareReplacementRows` and thus new dates.
No click log, schema migration, background writes or board pagination are necessary.

## Identity

Use the same canonical repository as `dedupeRepositoriesByIdentity`.
For duplicate stored rows, map aliases to the winning ID before counting distinct tasks.
Use the same workspace's saved repository catalog to relate the returned IDs to visible choices.

- Match local choices by saved ID. Reuse `normalizeRepoPath` for a unique discovered path match.
- Match remote choices with `remoteRepositorySelectionIdentity` using provider, repository ID, normalized host and scope.
  Resolve built-in host formats consistently on both sides. If the stored ID is absent, allow an exact provider, host, scope and full owner/project path match.
  A conflicting ID or scope forbids fallback. Keep plugin IDs opaque.
- Treat missing, incomplete or ambiguous matches as unused. Never match on a short name alone.
  Keep a local checkout distinct from a separate remote registration. History cannot add options.

## Preference

Add `repository_picker_sort` to backend user settings alongside `kanban_sort`.
Use `recent` for missing or unknown stored values and validate explicit updates against `recent`, `frequent` and `alphabetical`.
Use the existing sparse settings update, revision handling, JSON store, DTOs, settings catalog and per-user notifications.
Preserve concurrent unrelated edits and `task_create_last_used`.
Follow [ADR 0041](../../../decisions/0041-backend-owned-portable-user-settings.md)
and [ADR 0028](../../../decisions/0028-task-create-last-used-source-of-truth.md).

Map boot, update and live settings through `lib/ssr/user-settings.ts` into `repositoryPickerSort`.
Add one `SettingsRow` to the existing Creating and opening tasks group in `TaskBehaviorSettings`.
Follow [Settings composition](../../ui/requirements/settings-composition.md) and `AgentTabCloseBehaviorSettings`.
Place **Repository order** after the generated titles row. Explain that it applies to repository lists and search results when creating or updating tasks.
Use the shared Select with an associated label and description. Keep the control beside the label on desktop and below it on phones.
Localize the row, options and search aliases in the settings namespace.

Register `setting-repository-order` in `GENERAL_SETTINGS_TARGETS` and the preferences discovery catalog.
Link it to `TASK_BEHAVIOR_SETTINGS_HREF`. Map target and save contributor to the tasks tab in `task-behavior-tabs.ts`.
Include search terms for repo sort, alphabetical and both usage modes. Keep the coverage inventory current.

Use `useSettingsDraft` and `useSettingsSaveContributor`. Only Save changes calls `updateUserSettings` with this field alone.
Apply confirmed results via `isUserSettingsResponseCurrent` and `mapUserSettingsResponse`.
Reset restores the saved value. On rejection keep the unsaved draft and let the existing coordinator show the error and retry.
Do not persist defaults from an unloaded store or roll back a newer revision. Pickers consume the confirmed setting only.

## Ordering

Opt in at `RepoChipsRow` and `AddWorkspaceSourcesDialog` with `TaskRepositoryOrderProvider`.
Leave other consumers of `RepositoryPicker` unchanged. In usage modes, use a domain hook to fetch usage on open and Refresh.
Key results by user and workspace. Clear stale state synchronously on scope change, abort obsolete reads and ignore late completions.
Retry on reopen. A read failure leaves the existing picker usable. Reuse current history across queries and switches between usage modes. Skip usage reads in alphabetical mode.
If a live settings update enables usage ranking, read history for the open picker.

Keep the [picker ranking](repository-picker-ranking.md) for eligibility, search relevance groups and ties.
Within each relevance group, apply the chosen order to a copy of the ranked local and remote choices together.
The original ranking remains available during loading and on failure.
Keep provider readiness, URL handling and clone inspection intact.
For usage modes, put known entries first. Compare descending count in frequent mode, then descending date in either usage mode.
For alphabetical mode, use one `Intl.Collator` per active UI locale with numeric comparison and base sensitivity.
Compare the primary visible label, including remote `fullName`. Ignore usage, secondary paths and badges.
Use original index for remaining ties. Reapply to new results and confirmed setting changes.
Leave the saved list, selected chips, branches, defaults and submit payload untouched.

### Editing a repository choice

Pass the same ranking logic to the task forms' local and remote chip pickers.
Opt in at the task form boundary so Quick Chat and unrelated shared controls retain their behavior.
Activate the usage hook only for the open picker. Pass workspace and saved catalog context through the task callers.

- For `RepoChipRepositoryPill`, rank `buildRepoOptions` output and preserve existing header actions.
  Preserve `prioritizeSelectedOption` on empty search per [selected option prominence](../../ui/requirements/selected-option-picker-prominence.md).
  Use the `Pill` filter prop with cmdk's `defaultFilter` for membership. Disable automatic scoring so React keeps the ranked order as results change.
  Recompute active search order on a sort change without clearing the input. Verify actual DOM order after cmdk updates.
- For `RemoteRepoPickerContent`, supply ordered results to `RemoteRepositoryPickerPanel` only for task callers.
  Keep provider and allowed-repository filters, URL actions and existing checks.

## Interaction and recovery

Keep the existing search row and source controls. Pass a sort menu before Refresh only from task pickers.
Use the shared radio menu with a check for the current mode and a Default label for the saved mode.
The same trigger opens the responsive menu on a phone. Keep the menu keys separate from list navigation.
Store an optional override in the picker instance. Use the resulting mode for both usage reads and comparison.
Retain it across query, filter and refresh changes. Clear it on close or when the user selects the default.
Show an active trigger only while the modes differ. Never write the setting from a picker.
Keep the source filter for attachment. Keep URL actions, loading, retry, empty states and creation actions outside the ranked options.
Reuse `UnifiedChoiceList` for both task creation and attachment.
Preserve disabled states, markers, provider details and callbacks. Key rows by stable source identity, including host and scope.
Use DOM order for arrow navigation. Keep focus on the same repository when asynchronous data moves it.
If it disappears, return focus to search.

Reuse the desktop popover and the existing `MobilePickerSheet` for this temporary choice.
Keep the drawer header, dismissal and focus return. Use one contained results scroller with dynamic viewport limits and safe-area clearance.
Avoid competing sheet and list scroll regions. Keep controls reachable with the keyboard open.
Use 28px desktop controls and at least 44px targets for phones and coarse pointers.
Apply changes instantly without animating rows. Preserve the active choice through empty results and provider failures.
