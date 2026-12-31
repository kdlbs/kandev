---
title: "Automation and MCP"
description: "Create scheduled, GitHub, or webhook automations and connect agents through task, profile, and external MCP."
---

# Automation and MCP

Kandev has several mechanisms that can act without repeated manual setup. Their scopes and trust boundaries differ:

| Mechanism                   | Purpose                                                                                                        |
| --------------------------- | -------------------------------------------------------------------------------------------------------------- |
| Workflow events and actions | React to an existing task entering a step, receiving a message, or completing an agent turn.                   |
| Workspace automations       | Create task-backed work from a schedule, GitHub pull request, webhook, or manual trigger.                      |
| Task MCP                    | Give an active Kandev session task, plan, conversation, and coordination tools.                                |
| Office MCP and runtime CLI  | Give an Office run a restricted coordination surface and permission-checked commands for Office state changes. |
| Workspace MCP               | Configure reusable MCP definitions and select them for repositories, profiles, tasks, and sessions.            |
| External MCP                | Let a client outside a task configure Kandev and create or manage work through the backend.                    |

Use workflow events for predictable transitions on existing work. Use a workspace automation when an external signal must create new work. MCP is a tool interface, not a scheduler.

Across Kandev's task, configuration, external, and Office MCP modes, each tool call is validated against that mode's live `tools/list` schema before its handler runs. Missing required fields, wrong types, declared constraint violations, and unknown top-level fields return a tool error without performing the requested action. A missing-field error names each absent schema property, but never echoes submitted argument values. Nested configuration maps still accept arbitrary keys when their schema defines them as open.

## Create an automation in configuration chat

Ask configuration chat to create a workspace automation, for example:
“Create a daily progress report at 09:00 UTC.” The chat can use
`create_automation_kandev` after discovering the workspace and any workflow,
repository, agent, or executor profiles it needs.

The tool requires `workspace_id` and `name`. It accepts the existing automation
creation fields, including `prompt`, repository/base-branch selections, target
mode, continuation policy, concurrency limit, and initial triggers. A scheduled
trigger uses `config.cron_expression` and optional `config.timezone`.

New automations are enabled. Each trigger has its own `enabled` value, which
is false when omitted. Creation does not manually start a run, but an enabled
trigger can fire as soon as its conditions are met. The default target is a
hidden automation run with no repository, a new task for each firing, and one
concurrent run. The `normal_task` target requires a workflow. A
`managed_conversation` target delivers the prompt to an existing retained plugin
conversation selected in the workspace; it does not create an automation task.

The result includes the saved automation ID and triggers, plus the webhook
secret revealed on creation. Later reads redact that secret. You can inspect
or edit saved automations with the existing settings tools or automation editor.
Creation is not idempotent, so inspect saved automations before retrying an
uncertain result. This creation tool is available to configuration chat only.

## Task creation boundaries

Task creation depends on the caller surface and the destination workspace:

| Caller              | Creation path                                               | Allowed destination                    |
| ------------------- | ----------------------------------------------------------- | -------------------------------------- |
| Kanban task session | `create_task_kandev`                                        | Authorized Kanban workspaces           |
| Office run          | Office skills and injected `$KANDEV_CLI kandev task create` | The Office workspace and runtime scope |
| External MCP client | Existing `create_task_kandev`                               | Authorized Kanban or Office workspaces |

Office sessions do not receive an MCP task-creation tool. A direct backend call from an Office session is also denied. External MCP uses the same `create_task_kandev` contract for both workspace modes, subject to the client's authorization. The `workspace_mode` argument controls materialized workspace behavior, not Kanban or Office mode. `agent_profile_id` selects a launch profile and is not an Office assignee.

Set an Office assignee in the Office task panel or send
`PATCH /api/v1/office/tasks/{task_id}` with `assignee_agent_profile_id`.
Agent callers need the `can_assign_tasks` permission.

The optional `workspace_mode` field advertises exactly two values: `inherit_parent` reuses the parent's exact materialized checkouts and files and requires `parent_id`; `new_workspace` requests a separate workspace/worktree. Omitting the field for a subtask selects `new_workspace`, including when the parent has a saved child-workspace preference. Omission on a top-level task keeps its existing behavior.

For a separate subtask that inherits repositories, a top-level `base_branch`
changes only the first repository in the parent's order. For example, if
your app has a local feature branch and the plugin uses `main`, setting
`base_branch` to the feature branch keeps the plugin on `main`.

To choose bases individually, pass a nonempty `repositories` list.
It replaces the inherited selection in the order supplied. Use registered
repository IDs and omit top-level `repository_id`, `local_path`,
`repository_url` and `base_branch`. Each entry accepts an optional
`base_branch`. If you previously used one override for all repositories,
repeat that branch in each entry.

```json
{
  "title": "Check plugin compatibility",
  "parent_id": "self",
  "repositories": [
    { "repository_id": "app-id", "base_branch": "feature/local" },
    { "repository_id": "plugin-id", "base_branch": "main" }
  ]
}
```

If a new launch for an inherited child selects a different non-Kubernetes executor from the parent's materialized environment, Kandev creates a separate workspace owned by the child. Uncommitted parent changes are not copied into that workspace. A session that is still bound to the inherited environment must resume with its original executor. Kubernetes environments remain task-owned and cannot be shared across tasks.

For a Kubernetes parent, use `workspace_mode: "new_workspace"` when creating a child that will run. Kubernetes Pods belong to one task, so a child cannot attach to the parent's environment.

Queued creation with `start_agent: false` omits the materialized workspace until launch. If you explicitly select `inherit_parent`, creation still succeeds, but opening or launching that child returns `workspace_reuse_unsupported` before a session is created. Select `new_workspace` to proceed; retrying or restoring the healthy parent does not enable cross-task attachment. Additional sessions on the same Kubernetes task remain supported.

Omit `workspace_mode` to create an isolated subtask by default; send `inherit_parent` to share the parent's existing files and checkout. Use omission instead of an empty string to request defaulting. MCP schema validation rejects empty, whitespace-only, and padded values before backend dispatch, even though the backend policy resolver still trims strings. `shared` and `shared_group` are not supported by this MCP endpoint.

## Agent Project task MCP

When **Agent Projects** is enabled in **Settings > System > Feature Toggles**, a
coordinator session gets project-scoped MCP tools. A coordinator can read its
project with `get_agent_project_kandev` and list direct workers with
`list_agent_project_workers_kandev`.

Use `create_agent_project_worker_kandev` to create and start an economy or
frontier worker. The project supplies the worker profile and executor. Omit
`repositories` to use all repositories selected for the project. If you pass a
repository list, each repository must belong to the project and each selected
base branch must exist on the remote.

Use `message_agent_project_worker_kandev` or
`stop_agent_project_worker_kandev` with a direct worker ID returned by the
project tools. A worker session gets `get_agent_project_task_kandev` to read its
own task, result, and repository branch status. These tools cannot select an
arbitrary workspace, parent task, profile, or executor.

A worker sends a summary and optional artifact references with
`report_agent_project_worker_kandev`. Reuse the same `submission_id` when
retrying a report. Reserve `ask_parent_question_kandev` for decisions that
block the worker. The coordinator answers through
`message_agent_project_worker_kandev` with the matching `reply_to_question_id`.

Use `revise_agent_project_worker_kandev` with a message for another round or
`accept_agent_project_worker_kandev` to record the handoff. Supply the direct
worker ID, latest report ID, generation and a stable request ID. Workers
created with `auto_archive: true` become eligible for cleanup after acceptance.
Use `retry_agent_project_cleanup_kandev` or `cancel_agent_project_cleanup_kandev`
when cleanup is blocked.

Read shared notes with `read_agent_project_notes_kandev`. Pass the returned
revision as `expected_revision` to `write_agent_project_notes_kandev` so a
concurrent edit cannot silently overwrite newer notes.

## Quick path

- Use a **workflow event** for predictable transitions on existing tasks.
- Use a **workspace automation** when a schedule or external signal should create work.
- Use **task MCP** for tools inside an active agent session.
- Use **workspace MCP** to configure reusable servers and select their scope.
- Use **external MCP** to expose Kandev tools to third-party clients.
- Treat credentials delivered through any MCP or executor profile as available to the receiving agent.

![Automation flow from an external trigger to an AutomationRun, a task or continued session, and run history.](../screenshots/automation-and-mcp.svg)

[Open full-size SVG diagram][automation-and-mcp-diagram]

[automation-and-mcp-diagram]: ../../docs/screenshots/automation-and-mcp.svg

Every firing gets a traceable run identity. The task destination and context setting determine whether Kandev creates a new thread or continues the previous session.

## Workflow events and human gates

Regular workflow entry actions can enable plan mode, reset agent context, or auto-start an agent; auto-start can use the step prompt or a stored prompt override. Turn-start and turn-complete events can move the task, while turn-complete and step-exit actions can disable plan mode. There is no regular standalone **stop agent** or **send prompt** workflow action. Approval/review steps and steps without automatic start remain the supported human gates. Inspect events on both the source and destination step before enabling a move or automatic start; otherwise two steps can form a loop.

See [Tasks and workflows](tasks-and-workflows.md) for event configuration and defaults.

## Create a workspace automation

Open **Settings > Workspaces > _Workspace_ > Automations** (`/settings/workspace/{workspaceId}/automations`) and select **New Automation**. The top-level `/settings/automations` route redirects to, or asks you to select, a workspace.

![Settings > Workspaces > Default > Automations showing enabled scheduled and webhook automations, export, new automation, and run actions.](../screenshots/automation-list.png)

The editor reads top to bottom, and each choice sits above the fields it changes.

1. Enter a required name. The **Enabled** switch sits beside it.
2. Under **When**, choose a schedule and optional GitHub condition, or switch to webhook mode. **No schedule** stays available after you pick a schedule, so you can remove it again.
3. Under **Where runs go**, choose the **Run destination**. One line describes the selected option. With a mouse or keyboard, hover or focus another option to read what it does.
   - **Automation history** keeps each generated task out of Kanban and the sidebar. The **Workflow** below it is optional.
   - **Normal task** creates ordinary workflow work that appears in Kanban and the sidebar. The **Workflow** below it is required; an empty starting step uses that workflow's configured starting step.
   - **Managed conversation** delivers each firing to a retained plugin conversation. Select the plugin installation and conversation instance in this workspace. This destination does not create a task, so the workflow, task-for-each-run, task title, **Agent**, and **If a run fails** settings are hidden. Selecting it resets the unsaved retry draft to disabled; switching back to another destination does not restore discarded settings. For an existing automation with a previously saved enabled retry policy, the saved value remains unchanged until you explicitly save the reset. Generic retry admission can still use that saved policy before the reset is saved.
