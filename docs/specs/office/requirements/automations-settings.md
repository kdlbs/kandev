---
status: active
system: office
created: 2026-05-21
owners:
  - jcfs
---
# Automations in Settings Requirements

## Overview

Users want to schedule an agent to run a prompt on a cron (or on a GitHub PR event, or on a webhook) without first navigating to per-workspace settings, picking the right workspace, then drilling down into a workflow. What they get back is informational — a report to read — so it must not land on the board as if it were work someone has to move.

## Requirements

### REQ-OFFICE-AUTOMATIONS-SETTINGS-001: Automations in Settings

**Intent:** Users want to schedule an agent to run a prompt on a cron (or on a GitHub PR event, or on a webhook) without first navigating to per-workspace settings, picking the right workspace, then drilling down into a workflow. What they get back is informational — a report to read — so it must not land on the board as if it were work someone has to move.

#### Acceptance criteria

- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.1:** Every automation produces the same kind of run. There is no execution-mode choice — the task/run selector is removed, and the field is ignored. A control that decided both *where a run appeared* and *how it lived* could not be labelled honestly: "Run" silently meant the worktree was destroyed, "Task" silently meant the schedule jammed after one firing.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.2:** Every automation has an optional `repository_ids` field — an ordered list of repository IDs. When non-empty, scheduled and webhook firings pin the task to every listed repository (each on its own default branch, mirroring how the task-creation dialog resolves an explicit repository). When empty, falls back to the workspace's first repository (legacy behavior). `github_pr` triggers always use the PR's own repository and ignore `repository_ids`.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.3:** The editor's repository picker matches the task-creation dialog's UX: lists both registered workspace repositories AND filesystem-discovered repositories under the workspace's roots. Picking a discovered repo registers it with the workspace at automation-save time (one round-trip via `createRepositoryAction`), then stores the resulting id on the automation. After the first save, the selection is promoted from `discovered` to `registered` so subsequent edits don't try to re-register.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.4:** **Multi-repository selection is gated on the selected executor profile's capability**, reusing the task-creation dialog's `getMultiRepoExecutorDisabledReason` predicate (`apps/web/components/task-create-dialog-multi-repo-guard.ts`): `worktree`, `local_docker`, `remote_docker`, `ssh`, `sprites`, and `k8s` executor types support sibling repositories; `local` and `local_pc` do not.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.5:** When the selected executor profile's type supports multi-repo, the picker renders as a repeatable list (0..N rows) with an "Add repository" control. Each row independently picks a registered or discovered repository; a repository already selected in another row is marked and not independently selectable a second time (mirrors the task-creation dialog's "Already added" marker).
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.6:** When the selected executor profile's type does not support multi-repo, the picker renders as today's single dropdown (registered/discovered repos, or "Auto").
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.7:** The Executor Profile picker disables executor profiles that don't support multi-repo whenever two or more repositories are currently selected, with the same disabled-reason text as the task-creation dialog, so a user cannot silently strand a multi-repository automation on an incompatible executor.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.8:** Automations created via the WS API directly (bypassing the editor) may still combine an incompatible executor with multiple repository IDs; this is a client-side authoring guard, not a backend rejection. Task launch on an incompatible executor fails the same way manual multi-repo task creation would.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.9:** When a user initiates automation deletion from the workspace automation list or the automation editor, the settings UI shall show a confirmation dialog that identifies the automation and states that the deletion cannot be undone.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.10:** When the user dismisses or cancels the deletion confirmation, the automation shall remain and no delete request shall be made. When the user confirms, the UI shall perform one deletion and preserve the existing result for that entry point: remove the list item or return the editor to the workspace automation list.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.11:** On a phone viewport, the deletion confirmation shall remain inside the viewport and expose reachable Cancel and Delete actions with touch-sized hit areas, while preserving the same deletion outcome as the desktop flow.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.12:** Every workspace automation settings list shall expose only rows belonging to its requested workspace, on desktop and phone. While another workspace's list is pending, navigating back to an already loaded workspace shall restore that workspace's rows immediately; settlement of the other workspace's request shall not replace them. With no requested workspace, the list shall expose no rows and no loading state.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.13:** Within one application state and one workspace, the most recently started list request shall own subsequent list publication across all settings consumers. Earlier success or failure shall not replace its result or clear its loading state, in either settlement order. An accepted empty result shall replace previously displayed rows.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.14:** Settings consumers sharing an application state and workspace shall share accepted rows and list loading state. Reopening an already loaded list shall reuse its accepted rows without an automatic request; concurrent initial consumers shall share a pending initial request. Consumers of different workspaces or independent application states shall remain isolated. Removing an initiating consumer shall not strand a remaining consumer's pending list or prevent later cache reuse.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.15:** A current initial list failure shall settle to an empty, loaded, non-loading list. A current refresh failure shall retain that workspace's accepted rows and settle its loading state. An explicit refresh shall recover after either failure. Obsolete failures shall have no effect on accepted rows or current loading state.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.16:** Creating an automation with initial scheduled triggers, adding a scheduled trigger, or updating its supplied schedule config shall reject a non-empty schedule when the scheduler cannot compute a next occurrence within its supported search horizon, including impossible calendar dates such as February 31. Rejection shall persist no new automation or trigger rows, partial initial trigger set, or changes to an existing trigger. An empty schedule shall remain an accepted "not scheduled yet" configuration.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.17:** An already-persisted scheduled trigger with no next occurrence shall never be automatically due. Repeated scheduler checks shall create no runs, skipped runs, or automation-triggered events for that trigger and shall leave its config, enabled state, and evaluation cursor unchanged. Other schedulable triggers shall continue to be evaluated independently.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.18:** Schedule validation and automatic due evaluation shall preserve supported five-field expressions, descriptors, intervals, configured timezones (UTC when empty), and daylight-saving behavior. Valid leap-day schedules within the supported search horizon and day-of-month/day-of-week OR expressions such as `0 0 31 2 MON` shall remain eligible. A valid occurrence shall be due at its computed instant and shall not be due before it.

- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.19:** A `github_pr` trigger shall poll for matching open PRs only when its saved event selection contains at least one exact `opened` value, including a mixed selection, or an exact `new_commits` or `review_requested` value as defined by [GitHub PR follow-up](automations-pr-follow-up.md). Empty, missing, null, or unsupported-only selections shall produce no provider search, automation-triggered event, dedup reservation, admission, or run. The new-trigger default shall remain explicitly `opened`; clearing the selection shall remain cleared. Selecting `opened` shall retain existing enabled, ownership, repository, branch, author, draft, and dedup behavior on desktop and phone; which open pull requests it fires for is defined by [GitHub PR follow-up](automations-pr-follow-up.md) AC-001.10.

- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.20:** When a saved cron expression or effective timezone changes, automatic execution shall start with the first occurrence strictly after the successful edit. Earlier occurrences of the replacement schedule shall not cause a run. This rule shall also apply to a trigger that never ran.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.21:** When a save leaves the schedule definition unchanged, it shall preserve the next execution and any pending occurrence. JSON formatting, member order, surrounding expression whitespace, and an empty timezone versus UTC shall not replace the schedule. A timezone field ignored by an interval or an explicit expression timezone shall not replace the schedule.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.22:** When a disabled trigger receives a replacement schedule, it shall remain disabled and shall use the replacement boundary after re-enabling. An enabled-state-only update shall preserve the existing schedule boundary.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.23:** When a schedule becomes empty, automatic checks shall create no runs. When that schedule later becomes non-empty, its first automatic occurrence shall follow that later edit.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.24:** When a schedule edit fails validation or persistence, the previously saved schedule, enabled state, and evaluation history shall remain unchanged.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.25:** When an edit completes before an automatic occurrence reaches run admission, the scheduler shall discard its obsolete observation. That observation shall create no run, skipped run, event, or evaluation-history change. A later check shall evaluate the saved schedule.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.26:** When the backend misses occurrences after the current schedule boundary, it shall retain the existing single catch-up execution on its next check. Saving an unchanged schedule shall not discard that pending execution.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.27:** When a schedule edit follows run admission, the admitted run shall retain its lifecycle and history. That run's evaluation shall not move the replacement boundary backward.

- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.28:** When an enabled automation reports that its configured schedule trigger is off, Run detail shall offer **Turn on schedule** beside that reason on desktop and phone.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.29:** **Turn on schedule** shall change only the enabled state of the scheduled trigger shown in Run detail. After success, Run detail shall show the next-firing status from saved state.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-001.30:** If the trigger update fails, Run detail shall show an error and allow the user to retry.

### REQ-OFFICE-AUTOMATIONS-SETTINGS-002: Organize the automation editor

**Intent:** Each choice sits above the fields it shows, hides, or changes, so
selecting an option never reveals a field elsewhere on the page. The editor
shows each choice first and its detail on demand.

- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.1:** The editor shall present, in order:
  the name with the **Enabled** switch; **When**; **Where runs go**; **Repeat
  runs**; **Instructions**; **Agent**; **If a run fails**; recent runs; and
  deletion. A section with nothing to show for the selected run destination
  shall be absent. A new automation shall be created in the state its
  **Enabled** switch shows.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.2:** **Where runs go** shall hold
  **Run destination**, then the workflow (required for normal tasks, optional
  for automation history) or, for managed conversations, the conversation.
  Choosing a managed conversation shall return **Task for each run** to **New
  task each run** and clear its per-PR options; a managed conversation shall
  never save a workflow or a hidden repeat-run choice. **Repeat runs** shall hold **Task for each run** with its per-PR options,
  then **Max concurrent runs**. **Instructions** shall hold the task title, the
  instructions, the follow-up instructions, and one placeholder list.
  **Agent** shall hold the agent and executor profiles, repository access, and
  the tools. Picking the workflow that is already selected shall keep the
  chosen steps. Each section shall show as changed when any field inside it,
  including the tools, differs from the saved automation.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.3:** **Run destination**, **Task for
  each run**, and **Automatic retries** shall each be one labelled radio group
  with short option labels side by side on desktop and stacked on
  phones. One line shall describe the selected option. With a fine pointer,
  each other option shall describe itself in a tooltip on hover or keyboard
  focus. The selected option shall differ from the others by fill and outline,
  not only by text weight, in light and dark themes. Each option shall provide
  a touch target of at least 44 pixels on phones and coarse pointers. Pressing
  the selected option shall keep it selected, and the arrow keys shall move
  the selection.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.4:** The trigger's placeholders shall be
  listed once for all prompts, behind a collapsed **Show placeholders**
  disclosure. Prompt editors shall keep offering placeholders as the user
  types.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.5:** **Tools** in **Agent** shall group
  MCP access and plugin tools behind a collapsed disclosure whose summary names
  the enabled tools. It shall open by itself each time the MCP choices fail to
  load, saved MCP choices conflict, or approved plugin tools need review, and
  shall still close on request. When the MCP choices fail to load, the summary
  shall say so.
  The Configuration package's authority note shall appear in that package's
  details.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.6:** When **One shared task** is
  selected, **Max concurrent runs** shall be locked to 1 with a visible
  reason. **If a run fails** shall hold **Automatic retries**; attempt, delay,
  backoff, and history settings shall appear only while retries are on.
- **AC-OFFICE-AUTOMATIONS-SETTINGS-002.7:** When another trigger can start the
  automation, an empty schedule shall read **No schedule.** without claiming
  that the automation never runs. The schedule shall always offer **No
  schedule**; choosing it removes the schedule. A GitHub PR trigger summary
  shall name its events by their localized labels.

## List contract exclusions

These criteria govern settings list reads and their visible state. They do not
establish coherence between list responses and concurrent mutations, backend
events, other browser tabs, or the separately fetched sidebar and automation-run
lists. Automation mutation results and one-time webhook-secret handling retain
their existing contracts.

## System design

The technical source is split into [part 1](../system-design/automations-settings-01.md), [part 2](../system-design/automations-settings-02.md), and [schedule replacement](../system-design/automations-settings-03.md), and [editor layout](../system-design/automations-settings-04.md).