4. Under **Repeat runs**, choose the **Task for each run**:
   - **New task each run** creates a separate task, conversation, and task environment for each firing. Runs can overlap.
   - **One shared task** reuses one task, primary session, conversation, and worktree across every firing, whatever triggered it. With a GitHub PR condition, different pull requests share that task. The destination and exact repository/base-branch pairs remain part of continuation compatibility.
   - **One task per pull request** appears when the automation has a GitHub PR condition. Each pull request keeps its own task, so different pull requests never share one and can run in parallel. See [Following up on a pull request](#following-up-on-a-pull-request).

   **Max concurrent runs** follows in the same card. Keep the default of 1 unless parallel work is safe. **One shared task** locks it to 1.

5. Under **Instructions**, enter an optional task-title template and the instructions. **Show placeholders** lists the trigger's placeholders; typing `{{` in a prompt also offers them.
6. Under **Agent**, select an agent profile and executor profile. Passthrough profiles are not offered. Worktree and Local-compatible profiles can run without a repository in a task-owned scratch workspace.
7. Add one or more repository and base-branch pairs, or leave the list empty. The selector is the same searchable paired-chip control used by New Task. A discovered repository is registered in the workspace when the automation is saved. An empty list uses a task-scoped scratch workspace and does not create a Git worktree. Kandev never selects the workspace's first repository for you.
8. The **Tools** row names the enabled tools. Select it to choose [MCP access](#choose-mcp-access) and, for automation-history runs, [plugin tools](#opt-in-plugin-tools). It opens by itself when MCP choices cannot load, saved MCP choices conflict, or approved plugin tools need review.
9. Under **If a run fails**, choose [automatic retries](#automatic-retries).
10. Save, use **Run now** on the automation's page, then read what it said before widening credentials or scope.

![Automation editor showing Where runs go with a Normal task destination and its workflow, Repeat runs with the task for each run and max concurrent runs, Instructions, and Save changes.](../screenshots/automation-editor.png)

The form can save an empty agent or executor selection, but launch still needs a usable profile. Scheduled, manual, webhook, and provider-triggered runs can remain repository-free. When a provider event supplies an exact repository through its established contract, Kandev uses that event context. A GitHub pull-request run with configured repository access checks out that PR's head branch and uses its base branch.

### Automation credentials

When an automation is enabled, **Save** checks that its known agent-profile, executor-profile, repository, and selected MCP secret references are readable by its creator. A failed check names the field and source, then keeps the draft in the editor. Turn **Enabled** off to save the draft while you repair access. Kandev checks the current references again before each launch, including scheduled and manual runs.

Credential choices apply to automation-history runs that create a new task, use fixed agent and executor profiles, and start from a manual or scheduled trigger. Task-based webhook and provider-event runs keep checking their existing references. Continued-task runs and managed-conversation delivery do not use these choice controls.

For a supported secret-backed environment field on a shared agent or executor profile, the automation creator can choose one of their own Global secrets beside that field. This binding applies only to that automation and does not edit the shared profile. The resolved value is available to the agent and commands in the run environment. Portable exports omit personal bindings and import as disabled automations for review. This also applies when the profile default is an Org secret. Changing that default to a different secret ID invalidates the saved override until the creator explicitly repairs or removes it; rotating the same ID preserves it. Provider API-key and MCP fields gain no personal override option.

Workspace-provided Agent and Executor inputs resolve through the automation's actual consuming workspace under its active saved creator. Eligible Shared or Org bindings need no new per-automation grant. This also works for repository-free tasks. For continued or reused tasks, Kandev checks the persisted task and session profiles, rather than replacing them with the creation defaults.

If a profile input becomes workspace-provided while the automation retains a personal choice for that field, the sources conflict. The creator must explicitly remove the personal choice; neither source silently overrides the other. An unbound or unavailable effective input blocks the operation without a fallback. Rotation and rebinding apply at supported fresh resolution boundaries, and existing task exposure to an old secret remains subject to that secret's current policy. See [workspace-provided profile credentials](team-access.md#workspace-provided-profile-credentials).

A personal Workspace secret already bound to a selected repository needs owner approval before an automation creator can use it. The current workspace owner can grant that exact secret at that repository field on one saved automation, if the owner also owns the secret. The approval applies to that automation's fixed creator; another automation needs its own grant. Revoking approval blocks future starts, retries, prompts, and runtime attachments. A process that already received the value keeps it until it stops. Portable exports omit grants. See [Team Access](team-access.md#what-stays-with-the-owner) and [Executor profiles](executors.md#automation-credential-bindings).

A **Shared** secret in a repository or selected MCP needs no per-automation approval when the creator is eligible under its use policy. The editor shows that the field is available through the policy. Under **Workspace owner only**, a manager can grant an existing repository binding to one automation like a personal Workspace secret. MCP inputs have no per-automation grant in this release. When the creator is not eligible, the editor names the affected repository/key or MCP/input as unavailable, and a launch records one failed run. Use implies read access; see [Shared secrets](team-access.md#shared-secrets).

An Org-backed reference needs no per-automation grant when the creator qualifies under its current policy. Repository grants do not authorize Org secrets. Unattended launches recheck the creator, tenant, and actual target workspace; see [Org secrets](team-access.md#org-secrets).

### Shared credentials for workspace MCPs

A workspace manager can bind a Shared or eligible Org secret directly to a remote MCP header or a local MCP environment input. Select the definition for the task, profile, or automation in its workspace. No repository is required to deliver that MCP credential. The creator still needs separately usable agent and executor credentials.

An effective MCP binding that cannot resolve blocks startup or the requested reconfiguration. Kandev records Shared credential use before releasing its value; a storage failure also blocks delivery. This replaces the previous behavior of omitting a server with an unavailable personal credential. Existing successful personal references keep their IDs and ownership.

Live changes apply only when the provider supports them. If a turn completes without an attributable caller for new credential delivery, the change waits for the next admitted prompt or supported process start. The next caller is checked before the update and prompt are sent. A failed update keeps the previous accepted setup. Role or policy restoration permits a subsequent explicit retry; it does not itself prove that a provider reloaded configuration.

Use exposes the credential inside the task executor. Revocation blocks future delivery and prompt/shell admission, including after the MCP selection is removed. A running process retains values it already received; transcript access keeps its existing rules. See [Shared secrets](team-access.md#shared-secrets).

### What a firing produces

Every firing produces a distinct `AutomationRun` with exact task, session, and turn identity. A hidden destination uses `origin = automation_run`; that origin, not `is_ephemeral`, keeps its persistent task out of Kanban and task lists. A normal-task destination uses a separate visible automation origin, enters the selected workflow at its configured start step, and follows the ordinary task lifecycle. The workflow selector shows the same ordered step preview as New Task; automations do not have a separate step selector. The trigger is the start signal, so the agent starts immediately rather than waiting for a workflow step's `auto_start_agent` action.

With **New task each run**, each firing gets its own task, primary session, worktree or scratch workspace, and conversation. With **One shared task**, the first firing creates one task and later firings send a new turn to its primary session. Kandev does not reset or rebase a reused checkout. If the saved task, session, runtime, or task environment is missing or incompatible, the firing creates a replacement thread and records that action on the run. A reused task keeps its creation title; each run keeps its own rendered `display_title` snapshot.

A finished run parks in `WAITING_FOR_INPUT` rather than `COMPLETED`, so you can reply to it and the agent continues in the same session and worktree. A run is a thread, not a receipt. Worktrees are retained for the ten most recent finished task IDs of each automation and reclaimed beyond that, so an older run stays readable but can no longer be answered.

The run destination and ordered repository/base-branch pairs are explicit saved settings. Existing empty repository selections migrate to scratch execution; there is no workspace-default fallback. Existing selected repositories use their configured default branch until the automation is saved with an explicit branch. Changing the destination, workflow, repository pairs, or runtime profiles replaces an incompatible reusable continuation on its next firing. Visible automation tasks survive automation deletion; hidden tasks use the automation cleanup lifecycle.

Selecting an unprotected run opens the shared transcript and focuses its exact turn. Replies sent from that transcript create a new turn in the same conversation and remain visible; run selection does not filter away newer replies. When a run uses a personal or Workspace credential choice, only its creator can open or reply to the transcript. Other workspace members see safe run status without task or session details. The workspace owner can stop a protected live run but cannot read its transcript.

CLI passthrough output does not appear in the run transcript. You cannot recover this output from the run transcript. To record output in future sessions, disable CLI passthrough in the automation's agent profile.

A run cannot wait for a permission response. Kandev rejects the request and marks the run failed. Use only a profile whose intended, constrained actions can complete without a prompt.

For a managed-conversation destination, each firing is admitted as durable ordered
input to the selected conversation. Automation delivery status records whether
the input was accepted, separately from the agent's result. Pausing or deleting
the schedule does not delete the shared conversation. Portable automation export
stores the plugin ID and instance key, not a private conversation ID; import
requires an explicit binding to an available conversation in the destination
workspace.

### Private executor access

Automations and provider watches retain the Kandev user who created them.
Background dispatch, retries, and deferred launches check that user's current
executor access. Editing or manually triggering a source also checks the
caller's access, so another workspace member cannot borrow its creator's
private compute. A disabled or missing creator cannot authorize private
compute. Legacy sources without a recorded creator continue to use shared
executors; recreate the source as the intended user before choosing a private
executor.

The same executor checks cover workflow execution and existing task sessions.
A task's MCP principal uses its recorded execution actor for executor access;
workspace ownership does not supply another user's private authority. See
[Private executors and profiles](executors.md#private-executors-and-profiles).

## Trigger behavior

The editor has two exclusive layouts:

- **Scheduled**: one schedule plus at most one GitHub condition;
- **Webhook**: one authenticated webhook trigger. Switching to webhook deletes the schedule and condition, and switching back deletes the webhook trigger.

In the current backend, the schedule and GitHub PR condition are independent triggers. A non-empty schedule creates generic scheduled runs, while the PR trigger separately polls GitHub. Adding a PR condition does not constrain the scheduled run. Choose **No schedule** if the automation should run only for matching PRs.

### Webhook delivery contract

Send `POST /api/v1/automations/webhook/<automation-id>` with the
`X-Webhook-Secret` and `X-Kandev-Delivery-ID` headers. Delivery IDs are required
and deduplicate a delivery per automation, so a provider can safely retry the
same request. The endpoint accepts bodies up to 1 MiB and never stores request
headers. With no `safe_json_pointers` configured, the validated bounded JSON
body is retained for legacy webhook interpolation, dedup-key, and repository
selector paths. When pointers are configured, only selected values are retained
in retry history; path-based features can resolve only those retained values.
Invalid pointers, pointers deeper than eight segments, and projected values
over the configured bounds are rejected.

Automation retry history groups all attempts under the original trigger
identity. The history view returns a bounded page, an opaque continuation
cursor, and a high-water mark so clients can continue paging without losing
newly-created retry groups.

### Initial task start

An automation owns the first start of the task it creates. If a workflow feeder
immediately moves that task into an automatic step, the workflow waits for the
automation's start. A ceiling-queued start keeps that ownership until its replay
or definitive drop resolves. Reusing a conversation keeps its original identity.

A backend restart does not release an unresolved start. If an older task remains
blocked without enough ownership evidence, inspect its automation run and use
explicit task/session recovery. Pending retry ownership still requires a
confirmed completion or Stop before another execution can start.

### Automatic retries

Task automations can choose **Don't retry**, **Fixed number of times**, or **Until it succeeds**. Attempt, delay, backoff, and history settings appear once retries are on. Fixed delay keeps the same interval; exponential delay increases the interval between attempts. **Every attempt** lists each retry as its own run; **Retry timeline** groups them into one entry. Both retain the original firing and its related history.

A retry keeps one task, session, turn and submission identity through queued starts and backend recovery. If provider acceptance cannot be established, the run remains pending with an error and is not automatically sent again. It continues to occupy capacity until its exact turn completes or the observed execution is confirmed stopped. Stop, disable and delete can therefore report pending ownership instead of silently releasing a possibly live run. Retrying a failed Stop targets that same execution. Older retries without sufficient acceptance evidence also remain pending.

### Schedule

The scheduler checks every 30 seconds and computes each expression's next calendar fire time in its configured timezone. A schedule created part-way through the day first fires at its next scheduled occurrence after creation (not immediately). A schedule missed while the backend was stopped fires once on the next check rather than once per missed occurrence.

Editing a saved schedule starts the new definition at its first occurrence after the successful save. Earlier occurrences of the replacement expression do not run, so changing a weekday or time does not replay history.

- **Replacement:** a changed cron expression or effective timezone starts a new schedule boundary.
- **Not a replacement:** JSON formatting, expression whitespace, an empty timezone versus `UTC`, or a timezone field that an `@every` or `TZ=`/`CRON_TZ=` expression ignores. These saves keep the pending occurrence.

Clearing the expression stops automatic runs. Entering a non-empty expression later starts from that later save.

An automation can be enabled while its schedule trigger is disabled. In Run
detail, select **Turn on schedule** to enable only the trigger without changing
its schedule. If the current schedule has a missed occurrence, it can run once
on the next scheduler check.

<DocsVideo
  webm="./media/feature-guides/scheduled-workflow-automation.webm"
  mp4="./media/feature-guides/scheduled-workflow-automation.mp4"
  poster="./media/feature-guides/scheduled-workflow-automation.webp"
  title="Schedule workflow automation"
  caption="A workflow automation is configured with a schedule and saved for recurring execution."
/>

Use the supplied presets: every 5, 15, or 30 minutes; hourly; every 6 hours; daily; or weekly. The backend also accepts `@every` followed by a Go duration, `@hourly`, `@daily`, `@weekly`, and step forms such as `*/10 * * * *` or `0 */6 * * *`.

The editor accepts arbitrary five-field cron text, including fixed calendar forms such as `30 8 * * *`, weekday ranges such as `15 9 * * 1-5`, and day-of-month schedules, all of which now fire at the correct time. A saved timezone (for example `America/New_York`) is honored, including that zone's daylight-saving transitions; an empty timezone means UTC, so schedules are deterministic regardless of the host clock. Scheduled runs are deduplicated per trigger per minute.

A non-empty schedule must have a next occurrence within the supported five-year search horizon. Schedules such as February 31 are rejected on save. Already-saved impossible schedules do not create automatic runs; edit them to a valid schedule. Empty schedules remain unscheduled. Valid leap-day schedules within that horizon remain supported, and day-of-month/day-of-week OR expressions such as `0 0 31 2 MON` still run on Mondays in February.

### GitHub pull requests

The GitHub evaluator polls every 60 seconds and requires a working GitHub integration. It lists each selected repository's open PRs and supports:

- an explicit list of repositories;
- base-branch glob filters, including `*` and a trailing wildcard such as `release/*`;
- exact author-login filters;
- label filters (saved through the API, MCP, or YAML; the form does not offer them), which match a PR that has at least one listed label;
- draft exclusion.

Select at least one repository. Although the UI offers **All repos**, an empty repository list is not evaluated, so it produces no PR runs. A missing, null, or empty event selection stays inactive. The condition offers three events:

- **Opened** (`opened`) fires once per matching PR opened after the trigger was created. PRs that were already open, including ones open before you added **Opened** to an existing trigger, are skipped. Check **Also run on pull requests already open** (`include_existing_prs`) to also run once for each matching PR that is open now. Each PR is deduplicated once per automation by repository and PR number.
- **New commits** (`new_commits`) fires once for each new head commit of an open PR. The first time a trigger sees a PR, Kandev only records its head, so enabling the event does not review every open PR. Pushes made while a PR does not match the filters do not fire later. **Wait until pushes stop for** (`quiet_period_minutes`, 0 to 1440) fires only after the head stays unchanged that long; a newer push restarts the wait.
- **Review requested** (`review_requested`) fires when a matching reviewer is newly requested, including **Re-request review** after an earlier review. **Reviewers** (`reviewers`) accepts user logins and `org/team-slug` values; empty matches any reviewer.

Kandev fires at most one of these per PR per poll, in the order above. Every filter applies to every event.

#### Following up on a pull request

With **One task per pull request** (`reuse_per_pr`), the first firing for a PR creates its task, and later firings for the same PR send a new turn to that task's session. A firing without a PR, such as **Run now** or a schedule, starts a new task. If the PR's task is deleted, archived, incompatible, or its session ended, Kandev creates a replacement task and records that on the run.

- **Follow-up instructions** (`follow_up_prompt`) appear directly under the instructions and replace them when a firing continues the PR's task. Leave them empty to send the main instructions.
- **Move to step when continuing** (`pr_continuation_step_id`, normal tasks only) moves the task to a workflow step, such as a review column, before the follow-up. The step's own auto-start prompt does not run; its other entry actions, such as resetting the agent context, still apply.
- **When merged** and **When closed without merging** (`pr_merged_action`, `pr_closed_action`) keep, archive, or delete the PR's task. Kandev applies them directly, without an agent run, within about a minute of the PR ending. Deleting removes the task's conversation and files.

When the PR's task is busy, because a run is open or someone is using its session, Kandev holds new firings and checks again each minute. The next check after the task is free fires once, for the PR's latest state. Maximum concurrent runs still applies to the whole automation.

### GitHub pull requests merged

The **Pull request merged** condition watches pull requests linked to tasks in the
automation's workspace. Select **All repositories** or an explicit repository list, then
optionally filter by the pull request's base branch (for example `main` or `release/*`).
Kandev uses the existing GitHub PR poller, so a merge can take up to one minute to be
noticed. There is no backfill sweep when you create or enable the condition: it fires on
the first qualifying `github.task_pr.updated` event. Linking an already-merged PR, or a
later sync that changes a merged PR row, can therefore qualify that task once.

Each firing creates a hidden automation run task and carries the linked task id as
`{{data.task_id}}`. The default prompt asks the agent to call `archive_task_kandev` for
that task. The backend also binds the run to the event-selected task, so a missing or
different archive target is rejected before any task is changed. An already archived
target is safe and reports `already_archived`.

The merge is deduplicated per automation, task, repository, and pull-request number. A
concurrency-cap skip or a failure before a task is created does not consume that key, but
there is no durable retry queue; another PR update must arrive for it to be tried again.
**Run now** creates a manual run without a linked task id, so it tests the automation but
does not replay a missed merge.

### GitHub push and CI checks

Push and CI-check conditions are webhook-driven rather than polled. They require a workspace GitHub App connection (Settings > Workspaces > _workspace_ > GitHub) whose installation is subscribed to the `push` and `check_run` events. When the App delivers a matching, HMAC-verified webhook, the installation is resolved to its workspace and the matching automation fires.

- **Push**: fires when commits are pushed to a matching branch. Configure an explicit repository list and optional branch glob filters (`main`, `release/*`). Branch deletions are ignored. Deduplicated per repository by branch and pushed commit SHA.
- **CI check**: fires when a check run completes. Configure an explicit repository list, the conclusions to match (defaults to `failure`, which drives auto-fix-CI flows), and optional check-name and head-branch filters. Deduplicated per repository by check-run ID.

Because GitHub Apps only deliver events a user subscribed to at installation time, an App connection created before push/CI support was added must be reinstalled (or updated from its GitHub settings page) before these webhooks begin arriving. This generic CI trigger is distinct from the task-specific PR check remediation described under review features.

### Webhook

After creating a webhook automation, copy its URL and one-time displayed secret. The edit page can reveal the secret again.

Send:

```http
POST /api/v1/automations/webhook/{automationId}
X-Webhook-Secret: <secret>
X-Kandev-Delivery-ID: <delivery-id>
Content-Type: application/json
```

Webhook requests must include `X-Kandev-Delivery-ID`, limited to 256 characters. If a configured deduplication path resolves to a supported, non-empty value, that value deduplicates deliveries. If the path is not configured or does not resolve to a supported value, Kandev uses the delivery ID instead. Kandev accepts an empty body, rejects invalid JSON or invalid JSON-pointer projections with `400`, and rejects bodies larger than 1 MiB with `413`.

Webhook trigger configuration can retain selected payload values with up to 32 bounded RFC 6901 pointers. When pointers are configured, only selected values are stored in retry history. Without pointers, the validated payload is retained up to the 1 MiB request limit to preserve legacy `{{webhook.<path>}}` interpolation. A delivery whose configured deduplication key resolves to a value seen on an earlier firing is recorded as a duplicate and creates no new task.

A webhook trigger's configuration can optionally set a deduplication key, a list of filters, a repository selector, and safe JSON pointers:

- **Deduplication key**: a dot path into the payload, for example `issue.id`. A delivery whose resolved value repeats an earlier firing's is recorded as a duplicate and creates no new task. If the path is blank or does not resolve to a supported value, Kandev deduplicates by delivery ID.
- **Filters**: an ordered list of `{path, op, values}` predicates, evaluated before deduplication and before the run's concurrency slot is claimed. Every filter must pass for the delivery to fire; a rejected delivery still returns the uniform 200 response, creates no task, and is recorded as skipped. Supported operators are `eq`, `ne`, `in`, `not_in`, `exists`, `not_exists`, and `contains`; the five comparison operators other than `exists`/`not_exists` trim and lowercase both sides before comparing, so filter values are case-insensitive. A path that does not resolve fails every operator except `not_exists`.
- **Repository selector**: a dot path whose resolved value is matched, exactly and case-sensitively, against one of the automation's already-configured repositories by name. Exactly one match binds that repository to the run; no match, or more than one, binds none. This is deliberately not the same resolution GitHub pull request triggers use, because the webhook route is exempt from session authentication and authorized by its shared secret alone, so a payload must never be able to name an arbitrary repository.
- **Safe JSON pointers**: up to 32 RFC 6901 pointers select payload fields retained in retry history. Selected values have per-value, total-size, and pointer-depth limits. When configured, unselected fields are not persisted in retry snapshots; when omitted, the bounded validated payload is retained for legacy interpolation.

Make downstream actions idempotent regardless: a sender can still retry a delivery that Kandev has already deduplicated or filtered. The secret is stored with the automation rather than in Kandev's encrypted provider-secret store, and anyone with Kandev settings access can reveal it. Treat it as a credential, use TLS, keep it out of URLs/logs, and replace the automation if rotation is required.

See [Firebase Crashlytics alerts](crashlytics-alerts.md) for a worked example of dedup key, filters, and repository selector configured together.

### Manual trigger

**Run now** on an automation's page and the play action in the settings table fire a run with trigger type `manual` and no deduplication. Use either action to test repository/profile resolution and read what comes back.

A trigger can succeed and still run nothing. A disabled automation, an already-fired dedup key, or a concurrency cap that is already reached all report **skipped with the reason** rather than claiming a fire. A cap skip writes a run row so the history explains itself; a disabled automation does not, since nothing was ever going to run.

## Prompt and title placeholders

Every trigger supports `{{trigger.type}}`, `{{trigger.timestamp}}`, and `{{data.<path>}}`.

GitHub PR runs additionally support `{{pr.number}}`, `{{pr.title}}`, `{{pr.url}}`, `{{pr.author}}`, `{{pr.repo}}`, `{{pr.branch}}`, `{{pr.base_branch}}`, `{{pr.body}}`, `{{pr.head_sha}}`, `{{pr.previous_head_sha}}` (the head the previous firing saw; empty for `opened`), `{{pr.event}}` (`opened`, `new_commits`, or `review_requested`), and `{{pr.requested_reviewers}}` (newly requested reviewers for `review_requested`).

Webhook runs support `{{webhook.body}}` and `{{webhook.<path>}}`. Dot segments traverse nested objects, and a numeric segment indexes an array, for example `{{webhook.commits.0.message}}`. Scalar values are converted to text; objects and arrays become JSON. Missing or unresolved placeholders are removed rather than sent literally.

Trigger payloads are untrusted input. Do not let a PR body or webhook field silently choose credentials, repositories, shell commands, or a production target. As a further precaution on the webhook trigger specifically, since its route is exempt from session authentication, every substituted `{{webhook.<path>}}` value and the whole `{{webhook.body}}` payload are wrapped in inline code or a fenced code block in the agent's prompt, so a payload cannot forge Markdown structure or a fake `{{...}}` placeholder that gets treated as another instruction. This does not apply to `{{data.<path>}}` values on other trigger types, whose payloads come from Kandev's own pollers rather than an unauthenticated endpoint.

## Read what an automation has been doing

**Automations** in the sidebar lists the workspace's automations with a health dot. Picking one opens it. **`/automations`** is the agenda across all of them, what fires next, and the recent runs of every automation in one feed. **`/automations/<id>`** is one automation's conversation: it opens on the newest run's transcript, carries the run's title snapshot and a reply box, and groups runs as Running / Completed in a rail or mobile drawer. A selected open run exposes **Stop current run**, which cancels its exact task, session, and turn without touching another run in a shared session. Configuration is behind **Details**, because an automation is configured once and read continuously.

The Automations section, agenda, and phone navigation prioritize running work (blue), then a paused automation or disabled schedule (gray); otherwise the indicator follows the newest run: red for failure or a retry that could not be scheduled, green for success, amber for cancellation or a scheduled retry, and gray for skipped or archived runs. Non-success outcomes remain visible even when paused: the desktop sidebar shows the outcome before its age, such as **Failed, 4m ago**, while the agenda keeps its next-firing information and phone rows show status without adding an age. A newer success clears an earlier failure after refresh; an automation that has never run retains its idle or paused indication without an outcome label or last-run age.

![Kandev sidebar showing the Automations section with workspace automation shortcuts.](../screenshots/automation-sidebar.png)

`/runs` still resolves to the same places, so older links keep working.

## Concurrency, history, and cleanup

Maximum concurrent runs defaults to 1 and cannot be less than 1. An admitted `triggered` run and a bound `task_created` run are both open until their exact turn is settled. An unresolved retry launch continues to count as active even if its task is archived or cancellation was requested. Other runs count as active while their task is neither deleted, archived, nor explicitly cancelled, the same definition the UI uses when it says an automation will not fire because a run is still open, so the reason shown and the cap causing it cannot disagree. `reuse_thread` requires `max_concurrent_runs = 1`. When the cap is reached, Kandev records a `skipped` run and advances the schedule's evaluation time rather than retrying every 30 seconds.

The Automations page and an automation's history page show a newly recorded run within a couple of seconds, without a reload, whether a schedule, a webhook, or the GitHub poller recorded it.

Run history can report `triggered`, `task_created`, `succeeded`, `failed`, `skipped`, `archived`, or `cancelled`. `triggered` means that admission succeeded but task/session/turn binding is not complete. When the instance session limit delays a run's start, Kandev keeps the run `triggered` and retries the start automatically; the run holds its concurrency slot for as long as the limit stays full. Stopping the run cancels the waiting start. For legacy runs, a backend restart or deletion of the waiting task marks the unbound run `failed` and drops its start. Retry-enabled runs can remain held after restart while Kandev reconciles their start. If start acceptance or stopping is unresolved, restarting, waiting for a lease to expire or deleting the task does not authorize a replacement start; use the existing run/session recovery controls. The last two are derived at read time, not stored: a `task_created` run whose task was deleted or whose primary session was cancelled reads as `cancelled`, and one whose task was archived reads as `archived`. That derivation is defined once and shared by every view, so two surfaces cannot disagree about the same run.

A run that produced a task opens its conversation. A run that never produced one (a skipped firing) is listed but inert; there is nothing to read.

Deleting one run also deletes its associated task when no other automation run references it. **Delete all runs** deletes all now-unreferenced associated tasks and history for that automation and is irreversible. Automation deletion captures referenced hidden tasks in durable cleanup jobs and retries task/worktree cleanup after the database deletion if necessary.

### Continuation and fallback history

Native session continuation and provider-managed compaction remain authoritative for a healthy reusable session. If Kandev must synthesize a non-native resume prompt, it includes only the newest 50 non-empty `user_message` and `agent_message` entries, returned in chronological order and truncated per message. Tool calls, tool results, status events, and unknown event types do not appear and do not consume slots. The current firing prompt is added outside that 50-message window. Durable session history is not rewritten.

### Automation coordinator MCP

Private automation sessions receive required, workspace-scoped Core tools for coordination and pending blockers. The backend binds the automation, workspace, task, and session identities. Tool arguments cannot replace them.

### Choose MCP access

1. Open **Settings > Workspaces > your workspace > Automations** and select an automation.
2. Under **Agent**, select the **Tools** row. Under **MCP access**, use the **On** or **Off** switch in each package row. Select a package name to read its details, including what Configuration can change. Configuration, Rich Output, Walkthroughs, and Diagnostics are optional. Core stays required.
3. Select additional **Workspace MCP servers** from that workspace's saved catalog. Repository and agent-profile inheritance remains additive.
4. Use **Save changes**. Use **Reset** to remove unsaved edits.

**Configuration grants mutation access** to authorized workflows, profiles, prompts, executors, and automations. The private run keeps its automation identity and workspace restrictions. Native Configuration tools cannot change package grants, automation MCP selections, plugin approvals, or profile MCP server access. Selected third-party servers use their own tools and credentials. The native dispatcher does not sandbox those servers.

Private-run choices apply from the **next agent start**. Saving does not restart a run. A continued task keeps its accepted selection until its agent restarts. A fresh process, including a retry or replacement, reads current choices. Use the MCP plug icon to inspect MCP information when the viewer is available. The run conversation has no separate MCP access summary.

Built-in package switches use explicit **On** or **Off** selections directly in the package list. Select a package name to inspect its details. Automations do not offer a package inheritance action. Core remains required.

For **normal task** automations, MCP choices form a template for newly created tasks. Workspace task-package limits still apply. Reusing an existing task preserves that task's later customization. Managed conversations use their destination's tool policy.

Existing automations keep their current tools until an explicit selection is saved. Portable exports omit access selections, so imports require a native configuration save. An older helper that cannot enforce explicit automation selection reports an upgrade error before starting.

An unavailable definition remains visible for removal. Selecting a server does not create credentials or prove a connection. Confirmed catalog deletion leaves its automation reference unavailable until you remove it in the editor. See [Built-in MCP packages](builtin-mcp-packages.md) for package identities and application timing.

### Opt-in plugin tools

A private automation can also use exact plugin tools that its owner selected in the editor. The `Plugin tools (optional)` section under **Agent > Tools** lists active, configured plugins whose manifests declare `automation` tools. Only those plugins appear; third-party plugins remain unsupported until their authors add and accept the surface. Select individual tools and use the editor's existing **Save** action; that save is the approval. Saving an unrelated field leaves the stored selection unchanged.

Access is bounded to the automation, workspace, plugin installation, and plugin policy version shown at save time. Reinstalling a plugin or saving its configuration, including a secret-only change, requires review and reselection. Previously selected tools stay visible for reference but grant nothing until the owner selects current tools again. Clearing a plugin's selection removes its access.

Discovery and every call re-read the current approval. Removed tools, disabled plugins, stale policy versions, and unreadable approval data fail closed. Plugin tools add no core or administrative MCP capability, and results stay in automation history: a hidden run never adds a task to Kanban or the sidebar without an explicit task-creation action.

The automation's own hidden task and every session on it are invalid targets for messaging, stopping, spawning, and blocker discovery or resolution, and for coordination mutations except archiving. Selected authoring packages can write output and walkthroughs for the current hidden task. An automation can archive its own hidden task; that is its normal end-of-run completion signal, not a self-mutation. Foreign-workspace targets return the same not-found result as unknown targets. The archive exemption covers only the automation's own hidden task; sessions on it remain invalid targets. A task spawned on another allowed task receives that target task's normal MCP profile and never inherits the automation surface. Reused worktrees are not reset or rebased by coordinator actions.

## Export automations

The automations settings page (**Settings > Workspaces > _Workspace_ > Automations**) has an **Export** control next to **New Automation**. It downloads every automation in the workspace as a zip, one YAML file per automation at `.kandev/automations/<slug>.yml`, ready to read, diff, or check into a repository. A workspace with no automations still downloads a (empty) zip rather than showing an error.

The same data is available directly over REST for scripting: `GET /api/v1/workspaces/:workspaceId/automations/export` returns one YAML document (`application/yaml`) listing every automation, and `GET /api/v1/workspaces/:workspaceId/automations/export/zip` returns the same per-file zip the UI control downloads (`application/zip`). Both are read-only and deterministic: exporting an unchanged workspace twice produces byte-identical output. A workspace you cannot access and a workspace that does not exist both return `404` with no distinguishing detail; any other failure returns `500`.

## Workspace MCP

Workspace MCP definitions are reusable, workspace-owned server configurations. Open **Settings > Workspaces > _workspace_ > MCP servers** to use the **Configured** and **Marketplace** views. This page manages MCP servers that Kandev delivers to agents. **External MCP** is separate and exposes Kandev's own MCP endpoint to outside clients.

Add a custom definition as a remote endpoint, an exact-version managed npm package, or an existing executable. Bind credentials by personal, Shared, or eligible Org secret reference. Saving a definition does not download, connect to, or start a server. Managed npm packages are materialized lazily in a Kandev-owned task-executor cache and do not change repository files or lockfiles.

After adding a custom or marketplace server, **Saved to _workspace_** confirms
its name in **Configured**. Choose **Done** to leave it saved, or **Use in** to
choose a repository, an enabled agent profile in this workspace, or an existing
task session. **Use in** is also available on saved catalog cards.

Review the scope, then choose **Open MCP settings**. This only opens the existing
editor and highlights the server once. Select its checkbox to add it. Repository
and profile edits use **Save changes** and affect future sessions in that scope.
A session link opens the named conversation; open its plug menu and **Customize**
to select the server. That selection saves automatically for this session and
uses the provider's existing application timing.

If owner discovery fails or the owner becomes unavailable, the definition stays
saved. Retry reads the current choices; it does not register another server or
start an agent. Enable disabled definitions before using **Use in**.

If Kandev cannot confirm the save, choose **Review saved servers**. This refreshes
the catalog before you can add another server. Check for the server you intended
to save; Kandev does not repeat an uncertain registration automatically.

For an executable, each **Arguments** row is one argument, including spaces or an empty value. Configure non-secret environment values or HTTP headers in the editor. Use **Secret bindings** to choose a workspace or global secret reference for a credential. Only the reference is saved in the definition; the task executor receives the bound value when the server is prepared.

Marketplace review shows the inputs requested by the selected setup. Complete required values and secret references before adding it. Choices that require unsupported variable substitution are unavailable.

Marketplace entries come from Kandev-curated templates or cached public Registry metadata. Registry metadata is publisher supplied, not a Kandev security review. Review the publisher, selected remote or exact package version, transport, requested configuration, and secret bindings before adding an entry. A Registry outage shows the last successful cache with a stale or degraded status. Deprecated and deleted entries are not offered for new installation.

Each saved catalog definition has **Used in**, which lists its directly selecting
owners that you can access. Open a named owner to manage its existing selection.
The list is paged and excludes inaccessible owners. It does not infer inherited
use or connection health. Opening an owner never selects a server or starts an
agent.

Saved global profiles require an explicit workspace choice or a valid workspace
link. Switching that context uses the shared unsaved-settings guard. Profile
and repository edits retain **Save changes**; session edits keep their existing
autosave behavior. See [Agents and profiles](agents-and-profiles.md#find-where-a-server-is-selected)
for navigation and legacy configuration recovery.

Select configured definitions at the profile, repository, task, or task-session scope. Repository selection is collapsed by default. Task creation keeps its selector inside collapsed **Advanced** settings. The effective set is additive across every task repository, the workspace-contextual profile, task, and session. Duplicate definitions are delivered once with all contributing origins; inherited definitions cannot be removed at a narrower scope.

Selection lists show each server's runtime name, supplied description, setup
mode, transport and known catalog source. Repository settings reveals these
choices directly when you expand **MCP servers**.

In a session's **Customize** view, populated sections show servers selected for
the task, inherited from repositories, or inherited from the agent profile.
Each server appears once: task selections group first, then repositories, then
the profile. This display order does not override another source. Rows list any
other contributing sources under **Also selected by**. **Additional servers**
contains choices from the workspace catalog for this session, with descriptions
and setup mode, transport and catalog-source labels. A label such as **Custom**
describes how the definition entered the catalog, not which scope selected it.

An active turn keeps its current MCP list. Existing task sessions save a desired revision and apply it after the turn becomes idle. Providers that advertise safe ACP reconnection reuse the same session. Unsupported reconnection defers the change until the next start, and a failed reconnect keeps the previous applied revision active until retry.

## Task MCP

Kandev automatically injects a task-aware MCP server into supported agent sessions. You do not need to add it to the profile. It lets the active agent use current IDs and structured operations instead of inferring board state from text.

### Subscribe to session and task activity

Task sessions with the optional `kandev-subscriptions` package can call
`subscribe_kandev` with `session:<id>` or `task:<id>` and one or more of
`settled`, `needs_input`, and `failed`. Kandev queues a wake in the subscribing
session when the selected event occurs, so agents can wait for a change instead
of polling. The subscriber is always the calling session; targets must be in
the same workspace.

Use `list_subscriptions_kandev` to see the caller's active watches and
`unsubscribe_kandev` to stop one. Subscribing to the same target again replaces
its event set and preserves its mode unless you pass a new one. The default
for new subscriptions is `observe`. Set `mode: "wait"` to hold settlement
until the subscription ends. Kandev rejects self-session watches, ended
targets, and blocking wait cycles, including cycles through tasks. Each
session can have up to 20 active subscriptions. Read the current target state
on each wake because undelivered changes can coalesce. See
[agent communication](agent-communication.md#subscribe-to-session-task-pull-request-and-merge-request-activity)
for delivery and retry behavior. This package is selected by default for Kanban tasks and automations,
but workspace or task policy can remove it. Office and configuration sessions
do not receive it.

### Discover executors and profiles

Call `list_executors_kandev` without arguments to list the executors and
profiles available to the task caller. The catalogue includes custom executor
IDs. It filters foreign-owned executors and profiles, including foreign
profiles on a shared executor. A visible executor can have no visible profiles.

Use a returned profile ID as `executor_profile_id` in `create_task_kandev`.
`list_executor_profiles_kandev(executor_id)` remains available when you need
to look up profiles for one known executor. Discovery does not authorize a
future launch: task creation and executor admission check current ownership.
With authentication disabled, the existing single-user identity can see all
resources. See [Private executors and profiles](executors.md#private-executors-and-profiles)
for the ownership rules.

### Manage linked pull and merge requests

Task MCP provides one shared contract for GitHub pull requests and GitLab merge
requests. Use `get_task_change_requests_kandev` to read the current task's
linked requests, automation settings, and provider capabilities.

Use `manage_task_change_request_kandev` with `operation` set to `link`, `unlink`,
or `replace`. Explicit mutations need `task_id`, `provider` (`github` or
`gitlab`), the canonical `repository_id`, and a positive request number. A
number by itself is rejected, so a fork and its canonical repository can safely
have the same number.

For a new observation link, send `operation: "link"`,
`association_mode: "observation"`, and a full GitHub pull request `url`
instead. The link binds to the calling task and resolves an authorized
repository in the workspace, which may be outside the task checkout. If several
workspace entries match the pull request, Kandev uses one attached to the task,
or the oldest entry when none is attached. It is
idempotent, never changes comparisons or automation, and does not create a PR
watch. Mixed provider, repository, number, or old-identity fields are rejected;
unknown targets, revoked access, and detached associations stay
unlinked with a structured `linked`, `already_linked`, `suppressed`, or
`unavailable` outcome. For example:

```json
{
  "operation": "link",
  "association_mode": "observation",
  "url": "https://github.com/acme/app/pull/42"
}
```

Explicit management still uses the attached-repository contract. For a new
`link`, use the Kandev ID in `repositories[].repository_id` from
`list_tasks_kandev`. The repository must be attached to the target task. An
unmatched ID returns a validation error for `repository_id`.

For `unlink`, use the repository ID from the stored association. Unlink can
remove that association after its repository is detached. The management tool
is available only in task-mode sessions whose calling task has at least one
attached GitHub or GitLab repository. If the calling task has none, attach a
supported repository and start or resume its task session to restore the tool.
Then unlink the target task's association with its stored provider, repository
ID, and request number.

For example:

```json
{
  "operation": "link",
  "task_id": "…",
  "provider": "gitlab",
  "repository_id": "…",
  "number": 42
}
```

`replace` also requires `old_provider`, `old_repository_id`, and `old_number`.
Replacement supports one provider at a time. Every successful mutation returns
the resulting active link set, and the target task must be reachable from the
the calling task's workspace. For replacement, `old_provider` must equal
`provider`; cross-provider replacement is rejected. Observation links appear
in task reads and the PR menu, can be refreshed read-only or unlinked, and are
excluded from comparison selection, upstream mutations, automation fan-out,
workflow triggers, and watch creation.

Use `update_task_change_request_automation_kandev` for an exact association or
for all current links of explicitly selected providers on the current task.
Association targets require `provider`, `repository_id`, and `number`. Task
targets require a nonempty `providers` list. Prompt overrides are task/provider
settings and can be changed only with a task target. The tool does not create
defaults for future links. The read and automation tools are bound to the
calling session's own task: they take no `task_id` argument, and passing one is
rejected with an error that names the argument and states the binding.

`report_change_request_auto_fix_outcome_kandev` is available only when GitHub is
among the task's supported providers. It reports the outcome of a server-bound
GitHub auto-fix turn; it does not report manual work or GitLab auto-fix turns.

`list_tasks_kandev` and `list_related_tasks_kandev` expose active GitHub PR and
GitLab MR associations in the provider-neutral `change_requests` field; the
legacy `prs` field remains GitHub-only for compatibility.

`list_related_tasks_kandev` defaults to the current task. Another target is
readable only when it is an ancestor, a descendant, a sibling with a shared
non-empty parent, or a blocker of the caller in the same workspace. An
unrelated task is denied, including in the same workspace. The compact output
option is not a separate permission: `verbose` adds descriptions and never
widens access.

Unlinking changes only the active association and its matching automation
state. It does not delete conversation history, terminal receipts, or the
upstream pull request or merge request.

Names ending in `_kandev` are the canonical MCP protocol tool names. Some agent clients show or register a server-qualified alias instead. For example, a client may expose canonical `step_complete_kandev` as `mcp__kandev__step_complete_kandev`. That qualified form is client-specific, not a second tool or a universal name; use the form exposed by the active client.

Task tools use normal client discovery. When `step_complete_kandev` is required but is not already visible, the agent should search the active tool catalog for its canonical name. Kandev does not request eager loading through client-specific metadata.

`create_task_kandev` advertises `prompt` for instructions delivered to a newly started agent. Older callers may still send `description` when `prompt` is absent, but sending both is an error; the compatibility name is intentionally omitted from the advertised schema.

In task mode, a session-bound Kanban child can pass `parent_id: "self"` to create a sibling under its direct parent when the one-level Kanban depth limit is reached. The result reports the requested and effective parent and explains that the common parent owns coordination while the calling session remains the creation source. An explicit child ID retains the depth error. External MCP callers cannot use the `self` shorthand, and Office task creation keeps its existing runtime and skill boundary.

The additive `parent_resolution` result contains `requested_parent_id`, `resolved_parent_id`, `reason: "kanban_depth_limit"`, and an explanatory `message`. A deduplicated result describes existing work without creation or reparenting; its top-level `parent_id` remains the returned task's actual parent. The `deduplicated` and `creation_complete` indicators retain their existing meaning. See [Coordination](coordination.md#create-a-subtask-from-an-agent) for inheritance and parent controls.

### Read only the relevant part of a plan

For focused changes to a large plan, call `get_task_plan_kandev` with a range:

```json
{ "offset": 0, "limit": 2000 }
```

`offset` is a zero-based Unicode code-point position, not a byte or UTF-16
position. `limit` is the maximum number of characters to return, from 1 through
8,192. Supplying either argument enables partial reading: an omitted offset
defaults to zero, and an omitted limit defaults to 4,096. Omit both for the
existing full-plan read. Null, fractional, negative, and otherwise invalid
range arguments are rejected instead of falling back to a full read.

The result separates metadata from exact content. Partial metadata includes
`partial`, `version`, `offset`, `limit`, `total_characters`,
`total_content_bytes`, `returned_characters`, `content_bytes`, `has_more`, and
`next_offset`. `content_bytes` describes the returned fragment; the total fields
describe the whole plan. Whitespace and line endings are preserved.

To continue, use the returned `next_offset` and pass the first page's `version`
as `expected_version`. A changed or deleted plan returns `plan_version_conflict`
without content; reconcile the current plan before continuing. Offset exactly
at the end returns an empty final page, with `has_more=false` and
`next_offset=null`. An offset beyond the end is rejected. A missing plan without
an expected version keeps the existing no-plan result.

Use a fragment from the read with `edit_task_plan_kandev`:

```json
{
  "expected_version": "<version from read>",
  "old_text": "- [ ] Run tests",
  "new_text": "- [x] Run tests"
}
```

The match must be unique across the entire plan, even when it appears only once
in the returned page. Never submit a partial read as a whole-document
replacement. Successful writes return a compact acknowledgement and a new
version; reuse it for another known fragment edit. Restart pagination after a
write because previous offsets belong to the earlier version. For adding a
section, use the append mode described below.

### Protect task plan writes

Task plans are shared documents. Agent writes use an opaque `version` to detect
an intervening write. The version changes after every title or content write,
including a write that coalesces into an existing history revision. Comment and
implementation-marker updates do not change it.

Use `get_task_plan_kandev` before a whole-document replacement. Pass its
`version` as `expected_version` to `create_task_plan_kandev` or to
`update_task_plan_kandev` in `replace` mode. A new plan does not need an
expected version. A stale version rejects the write before Kandev changes the
plan or publishes a plan event.

Kandev rejects a suspiciously smaller replacement before storage. The error
includes a stable reason, the current version, and a correction. Use
`edit_task_plan_kandev` for a local change. It replaces one exact, unique
`old_text` match and preserves all other bytes, including line endings. An
empty `new_text` deletes the match. Ambiguous, missing, or stale edits do not
write anything.

Set `allow_truncation=true` only for an intentional large reduction. The
request still needs the current `expected_version`. Kandev checks that plan
history is available, keeps the previous snapshot, and writes the reduction as
a new revision.

Use `update_task_plan_kandev` with `mode="append"` to add a section without
reading the plan first. Kandev reads the stored plan and adds one blank line
before the fragment. Append is not idempotent. A repeated call adds the
fragment again. `expected_version` is optional for append mode, but a supplied
stale version is rejected.

### Recover a plan revision

Use these task-scoped tools when a plan needs inspection or recovery:

- `list_task_plan_revisions_kandev` returns newest-first metadata without
  revision content. It returns 20 rows by default and accepts a cursor and a
  maximum page size of 100.
- `get_task_plan_revision_kandev` returns one exact title and content, plus its
  `revision_version` snapshot token.
- `restore_task_plan_revision_kandev` restores the selected snapshot as a new
  agent-attributed revision. Pass both the current plan `expected_version` and
  the selected `expected_revision_version`.

The restore rejects a changed current plan or a changed source revision. It
preserves the source history and reports `already_current` without writing when
the selected snapshot already matches the current plan. These tools accept
another task ID only when that task is within the caller's reachable workspace
or task tree.

### Native rich output

Task and Office agents with the Rich Output package can call `show_rich_output_kandev` when a workspace file,
trend, comparison, or small metric group is materially clearer as a native
presentation than as prose. When that package is selected, the injected agent context requires this tool for
structured comparisons, recorded checks, charts, graphs, plots, file previews
and KPI or metric requests when suitable data is available. Prefer plain text or Markdown for ordinary answers. Small textual comparisons can remain Markdown tables. For structured multi-row
comparisons, verification findings or a prominent observation, agents can use
Table, StatusList and Callout from the discovered catalog. Users can ask about
their data without naming a tool or component.

New calls use `version: 2` and `catalog_version: 1`. A presentation has a title,
an optional description, and a `spec` containing a `root` element ID and an
`elements` map. Each element has a catalog `type`, literal `props`, and ordered
`children` IDs. Discover the tool schema for exact properties. Use the
authoring examples below as starting points.

Malformed calls fail before workspace reads. Validation feedback identifies the
field and expected shape for the selected component and source form. Ambiguous
forms report separate alternatives. Agents can use that feedback and the
authoring examples to correct a rejected call. Diagnostics omit rejected
values and file contents.
If a rich-output call fails, select its error icon to read the diagnostic
before you correct the call.

| Component     | Purpose                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Stack`       | Ordered vertical or horizontal children. Horizontal groups stack below 768px.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `Group`       | Children with an optional plain-text title.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `Text`        | A plain-text explanation, up to 500 characters.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `Chart`       | A line or bar chart with a required nonvisual summary and inline or CSV data.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `Table`       | One to eight labelled columns and up to 100 literal-text rows, inline or selected from a workspace CSV. Phone rows retain every field.                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `StatusList`  | Up to 20 ordered, static verification findings with visible status labels and icons.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `Callout`     | A static info, success, warning or error note with optional title and plain text.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `Metrics`     | One to six label/value pairs with optional details.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `FilePreview` | A workspace-relative file path with optional title, caption, and `sandboxUri` exact export alias. Paths start in the session working directory. For files saved in `KANDEV_TASK_ARTIFACTS_DIR`, use `.kandev-artifacts/<path>`. In a workspace with several repositories, set `repo` only for checkout files; omit it for task artifacts, whose path is relative to the task root. Prefer ordinary relative Markdown links. Use a path such as `reports/snapshots.diff` for a unified patch. Native previews for `.diff` and `.patch` expand automatically in side-by-side view and support switching to Unified. |

Agents choose hierarchy and ordering from this catalog. Kandev owns styling,
axes, legends, tooltips, and responsive behavior. HTML, Markdown, JavaScript,
CSS, arbitrary components, state bindings, event handlers, and actions are not
accepted. Use Markdown for small textual comparisons.

The input is limited to 64 KiB, 64 elements, eight levels, and four total
`Chart`, `Metrics`, `FilePreview`, `Table` or `StatusList` elements. Callout is
explanatory text under the same byte, node and depth limits. Element IDs start with an ASCII
letter and contain at most 64 letters, digits, underscores, or hyphens;
`constructor`, `prototype` and `__proto__` are reserved. Every element must be reachable
exactly once from the root. Containers require children, leaves have none, and
cycles, shared children, unknown fields, and unsupported versions are rejected.
Titles are limited to 120 characters and the presentation description to 500.

This composition groups verification metrics beside an explanation:

```json
{
  "version": 2,
  "catalog_version": 1,
  "title": "Build health",
  "spec": {
    "root": "report",
    "elements": {
      "report": {
        "type": "Stack",
        "props": { "direction": "horizontal" },
        "children": ["checks", "context"]
      },
      "checks": {
        "type": "Group",
        "props": { "title": "Checks" },
        "children": ["counts"]
      },
      "counts": {
        "type": "Metrics",
        "props": { "items": [{ "label": "Passed", "value": "38" }] },
        "children": []
      },
      "context": {
        "type": "Text",
        "props": { "text": "All focused checks passed." },
        "children": []
      }
    }
  }
}
```

Tables use unique `columns` containing a `key` and visible `label`, each 1 to
120 Unicode code points. Supply either `rows` of strings or `csv` with a
workspace-relative path and optional `repo`. A CSV column key selects its exact
normalized header. Each row has one cell per column, with at most 500 code
points per cell. Numeric formatting, blanks and markup characters remain
literal text; empty cells and header-only tables receive localized empty copy.
Desktop uses column headers, while phone rows show every field with its label.

StatusList items contain a `label` (1 to 120 code points), `status` and optional
`detail` (up to 500). Status is `passed`, `failed`, `running`, `pending` or
`skipped`. These are recorded findings supplied by the agent, including running
and pending; they do not poll executions or change workflow state. An empty
list shows localized empty copy.

Callout uses `kind` (`info`, `success`, `warning` or `error`), optional `title`
(up to 120 code points) and `text` (1 to 500). Every kind has a localized label
and icon. Notes stay static on replay and are not live alert announcements.
Table and StatusList also accept an optional title of up to 120 code points.

This report selects service fields from CSV, records checks, and highlights a
finding.

```json
{
  "version": 2,
  "catalog_version": 1,
  "title": "Service verification",
  "spec": {
    "root": "report",
    "elements": {
      "report": {
        "type": "Stack",
        "props": { "direction": "vertical" },
        "children": ["services", "checks", "finding"]
      },
      "services": {
        "type": "Table",
        "props": {
          "columns": [
            { "key": "service", "label": "Service" },
            { "key": "monthly_cost_usd", "label": "Monthly cost (USD)" }
          ],
          "csv": { "path": "services.csv" }
        },
        "children": []
      },
      "checks": {
        "type": "StatusList",
        "props": {
          "items": [
            { "label": "Unit tests", "status": "passed" },
            {
              "label": "Load budget",
              "status": "failed",
              "detail": "Payments p95 exceeds the target."
            }
          ]
        },
        "children": []
      },
      "finding": {
        "type": "Callout",
        "props": {
          "kind": "warning",
          "title": "Investigate Payments",
          "text": "Highest cost and latency in this sample."
        },
        "children": []
      }
    }
  }
}
```

For inline tables, replace `csv` with `rows`, for example
`[["API", "00420"], ["Payments", "680"]]` for the two columns above.

A generated image uses `FilePreview` with its workspace-relative path. Save the
image in the current workspace, or in the folder named by `KANDEV_TASK_ARTIFACTS_DIR`,
before calling the tool. In multi-repository workspaces, omit `repo` for task
artifacts and use it only for checkout paths. Prefer ordinary relative Markdown links. If an export URL
must be referenced, declare its exact `sandbox:/mnt/data/...` name in `sandboxUri`.

```json
{
  "version": 2,
  "catalog_version": 1,
  "title": "Rendered check",
  "spec": {
    "root": "view",
    "elements": {
      "view": {
        "type": "FilePreview",
        "props": {
          "path": "previews/view.png",
          "title": "Rendered check",
          "caption": "Screenshot from the latest run."
        },
        "children": []
      }
    }
  }
}
```

Charts accept inline `labels` and one to four `series`, each with a label and
one finite numeric or `null` value per x label. Up to 100 labels are accepted.
For example, use `"labels": ["API", "Payments"]` with
`"series": [{"label": "Failures", "values": [42, 27]}]` in `props`.

To chart a workspace CSV, map its exact headers.

```json
{
  "version": 2,
  "catalog_version": 1,
  "title": "API latency",
  "spec": {
    "root": "latency",
    "elements": {
      "latency": {
        "type": "Chart",
        "props": {
          "chart_type": "line",
          "title": "p95 latency",
          "summary": "Latency across recorded samples.",
          "csv": {
            "path": "reports/latency.csv",
            "x_column": "recorded_at",
            "series": [{ "column": "p95_ms", "label": "p95 (ms)" }]
          }
        },
        "children": []
      }
    }
  }
}
```

The source file might contain:

```csv
recorded_at,p50_ms,p95_ms
2026-08-13T10:00:00Z,18.2,29.4
2026-08-14T10:00:00Z,16.4,25.1
```

For a categorical comparison, use `chart_type: "bar"`, an x column such as
`route`, and numeric series such as `requests`. CSV descriptors can include a
`repo` discriminator and one to four numeric column mappings. Sources must
be workspace-relative `.csv` paths. File references reject absolute paths,
traversal, URLs, data URIs, and inline bytes.

CSV files must be UTF-8 text with unique headers, no more than 256 KiB,
and at most 100 data rows. Chart sources require at least one data row;
Table sources allow header-only files. Blank/duplicate headers and malformed
row widths are rejected. Named columns must exist exactly. Chart x values must be
nonempty and at most 120 characters. Selected chart numeric cells must be finite
numbers or empty; empty cells become gaps. Malformed rows and invalid values
reject the tool call with the source row and column when available.

Kandev displays visible x/y values and shortens ISO dates, large numbers, and
long categories on the axes. Tooltips retain original labels and full values.
Label series with units, for example `p95 (ms)`. A single series has an
informational legend; multiple series have keyboard- and touch-operable local
filters. Those filters change the current view, not the accepted result.

A completed presentation persists with the conversation and replays after a
reload. CSV results store bounded labels and numeric or `null` chart values in
`resolved_charts`, and selected column definitions/literal cells in
`resolved_tables`, addressed by exact `element_id`. The envelope uses
`version: 2` and `catalog_version: 1` and stays within 64 KiB. Mixed sources
resolve atomically; a source failure produces no partial report. They never store raw
CSV or reread the source on replay. Later edits or workspace cleanup do not
change the accepted chart or table.

File bytes do not persist. Image file cards expand and load automatically when
they appear in the conversation. Select **Hide preview** to collapse an image
and **Preview** to reopen it. Click or tap the image to inspect it in a larger
dialog, as with image attachments. Select **Actual size** to inspect image
details and scroll within the dialog; select **Fit** to see the whole image
again. Close the dialog to return to the preview. Each opening starts in Fit.
To start image cards collapsed, turn off **Show image previews by default** in
**Settings > Preferences > Appearance** and select **Save changes**. This
preference is saved on this device and applies when a card has no retained
Show/Hide choice. You can always select **Preview**, then click or tap the
visible image to open the larger dialog.
Other files load only after you select
**Preview**. For a text preview, select **Hide preview**, then **Preview** to
read the current workspace contents. **Open file** uses the native desktop or
mobile viewer. If the workspace disappears, the report remains and the file
preview reports that it is unavailable.

Historical version 1 reports still render, including their stored CSV snapshots.
New version 1 calls are rejected with guidance to refresh tool discovery and
send the version 2 composition. Retained history does not enable the old
`blocks` authoring format or its unused MIME hint in new calls.

Catalog version 1 can gain optional capabilities without changing existing
meaning. Breaking component or property changes require a new catalog version
and an explicit historical-reader migration. Agents must follow the schema
returned by the running Kandev instance.

This is a Kandev-native MCP tool, not a portable MCP rich-content standard or an
MCP App. Portable MCP content uses protocol-level content and resource types that
multiple compatible hosts can interpret, usually with less host-specific visual
control. MCP Apps let a server supply an interactive `ui://` application that a
supporting host runs in a sandbox; that enables richer interaction but introduces
a larger trust, permissions, lifecycle, and compatibility surface. Neither path
is implemented by this tool, and other MCP clients should not be expected to
render its payload as Kandev does.

### Task dependencies over MCP

`create_task_kandev` accepts `blocked_by`, a list of task IDs the new task must
wait on. Two further tools manage links on an existing task:

- `add_task_dependency_kandev` with `depends_on_task_id`, and an optional
  `task_id`.
- `remove_task_dependency_kandev` with the same arguments. Removing a link that
  is not there succeeds.

In a task-bound session, `task_id` defaults to the agent's own task and may only
name that task; use `depends_on_task_id` for the other end. The link is
authorized against both tasks, and a link that would close a cycle is rejected
with the offending path.

**Use a dependency for ordering, a subtask for decomposition.** Reaching for
`parent_id` to express "do this one first" gets neither the start gate nor the
chain: children run whenever they are started, and a parent's completion signal
fires when all children reach any terminal state, including failure.

An agent decomposing a plan into ordered steps should create each step with
`blocked_by` pointing at the previous one and leave `start_agent` at its
default. A create that declares dependencies does not launch immediately: the
requested start is recorded and fires once every predecessor has completed
successfully, so three chained creates produce a chain rather than three agents
in the same repository at once. Pass `start_when_unblocked: false` to create the
links with no launch intent at all. With no `blocked_by`, `start_when_unblocked`
records nothing and the task starts or does not start purely per `start_agent`.

Only success resolves a link. A predecessor that fails or is cancelled leaves
its dependents blocked with a reason naming it, and Kandev does not retry it or
drop the link on its own.

Starting a chain step by any other means consumes its recorded start, so the
gate cannot fire a second session on a task that is already running. A start
that fails keeps the intent, and preparing a workspace without launching an
agent does not consume it.

While a step is still waiting, `update_task_kandev` accepts
`deferred_launch_prompt` to replace the prompt it will launch with. Use it when
the brief written at creation time has gone stale. The rest of the recorded
launch (agent profile, executor) is preserved. Once the task has started the
update is rejected, because nothing would read the new prompt; send the new
context with `message_task_kandev` instead.

### Autopilot tasks and MCP profiles

Task creation accepts one optional boolean:

```go
mcp.WithBoolean(
    "autopilot",
    mcp.Description(
        "Start this task in autopilot mode. Default: false. The value is fixed at creation and is not inherited by subtasks. The agent does not ask the user directly; it asks its direct parent only for critical decisions.",
    ),
),
```

The value defaults to `false`. It is fixed when the task is created and is not
copied to a subtask. The task record is the source of truth after creation; a
later task update cannot switch the prompt or MCP tools between normal and
autopilot behavior.

The top-level task dialog does not expose this option. The subtask dialog has a
compact Autopilot switch with help text, but the value remains fixed after the
subtask is created.

Kandev builds the task MCP server from a backend-owned profile. The base
surfaces are `kanban-task`, `office-task`, `configuration`, and `external`.
Optional capability groups, such as task titles, provider automation, user
questions, and parent questions, are added or removed from that base profile.
This keeps tool discovery small and makes a context change atomic.

For a Kanban task, normal sessions receive `ask_user_question_kandev`.
An autopilot child receives `ask_parent_question_kandev` instead. An autopilot
root receives neither question tool. Kandev never registers both question
tools for one task session. Office sessions use their smaller skill/CLI
surface and do not receive Kanban task-creation tools.

An autopilot child should ask its parent only when a decision blocks useful
progress. `ask_parent_question_kandev` returns a `question_id` immediately;
the child turn then ends. The parent receives a durable question message and
answers with `message_task_kandev` using the child task ID and
`reply_to_question_id`. The child stays in the waiting-for-input state until
the correlated answer arrives, so the sidebar shows the normal question
indicator during the wait.

### Create idempotency with `external_id`

A caller that cannot tell whether an earlier `create_task_kandev` call (or `POST /api/v1/tasks`) actually landed (a crash before recording the response or a webhook redelivery) can pass an `external_id` and retry safely instead of guessing. `external_id` is an opaque, caller-chosen string, case-sensitive and byte-exact, unique per workspace: two workspaces can each hold their own task for the same value, but a second create for a value already held in the same workspace never makes a second task there. It is validated and trimmed like other free-text fields; a value that is empty after trimming is treated as if the field were omitted.

Every create response from both the MCP tool result and the REST response body always carries two additional fields, whether or not the request included an `external_id`:

- `deduplicated`: `true` when the returned task already existed for that identity, `false` when this call created it.
- `creation_complete`: `false` only when the returned task is an existing one whose own create had not finished when observed and may still be running (it is not proof the other create is still alive; it may have crashed). Every other outcome reports `true`.

<details>
<summary>Reading the four outcomes</summary>

| `deduplicated` | `creation_complete`                                | Meaning                                                                                                                                                                                                                |
| -------------- | -------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `false`        | `true`                                             | This call created the task.                                                                                                                                                                                            |
| `true`         | `true`                                             | An earlier, finished create already holds this identity; that task is returned unchanged, with no new task, agent, or side effect of any kind.                                                                         |
| `true`         | `false`                                            | An earlier create for this identity had not finished when observed and may still be running, or may have crashed. The task is returned as-is; nothing about it is started, modified, or assumed finished.              |
| `false`        | `true`, and `external_id` absent from the response | This call finished creating a task, but another actor released or reused the identity in the narrow window before settlement. The task exists and is otherwise normal; it simply is not holding that identity anymore. |

</details>

**Do not react to `creation_complete: false` by releasing the identity and retrying.** The other create may still be doing required work; releasing it out from under that work can produce two tasks for the same identity. `creation_complete: false` means "ask again later," not "safe to force." An operator who has independently confirmed a create is abandoned (not merely slow) can free its identity with `DELETE /api/v1/workspaces/:workspace_id/tasks/by-external-id?external_id=...`, which returns `204` and leaves the task itself untouched. `GET` the same path to look up the task currently holding an identity, including one still unsettled, without creating anything; it returns `404` when nothing holds it.

Deleting or archiving the task that holds an identity does not carry the identity forward: archiving leaves it in place, but deleting the task frees the identity for reuse by a later create. `external_id` cannot be changed after creation; update requests that include it leave the task's identity untouched. The WebSocket `task.create` action and the plugin host's `Tasks().Create` do not accept `external_id`; use `create_task_kandev` or `POST /api/v1/tasks` for idempotent creates.

### Select repositories when you create a task

`POST /api/v1/tasks` accepts an ordered `repositories` array. Each entry can use
`repository_id`, `base_branch`, `checkout_branch`, `branch_policy_id`,
`pr_number`, and `checkout_options`. Local execution also accepts the fresh
branch fields `fresh_branch`, `new_branch_name`, `confirm_discard`, and
`consented_dirty_files`. Use this form when a repository needs its own settings.

For ID-only selections, send `repository_ids` instead. The server attaches the
listed repositories in the given order, with the same defaults as entries that
contain only `repository_id`.

An empty array skips automatic project sources for a root task. A subtask with
an empty repository list can still inherit its parent's repositories.

Treat an omitted or `null` field as no selection. If neither field contains an
array, a root task can use its project's repository sources and a subtask can
inherit its parent's repositories. If one field contains an array, that array
supplies the selection, subject to subtask inheritance when it is empty.

Send only one of `repositories` or `repository_ids`. If both fields contain
arrays, the server returns HTTP `400` with `creation_rejected: true`, even when
one or both arrays are empty. A malformed ID list or a repository outside the
workspace also rejects task creation.

For normal deletion when workspace inspection fails, `delete_task_kandev`
requires both `discard_worktree_changes: true` and
`allow_unverified_workspace_changes: true`. These flags acknowledge possible
loss of local changes. They do not bypass ownership checks for file removal.
The response reports `cleanup_operation_ids`, `workspace_cleanup_pending`, and
`runtime_stop_pending`. A successful task deletion can have pending cleanup.

For an authorized task deletion, `delete_task_kandev` accepts the optional
`workspace_cleanup` value `delete` (default) or `retain`. Use `retain` to delete
the task and conversation while keeping workspace files and branches, including
when workspace inspection fails. Existing task scope and authorization rules
still apply. The response includes `workspace_cleanup`,
`retention_operation_ids`, and `runtime_stop_pending`. A pending runtime stop
does not mean the task deletion failed. Retained resources remain excluded from
automatic cleanup and can continue to consume disk space or provider capacity.
See [task deletion recovery](tasks-and-workflows.md#delete-a-task-when-its-workspace-cannot-be-checked).

A task session currently registers these tool groups:

| Group                               | Available operations                                                                                                                                                                                                                                               |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Board lookups and task lifecycle    | List workspaces, workflows, workflow steps, tasks, agents, executors, and executor profiles; create, update, move, archive, or delete tasks; halt all live work on a direct child. This mode does not mutate workflows, profiles, or executors.                    |
| Coordination                        | Message a task or targeted session, spawn a named session on the current or another same-workspace task, and read task conversation. See [Agent Communication](agent-communication.md) for delivery semantics, bidirectional reply patterns, and a worked example. |
| User interaction                    | Ask a structured question when the current agent/session supports it.                                                                                                                                                                                              |
| Plans                               | Create, get, update, and delete the current task plan; apply exact edits; list, read, and restore revisions.                                                                                                                                                       |
| Walkthroughs                        | Show, get, and delete the task's code walkthrough.                                                                                                                                                                                                                 |
| Relationships and workspace sources | List related tasks, add a mixed repository/folder source batch to an idle task, use the legacy one-branch tool, and change a repository's diff base.                                                                                                               |
| Workflow signal                     | Signal step completion when an auto-advance step explicitly requires that signal.                                                                                                                                                                                  |

When **Settings → Preferences → Task Behavior → Tasks → Agent-generated task titles** is enabled, a task-mode session for a new task or subtask can receive `set_task_title_kandev`. The setting is on by default. An explicitly saved **off** value stays off.

- The first eligible session to launch claims the handoff and receives the instruction before other work. The task already has a provisional title.
- Use a short, sentence-case title phrase of about six words.
- The tool is not available to ordinary tasks, tasks created while the setting is off, config or Office sessions, or later sessions on the task.
- If a person renames the task first, the owner call returns `title_not_pending`. A non-owner call returns `title_not_owner`. Neither call changes the title.

The same setting applies to ordinary Quick Chat. Quick Chat keeps its agent-and-chat-number label until
the owner receives the first user request, then the owner can set a more useful title. The owner keeps
the title capability while the title is pending, so a later request can retry after an ignored or failed
call. Configuration Chat and Quick Terminal do not expose this capability.

When the owner accepts a generated title, Kandev also updates the names of the task's Kandev-managed
branches from that final title and refreshes the session's branch snapshots. This is evaluated per
repository: a repository opened from an existing checkout branch (including a GitHub PR) is preserved,
as is every Local/Local PC checkout. A branch manually selected before the title call is preserved.
If one managed repository cannot be renamed or its snapshot cannot be persisted, the title remains
accepted and the response reports the successful, preserved, and failed branch outcomes separately.

Task identity is injected for operations that require it. Workspace, parent/subtask, executor, and task-state rules still apply.

GitHub rate coordination is internal to Kandev. The MCP surface does not expose
a standalone rate snapshot tool. Workflow Sync documents the operation-local
details returned when a sync fails because of a GitHub rate limit.

### Provider-scoped review automation tools

Task-mode review automation tools follow the providers attached to the task's
repositories. Kandev computes their union when the session launches or
resumes:

| Attached providers  | Discoverable tools                                                                                                                                                          |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GitHub only         | `get_task_change_requests_kandev`, `manage_task_change_request_kandev`, `update_task_change_request_automation_kandev`, and `report_change_request_auto_fix_outcome_kandev` |
| GitLab only         | `get_task_change_requests_kandev`, `manage_task_change_request_kandev`, and `update_task_change_request_automation_kandev`                                                  |
| GitHub and GitLab   | The four tools above                                                                                                                                                        |
| None or unsupported | None of these change-request tools                                                                                                                                          |

Adding a repository source successfully to an idle task can update the live
session's task MCP tool list after materialization. If live refresh is
temporarily unavailable, the source attachment remains committed and the next
launch or resume reconciles the tool list. Tool discovery only describes the
available surface; backend authorization and task/provider validation remain
authoritative for every call. After an upgrade, rediscover the catalog or resume
the task so cached clients use the shared names. An already-running older
agentctl keeps its old catalog until it resumes on the new runtime.

`spawn_session_kandev` creates a named sibling session on the current task by default and can target another task in the same workspace. The exception is a task that was opened but never started: its [unused prepared session](agent-communication.md#sending-a-message) can be started and returned instead, which makes the primary conversation the spawned one. `message_task_kandev` can address a task's primary session or an explicit session ID: a running agent receives queued input, an idle/created session can be started, and a failed or cancelled session rejects the message.

Without `session_id` the message goes to the task's primary session. If that primary is cancelled or failed, Kandev falls back to the newest session on the task that can still take a message, so a task with a live session stays reachable after its primary was stopped. A session named explicitly by `session_id` is never redirected. When every session is terminal the call fails and names `spawn_session_kandev`, which is the way to give the task a new session.

A same-task message requires the sibling's session ID. Normal messages can cross workspaces when the sender knows the full task ID. Delivery to a running session is queued by default. When a direct child must abandon its current approach and receive replacement work now, its parent should use `message_task_kandev` with `delivery_mode: "interrupt"`; another sender receives a hard error rather than a silent downgrade, and a request that cannot dispatch safely remains queued.

Use `stop_task_kandev` only when the direct child should halt without a replacement prompt. It has no session selector: one call gracefully stops every execution Kandev still observes as live across the child's active sessions, including non-primary sessions. Accepted sessions become `CANCELLED` before runtime teardown is scheduled. `status: "stopped"` confirms logical cancellation and asynchronous teardown, not operating-system process exit; a child with no live execution returns the idempotent `status: "not_running"` without changing task or session state.

After an accepted stop, Kandev attempts to move an unarchived, non-Office task from `IN_PROGRESS` or `SCHEDULING` to `REVIEW`; other task states are preserved. Worktrees, task environments, commits, task records, descendants, and queued messages remain available, and the task can be started again later.

`add_workspace_sources_kandev` accepts the same mixed source batches as the Files panel. It adds sources to an idle task and defaults `task_id` to the current task.

- It can target a same-workspace direct child. Kandev checks the caller's task and session on the backend; the agent cannot set them.
- A `repository` source uses one saved repository ID, local Git path, or remote locator with branch fields. A `folder` source uses a local path and optional display name.
- Repository sources work with Worktree, Local/Local PC, Local Docker, Remote Docker, Kubernetes, SSH, and Sprites. Folder sources work only with Worktree and Local/Local PC.
- The task must be repository-backed and have no active turn or tool call.
- Exact normalized retries are idempotent. Contradictory duplicates, unsupported sources, or failed sources roll back the batch.

`add_branch_to_task_kandev` adds one repository and branch during an active turn on host Worktree and Local executors:

- It creates a sibling worktree, makes its parent the Files root, and rescans without restarting the agent or workspace processes.
- Pass `worktree_path` to attach a linked Git worktree the agent already created inside the task workspace. Kandev validates the path, repository, and branch, attaches it in place, and never moves, recreates, or rewrites it. The response adds `adopted: true` and `already_attached: true` when an existing root is reused.
- A `worktree_path` report on a Docker, SSH, Kubernetes, or Sprites executor is rejected with an actionable error. Detection never adopts paths outside the task workspace root, foreign repositories, submodules, detached `HEAD`, or a path the user removed from the task.
- The response includes `worktree_path`, `task_workspace_path`, and `agent_cwd_changed: false`. Deferred pre-launch materialization omits both paths.
- The running agent keeps its original working directory. Repository-relative chat links emitted before or after attachment therefore continue to open the original checkout under the new Files root. Explicit source prefixes such as `master/docs/guide.md` are preserved, and Kandev never searches sibling repositories for a duplicate filename.
- The original repository stays a separate worktree, so Git does not report the sibling as embedded or untracked files.
- Use `add_workspace_sources_kandev` for mixed source batches on an idle task. `update_repository_base_branch_kandev` changes Kandev's diff base, not a pull request's target.

For eligible Local and Worktree tasks, source attachment can recreate a missing
provider clone at its exact current workspace-managed destination. Live branch
attachment supports this recovery on Worktree tasks. A valid managed clone is
reused. Explicit local repositories retain their own paths, including when they
carry provider metadata; a missing local folder is not replaced by a clone.

A missing older managed clone requires explicit re-import. For a built-in
provider, an authorized caller can create a separate registration with
`POST /api/v1/workspaces/:id/repositories`: give it a new display name,
`source_type: "provider"`, the same provider/host/owner/name, and no `local_path`.
Select the returned repository ID for the new attachment. Keep the old
registration for its existing tasks; this operation does not migrate their
worktrees or recreate the old clone path. Invalid origins, foreign paths,
unverifiable Git metadata and failed verified-path persistence reject the
attachment. A verified shared clone may remain after a later task attachment
failure so a retry can reuse it.

A backend hosted in Docker uses its server filesystem for Local/Worktree tasks.
That is different from a task using a Docker executor, which retains executor-side
repository materialization. This recovery does not change remote executor routes.

The HTTP equivalent is `POST /api/v1/tasks/:id/workspace-sources`, with `{ "sources": [...] }`. An exact normalized retry succeeds as a no-op. It returns `400` for invalid input, `404` for a missing task/source outside the workspace, `409` for contradictory duplicates or an active task, and `422` when materialization or executor capability fails. Successful adoption publishes `task.updated` and `session.workspace_sources.updated`; clients should refresh their Files and repository state from those updates.

`step_complete_kandev` is registered and discoverable in every task-mode session, and in Office sessions per ADR 0015. Kandev includes its completion instruction, and acts on its signal, only on steps whose auto-advance action explicitly requires that signal: on Kanban boards this is opt-in per step, while office-default's `work` step ships with the requirement on. A user message arriving before transition can cancel that automatic move.

Set `review_request: true` to offer independent review on the next step.
The default is `false`. An offer leaves the destination's completion rules
unchanged. An agent verdict records review evidence. It cannot satisfy a
required human approval or advance the task on its own.

For a routed workflow entry, only the conversation selected to execute the
current step can submit a new completion signal. Other conversations can still
send findings to that owner, but their own signal is rejected before it changes
the owner's claim or handoff. Send findings to the selected conversation and
end your turn. If the entry has no verified owner yet, ask the user to retry
routing or move the task manually.

The tool result separates acceptance from movement. `accepted: true` with a `pending` outcome means the signal is durably recorded. It does not prove that a transition committed, that the task entered the workflow step named Review, or that a reviewer received the handoff. A committed result includes the exact `transition` ledger and destination. A duplicate returns `already_signaled` with the retained `signal_id`, `source`, `outcome`, `transition` when one exists, and a `current` snapshot of the task route.

If an agent resumes itself after background work finishes, its new output turn can signal completion for the workflow entry in which that turn started. A later turn in the same entry can replace an unconsumed earlier signal with its own summary and handoff. An older turn stays tied to its original entry, including when the task leaves and returns to the same step. A native verification turn without another completion call leaves the accepted handoff unchanged.

When the response says that the workflow step or entry changed, the calling turn is stale. A step-change error identifies the launch and current steps. Retrying the same stale turn cannot recover. End the turn and have the user resume the session, then complete the current step and call the tool from the fresh turn. A normal manual workflow move remains available to an operator after verifying the work and destination. This recovery path does not grant an agent automatic move authority.

Older turns or pending completion signals created without workflow-entry evidence are not backfilled. If completion cannot resolve the calling turn, have the user start a fresh turn in the current step before signaling again.

When `create_task_kandev.repository_url` is a canonical GitHub pull request URL or a GitLab merge request URL on the configured host, Kandev resolves the contribution before creating the task. The contribution must still be open, have a valid source branch and head commit, and permit the target project to contribute; Kandev keeps the target repository as `origin`, fetches the exact source commit, and routes commits to the contributor's existing source branch. The existing pull request or merge request is associated with the task and reused for later changes, so Kandev does not open a duplicate. Provider-authored title, description, comments, and diff content are not copied into trusted task context. Configure the task's Git credentials as described in [task Git credentials](integrations.md#choose-task-git-credentials); Kandev runs a write preflight before starting the agent.

The task server runs inside agentctl's local runtime boundary. Its MCP routes do not use a separate bearer token. Do not expose agentctl ports; rely on the executor's process/network isolation and Kandev's session scoping.

### Transfer a task between workspaces

`transfer_task_kandev` moves one existing task identity across workspaces without stopping its running session or recreating its task data. It is available to configuration and external human clients, plus a server-attested Office CEO session. Regular Kanban agents and automation coordinators do not receive it.

The request must bind the exact source workspace, workflow, lane, and current `updated_at` generation. It also supplies the destination workspace and workflow, either a stable destination lane ID or one unique exact lane name, a unique `idempotency_key`, and `preservation_policy: "preserve-task-identity-v1"`. Source and destination workspaces must have the same owner. The destination lane must have the same inherited workflow prompt, effective agent, events, participant slate, completion behavior, and capacity policy as the source lane; its name may differ, in the same or another workflow.

Kandev transfers the task UUID atomically and preserves its sessions and active turn, task environments and worktrees, repositories and branches, plans and messages, parent/dependency relations, pull-request associations, status summaries, pending move state, and history. Workspace-owned projections are rebound in the same transaction. For an authorized Office transfer, the CEO runner seat maps to the destination workspace's unique active CEO while any live session continues unchanged; a coordinator may map only its own runner seat. Other workspace-scoped participant profiles, incompatible labels, workspace groups, Office projects or tree holds without a destination mapping, active cleanup, ambiguous lane mapping, a full destination lane, stale placement, or stale generation fail closed without moving the task.

Every attempt writes a redacted audit row. A successful receipt includes the operation ID, source and destination placement, committed task generation, step-transition ID, session census, preservation counts and digest, idempotency key, and policy. It never contains prompts, message bodies, secrets, or repository credentials. An exact retry by the bound actor and session returns the stored receipt after current task and destination-workspace access is confirmed; it does not depend on mutable workflow or lane configuration. Reusing the key for a changed request or actor returns a conflict. Destination-bound Office authorization is replay-only and cannot create a fresh transfer.

Configuration access is derived from the calling session's stored purpose. Office CEO authority requires an enabled, active profile. Lane equivalence also checks session start/end policy, session target, completion on entry, and the unclassified fallback veto. Step references inside step actions and session targets compare by the referenced step's name, so copies of the same workflow template match. An unmapped workspace-owned record blocks its task's transfer; empty tables and records for other tasks do not. After a denied or failed attempt, that caller must supply a fresh idempotency key.

A busy PostgreSQL transfer reservation returns a conflict and leaves the task
unchanged. This can happen while another task's related rows are being written.
After that operation finishes, manually retry the same unchanged request and
idempotency key. Kandev does not automatically retry this conflict. Denied or
failed attempts still require a fresh key as described above.

Every caller also needs permission to edit tasks in the task's current workspace and in the destination workspace, including for a replay. People can make the same audited move from the Web UI with **Move to** > **Different workspace...**; see [Move a task to another workspace](tasks-and-workflows.md#move-a-task-to-another-workspace). MCP errors stay generic and do not reveal whether a task exists.

The database migration is additive. Rolling back the application binary leaves transfer receipts and audit rows intact for a later upgrade; do not drop the transfer ledger tables during an application rollback.

<details>
<summary>Office MCP and runtime CLI</summary>

## Office MCP and runtime CLI

Office runs use a smaller MCP surface than regular task-mode sessions. Core registers the required Office tools below; `show_rich_output_kandev` belongs to the optional Rich Output package, which is on by default. See [Built-in MCP packages](builtin-mcp-packages.md).

- `ask_user_question_kandev`;
- `create_task_plan_kandev`, `get_task_plan_kandev`, `update_task_plan_kandev`, and `delete_task_plan_kandev`;
- `edit_task_plan_kandev`, `list_task_plan_revisions_kandev`, `get_task_plan_revision_kandev`, and `restore_task_plan_revision_kandev`;
- `list_related_tasks_kandev`;
- `list_task_documents_kandev`, `get_task_document_kandev`, and `write_task_document_kandev`;
- `show_rich_output_kandev`;
- `transfer_task_kandev` is available only to a server-attested Office CEO session. It applies the atomic, audited transfer contract above.
- `step_complete_kandev`, per ADR 0015: Kandev includes its completion instruction, and acts on its signal, only on Office steps whose auto-advance action explicitly requires that signal (office-default's `work` step is one such step).

These tools cover human questions, the current task plan, plan edits and recovery, related-task discovery, task documents, the restricted transfer operation, and the step-completion signal. GitHub rate coordination stays internal, with operation-local details documented by features such as [Workflow Sync](workflow-sync.md). Office state changes use the injected `$KANDEV_CLI kandev ...` commands instead. An Office agent should not search for additional Kandev MCP tools: Kanban/configuration tools are task-mode only and are not registered in Office mode.

### Runtime credentials

Kandev injects `$KANDEV_CLI`, `KANDEV_API_URL`, and `KANDEV_API_KEY` when the
Office scheduler starts an Office run. The API key is a short-lived, scoped
runtime token; it is not a personal access token or a value to create, copy,
or persist in configuration. The run also receives its agent, workspace, task,
and run identifiers automatically, and the launch context is bound to that
task.

If `agentctl kandev ...` reports that `KANDEV_API_URL` or `KANDEV_API_KEY` is
missing, do not set either variable yourself. A regular task session should use
its injected Kandev MCP tools. An Office-owned task must be started or woken
through Office so the scheduler can supply its signed runtime context.

Reviewers and approvers record a workflow-step verdict through the task-bound
runtime CLI. The command accepts only `approved` or `rejected` and requires a
non-empty reason:

```bash
$KANDEV_CLI kandev task decision --decision approved --reason "..."
```

The runtime derives the task, session, and agent identity from the signed run
context. A repeated decision supersedes the earlier decision for that
participant and step. Comments and approval-inbox commands do not record a
workflow-step verdict.

An Office run can inspect the projects in its current workspace:

```bash
$KANDEV_CLI kandev projects list
```

An agent with the `can_create_projects` permission can create a project. CEO agents receive this permission by default; other roles do not unless it is explicitly granted. `--name` is required, and `--repository` can be repeated for every repository URL or local path owned by the project:

```bash
$KANDEV_CLI kandev projects create \
  --name "Payments" \
  --description "Payment services and checkout" \
  --repository "https://github.com/acme/payments" \
  --repository "/workspace/checkout"
```

The optional project flags are `--lead-agent-profile-id`, `--color`, `--budget-cents`, and `--executor-config`.

Use the returned project ID when creating work in that project:

```bash
$KANDEV_CLI kandev task create \
  --title "Add payment retry policy" \
  --project "$PROJECT_ID" \
  --assignee "$AGENT_ID"
```

`task create` also accepts two relation flags:

- `--blocked-by ID,ID` makes the new task wait for the listed tasks. Each one must be the run's own task, a task in the run's scope, or a task the run's task can read (the run task's ancestors, descendants, siblings, or blockers). Anything else is refused without revealing whether the task exists. Blockers can only be declared on the task being created.
- `--workspace-mode new_workspace` gives the new task its own workspace and worktree. `inherit_parent` (valid only with `--parent`) shares the parent's. Omit the flag to keep the default: a subtask shares its parent's workspace.

`--priority`, `--workspace-group-id`, `--default-child-workspace`, and `--default-child-ordering` are not available to Office runs.

Project list and create operations are forced to the workspace in the validated Office run token; the agent cannot select another workspace in these commands. Office runs cannot create or administer workspaces. Create additional workspaces through Kandev's user-facing setup and settings surfaces.

An Office run can read tasks in its signed workspace with:

```bash
$KANDEV_CLI kandev tasks list
```

The command supports repeatable `--status` and `--priority` filters, plus
`--assignee`, `--project`, `--sort`, `--order`, `--limit`, `--cursor`,
`--cursor-id`, and `--include-system`. Use `--cursor` and `--cursor-id`
together to continue a page walk. The workspace comes from the short-lived
runtime token, so `KANDEV_WORKSPACE_ID` is not required for this command.
Taskless launch and session creation remain separate Office scheduler work.

</details>

<details>
<summary>Profile and executor MCP</summary>

## Profile and executor MCP

An agent profile can add `stdio`, `http`, `sse`, or `streamable_http` servers when that agent supports MCP. Kandev injects its [built-in packages](builtin-mcp-packages.md) separately. Their native server names, including `kandev`, are reserved and cannot be replaced by profile entries.

Stdio normally starts per session and cannot be shared. Network servers can be shared or per-session. The executor's MCP policy can deny transports/server names, rewrite URLs, or inject environment. See [Agents and profiles](agents-and-profiles.md) for configuration, secret handling, and failure behavior.

### Inspect one running session

Open the **MCP servers** explorer with the button beside the chat composer. The
explorer shows attachment status for the current session and execution. On
desktop, it opens a wide dialog. On touch devices, it opens a full-height
drawer.

The explorer has server, tool-list, and tool-detail levels. On desktop, the
server list stays visible beside the active level. On touch devices, select a
server to open its tool list. Select **Back to servers** to return.

Select a native package server after it serves `tools/list`. The tool list is sorted and
scrolls independently from the explorer header. Each row shows the tool name
and an estimated token value. Select a tool to open its description and
arguments. Select **Back to tools** to return to the same list position.

The tool page shows common object properties as argument rows. It also shows
plain JSON for nested or composed schemas. A tool without an input schema shows
**No arguments**. A schema that exceeds a storage limit shows **Schema too
large to display**.

Kandev stores at most 64 KiB for one input schema and 512 KiB for all schemas
in one catalog. It stores at most 128 tools and 1,024 UTF-8 bytes for each
description. Notices identify truncated catalogs or schemas.

The `~N tokens` value uses `o200k_base` on the complete compact MCP tool JSON.
It is an estimate, not a provider context count or billing count. The agent can
use a different tokenizer or tool-loading format.

A profile server can show **Delivered, connection unverified**. That server
connects directly to the agent, so Kandev cannot inspect its `tools/list`
result, descriptions, schemas, or token estimates. The explorer still shows
safe status metadata. The built-in Kandev server becomes **Connected** after
protocol acceptance, either legacy MCP initialize or an accepted modern
request. It becomes **Active** after it serves `tools/list`. Missing
observation is not a failure. Delivered and unobserved rows use neutral styling.
A configured name alone stays **Unknown**; another server's active report
does not establish delivery. Saved-change notices remain independent of these
connection states. Red appears only for an explicit sanitized error.

The report is per Kandev session and execution. It stores only bounded,
sanitized attachment facts. It does not store MCP headers, environment values,
tool arguments or results, raw ACP frames, or agent output.

</details>

<details>
<summary>External MCP</summary>

## External MCP

Open **Settings > External MCP** (`/settings/external-mcp`) for client-specific snippets for Claude Code, Cursor, Codex, Auggie, OpenCode, and GitHub Copilot CLI.

The recommended Streamable HTTP endpoint is:

```text
http://127.0.0.1:<backend-port>/mcp
```

SSE compatibility uses `/mcp/sse` with messages sent to `/mcp/message`. A reverse proxy must support long-lived streaming connections.

### MCP protocol versions

The `/mcp` endpoint supports protocol negotiation for modern and legacy clients.

- Modern clients can select `2026-07-28` with `server/discover`, or send a direct request with the modern request metadata.
- Legacy clients use `initialize` and can negotiate `2025-11-25`, `2025-06-18`, `2025-03-26`, or `2024-11-05`.
- Modern requests are stateless. They do not use `Mcp-Session-Id`.
- SSE remains a legacy transport. Use `/mcp` when the client supports `2026-07-28`.

Automatic client negotiation depends on the client SDK. Some clients need an explicit option to enable discovery. Kandev does not enable modern protocol use for every client by default.

For valid notifications with no `id` and no `params._meta`, Kandev can use a supported
modern protocol header to supply the missing version metadata. Accepted
notifications return HTTP 202 with no body. This accommodates roots-change
notifications sent when a client restores a conversation.

Tool requests still require their normal metadata. Explicitly supplied metadata,
duplicate JSON members, and noncanonical field spellings retain SDK validation.

New managed agentctl instances negotiate helper-scoped native MCP routes during creation. Core routes use `/i/<helper-id>/mcp`, `/i/<helper-id>/sse`, and `/i/<helper-id>/message`; optional built-in package routes add `/packages/<package-id>` after the transport path. Older helpers that omit this mode continue to use the bare agentctl routes. The external server keeps `/mcp`, `/mcp/sse`, and `/mcp/message`.

### Configured third-party MCP servers

Kandev delivers configured third-party MCP server definitions directly to the agent. The agent and each third-party server negotiate their own protocol and authentication.

Kandev does not upgrade or proxy configured third-party MCP servers. Their supported versions depend on the agent, client, and server.

This compatibility work does not add MCP Tasks, new OAuth behavior, or third-party MCP proxying.

External MCP exposes tools in these groups:

- workspace/workflow configuration: list workspaces, workflows, repositories, and workflow steps; create, update, delete, import, or export workflows; create, update, delete, or reorder steps;
- agents and profiles: list/update agents; create/delete profiles; list/update profiles; get/update profile MCP configuration;
- executors: list executors and profiles; create, update, or delete executor profiles;
- saved prompts: list prompt summaries without content or read one prompt by its exact, case-sensitive name; create new prompts or update custom prompts that allow agent edits;
- agent-accessible settings: search setting definitions, describe a field, list authorized resource targets, read saved values, and update declared values through one compact contract;
- tasks: list, create, move, delete, archive, update task fields and state, and change task priority; list a task's sessions; read task conversation; send a user follow-up to an exact session, confirm its acceptance, and stop one observed turn; discover or answer pending clarification questions; and discover or resolve live agent permission requests.

### Set task priority through MCP

`create_task_kandev` accepts the optional `priority` values `critical`, `high`,
`medium`, and `low`. If you omit it, Kandev uses `medium`, including for a
subtask whose parent has a different priority.

External MCP, task MCP, and automation MCP expose `update_task_kandev`. Send
`task_id` and `priority` to change priority without changing task state:

```json
{ "task_id": "task-uuid", "priority": "high" }
```

The update field accepts the same four exact values. Omit `priority` to leave
the stored value unchanged. Empty, padded, uppercase, and unknown values are
rejected. External updates use the authenticated caller's existing workspace
permissions.

If a `create_task_kandev` retry uses an `external_id` that already belongs to a
task, Kandev returns that task with its current priority. A later priority in
the retry does not change it. Call `update_task_kandev` to revise the task.
Configuration MCP keeps its state-only task update, and Office task sessions do
not receive the generic task update tool.

### Agent-accessible settings

External and task-scoped agents can use the same compact settings tools:

```text
search_settings_kandev
describe_setting_kandev
list_settings_resources_kandev
get_settings_kandev
update_settings_kandev
```

Search returns metadata only. Use `describe_setting_kandev` for the schema,
target rules, authority, replacement behavior, and recovery guidance for one
field. Use `list_settings_resources_kandev` when a field needs an exact
workspace, repository, profile, task, or integration target. Then pass one
target and the declared field paths to `get_settings_kandev` or
`update_settings_kandev`.

The backend validates every target and change against the owning domain. Writes
keep the existing domain authorization, reference checks, atomicity, events,
and cache behavior. Saved credential values are not returned. Secret-bearing
fields return redacted values or safe references, and credential enrollment,
deployment-owned configuration, plugin-owned settings, client-local state,
and lifecycle actions remain on their existing explicit surfaces.

The compact envelope is stable as domains grow. Agents should discover fields
at runtime instead of assuming that a domain's full schema is present in the
tool definition. Existing lifecycle tools and compatibility MCP tools remain
available where documented.

Repository clone URLs use the same tools. Read the saved value with
`get_settings_kandev`, then preview one replacement without writing:

```json
{
  "target": {
    "resource_type": "repository",
    "resource_id": "repository-id",
    "workspace_id": "workspace-id"
  },
  "changes": { "remote_url": "git@github.com:acme/widget.git" },
  "options": { "validate_only": true }
}
```

The result carries a `validation` object with the saved and effective URLs,
provider identity, and `validation_scope`. Repeat the same call without
`options`, or with `"validate_only": false`, to commit the change. A committed
update republishes `settings.remote_url` and a `repository.updated` event. With
`validate_only` set to `true`, the option accepts only a repository target with
exactly one `remote_url` change. With `validate_only` set to `false`, ordinary
repository settings updates and combined URL/settings or binding writes remain
available. Unknown options, non-boolean values, mixed preview changes, and null
or blank URLs are rejected without a write.

Built-in GitHub, GitLab, and Azure DevOps providers verify the credential-free
locator against the saved provider, host, namespace or project, and repository
name. An active plugin provider must instead return its exact HTTPS clone URL
and matching immutable descriptor. The preview is advisory: every update repeats
validation. The repair changes registration data only. It does not rewrite an
existing checkout or restart a task. See
[Repair a registered clone URL](git-operations.md#repair-a-registered-clone-url).

`export_workflow_kandev` takes `workflow_id` and returns one version 2
`kandev_workflow` JSON document with explicit step completion booleans. It omits
instance IDs and timestamps. Pass its JSON text unchanged as `document` to
`import_workflow_kandev` when it is within the existing 1 MiB import limit.
Version 1 documents remain accepted for compatibility.

### Read a saved prompt

Use `list_shared_prompts_kandev` without arguments to discover saved prompt names. The result
contains summaries only, so it does not include prompt content:

```json
{
  "shared_prompts": [
    {
      "name": "code-review",
      "builtin": true,
      "allow_agent_edits": false,
      "content_bytes": 1234
    }
  ],
  "total": 1
}
```

Use `get_shared_prompt_kandev` with one saved prompt name to read its full content:

```json
{ "name": "code-review" }
```

Names are case-sensitive. Kandev trims surrounding whitespace before lookup. The result contains
`name`, `content`, `builtin`, `allow_agent_edits`, `content_bytes`, `created_at`, and `updated_at`; it does not expose the
internal prompt ID. An empty or unknown name returns an error without prompt content. These tools
only read saved prompts and do not expand `@name` references.

### Create or update a saved prompt

Configuration and external MCP clients expose `create_shared_prompt_kandev` and
`update_shared_prompt_kandev`. Both require `org.config.manage` and accept:

```json
{ "name": "review-policy", "content": "Check correctness and test coverage." }
```

Creation fails if the exact name already exists. Update replaces the full content
of an existing, case-sensitive name and cannot rename it. Names allow up to 512
UTF-8 bytes, content up to 1 MiB; surrounding whitespace is trimmed. Success
returns the same saved-prompt fields as `get_shared_prompt_kandev`.

**Built-in prompts cannot be changed by agents.** Every custom prompt can be
updated through the existing authorized MCP write tools, including prompts
created in Settings and prompts that were previously marked as protected. The
`allow_agent_edits` response field remains for compatibility: it is `true` for
custom prompts and `false` for built-ins. It does not control a stored permission.
Generic `update_settings_kandev` writes can change custom prompt names and
content, but cannot change agent-edit eligibility.

Configuration assistants should create or update a shared prompt only when the
operator explicitly requests or agrees to the change. The backend does not
verify that request or agreement. Authorized prompt writes require
`org.config.manage`. Read the saved prompt back after writing it. Apply requested
shared prompt changes before changing workflow steps that inject them, then read
back both the prompts and steps. Successful writes refresh open prompt settings
pages and affect future `@name` expansions. They preserve unsaved editor drafts
and do not rewrite instructions already captured by a running turn.
There is no shared-prompt deletion tool.

### Transfer saved prompts

`export_shared_prompts_kandev` and `import_shared_prompts_kandev` move saved
prompts between installations as one portable `kandev_prompts` document. The
same document and rules back the prompts page's **Export all** and **Import**
actions; see [Prompt Sync](prompt-sync.md#import-and-export).

`export_shared_prompts_kandev` is read-only. Without arguments it returns every
saved prompt as JSON text, built-ins first and then by name. With an optional
`names` array of exact prompt names it returns only those prompts in list
order; surrounding whitespace in names is ignored, and an unknown name fails
the call with no document.

`import_shared_prompts_kandev` requires `org.config.manage` and takes a
required `document` string: the YAML or JSON envelope produced by the export
tool. It validates the whole document before creating anything, creates each
new name as a manual prompt, and skips names that already exist without
changing them. It returns the `created` and `skipped` names. A document that
is invalid, contains two entries with the same name, or would exceed the
2,000-prompt list limit is rejected with an error and creates nothing.

### Answer a pending clarification question

Use `list_pending_questions_kandev` when an external client needs to discover clarification
questions an agent is blocked on. All arguments are optional: `workspace_id` scopes the results,
`created_since` (RFC3339) filters by age, and `cursor`/`limit` (default 50, capped at 200) page
through results oldest-first.

```json
{
  "workspace_id": "optional-workspace-uuid",
  "created_since": "2026-08-01T00:00:00Z",
  "limit": 50
}
```

Each returned bundle carries `pending_id`, `task_id`, `session_id`, `created_at`, `age_seconds`,
`context`, and an ordered `questions` array; each question carries `question_id`, `title`,
`prompt`, `status`, and its `options` (`option_id`, `label`, `description`).

The bundle's `pending_id` is the durable identity of the visible question group. If the request
carrying an `ask_user_question_kandev` call is interrupted or times out while the call is waiting,
the question remains durably recorded. It stays visible and answerable while its bundle belongs to
the session's current turn and the session is non-terminal. When the agent re-sends the same
JSON-RPC request (same request id, normalized questions, and context) within the same MCP session,
Kandev maps the retry to the bundle its interrupted call created: no second question is published,
the bundle is marked attached again if the interruption had detached it, and a previously recorded
answer, rejection, or cancellation is reconciled instead of opening another wait. Reusing a
completed request id for different question content creates a new bundle. A superseded bundle or a
bundle on a completed, failed, or cancelled session is reported as no longer active.

Registration and answer delivery use one atomic handoff. If an answer commits during retry
reconciliation, it either reaches the re-registered tool waiter or continues through detached
delivery, never both. When detached delivery won first, the retry reports that delivery is already
in progress instead of returning a duplicate tool response. A new MCP session (for example after a
stdio agent restarts or a client drops its `Mcp-Session-Id`) starts fresh: a re-sent request id is a
new question there. A call with a new request id creates a distinct bundle, even when its questions
match an existing pending bundle. Calls without a transport retry identity retain the existing
pending-question deduplication behavior.

A provisional answer marked delivery-pending is not a confirmed outcome. An exact retry joins the
live delivery confirmation and returns only after persistence and the local watchdog notifier
complete. If confirmation fails, the retry reports an error and the bundle is restored when safe.

After the person answers, pass the bundle's `pending_id` plus one entry per question to
`answer_question_kandev`:

```json
{
  "pending_id": "bundle-uuid",
  "answers": [
    { "question_id": "q1", "selected_options": ["opt-a"], "custom_text": "" }
  ]
}
```

Pass `rejected: true` with an optional `reason` instead of `answers` to decline the whole bundle.
Exactly one caller wins a bundle: a losing call (including a REST submission racing this tool)
returns `claimed: false` with the winner's own recorded answer, not an error, so a caller can
always tell whether its answer landed. A `pending_id` that is no longer active with no winner
returns an error naming that state.

### Resolve a live agent permission request

Use `list_pending_agent_permissions_kandev` when an external client needs to show a person the
permission prompts currently blocking a task. `task_id` is required; `session_id` is optional and
must belong to that task. An authorized task with no live request returns an empty list. Each item
contains the exact task, session, request-generation, provider-pending, and tool-call identities;
creation time and status; an allowlisted action projection; and the provider's ordered option IDs,
names, and kinds.

```json
{
  "task_id": "task-uuid",
  "session_id": "optional-session-uuid"
}
```

Command text and working directory are included when safe. File contents, diffs, environment
values, headers, raw MCP arguments, provider-specific fields, and option metadata are omitted.
Credential-like values in presentation text are redacted, and the action reports whether its
returned text changed.

After the person chooses one listed option, pass the returned identities unchanged to
`resolve_agent_permission_kandev`:

```json
{
  "task_id": "task-uuid",
  "session_id": "session-uuid",
  "request_id": "kandev-request-uuid",
  "pending_id": "provider-pending-id",
  "option_id": "allow-once"
}
```

The mutation cannot accept a command, edited tool arguments, cancellation flag, or synthesized
option. To deny an action, select an original `reject_once` or `reject_always` option. Kandev
authorizes the task/session pair, records a durable audit claim, and only then delivers that exact
option to the current live provider request. A concurrent, replayed, withdrawn, expired, or
replaced request fails with a stable permission error and never acts on a newer request. The audit
records the resolving user, actor kind, source, option identity, time, and result, but never the PAT
record ID, credential, command environment, headers, or raw MCP arguments.

Live agentctl state is authoritative for whether a request can still be answered. Persisted message
audit is authoritative for history and replay prevention, but Kandev never reconstructs an
actionable request from message history after its execution is gone. These tools cover structured
agent command/tool permission prompts, not Office approvals or clarification questions.

In external mode, `create_task_kandev` has no current task and does not accept the `parent_id: "self"` shorthand. Its registered top-level contract asks for a repository ID, repository URL (including a supported GitHub pull request or GitLab merge request URL), or local path; workspace and workflow resolve automatically only when unambiguous. The current handler can nevertheless accept an omitted repository and create repo-less work, which is a contract/implementation mismatch rather than a supported equivalent of the regular UI's **None** option. Supply an explicit repository locator for portable clients. A resolvable agent profile is required even with `start_agent: false`; otherwise `start_agent` defaults to true. To create a subtask, pass the full ID of an existing parent.

`create_task_kandev` accepts task titles up to 60 characters. Use a concise, few-word title and put the implementation context in `description`; longer titles are rejected as validation errors.

External mode has no live Kandev session, so it does not expose session-bound peer messaging (`message_task_kandev`), task-wide stop (`stop_task_kandev`), task-scoped questions, plans, walkthroughs, sibling-session spawning, branch operations, or step-completion signals. The external `send_task_message_kandev`, `get_task_message_status_kandev`, and `stop_task_session_kandev` tools act as the authenticated user instead. Some external tools can delete or materially reconfigure data; review the client's tool approvals.

### Continue a task from an external client

Both `/mcp` and the legacy `/mcp/sse` transport expose the same conversation tools.

1. Call `list_task_sessions_kandev` with `task_id`. Each session includes `session_id` and `session_incarnation_id`. Keep both; they identify one session row even if its text ID is later reused.
2. Optionally call `get_task_conversation_kandev` with `task_id`, `session_id`, and `include_active_turn: true`. The response includes `active_turn_id` only while that session has an active turn. Keep the `cursor` value for polling.
3. Call `send_task_message_kandev` with `task_id`, `session_id`, `session_incarnation_id`, `content`, and a caller-generated UUID `client_message_id`.

```json
{
  "task_id": "task-uuid",
  "session_id": "session-uuid",
  "session_incarnation_id": "incarnation-uuid",
  "content": "Also add a regression test.",
  "client_message_id": "11111111-2222-4333-8444-555555555555",
  "delivery_mode": "queued"
}
```

`delivery_mode` defaults to `queued`. A busy session keeps the message in its user queue and follows the session's normal Auto-run and capacity policy. An idle, promptable session with an empty queue may dispatch it immediately. To replace an observed turn, pass `delivery_mode: "interrupt"` and the `active_turn_id` as `expected_turn_id`; the follow-up is admitted first and remains queued if the turn changed or dispatch must wait.

4. Poll `get_task_conversation_kandev` with `after` set to the previous `cursor` value to read the delivered user message and the reply.

If a send response is lost, call `get_task_message_status_kandev` with the same task, session, incarnation, and `client_message_id`. `status: "accepted"` with a `queue_entry_id` confirms admission. `status: "not_found"` means this caller has no receipt for that identity. A receipt confirms acceptance, not provider delivery or a reply; only the transcript shows those. Retrying with the same `client_message_id` returns the original admission. Changing `content`, `delivery_mode`, or `expected_turn_id` under that ID returns `CONFLICT`.

5. To stop one observed turn without sending a message, call `stop_task_session_kandev` with the same task, session, incarnation, and `expected_turn_id`. A stale turn or an overlapping cancellation returns `CONFLICT` and leaves a successor turn alone. A successful stop ends only that turn; the session stays available under its normal lifecycle.

A client must rediscover the session and active turn after replacement. Use `list_task_sessions_kandev` and `get_task_conversation_kandev` before targeting a new incarnation or turn.

</details>

### External MCP security boundary

The `/mcp`, `/mcp/sse`, and `/mcp/message` routes are mounted through
`externalMCPAuthMiddleware`. With authentication disabled, they remain open for
the current single-user behavior. When authentication is enabled, external
clients must provide a personal access token; an already-authenticated browser
session may also pass the same middleware. This is separate from task-mode MCP,
which runs inside the agentctl session boundary.

Permission discovery and resolution use the same task ownership checks as other task reads. A PAT
has only its owning user's scope; administrator role does not grant access to another user's
workspace. Unknown and unauthorized task/session IDs return the same not-found result.

- Bind the backend to loopback for a local single-user install.
- For remote use, place the whole backend behind a VPN, firewall, or authenticated TLS reverse proxy.
- Do not publish the MCP routes or backend port directly to the internet.
- Ensure the proxy protects both Streamable HTTP and SSE/message paths and permits long-lived requests.
- Scope integration, Git, and agent credentials for the damage an unattended client could cause.

## Troubleshooting

- **No scheduled run:** confirm the cron expression is valid five-field or `@`-shorthand text and the automation/trigger is enabled; a schedule fires at its next occurrence after creation or after its expression or effective timezone changes, not immediately.
- **No GitHub push or CI runs:** connect a workspace GitHub App whose installation is subscribed to `push`/`check_run` events, reinstall a pre-existing App so it receives them, and select explicit repositories (an empty repository list is not evaluated).
- **Scheduled run happened as well as a PR run:** clear the schedule expression. The two stored triggers fire independently.
- **No GitHub PR runs:** connect GitHub and select explicit repositories; **All repos** currently evaluates none.
- **Run fails before a task starts:** select valid non-passthrough agent and non-local executor profiles, and add/select a repository.
- **Run fails on permission:** an automation run cannot answer prompts. Use a safely constrained profile that does not require one, or reply to the run afterward and let the agent continue.
- **Webhook rejected or data is incomplete:** check the exact automation ID, `X-Webhook-Secret` header, and enabled automation/trigger. Bodies over 1 MiB are rejected with `413`; inspect the configured JSON pointers and retained trigger data for missing fields.
- **Missing template data:** inspect run trigger data and the dot path; unresolved placeholders are intentionally removed.
- **Task MCP tool missing:** confirm this is a Kandev task session, the agent supports the injection strategy, and the operation belongs to task rather than external mode.
- **One agent did not load MCP tools:** inspect that session's toolbar report. A delivered/unverified row is evidence that ACP or passthrough configuration reached the agent, not proof that the agent contacted the server. For deeper developer investigation, run `acpdbg mcp-probe` against the agent and inspect its JSONL.
- **External client cannot stream:** verify the base backend URL and configure the reverse proxy for both the selected MCP transport and long-lived requests.

Related: [Tasks and workflows](tasks-and-workflows.md), [Coordination](coordination.md), [Agents and profiles](agents-and-profiles.md), and [Integrations](integrations.md).

## Plugin webhooks

Plugins with automation adapters add their own provider group under **Add
Condition**. Choose a condition, configure its repository and filters, and save
the automation. Expand the condition and select **Configure webhook**, then copy
its URL and use **Reveal secret** to obtain the signing secret for the provider's
webhook settings. Keep both the automation and condition enabled.

Save filter changes before configuring the binding again. After **Rotate secret**,
update the provider's webhook secret. **Revoke webhook** removes the binding URL;
configuring it again creates a new URL. **Refresh deliveries** shows receipt
outcomes and links to the task when one exists. A 202 response means Kandev stored
the delivery; it does not mean the agent has finished or started successfully.
The original generic **Webhook** condition continues to use `X-Webhook-Secret`.
