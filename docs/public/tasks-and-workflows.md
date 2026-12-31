---
title: "Tasks and Workflows"
description: "Create scoped tasks, configure workflow behavior, use plans, and manage the task lifecycle."
---

# Tasks and Workflows

A task is the work to deliver. A workflow is the sequence of steps it follows. Use a task for the outcome and a workflow for the review process.

## Quick path

1. Add a repository to a workspace.
2. Create a task with a clear outcome, a compatible agent, and an executor.
3. Start the agent, review its changes, and move the task through the human gate.

![Task journey from workspace scope to task definition, agent session, human review, and a completed workflow position.](../screenshots/tasks-and-workflows.svg)

[Open full-size SVG diagram][tasks-and-workflows-diagram]

[tasks-and-workflows-diagram]: ../../docs/screenshots/tasks-and-workflows.svg

The task carries the outcome through the workflow. The repository and session provide the working context, while review remains an explicit human gate.

<details>
<summary>Browse this guide</summary>

**Create and start tasks**

- [Create an Agent Project](#create-an-agent-project)
- [Prepare a workspace](#prepare-a-workspace)
- [Clone a workspace](#clone-a-workspace)
- [Create a task](#create-a-task)
- [Start a task](#start-a-task)

**Organize and review work**

- [Task dependencies](#task-dependencies)
- [See the dependency graph](#see-the-dependency-graph)
- [Find and organize tasks](#find-and-organize-tasks)
- [Use the task plan](#use-the-task-plan)
- [Arrange task panels](#arrange-task-panels)
- [Manage forwarded ports](#manage-forwarded-ports)
- [Archive, unarchive, and delete](#archive-unarchive-and-delete)

**Configure workflows**

- [Move tasks](#move-a-task-with-one-time-entry-options)
- [Configure a workflow](#configure-a-workflow)
- [Troubleshooting](#troubleshooting)

</details>

## Manage forwarded ports

On a phone, open **Views** in the task header and choose **Port
forwarding**. The port manager opens in a bottom drawer without changing your
selected session panel. On desktop, enable **Port forwarding** from the task's
`+` menu, then use the network control in the task header. Tablets retain the
Port forwarding action in the task switcher.

The phone drawer's **Show in task header** switch controls an optional network
shortcut shared by everyone viewing that task. You can always reopen the port
manager through **Views**, with the shortcut on or off. Changing the shortcut
does not start or stop tunnels.

**Forwarded ports** appears first with the number of active tunnels. Each row
shows **Forwarding**, its dedicated tunnel URL, and controls to open, copy, or
stop that tunnel. **Other ports** lists detected and manually added ports that
you can start forwarding. Each group sorts by target port number.

A proxy URL is also available for each listed port. A proxy link alone does not
mean a dedicated tunnel is active. Dedicated tunnel URLs use HTTP on the returned
port; proxy URLs use the configured backend URL and its scheme. Starting a tunnel
moves the port to the top group; stopping it keeps the port available to restart
during that session visit.
Closing the port manager leaves active tunnels running.
Reopening refreshes detected ports and current tunnel state while preserving
your unfinished manual-port entry. Use **Refresh** to check for new listening
ports while the manager stays open.
If the current tunnel status cannot be read, the manager keeps the last known
status until a later successful read.

## Keep your view when creating tasks

In **Settings > Preferences > Task Behavior**, turn off **Open new tasks automatically**
and select **Save changes** to create tasks without leaving your current view.
The setting is on by default and is saved with your user preferences across
reloads. It works on desktop and mobile.

Tasks and agents still start as requested. You can open the new task manually
from the task list. This setting controls opening newly created tasks; it does
not change the separate preference for preventing agent auto-start on open.

## Understand the model

| Concept         | What it controls                                                                                                       |
| --------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Workspace       | The scope containing repositories, workflows, tasks, integrations, and workspace defaults.                             |
| Workflow        | An ordered set of steps plus the rules that run when a task or agent turn reaches an event.                            |
| Workflow step   | The task's current process position, such as Backlog, Work, Review, or Done.                                           |
| Task            | The title, prompt, workflow position, repository attachments, sessions, and one shared plan.                           |
| Task repository | A repository, base branch, and optional checkout branch attached to a task. A task can have more than one.             |
| Session         | One agent conversation attached to a task. Several sessions can share the same task environment.                       |
| Plan            | The task's single editable Markdown plan, with version history. Consecutive writes can be coalesced into one revision. |

Workflow position and runtime state differ. Moving a task changes its step. It does not prove that an agent ran, code was committed, review passed, or a pull request merged.

**During a move:**

- Kandev shows a spinner while the destination agent prepares or starts.
- Open the step details to see the lifecycle status and agent profile. On touch devices, use the **Move to** drawer.
- A destination without auto-start stays ready for a later agent start.

**Before a move:**

- The preview shows one outcome line for the session behavior and effective agent. Open the info control for session, profile, model, and dispatch details; expanding move options does not open those details.
- The condensed top bar shows **Move here** beside each eligible step. Open its options for the task-only agent choice and one-time entry details.
- The preview can change while a turn runs or another session becomes available. **Move here** checks routing, permissions, WIP, and session state again.

**After a move:**

- An open task follows the conversation selected for the destination after it becomes available.
- If routing is pending or fails, Kandev keeps your selected conversation. A later manual selection stays active.

If a cross-step board move fails, Kandev shows an error. The card returns to its previous
step unless a newer stage update has supplied its current placement, including
the same destination. This applies to desktop dragging and the phone card's
**Move to** menu.

## Move a task with one-time entry options

Normal **Move here** and next-step actions use the destination step's saved defaults. Choose **Move with options** in the workflow stepper, Chat status bar, or passthrough toolbar when one move needs an exception. The options apply to that entry only.

| Option               | Effect                                                                                                                         |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| **Agent**            | Chooses another compatible agent for this task's destination step. This choice stays with the task.                            |
| **Reset context**    | Adds a reset. It cannot remove a reset required by the destination step.                                                       |
| **Instructions**     | Adds one instruction block after the destination prompt.                                                                       |
| **Skip step prompt** | Suppresses the destination prompt and task-description fallback. Without instructions, the task moves without starting a turn. |

The **Agent** picker appears for a step that selects its own agent or uses the workflow default. It lists **Workflow default** first with the task's baseline profile, then compatible profiles; incompatible profiles are omitted. Choosing another profile marks it **Only for this task**. The first item resets a saved choice; an untouched picker keeps one. A step that continues another session has no picker because its session target is authoritative. **Instructions** sits below the picker. **Reset context** and **Skip step prompt** open under **More options**. These three apply only to that entry.

### Pinned workflow agents

At a task's first admitted agent start, Kandev records the workflow default profile and the profile of each fixed-profile step. Later edits to agent profiles in workflow settings do not change the agents of tasks that already started. Prompt edits, step order, automation, session targets, and step start or end behavior still reach those tasks; a step added later uses its current profile, then the pinned default.

Tasks that have not started an agent keep following current workflow settings. This includes backlog tasks, tasks waiting for capacity, and tasks that started before profile pinning was installed. Office tasks also follow current settings.

When a pinned profile is deleted, disabled, or incompatible with the task's executor, Kandev reports a profile error instead of silently using another agent. Choose a compatible **Agent** for that destination step while moving, or change the task's workflow. Choosing a new profile creates a task-only choice, and later steps that continue that session reuse the chosen profile. On a pinned task, changing workflows records the destination workflow's current profiles.

For a keyboard move, press `Cmd/Ctrl+K`, search for **Move to**, choose **Workflow step**, and select a destination. Press `Cmd/Ctrl+Enter` to move with defaults, or `Enter` to open options. A failed move keeps the form open with your choices and shows the reason, so you can retry. On touch devices, move options open in a bottom drawer.

Moves keep the normal reachability, authorization, WIP, archive, workspace, and active-session rules. A move waits for a running agent to finish, and its options survive queueing and backend restarts. Instructions require an active target session or a destination that auto-starts an agent. Pull-request draft and review status use the PR step's automation. For the agent tool contract, see [Automation and MCP](automation-and-mcp.md#task-mcp).

Moving an all-ended task into a step without agent auto-start does not select a
new conversation. A conversation search you opened while that move was pending
can finish after the move succeeds. A move with an actual session recipient
keeps its explicit destination-focus behavior.

## Move a task to a step, workflow, or workspace

A single task's card, sidebar, task actions, preview, Threads, and command-palette
menus group movement under **Move to**:

- **Workflow step** moves the task within its current workflow, with the step's
  normal entry options.
- **Different workflow...** opens the workflow change form described below.
- **Different workspace...** moves the task to another workspace you own.

A multi-task selection keeps its plural step and workflow actions; it cannot move
tasks to another workspace.

## Change a task's workflow

Choose **Move to** > **Different workflow...** from a single task's card, sidebar,
task actions, or command-palette menu. Select a destination workflow and the step where this
task will enter. The form previews the destination's session and settings before
you submit. The task keeps its identity, description, repositories, and existing
conversations.

When a destination workflow has fixed agent profiles, the form can map each
profile to a compatible profile for this task. These replacements affect this
task only. Reset a row to use the workflow's profile. Submitting replaces this
task's previous workflow-agent mappings with the form's current choices. The
form shows existing conversation relationships as read-only workflow details.

If the task changed while the form was open, refresh its assignment and review
the form again. If the server response is uncertain, the form refreshes the task
and blocks another submission until you review the refreshed assignment. If the
refresh confirms the requested workflow change, the form reports success;
otherwise, review the current assignment and form choices before deciding whether
to retry. A multi-task selection keeps the separate bulk workflow action and does
not support per-task profile mappings.

## Read a task's step history

Scripts and external tools can read who moved a task between workflow steps, and how, without reading Kandev's database:

```text
GET /api/v1/tasks/:id/step-transitions?limit=50&cursor=
```

The response lists the task's recorded moves oldest first. Each item has `id`, the source and destination `*_workflow_id`, `*_workflow_step_id`, and current `*_workflow_step_name`, plus `trigger`, `actor_kind`, `actor_id`, and `occurred_at`.

- `trigger` says what moved the task, for example `manual_move` (a person on the board or the move API), `mcp_move` (an agent tool), or `engine_transition` (a workflow step action).
- `actor_kind` is `human`, `agent`, `system`, `integration`, or `unknown`. `actor_id` is the user ID, session ID, or watch ID, or `null`. For REST moves, `human` means the request used a user credential. An API client can use a user credential too, so this value does not identify the board UI.
- A removed step, or a step in another workspace, keeps its ID with a `null` name. The task-creation record (`trigger` `task_created`) has no source step.
- `limit` defaults to 50 and is capped at 200. While `has_more` is `true`, pass `next_cursor` as `cursor` to read the next page.

The read needs the same workspace access as opening the task; an unknown or inaccessible task returns `404`. History starts when Kandev began recording step transitions and is never reconstructed for older moves.

## Move a task to another workspace

Choose **Move to** > **Different workspace...** for one task. The form shows the
task's current workspace, workflow, and step. Choose a destination workspace,
then a workflow, then a step; changing a workspace clears the workflow and step,
and changing a workflow clears the step. Steps whose settings differ from the
current step are greyed out, and so are workflows with no such step. A list
left with only one option you can pick is filled in for you, so with a single
other workspace the form opens with it selected. Browsing destinations does
not switch your active workspace. On a phone, the form opens in a bottom
drawer.

The same task moves with its history, plan, sessions, repositories, and pull
requests. A task without repositories can move while an agent turn is running.
A workspace move does not enter the step as a new move, so the step's entry
actions do not run.

Kandev accepts a workspace move only when it is safe to keep everything intact:

- You need permission to edit tasks in both workspaces, and both workspaces must
  have the same owner.
- The destination step must have the same saved settings as the current step,
  including its prompt, events, agent profile, and limits. Its name can differ,
  and it can be in a different workflow. Steps that move tasks to other steps
  match when the target steps have the same names.
- Workspace-owned associations such as labels, a project, or a workspace group,
  workspace-specific agent profiles, and a queued move without a matching
  destination step block the move until you resolve them.

A task with repositories has more conditions, because its files, branches, and
credentials must work in the new workspace without being copied:

- Each repository must match exactly one repository in the destination
  workspace. A provider repository matches the same repository on the
  same provider host; a local repository matches the same Git repository on
  disk. A self-hosted provider needs a connection there. Kandev
  does not add missing repositories for you. If the task has several
  repositories or folders, each repository also needs the same name there,
  because its place in the task's workspace is named after it. A
  repository that is downloaded on demand or in part also needs Git credentials
  managed by Kandev there. Linked pull requests and merge requests also need the destination workspace to be connected to the same
  provider host, with the repository under the same path. Public GitHub needs no
  connection of its own, and a pull request from a fork can stay in the parent
  repository.
- Nothing can still be using the repositories. Stop the task's sessions, close
  its terminals, and wait for queued messages, background work, reviews, and
  cleanup to finish.
- A task that an issue or review watch created stays in the watch's workspace,
  because the watch can still delete it. The same applies to the task that an
  automation keeps for a pull request.
- A conversation that is waiting for your next message must be resumable. If its
  agent kept nothing to resume from, the task cannot move.
- Files and branches already created for the task must belong to a local Git
  repository that both workspaces use, on the **Local** or **Worktree**
  executor. A task whose worktree comes from a provider clone, or that ran on a
  container or remote executor, cannot move. A task that used a Kandev-created
  **Worktree** folder cannot move yet, because that folder records the source
  workspace. A repository that was attached but never used can.
- Branch policies, contributions to another repository, and files kept by an
  earlier workspace recovery prevent a move. So does pull request or merge request
  automation while it is turned on or still working. Turn it off and let its
  current work finish. The settings then move with the task, so you can turn them
  on again in the destination.

After the move, open the same session to continue its conversation and checkout
with the destination workspace's repositories and credentials. The next start
also uses its GitHub connection, secrets, profile settings, and default
executor. If one of them is missing or conflicts, the start fails and tells you
why; correct it there and start again.

If the move is rejected, the form explains why and keeps your choices. After a
successful move from a board or list, the listing stays where it is and offers
**Open task**. A task that is already open stays open with its selected session
and follows its new workspace.

If the result of a move is not confirmed, for example after a network error,
the form keeps the submitted choices and offers **Check result**. Checking
repeats the same request and never creates a second move. If your current access
cannot check the result, the same request is kept until you can check again.
When the check reports that the move did not happen, refresh the task and review
its placement before moving it again.

Agents and integrations use the same audited transfer through the
[MCP transfer tool](automation-and-mcp.md#task-mcp).

## Find a task from its conversation

Open `Cmd/Ctrl+K` and enter a phrase from a user message or an assistant reply.
The Commands and Tasks scopes search titles, descriptions, repository details,
and saved conversation text across the selected workspace. On a phone, open the
navigation menu and select **Search tasks**.

Conversation search uses literal text, ignores case, and keeps accents significant.
Enter 3 to 200 characters with at least three consecutive letters or digits.
Quotes and punctuation have no special search meaning. Tool output, thinking,
plans, and attachments are not included.

A conversation result shows a highlighted excerpt. Select it to open the matching
session. Archived tasks can appear after active tasks; opening one does not restore
it or start an agent. Files and Contents continue to search repository files.

Existing history is indexed in the background. During indexing, some matches can
be missing. Refine the phrase if the palette reports limited results. Title and
description search remain available if conversation search is unavailable.

## Task actions from the command palette

On desktop, use the **Command Panel** shortcut to find a task in **Commands** or **Tasks**.
Right-click the result, select **Actions** in the footer, or highlight the result and use the **Task actions in the command palette** shortcut.
Both shortcuts default to `Cmd/Ctrl+K`. With the defaults, press it once to open the palette and again on a task result to open Actions.

Type in the search field at the top to filter actions for that result.
For example, type `priority`, press Enter, choose **High**, and press Enter again.
The task you were viewing stays open. Choose **Open task** to switch to the result.

Press Escape to go back one level. Press the Actions shortcut again to return
directly to your search. To change or clear this shortcut, open **Settings** >
**Preferences** > **Keyboard Shortcuts** and find **Task actions in the command palette**.
This setting is separate from **Command Panel**.

While a task is open, `Cmd/Ctrl+K` also offers the task actions available from its sidebar
menu, including Pin/Unpin, Color, Priority, Edit, Rename, Create subtask, Nest under,
Link, Move to (a workflow step, a different workflow, or a different workspace),
Archive, and Delete. Detach and plugin actions
appear when applicable. These commands target the open task, even when the search
also shows other tasks. Duplicate remains disabled.

Use arrow keys and Enter to choose an action or nested option. Back or Escape
returns to the previous choices. Archive and Delete retain their confirmations.
On phones, open **Search tasks** from the navigation menu to use the palette,
or use task overflow for actions on the current task.

When you dismiss a Jira, Linear, or Sentry link form after saving, that request
can still finish. Reopening Link gives you a fresh form: the earlier result
leaves your new draft open, and failures still appear as notifications.

## Prepare a workspace

A new workspace created from **Settings → Workspaces** automatically receives a **Kanban** workflow
with the built-in Kanban steps, so it can accept tasks immediately.

1. Open **Settings → Workspaces** and select **Add Workspace**. When Office is enabled,
   **New kanban workspace** in the workspace picker opens the same form directly.
2. Enter the required workspace name.
3. Open the workspace's **Repositories** page and add the existing local repositories the workspace needs. Create an empty local repository from **New Task** when needed. Remote URLs are not registered on this page; add them through the repository picker in **New Task**. Use [Repository sets](#repository-sets) to select groups of repositories together.
4. Open its **Workflows** page to review the default **Kanban** workflow. Create, import, or synchronize another workflow when the workspace needs a different process.
5. On **Workspace Settings**, optionally choose a **Default Executor** and **Default Agent Profile**. Both default to **No default** unless configured.

The initial database bootstrap can include a **Default Workspace** and a **Development** workflow.
Later user-created workspaces receive **Kanban** instead; they do not inherit other workflows or
settings from the default workspace.

## Clone a workspace

Open **Settings → Workspaces** and use the **…** actions menu beside the source
workspace name, or use the same menu in that workspace's settings header.
Select **Clone workspace**, enter a name, then select **Clone workspace**.
Clone copies saved setup; save any settings edits first. The copy opens in its
settings; your active workspace stays selected. On phones, the form opens in a bottom sheet.

The copy includes general settings, repository configuration and scripts,
repository sets, workflow definitions, and the GitHub connection plus saved and
default queries. Synchronized workflows become independent editable copies.
Local repository paths still point to the same checkout; repository files are
not duplicated.

Tasks, sessions, history, members, general secrets, repository secret bindings,
automations, and other integration connections are excluded. Configure those
separately. A copied GitHub PAT has its own encrypted secret. Named CLI accounts
and GitHub App installations reuse their existing account or installation;
personal GitHub sign-ins must be connected again.

Cloning requires workspace management and credential permissions. Office and
Improve Kandev workspaces cannot be cloned. If the request is interrupted, check
the workspace list before trying again because the copy may already exist.

## Create an Agent Project

An Agent Project keeps one coordinator conversation, its worker tasks, and shared context together. Project tasks do not use a workflow.

An administrator must enable **Agent Projects** in **Settings → System → Feature Toggles**. The workspace must have an active local worktree executor and compatible agent profiles. You can choose an eligible repository already in the workspace or add one from a connected provider in the project form.

In a standard workspace, the sidebar places **Integrations**, **Projects**, and **Tasks** in that order. An empty Projects section starts collapsed, and its plus button stays available in the header.

1. Open **Projects** in the sidebar and select **Add project**.
2. Enter a name, choose one or more repositories, and select the primary repository. You can search the connected provider list or paste a supported repository URL.
3. Choose a coordinator profile. Economy and frontier worker profiles use the coordinator by default; open **Advanced settings** to choose separate profiles.
4. Optionally enter an initial prompt. Select **Create and start** to save the project and send that prompt to its coordinator. Leave the prompt blank and select **Create project** to create an idle project without starting a session.
5. Open the project row to view its coordinator. Ask it to create an economy or frontier worker when you need separate work.

Expand the project row to open its worker tasks. Each worker has its own repository checkout and status. A worker can submit a report or ask its coordinator for a decision while other workers continue. When automatic queue processing is off, open the coordinator queue to handle pending messages. Ending a worker turn alone does not wake the coordinator.

### Review a worker report

Open the project menu, choose **Workers and history**, then select **Reports**. Request changes to continue with the same worker and conversation. Accept the latest successful report to save its summary and artifact references. If a newer revision has started, review its report before accepting.

To revisit an accepted revision, select **Project history** and choose **Open report**. The report opens alongside the worker conversation.

Workers stay available by default. Choose **Archive automatically after acceptance** when creating a worker to retire it after review. Publish the work and preserve any files you need outside its checkout first. If Kandev cannot verify safe cleanup, the worker stays available with a reason. Retry after resolving the problem or cancel cleanup to request further changes. Manual archive follows the usual worktree removal rules.

Coordinator delegation is advisory by default. Enforced delegation requires a verified provider configuration. If it is unavailable, the coordinator can still use its provider's native tools in advisory mode.

Use **Edit project** to change the name or agent profiles. Coordinator profile changes apply to new sessions. Existing sessions and workers keep their assigned profiles.

The coordinator's **Files** panel starts at **Context**. The context folder includes an `index.md` entry point and `notes.md` starter. Keep the index links current as you add documents. New knowledge concepts use Markdown with a YAML `type` field; existing text and Markdown remain editable as-is. The editor reports format issues as advice and still lets you save the draft. Select **Workspace** to browse repository files. A worker's Files panel starts at its workspace and also gives access to project context. Context files are shared by project tasks and do not appear in **Changes**.

The project menu lets you archive or delete a project. Archive keeps shared context and removes the project from the active sidebar. Archived projects are hidden from sidebar navigation in this release; the existing project API still supports restore. Delete removes its coordinator and worker tasks. You can keep or remove shared context files. If a task worktree has local changes, select **Permanently discard tracked and untracked changes** to continue.

Project context lives on the Kandev host under `<home>/agent-projects/`. Database backups do not include these files. Copy this directory separately when you back up Kandev.

## Create a task

Use **New Task** in the sidebar. In an open task, the **Task** split button also opens task creation.

From a task in a regular workspace, press `Cmd/Ctrl+K` and select **Create New Task**.
On a phone, open the navigation menu, tap **Search tasks**, then select **Commands** and **Create New Task**.

IME composition confirmation keeps your text in the creation dialog. When ready,
use a separate `Cmd/Ctrl+Enter` shortcut or the visible submit action.

<DocsVideo
  webm="./media/feature-guides/task-create.webm"
  mp4="./media/feature-guides/task-create.mp4"
  poster="./media/feature-guides/task-create.webp"
  title="Create a task"
  caption="A focused task is entered while its repository, agent profile, worktree isolation, and start mode remain visible for review."
/>

1. **Set a title.** If the title field appears, enter up to 60 characters. With **Agent-generated task titles** enabled, Kandev uses the prompt's first six words as a provisional title. See [advanced task creation](#let-the-agent-name-new-tasks).
2. **Choose a workspace and workflow.** Kandev can infer them from the current view. A regular task must belong to a workflow. Use the arrow between the workflow and step names to see where each start action places the task. Open the workflow selector to compare the ordered steps in each available workflow. If a preview fails, select **Retry** on that row. Your workflow selection and task draft stay unchanged.
3. **Add workspace contents.** Mix local repositories, remote repositories, and folders in the order you need.
   - On a phone, tap **Add repository or folder** above the prompt. If you already selected a source, tap its name to edit the selection or add another source. A count such as **+2** means you selected two more items.
   - On desktop, select **+ Add Repository/Folder** for the first source. Use **+ Add** for each additional source.
   - **Repositories** opens first. Search local checkouts and remote repositories together. Use **All sources** to narrow the list to **Local** or a connected provider such as GitHub, GitLab, or a repository plugin. You can also create a repository on `main` with an empty initial commit. Choose a base branch or a [branch policy](#branch-policies) for each repository.
   - **Folders** lets you browse or enter a host folder path. The agent uses the existing folder without Git branch controls.
   - **Sets** lets you search saved sets by name and append missing members while keeping current selections and branches.

   By default, **Most recently used** puts the repositories you last added to saved tasks first. To change the default order for lists and search results, go to **Settings → Preferences → Task Behavior → Tasks → Repository order**. Choose **Most used** to rank by the number of your saved tasks in this workspace, or **Alphabetical** to sort by name. Each task counts once per repository, even if you add several branches.

   When you search across sources, exact name matches appear before partial names and path matches. Your order applies within each group.

   To change the order temporarily, select **Repository order** next to **Refresh**. A check marks the current order. **Default** marks your saved choice. The temporary order stays active while you search, filter, or refresh. Close the picker to restore your default.

   Typing searches GitHub and GitLab for any repository you can access, not only the most recently active ones. While the search runs, the picker shows a loading row and keeps matches it already has. If a provider's search fails, its error appears with **Retry**, and matches from the other sources stay available. The "No repositories found" message appears only when every search finished without a match or an error.

   To add a supported URL, paste it into the picker and press Enter. Public GitHub repository branches, pull requests, and issues, plus public `gitlab.com` branches, are available without credentials. Private access and authenticated provider actions require a working connection.

   On a phone, the contents button opens a sheet with the same source choices. Use **Back** to return to the list and **Done** to close the sheet. Leave the selection empty to start in a scratch workspace. Files persist across sessions for that task.

   In-app directory browsers list directories on the Kandev host. By default,
   they hide names that start with a dot, such as `.config` or `.local`. Select
   **Hidden folders** beside the path to show them. The switch is off by default,
   and Kandev remembers your choice across in-app browsers. The desktop app's
   native folder picker uses the operating system's control for hidden entries.

   For a Worktree task with one initial repository, **Advanced settings** includes **Start in a parent workspace folder**. It is off by default. Enable it when later repositories should be siblings and the agent should start in the task folder above the first repository. A task with multiple initial repositories uses that parent layout automatically. The setting is available only when the selected executor and source set support the layout.

4. **Choose an executor and agent profile.** Both profiles must be compatible. A plugin executor also needs an executor profile. A workflow default agent profile locks the task-level selector. For a repository-free Quick Chat, Kandev selects the only executor profile you can use for the selected executor, including a Docker executor, asks you to add one when a plugin executor has none, and asks you to use New Task when more than one profile is usable.
5. **Add a description when needed.** Use the eye button beside **Enhance prompt with AI** to preview a step's prompt template. The preview does not resolve task IDs or saved-prompt references until the task exists.
6. **Choose how to start:**
   | Action | Result |
   | --- | --- |
   | **Start Plan Mode** | Creates an empty task in plan mode at the first positional step. Available only when agent-generated titles are off. |
   | **Start task** | Requires a description and starts the agent. Uses the first step with **Auto-start agent**, then **Start step**, then the first step. |
   | **Start task in plan mode** | Requires a description. Starts the agent in plan mode using the same step rules as **Start task**. |
   | **Create without starting agent** | Requires a description and uses **Start step**, or the first positional step if none is set. A structured ACP profile prepares the session; passthrough/TUI starts immediately to create its PTY. |

   On mobile, **Plan mode** and **Create only** provide the same behavior as the two non-primary actions.

When you choose **Remote**, Kandev can reuse an available matching checkout.
If a previously registered local checkout folder was deleted, it uses another
available source or creates a managed clone. The original local registration
and its existing task associations remain unchanged; selecting that local
repository explicitly still requires its checkout to be available. If an
existing local checkout's origin no longer matches the selected remote,
Kandev reports a validation error. Correct its origin or select it explicitly
as a local repository.

### Recover an uncertain task creation

A connection interruption can hide the result of **Start task**, **Start task in plan mode**, or **Create without starting agent**. The task can exist even when the dialog reports an error. Do not submit the same work again.

When the dialog reports that creation is unconfirmed:

1. Select **Check status**. Kandev checks the earlier submission and reports whether the task exists.
2. If the task exists, select **Open task**. Review the task and its conversation.
3. If no task exists and **Retry submission** is available, select it. Kandev sends the earlier values and keeps newer edits in the draft.
4. Select **Close** to keep the unconfirmed submission for later. Closing does not cancel the agent or delete a task.

If the earlier submission is no longer needed, select **Discard submission** and confirm the warning. Discard forgets only the saved browser receipt. It does not delete a task that may already exist. The draft stays editable, and the next submission uses the visible draft with a new identity. Attachments stay with the earlier task and are uploaded again for the new submission.

An unconfirmed submission keeps its earlier values and start mode. A later error or an empty status check does not create a second task. After you open a recovered task, a new submission creates a new task.

If **Check status** reports that creation is still in progress, open the task and wait. Recovery does not start or repair the task. If the task is no longer available, select **Close** and create a new task only when the work is still required.

Phones show the same actions in the dialog footer. The status and actions stay above the safe area while the draft scrolls.

### Reduce downloads for a large remote repository

In **New Task → Remote**, select a repository and open its gear (**Repository options**).
These settings apply only to that repository row in this task.

1. Choose **On demand** to download file contents as Git needs them while retaining
   full commit history. **Standard** keeps the existing download behavior.
2. Choose **Selected folders** and enter repository-relative directories, one per
   line, for example `extensions/my-extension`. Include shared packages your work
   needs. Up to 64 directories are supported; wildcards and parent paths are not.
3. Select **Apply**. A summary below the repository shows the applied choices.
   **Cancel** discards draft edits; **Reset** restores Standard and All folders.

Advanced options are available for GitHub repositories using **Worktree** or
**Local Docker** with the built-in preparation script and Kandev-managed Git
credentials. Other preparation paths
show an explanation and keep advanced controls disabled. On phones, the gear
opens a drawer with the same settings.

Selected folders use Git's directory-based sparse checkout: root and ancestor
files remain available, and omitted files are not reported as deleted. Git can
materialize additional files during conflict resolution. This is not an access
restriction. Settings cannot change after the task environment is created;
create a new task for a different scope. A new independent task starts with the
default settings.

These options reduce download and checkout work. They do not change the existing
clone timeout or guarantee that every repository will finish within it.

### Branch policies

Manage named branch policies in **Settings → Workspaces → _workspace_ → Repositories**. A policy
stores a base branch, a branch-name template, and a pull-request target for one repository. The
task picker shows policies before raw branches.

| Choice            | Result                                                                                                                                                                                  |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Branch policy** | Starts a fresh branch from the saved base and applies its branch-name template. The saved pull-request target is the merge destination; open the information icon to review the values. |
| **Raw branch**    | Continues to open the existing branch.                                                                                                                                                  |

When you create a task, Kandev saves the selected policy values on the task repository. Later edits
or deletion of the policy do not change the task. Kandev's pull-request dialog uses the saved target
by default. You can change it before creation. Kandev also adds the saved target to the agent's task
context. The instruction tells the agent to pass the target explicitly to its provider CLI.
Policies are not offered in **Quick Chat**, **Add Sources**, or **Add Branch** flows.

Kandev remembers draft or recently used repository, branch, executor, and profile choices. Review the restored values before submitting, especially after changing workspace.

When the selected profile is dynamic, the task keeps one logical profile and one
session tab while Kandev chooses a concrete candidate in the configured order.
Provider errors before a result may move execution to the next configured
candidate. Kandev does not switch candidates after an ambiguous started turn.
If the route has no eligible candidate, wait for the current turn to settle and
use the session's **Retry current agent** or **Try next agent** recovery action.

Every editable local repository row in **New Task** offers **Refresh repositories** and **Create new repository**, including populated lists and empty search results. Refresh updates the available repositories without changing your selections. It stays visible but disabled during the request.

Kandev rejects an existing target path and creates one empty initial commit with no project files. It registers the repository in the workspace and selects it in the originating row. For a single-row task, Kandev selects a direct **Local** profile. If no direct Local profile exists, single-row creation stays disabled. For multiple rows, creation preserves the selected executor and the other rows. It does not require a direct Local profile.

### Work with an empty remote repository

An existing local checkout or a repository selected from an eligible provider can point to a remote with no refs. Kandev creates a local empty baseline so a normal **Worktree** task can start. The baseline contains no README, license, `.gitignore`, or other project files.

Task launch, resume, and worktree recovery do not write to the remote. When the work is ready, use the existing **Changes** action to **Push** or **Create pull request**. Kandev publishes the selected base branch first, then the task branch, with the task runtime's Git credentials. Read or clone access alone is not enough to publish.

If another person or tool initializes the remote before the first publication, Kandev stops without overwriting that history. Reconcile the remote and local task branch, then retry. When an existing contribution session resumes after the remote source branch advances, Kandev recognizes that history-only preflight result and lets the session continue without pulling, rebasing, resetting, or pushing. Inspect and reconcile the branch before publishing. Other contribution access or destination failures still stop the launch. If the base branch was published but the task branch failed, the task branch remains local and **Push** can be retried. On phones, use the same actions from the touch-sized **Changes** menu.

> **Local changes:** creating a fresh local branch can discard dirty files only after explicit consent. Save or commit important work before approving it.

<details>
<summary>Advanced task creation: agent-created tasks, long transcripts, multiple sources, and attachments</summary>

### Let the agent name new tasks

Open **Settings → Preferences → Task Behavior → Tasks → Agent-generated task titles** and choose **Save changes**.
The setting is enabled by default; an explicitly saved **off** value remains off. When enabled, new task
and subtask dialogs use the prompt as the source of the title: the prompt must contain text, and Kandev
immediately displays its first six normalized words as a provisional title. The first eligible task-mode
session to launch atomically claims the handoff, receives the `set_task_title_kandev` MCP tool, and is
instructed to call it before doing any other work. Ask for a short title phrase targeting about six words
in sentence case rather than a sentence or progress update. Later sessions do not receive the instruction
or tool, even if the owner fails before renaming the task. If the agent never renames the task, the
provisional title remains usable and can still be edited by a person.

The setting affects only new task/subtask creation. Existing task edits keep the title field, and
sessions for tasks created while the setting was disabled receive neither this instruction nor the
tool. Config and Office sessions never receive the title tool.

### Choose the profile for tasks created by agents

Open **Settings → Preferences → Task Behavior → Tasks → Profile for Tasks Created by Agents** to choose the fallback profile for new tasks and subtasks created by `create_task_kandev` without `agent_profile_id`. The choice also affects the first session's model, mode, and dynamic options.

| Preference                    | Profile and session behavior                                                                                                                                                                                                                                  |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Creating session profile**  | Uses the verified caller session's profile and current model, mode, and dynamic options. A workflow launch profile takes priority. This can reuse a more expensive setup.                                                                                     |
| **Workspace default profile** | Uses the workflow launch profile, then the target workspace's **Default Agent Profile**. Skips caller, source, parent, and current-task profiles. Does not copy the caller's model, mode, or dynamic options. Creation fails if neither profile is available. |

Select an option, then choose **Save changes**. Workflow-selected profiles always win when the new task lands on a workflow step. Away from a workflow step, an explicit `agent_profile_id` wins and prevents creator-session runtime inheritance. The only affected Kandev MCP tool is `create_task_kandev`. `spawn_session_kandev` adds a session to the current task, so it does not use this preference. Tasks you create in the UI are not affected.

External MCP calls have no verified creating session. With **Creating session profile**, those calls keep the compatibility fallback to the parent task when one exists, then workflow and target-workspace defaults. The preference applies across workspaces, but **Workspace default profile** resolves the default from each new task's target workspace. A resolved profile and runtime seed are stored even when `start_agent=false`, so a later manual start uses the same decision.

### Choose task-specific workflow profiles

When you create a task, open **Advanced settings** to find **Workflow agents**.
Each row lists the steps that share a fixed profile. The picker shows the
workflow's default profile until you choose a replacement.

Select an enabled profile to use for those steps. To restore the profile for
one row, select **Use default** beside its picker. If several rows have
replacements, select **Reset** to restore all defaults.

Replacements apply only to this task. Kandev keeps them out of recently used task settings.
Closing **Advanced settings** keeps your choices. Changing the workflow or opening a new task clears them.

Explicit **Initial agent session** and earlier-step session targets keep their
existing conversation selection. A replacement applies when a fixed step
starts or reuses a session. If the session already exists, the workflow
disclosure shows its actual model and session. Before a session exists, it
shows the planned replacement model. A profile that becomes unavailable blocks
creation until you choose another profile or reset the row.

### Open a task mentioned in chat

Agents can also link to existing tasks in their replies. A recognized task link
appears as a chip with a task icon and title. Click, tap, or press Enter to open
the task directly. On desktop, hover or focus shows status and session-count
badges, creation date, workflow, and parent when those details are loaded.
Sidebar-loaded tasks provide these details without opening a board first.
Chips follow the task's personal color. Changing or clearing that color updates
visible references immediately. Tasks without a personal color use Kandev's
accent color. On phones, long titles wrap inside the message.
Use Back to return to the source task.

The title written in the message stays unchanged after a task rename. The link
still opens the same task. Missing or inaccessible tasks use the usual task
error page. Raw view and copied Markdown retain the original link.

Type `@` in the chat composer and select a task from the suggestions. After
sending, its mention appears as a task chip with an icon. Click the chip, focus
it and press Enter, or tap it on your phone to open that task. The reference
keeps pointing to the same task after its title changes. Markdown characters
in a task title display as part of its name.

Ordinary typed `@text` is not turned into a task link. Older messages without
a usable task reference, or references with ambiguous titles, remain plain text.

### Navigate long chat transcripts

When your latest prompt has fully left the transcript viewport, **Scroll to
last prompt** appears beside the Chat share control. Select it to return to
that prompt; it hides again after any part of the prompt is back in view. Its
arrow points the direction the transcript will actually scroll: upward once
you've scrolled further down past your prompt, or downward if you've scrolled
back up above it while browsing earlier history. **Scroll to start of
transcript** appears when the first prompt is no longer fully visible. You can
show or hide each action independently in **Settings → Preferences → Task
Behavior → Conversation and panels**.

The control also appears when your latest prompt is
no longer part of the loaded transcript window, as after a long agent run; selecting it
loads that part of the transcript and aligns the prompt at the top.

For a compact reminder while you read later replies, enable **Show anchored
prompt bar** in the same settings section. On desktop, it pins a shortened
copy of your latest prompt below the session tabs once you've scrolled past
it further down the transcript. It stays hidden while you're browsing earlier
history above your prompt, even though the prompt itself is out of view.
use **Scroll to last prompt** to jump back to it instead. Expand the bar for
longer prompts, or use its scroll action to return to the full prompt; the
expanded view is capped at 40% of the transcript panel's height so it stays
proportionate whether the panel is a full-screen view or a small embedded
split. The anchored bar is desktop-only; phones use the scroll-to-last-prompt
action instead. Both scroll actions keep the transcript at your requested
position even if the agent streams new replies while the scroll is still in
progress.

### Multiple repositories

A task can include several local or remote repository rows and live local folders. Repository-only multi-repository creation supports **Worktree**, **Local Docker**, **Remote Docker**, **Kubernetes**, **SSH**, and **Sprites**. Live host folders are supported by **Local** and **Worktree** executors. One folder is the working directory; multiple contents use a task-owned root with named siblings. Host-folder transfer is not implemented. Public GitHub and GitLab repositories can be cloned and fetched anonymously. Private repositories and authenticated browse/write features need credentials that can access the selected base branch.

When a container or remote executor is selected, **Folders** is disabled. A local checkout can be selected only after Kandev verifies a usable remote origin, and Kandev clones that origin for the executor. Local uncommitted changes and unpushed commits are not included. Branch choices come from the remote; if a saved local-only branch is unavailable, the row stays selected and task creation remains blocked until you choose a remote branch or remove the row.

If Kandev cannot resolve a pasted remote URL or its branch, the repository row keeps the URL and shows the provider error. Use **Retry** after correcting the URL or when a transient provider failure has cleared.

If replacing a task's repository associations fails before the database commit, Kandev keeps the complete previous association set. Other task edits, repository setup, or Git work completed earlier can remain; a fresh-branch persistence error still requires checking the repository.

Changes and review are scoped by repository. State the expected deliverable, base branch, and pull-request target for every attachment. See [Coordinate work](coordination.md) for adding branches after creation and splitting multi-repository work.

</details>

### Repository sets

<details>
<summary>Repository set details</summary>

A **repository set** is a named, reusable group of a workspace's repositories: define **full-stack**
once, then fill the repository picker with all of its repositories in a single action every time that
combination of repositories is the one you need.

A set stores the repositories and order, plus an optional saved base branch for each member. When a
member has no saved base, applying the set uses the task form's normal defaulting. A saved base is
copied into the new task row, while the task branch or local checkout remains a separate choice.

Define a set in either place:

- **Settings → Workspaces → _workspace_ → Repositories**, in the **Repository sets** section: create,
  rename, add or remove repositories, set each member's base branch, reorder them, reset saved bases,
  and delete.
- **New Task → Sets → Save as set**, which captures the repositories currently selected in the form
  without disturbing the task you are creating.

Each set contains a repository only once. If the form contains several rows for one repository,
**Save as set** keeps the first row and its base choice. The dialog reports additional rows separately
from rows that are not workspace repositories. The task draft keeps all its rows.

Apply one from the **Sets** control beside **add repository** in **New Task** and **New subtask**.
Applying a set adds one row per repository, in the set's order. It is additive and repeatable:

- a repository already in the form is skipped, so applying the same set twice changes nothing and two
  overlapping sets give you the union;
- rows you already configured are never discarded or reordered;
- a repository that has since been removed from the workspace is skipped, and the dialog says how
  many were skipped.

Applying a set only fills the form. Nothing is saved until you create the task, so the repositories
the task ends up with are whatever the form holds when you submit.

Each set member's base selector includes **Task default**, with the repository's current default branch
shown as context when available. Open a selector to load its branch list. If a saved branch no longer
exists, the form keeps that value visible as unavailable and blocks task creation until you select an
available branch or **Task default**. For local execution, the saved base is used separately from the
repository's current checkout branch.

Sets are also available over the API for scripted setup:

```text
GET    /api/v1/workspaces/:id/repository-sets
POST   /api/v1/workspaces/:id/repository-sets   {"name","description","repositories"}
GET    /api/v1/repository-sets/:id
PATCH  /api/v1/repository-sets/:id              any of name, description, repositories
DELETE /api/v1/repository-sets/:id
```

`repositories` is an ordered list of objects. Each object has a `repository_id` and an optional
`base_branch`; an empty or omitted base uses task defaulting. A supplied list replaces the whole
membership list, which is also how you reorder one. Omit the field to leave membership untouched.
Existing clients may send ordered `repository_ids`; those members have no saved bases. Do not send both
member fields in one request. Omitted `name` and `description` fields are also preserved; send an empty
description to clear it. Concurrent updates to different fields preserve both changes. Updates to the
same field use the last committed value, and each supplied membership list replaces the entire list.
The same five operations exist as
`repository_set.list|create|get|update|delete` WebSocket actions, and
`repository_set.created|updated|deleted` notifications keep every open client current. See
[WebSocket API](websocket-api.md).

Sets are workspace-scoped and shared: everyone who can see the workspace sees and can apply its sets.
A set name is unique within its workspace, compared case-insensitively. Deleting a set removes the
grouping only, never a repository; deleting a repository removes it from every set and leaves the sets
themselves in place. Sets are available while editing a task repository draft and append registered
workspace members without changing existing rows. Unregistered local paths and pasted URLs are not
saved as set members. On an executor that cannot run a multi-repository task the control still
works; the executor picker marks that profile unavailable once several repositories are selected,
exactly as when you add the rows by hand.

</details>

### Add sources to an existing task

<details>
<summary>Adding sources details</summary>

For an idle, non-archived task with a prepared workspace, open the **Files** panel and choose **+ > Add repositories or folders**. This works for repository-backed tasks, Local folder tasks, and scratch tasks when the executor supports the selected source kind. Use **Add repository** to choose a workspace repository, an existing local Git checkout, or a provider-backed/pasted remote URL. The workspace option shares task creation's saved/discovered selector, refresh, and create-repository actions. Use **Add folder** for an arbitrary local folder on **Worktree** or **Local/Local PC**. Add one or more rows in a single submission. Repository rows choose a base branch once; the flow does not ask for a second checkout branch. Local/Local PC uses the user-owned repository's current checkout and never switches it. The whole mixed batch succeeds or fails together.

The list and search results use the same **Repository order** as New Task. Adding a repository to one of your tasks updates your history when you save.

The task must be idle: Kandev disables the action while a turn or tool call is active, and rejects a race without changing the task. Desktop opens a dialog; phones open the same flow in a full-height drawer. On success, repositories appear in Files and repository-aware Changes, branch, editor, and pull-request surfaces; folders are Files-only.

Before submission, the dialog or drawer summarizes the effect on the workspace, session context,
and running processes. **Cancel** or closing the surface sends no request and changes nothing. A
submitted batch remains all-or-nothing.

For a single-repository Worktree task that still uses the repository as its workspace root, a
repository, folder, or mixed batch lets you choose **Inside kandev/** or **Inside the current repository**. Both
choices keep the agent CWD and running workspace processes unchanged. Kandev records the selected
relative path, previews the destination, and protects the outer repository from staging the nested
worktree. The **Expand workspace root** choice remains unavailable until explicit idle session
recovery is available. A task that already starts in a parent workspace uses the current-root placement.
Previews support saved repositories, local Git paths, and remote URLs.

Local folder, Local scratch, and supported remote/container workspaces keep their established root,
agent CWD, and running processes unchanged. Local sources are live links into the current workspace;
folder edits therefore affect the original host folder. Agent access rules still apply. Docker, Kubernetes, SSH, and Sprites clone
repository sources inside the current executor workspace. Local Git rows need a cloneable origin on
those executors. Host folders are unavailable there; **Upload folder** remains a separate copy flow
when uploads are supported. This current-workspace flow does not expand the root or replace a native
provider session. See [Executors](executors.md#workspace-sources) and [Coordinate work](coordination.md#add-sources-after-creation) for runtime limits.

### Attachments and local-change consent

The task prompt supports image, audio, and resource attachments. Kandev accepts at most 10 files per submission, with a 100 MiB raw limit per file and a 100 MiB raw aggregate limit. Files are uploaded over authenticated HTTP before the task or message is submitted, so the task-create JSON and WebSocket frames carry attachment descriptors rather than base64 file contents. An upload that is still in progress or has failed must finish or be retried before the prompt can be sent. Removing a staged attachment discards its private upload; unclaimed uploads expire automatically after 24 hours. This prompt-attachment limit does not change the separate 10 MB task-document upload contract.

Task-session chat uploads files to the task's workspace. It also works when you open a task from Office before a Kanban board loads. If Kandev cannot find the workspace, the draft keeps the files and text. Kandev blocks message and plan implementation actions while an attachment has no upload descriptor. You can retry the workspace lookup. You can still send plain text. A restored attachment is uploaded before use when its bytes can be recovered; remove and reattach it if they cannot. Office thread comments use a separate API for text feedback. Office run transcripts remain read-only.

During workspace preparation, the initial message shows your uploaded screenshots and file labels. You can open image previews before the agent starts. The preview survives a page reload and remains visible if preparation fails. It does not indicate successful delivery to the agent.

Open an image attachment or composer image to inspect it. The preview starts in
**Fit**; select **Actual size** and scroll within the image to see fine detail.
Select **Fit** to return to the whole image.

Creating a fresh local branch is available only with the local executor. If the checkout is dirty, Kandev lists the affected paths and requires explicit consent before discarding those local changes. If another path becomes dirty after the warning, creation fails with a conflict and asks for consent again. Save or commit work before approving this operation.

</details>

## Start a task

A task created with **Create without starting agent** opens in a prepared workbench. Review its repository, branch, executor, profile, and initial prompt, then select **Start agent**. The run stays in the task conversation, where environment preparation, tool calls, permission requests, and the final response remain inspectable.

<DocsVideo
  webm="./media/feature-guides/task-start-agent.webm"
  mp4="./media/feature-guides/task-start-agent.mp4"
  poster="./media/feature-guides/task-start-agent.webp"
  title="Start an agent on a prepared task"
  caption="A prepared task starts its selected agent in the workbench and reaches a completed response."
/>

If the selected profile is unhealthy or incompatible with the executor, fix that configuration before launch. Starting an agent is separate from moving the task through its workflow; entry actions and turn-complete transitions can move or restart work afterward.

When you send the first message from Chat on a prepared task, Kandev keeps the task description in the first user prompt and places your instruction after it. This also applies if the backend restarts after workspace preparation but before the first user prompt is accepted. The combined prompt is stored and remains after reload. Later messages contain only their own text.

### Show changed files after a turn

After a completed turn, Kandev can show a changed-files card below the agent reply. The card summarizes repository changes captured between that turn's start and end.

This preference is on by default. If you saved a choice, Kandev uses that choice.

To change it, open **Settings > Preferences > Task Behavior > Conversation**. Set **Show changed files after each turn**, then select **Save changes**.

Each card uses retained data for that turn. Later edits, commits, or branch changes do not rewrite it. Select **Open diff** to review the full turn. Select a file row to open its historical diff. On a phone, the diff opens in a full-height drawer.

The diff shows the selected file’s full path and its previous path after a rename. If a file list fails to load, select **Retry**.

For a new capture, Kandev compares the turn with its captured history. If the branch integrates upstream commits during the turn, for example with a rebase or merge onto the configured comparison target, the card excludes those upstream changes. Starting local edits stay in the baseline, so a later revert still appears as a turn change. If Kandev cannot separate the history safely, the affected repository reports an unavailable comparison and does not show whole-repository totals as turn edits. Other repositories in the same turn remain usable.

Older captures keep their original files and counts with repository-change wording. Kandev does not reconstruct missing history from the current checkout.

Some captures are partial or unavailable. A completed turn with no recorded file entries has no card; this does not prove that a failed capture had no changes. A turn whose summary is unavailable or failed has no card, even when it retained file entries or a history comparison. Partial summaries with usable changes keep their card, label the state, and identify the affected repositories. The selected historical diff still explains why an unavailable comparison has no totals.

Kandev keeps the file counts and names after history compaction expires the diff. The card then shows an expiry message and does not replace the historical diff with current workspace content. The **Changes** panel continues to show the current workspace and Git history.

Saved files stay available while the remaining content is preserved. A selected file whose content is still pending shows the usual loading state. If preservation stops, the missing files report an explicit unavailable reason.

By default, a running session keeps the coarse **Generating** state and queues
another message even if Kandev detects background work. Operators can opt into
the high-risk **Claude background prompt handoff** feature toggle for controlled
testing. With that experiment enabled, a Claude Code session shows **Working in
background** after its foreground yields while a recognized async subagent,
`run_in_background` shell, or Monitor remains active. A follow-up is then sent
immediately and the child may continue streaming. Other providers and
foreground-generating Claude turns retain the coarse queueing behavior.

### Inspect background work

A chip above the message box shows what is running in the session, for example
**2 agents · 2 background**. Agents are subagents that the main agent or another
subagent started. Background jobs are other work, such as shells and monitors.
The chip adds a failed count when an agent or a job failed after your latest
message, and clears that count when you send a new message. The chip is absent
when nothing runs and nothing failed recently.

Select the chip to see an **Agents** section and a **Background jobs** section
without leaving your draft. Each section appears only when it has entries. The
list shows elapsed time when the agent supplies a valid start time.

Select a job to open a central tab on desktop or a full-height view on a
phone. Choose **View all** in the Background jobs section to open the
Background Work overview. Closing the list, tab, or detail view leaves the job
running.

Cursor shell watches also appear as Monitor entries. An explicit ACP failure
appears as Failed. A cancelled prompt interrupts only its watches that are still
running, and a replaced native session leaves unresolved watches as Unknown.
These states describe the watch, not the shell process. Cursor does not provide
shell output, controls, or an exit status in this view.

The overview has two tabs. **Active** lists running and waiting jobs. **History**
lists completed, failed, interrupted, ended, and unknown jobs. Each tab shows its
count before you search, and search filters the selected tab. Select anywhere
in a job row to open its details. The row says **No output** when there is no
output to show, or **Output unavailable** when the source provides no readable
output. Long commands truncate in the list. Desktop detail starts with a
one-line command preview. Select **Show command** to expand the full command,
or **Copy command** to copy it with its original spacing and line breaks. On a
phone, the full command wraps inside the detail view and **Copy command** stays
beside it.

Background Work stays reachable when no jobs are running. On desktop, open it from the
**+** panel menu. On a phone in a managed session, choose **Views > Background Work**. A job with unknown activity
appears in History with its actual **Unknown** status and never implies
completion. Unknown work can return to Active when new evidence arrives.

Background Work is available in all managed sessions. Each provider determines
which jobs and controls are available. Observation-only jobs have no controls.
The Claude background prompt handoff experiment remains independent.

The chip never changes how a prompt is admitted. A foreground that is still
generating keeps its normal **Queue** behavior. An idle foreground accepts an
ordinary new prompt while earlier jobs continue, and those jobs keep their
identity and history across the new turn.

What a job row can show depends on the agent runtime:

- **Running and waiting** counts come from a runtime that reports current job
  activity and later completion.
- **Unknown** means Kandev identified the launch but cannot establish current
  activity, for example after a reconnect or when the runtime ends delivery with
  the foreground prompt. Unknown is neither success nor verified running work.
- **Completed** and **Failed** rows stay reachable after the active count reaches
  zero. A failed row keeps its exit status and retained output when the runtime
  reports them.

When Kandev verifies that the owning agent process has ended, its jobs stop
contributing to the active count. Their history stays reachable when you
restart the session.

For a stable OpenCode v2 release at or above 2.2.0, the optional **OpenCode
integration plugin** can settle a detached shell job from the native exit event.
A job can therefore move from unknown to completed, failed, or interrupted
after the foreground prompt ends. The plugin is off by default; see
[Agents and profiles](agents-and-profiles.md#opencode-terminal-outcomes) for
activation and compatibility. Without the plugin, or on an ineligible runtime,
the job keeps the unknown fallback.

Controls appear only when the runtime advertises them and the job is currently
actionable. Runs that provide observation only, such as a detached OpenCode
shell launch without the integration plugin, show no Stop, Interrupt, or input
controls, and their output is labeled unavailable rather than shown as live
logs. The launch banner in the original tool message is not live command
output.

### Follow subagents

Each subagent has one line in the chat where it was launched. The line shows
its state, title, and latest known step or result. Select the line, or select
the agent from the chip, to read its work in its own tab on desktop or in a
full-height view on a phone.

The agent view shows the prompt, messages, tool calls, and result that the
provider shares, and the reported model, usage, and resume count. New messages
appear while the agent runs. Select **Load earlier** for older messages, or
**Show in chat** to return to the launch position. **Stop** appears only while
the agent runs and its provider supports stopping it. Closing the view leaves
the agent running. Permission requests from a subagent stay in the main chat,
below its line.

On desktop, an **Agents** tab appears in the right panel when a subagent starts,
without changing your selected tab. It lists the session's agents, with nested
agents under the agent that started them. If you close the tab, it stays closed
for that session. Reopen it from the **+** panel menu or with **View all** in
the chip's Agents section. On a phone, choose **Views > Agents**.

Two states need explanation:

- **Started** means the provider confirmed a background launch but does not
  report progress or an outcome.
- **Unknown** means the main agent or its connection ended before the provider
  reported an outcome. It does not mean that the agent completed.

Subagents appear in the Agents list, not in Background Work. See
[provider support](agents-and-profiles.md#inspect-agent-background-work) for what
each agent shares.

### Prevent auto-start on open

Under **Settings → Preferences → Task Behavior**, the **Prevent auto-start on open**
preference is off by default. When enabled in the web app, opening or refocusing
a task never launches or resumes its agent on its own; it shows the **Start
agent** button or the composer start hint instead. The preference applies in
three situations:

- **Opening a task in the final step of its workflow.** The task opens with a
  prepared session and the agent stays stopped until you select **Start agent**.
  Opening the same task with the preference off keeps the workflow step's
  normal auto-start behavior.
- **Opening an idle session that needs a resume after a restart.** When this
  preference is off, opening the task can resume its existing conversation.
  When it is on, the agent stays stopped until you select **Start agent** or
  send a message. The previous prompt is not replayed.
- **Opening or refocusing a session paused by the workspace ACP idle policy.**
  When this preference is on, the session stays suspended and the composer
  shows the start hint. Sending a message resumes the same conversation once.
  With the preference off, opening or refocusing the task resumes the session,
  except for [Agent Sandbox conversations](executors.md#run-tasks-with-agent-sandbox),
  which stay parked on focus. Send a message to continue a waiting conversation;
  an actionable workflow event can also wake it. **Resume** remains available for eligible stopped or failed sessions.
  A completed session keeps its terminal recovery actions instead of the
  composer hint.

Separately, after a backend restart Kandev runs a bounded background pass over
eligible interrupted sessions. It does not wait for you to open or focus each
task, and this preference does not disable that recovery. Kandev restores a
session only after it verifies the saved owner and native conversation. If the
owner, conversation, or delivery evidence is missing or changed, that session
stays blocked with its available recovery controls. See [Manage session state](sessions-and-review.md#manage-session-state) for those controls and recovery details.

After a verified restore, the same conversation shows one informational
interruption message and the normal composer. Kandev does not resend the
interrupted prompt. Existing failed sessions that meet the same identity and
delivery checks are included in the first startup after an upgrade.

Restart recovery also checks automatic workflow starts that were accepted but
never delivered their step prompt. It resumes that entry through normal capacity
and dependency admission. A hold step, deferred start, workflow queue, or Office
owner keeps its existing control of the task. An earlier visit to the same step
does not consume a newly accepted entry, and a prompt already accepted for the
current entry is not replayed.

The preference only gates passive opening and focus recovery in the web app.
Choosing **Start agent** (or a workflow step transition) always starts the
agent as usual, and a failed or interrupted session still shows its recovery
actions. Other clients and direct API calls do not enforce this web preference.

An interrupted task keeps its warning until the affected session accepts a new
prompt. Restoring the conversation does not clear the warning. A prompt that is
rejected, remains queued, or has an unknown delivery result also keeps it. If
another session on the task is still interrupted, the task keeps the warning.

## Use agent commands in the composer

In task Chat or Quick Chat, type `/` to browse the commands advertised by the
active agent. Select an entry with the arrow keys, Enter, Tab, a pointer, or a
touch. Selection adds the command to your editable draft. It does not send a
message or change the session configuration. Review the draft, add context if
needed, then select **Send**.

Kandev labels a command as a skill only when the agent identifies it as one.
For example, Codex ACP advertises `$retro`; the menu shows `/retro` with a
localized **Skill** chip, while the submitted command remains `/$retro`.
Commands without classification keep their advertised names and have no
inferred chip.

Verified mode-command metadata adds a **Mode** chip. Kandev shows **Active**
only when the session has confirmed that mode. A command can also show its
advertised argument hint, such as `/goal`'s supported arguments. These labels
and hints describe the command; they do not apply it until you send the draft.
Pasted rich text does not create a command chip; Kandev uses its visible plain text.

In task Chat, confirmed changes appear in one muted system message, such as
“Changed model `Sonnet`, mode `Plan`.” Changes before the next turn share that
message, with the latest result for each setting. Unconfirmed changes appear
in red with a message that explains the outcome.

Settings you choose before the agent starts appear as “Saved … for agent
startup.” When the agent starts, later changes appear in a new message.

A supported configuration command such as `/model <id>` can also report the
setting that the agent applied. Kandev shows that result beneath the command
for a short time. If the agent does not report a clear change, the message
says that the requested setting could not be confirmed. Reloading the page
clears these feedback messages.

## Recover from provider errors

### Connection loss

After a recognized connection loss, Kandev can continue an unfinished request
on the same live Cursor runtime when conversation evidence is valid. A
foreground tool can remain pending after its permission is resolved. Cursor
inspects this pending work and chooses what to do next. Kandev sends a hidden
`continue` prompt. It does not resend the original prompt or replay pending tool
calls. Cursor can repeat an action, so this policy does not promise exactly-once
effects. Failed, cancelled, unknown, or background tool work still requires
your review. If the runtime is unavailable or evidence is incomplete, Kandev
leaves the session waiting for you. A new message, a session change, **Cancel**,
or a backend restart stops pending automatic recovery.

### Prompt errors on a usable runtime

When an ACP agent returns a prompt error while its process and ACP connection
are still usable, Kandev ends that turn with a quiet error row and keeps the
same native conversation. This includes generic internal, database,
authentication, quota, and invalid-model errors. The composer stays available,
so your next message runs on the existing runtime instead of starting a new
conversation.

Retention is not a retry. Kandev does not replay the failed prompt and does not
start automatic recovery for an error class that has no existing policy. Chat
shows one quiet row saying **The agent couldn't finish this turn.**, with the
original failure behind **Show details** and no red text or warning surface.
The task row keeps an error badge until you select **Dismiss** in the current
failed-turn row, use the task menu **Dismiss turn error** action, send a new
prompt after the error appears, or select **Continue**. **Continue** sends one
visible `continue` message to the same conversation, then acknowledges the error
after the message is accepted. It keeps your composer draft and attachments, and
it is unavailable while another turn or automatic recovery owns the session.
Older failed turns keep the sentence and **Show details** without live actions.
A real process exit, transport loss, or recovery failure still uses the normal
runtime recovery controls.

### Model capacity

Kandev supports live model-capacity recovery for tested Codex and OpenCode ACP
profiles in interactive tasks. OpenCode can run its own short retries first. A
native retry does not start a Kandev retry and does not use the Kandev attempt
budget. When OpenCode ends those retries with a capacity refusal, Kandev keeps
the same runtime and continues the unfinished turn there.

Kandev retries a model-capacity error when the runtime supports live
continuation and at least one tool has a confirmed result. On a supported Codex
conversation, a command that ended with a confirmed nonzero terminal exit also
counts: its real failed result stays in the conversation, but it no longer
blocks recovery by itself. Kandev keeps confirmed actions in the conversation.
It asks the agent to continue without repeating those actions. This does not
guarantee exactly-once effects.

Kandev makes up to 11 additional attempts within 30 minutes. Waits increase
from 5 seconds to a maximum of 5 minutes. A short provider wait hint can raise
one of the first five waits. It never shortens a wait. The inline notice shows
the attempt count, next retry, deadline, and **Cancel** action. A new message, a
session configuration change, or **Cancel** stops pending recovery. A backend
restart also stops automatic recovery. It does not restore the retry schedule.
The deadline does not stop a turn that is already running.

Kandev leaves a model-capacity error for you to handle when a tool or permission
is pending, a tool outcome is uncertain, a non-command tool failed, a command
failed without confirmed terminal evidence, background work is unaccounted for,
the provider does not support live continuation, or the runtime is unavailable.
Review those tool results before you choose a manual next step. The composer
stays available for a new message. These limits apply to capacity recovery.
Connection-loss recovery uses the normal short retry policy.

## Answer clarification questions

When an agent asks a clarification question, answer it from the question panel
while the session is waiting. If the question becomes inactive before you
answer, its entry remains in the conversation with **Answer as new message**.
That action includes the question and your answer in a normal conversation
message. It does not reopen the old tool request.

Normal message rules still apply. An idle session receives the message; a busy
session sends or queues it according to its current input mode. If delivery
fails, the form keeps your answer so you can retry. **Close question** removes
the answer surface without sending anything, while the question stays in the
conversation history.

Unfinished answers stay with their question when you switch tasks or sessions
and come back. This includes text you have typed but not sent, selected options,
and your position in a multi-question bundle. Drafts last for the current
browser page: a reload, logout, or different signed-in user clears them. Kandev
keeps up to eight unfinished question bundles at a time and discards the least
recently used one after that.

## Task dependencies

A task can declare that it **depends on** one or more other tasks. This is a
peer relationship and is separate from the parent/child subtask hierarchy: a
subtask says "B is part of A", a dependency says "B cannot start until A
finishes". The two can be combined freely, including a dependency between a
task and its own child.

Dependencies form a graph, not just a line. A task can wait on several
predecessors and can itself block several dependents. A link that would close a
cycle is rejected when you try to create it, and the offending path is shown so
you can see which link to drop.

### Declare dependencies

Dependencies are declared in the **New Task** dialog under **Depends on**, or
by an agent over MCP. To change them later, open the task's **Edit** dialog
and update its dependencies, or use the MCP tools. The dependency chip and the
task graph only display dependencies; they do not edit them.

### What blocked means

A task with at least one unfinished predecessor is **blocked**. Blocked tasks
show a badge on their Kanban card and a dependency chip in the status row above
the chat box, next to the pull request chip. The chip reports both directions,
the tasks this one waits on and the tasks waiting on it, and each entry links
to that task.

While a task is blocked, no automated path starts it. That covers workflow
**On Enter** auto-start, promotion out of a WIP queue, integration watchers,
and dependency resolution itself. You can still press **Start agent**
yourself; a manual start is an explicit override, not an error.

A blocked task does not take a WIP slot on its own. When a step with a WIP limit
pulls work, it skips blocked tasks and takes the next task that can start.
Skipped tasks keep their place and are pulled once their dependencies complete.
If you move a blocked task into the step yourself, it takes a slot if one is free.

When a dependency resolves, Kandev leaves other blocked tasks in their current
steps. A task with a saved start intent in an auto-start feeder runs there
before a pull can move it to another step.

### Chains that run themselves

A task created with dependencies and an agent start request does not launch
immediately. It records the start as an intent, and Kandev launches it once
every predecessor has completed successfully. Setting that up along a path
produces a chain:

1. Create task A normally.
2. Create task B with **Depends on** set to A.
3. Create task C with **Depends on** set to B.

Starting A is the only manual step. When A completes, B starts. When B
completes, C starts. A is never restarted.

Auto-start grants eligibility, never a bypass. If a task's dependencies have
resolved but the target step is at its WIP limit, the task stays queued and
launches when the queue promotes it, exactly as any other queued task would.

### When a predecessor does not succeed

Only successful completion resolves a dependency. A predecessor that ends in
**Failed** or **Cancelled** leaves its dependents blocked, and the blocked
reason names the failed task rather than reporting a generic wait. The chain
stops there and waits for you. Kandev never retries a failed predecessor on its
own and never quietly drops the link.

Three things clear it, all of them deliberate: retry the predecessor until it
succeeds, remove the link over MCP, or start the dependent manually.

An **archived** predecessor keeps its outcome: **Completed** resolves the
dependency, **Failed** or **Cancelled** keeps the dependent blocked, and
unfinished work stays pending. Archiving does not remove the link.
**Deleting** a task removes its links in both directions, and any dependent
that was waiting only on it becomes unblocked. That dependent is not started:
deletion is not success.

### See the dependency graph

The task graph draws tasks as cards and dependencies as arrows, so you can see
what runs first, what waits, and what can run in parallel. It is read-only:
change links in the task's **Edit** dialog or over MCP.

There are two graphs:

- **Task graph tab.** Inside a task, select the hierarchy icon at the right of
  the status row above the chat box, after token stats and Share, or
  **View graph** in the dependency chip. The icon appears only when the task
  has a parent, subtasks, dependency links, or related tasks. The tab opens
  beside the chat and follows the task you are viewing.
- **Board Graph view.** On Home, select **Graph** in the view switcher, next
  to **Pipeline**. Each workflow lane shows the tasks the board currently
  shows, after filters and search, with subtasks framed by their parent.

To jump to one task in the graph, right-click it in the sidebar or on a Kanban
card and choose **Show in graph**. The board Graph view opens with that task
selected and in view.

Reading the graph:

- Each card shows a **step** number. Step 1 waits on nothing shown in the
  graph; every other task sits one step after its last predecessor.
- Arrows run from a predecessor to the task that waits for it. A solid grey
  line is done, a dashed line is waiting, and a red line means the predecessor
  failed.
- Turn on **Parallel steps** to lay tasks out by step. Each step gets a band
  that says how many of its tasks can run in parallel.
- Hover or focus a card to highlight everything it waits on and everything
  waiting on it.

In the task graph tab, **Subtasks** shows the task's subtasks (or its parent's,
when the task is itself a subtask), and **Chain** shows everything the task
waits on and everything waiting on it, across workflows. Select a card to open
that task. On the board, a click selects a card and **Open task** goes into
it; double-click opens it directly.

<details>
<summary>Limits and phones</summary>

- The task graph tab shows at most 200 tasks and says so when it is cut short.
- On the board, each workflow lane is its own graph. A dependency on a task in
  another workflow is not drawn there, so the step and parallel counts only
  reflect links inside the lane. Use the task graph's **Chain** mode to see
  links across workflows.
- On a phone, the graph icon and **Show in graph** open a full-screen sheet.
  Pan with one finger, pinch to zoom, tap a card to open it, and long-press
  to highlight its chain. The board Graph view, like Pipeline, is shown as
  Kanban on a phone.

</details>

## Find and organize tasks

To include tasks without a repository, open the sidebar filters and select
**None** in a **Repository** filter. With the **in** operator, select **None**
together with named repositories to include both. Save the view to retain the
selection.

In **List** view, compact and detailed task rows show critical, high, and low
priority indicators after the task title on desktop and phones. Medium priority
remains unmarked.

Press **Cmd/Ctrl+K** and choose **Go to archived tasks** to open the current
workspace archive. The shortcut starts with an empty search, all workflows,
and all repositories. It keeps your saved board filters.

In desktop **List**, use the archive, workflow, and repository controls above
the task rows. Search and filters use the same scope as the result count and
pages. Choose **Clear filters** to remove them. This keeps the sort, grouping,
and task-row settings.

On a phone, the tabs below the header show the saved views for the current
workspace. They use the same filters and sort rules as **Tasks** in the desktop
sidebar. Tap the **List** control to change the layout or edit the selected
saved view. The editor includes filters, ordered sort rules, grouping, task-row
settings, and automatic colors. Save or discard view changes in the editor.

Tap the search icon to show the search field and **Filters** button. These
controls temporarily narrow the selected saved view. They do not change its
saved filters. Choose **Clear filters** to remove the temporary search and
result filters. Opening an explicit list link keeps its scope through reload
and browser history without changing your saved view. Links to another
workspace select that workspace before loading tasks. If the workspace lookup
fails, select **Retry**. If the workspace no longer exists or is unavailable,
select **Home** to return to your task overview.

On desktop and tablet, the header switches between **Kanban**, **Pipeline**,
**Graph**, **Threads**, and **List**. Kanban and Pipeline show the same workflow
steps in different layouts. Graph shows the board's tasks as a dependency graph;
see [See the dependency graph](#see-the-dependency-graph). Threads shows agent conversations side by side. Kandev
remembers the last selected view in that browser on the current device. Phones
offer **Kanban**, **Threads**, and **List** under **View options**, with a native
Threads deck showing one conversation at a time. A saved desktop Pipeline or
Graph preference is kept but shown as Kanban on the phone. The standalone desktop **List** keeps its
own sort and grouping preferences.

Kanban and List share a compact phone header showing the workspace and current
mode. Tap the **Kanban**, **Threads**, or **List** control to open view options.
The hamburger opens app navigation, including the workspace picker and
**Home**. In Threads, tap the view name to choose a saved Threads view. In
Kanban, **Search tasks** lives under **View options**. Selecting it reveals and
focuses the search field below the header. Selecting it again hides the field
and clears the query. In List, the search icon reveals the hidden search and
temporary-filter row.

Under **Settings → Preferences → Appearance → Startup Page**, choose a destination, then select **Save changes**:

- **Task overview** (the default): open the last listing view used on this device, including Threads.
- **Last visited task**: resume the most recently opened task in the current workspace on this device when Kandev starts or you open the bare home address. If no matching task exists, open the remembered listing instead. Home navigation does not resume the task.
- **Threads**: always open Threads on startup and Home navigation in the selected workspace, even after using a different listing view. This saved choice follows your user across devices; changing a listing view does not change it.

Office workspaces keep their Office Home while Office is enabled. With Office disabled, Home keeps the workspace and uses the task-listing startup choice.

Explicit view selections (including Kanban, Pipeline, and List), task, session, workflow, overview, and focused Threads links keep their destination on reload instead of applying the saved Threads default. A task's **Task overview** or Back action still opens the overview family using the remembered listing; it does not apply the fixed Threads default.

By default, on desktop, hover over the collapsed sidebar for half a second to reveal its full navigation without moving the page. It closes when the pointer and focus leave the sidebar and its menus. Select **Expand sidebar** to keep it open. On phones, use the existing navigation menu by tapping its button.

In **Settings → Preferences → Appearance → Sidebar**, turn **Show sidebar on hover** on or off and set **Hover delay (ms)** from 0 to 5000 (default 500). Zero reveals immediately. Choose **Save changes** to apply the settings across your browsers. Turning hover off retains the delay and leaves explicit expansion available. You can edit these preferences on a phone, but hover activation requires a mouse or trackpad.

The **TASKS** list in the left sidebar can combine up to ten sort rules. Each later rule breaks ties from the rules above it. This is separate from sorting in the task **List** view. For example, **Running first → Red first → Last activity newest first** puts running red tasks first, running tasks with other colors next, non-running red tasks next, then the remaining non-running tasks. Newest activity orders tasks within each set. Move a rule to change its priority or remove it to stop using it.

| Sort rule                  | Meaning                                                                                                                                                                                                                                   |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Running**                | Tasks with a running session, primary or secondary, rank first or last. A running included subtask also promotes its parent. Workflow placement alone does not mean that an agent is running.                                             |
| **Color**                  | A chosen named color ranks first or last by the marker shown on each task. An automatic color rule takes precedence over a manual color. The marker is personal and does not change shared task priority.                                 |
| **Priority**               | Critical, high, medium, then low tasks, or the reverse. The rule uses each task's own priority, so a subtask does not move its parent.                                                                                                    |
| **Updated**                | The last task summary refresh. Background events, such as pull-request status changes, can change this time.                                                                                                                              |
| **Last activity**          | The last real user or agent action. Opening or focusing a task and background provider polling do not change this time. When a view includes this rule, each row shows its own activity time, while included subtasks help order parents. |
| **Created, Title, Status** | These fields can also order tasks in either direction. Manual order remains available as a standalone choice.                                                                                                                             |

On desktop, open **Sort** from the sidebar filter button. On a phone, open **Tasks**, tap **Sidebar filters**, then expand **Sort**. Each field can be set to its first or last order. Drag a rule by its grip to change its priority, or open **More** and choose **Move up** or **Move down**. The saved view keeps the rule sequence. With no later rule, the sidebar's usual tie order applies. Automatic color rules and task-row details use the same grip and **More** menu. Color-rule changes apply immediately; sort and task-row changes follow the view's save or discard controls.

When tasks are grouped, expand **Group by** and use **Indent grouped tasks** to align the rows with the normal sidebar inset. It is enabled by default. Turning it off removes only the group inset; headings, counts, collapse controls, and subtask nesting remain.

Expand **Task row** in sidebar filters to choose the details shown below each title and the value on the right. Choose **Nothing** on the right to hide change-request status icons; pull request numbers remain available as a separate detail. The task actions menu remains available.

On a phone, tap the three-dot **Task actions** button beside a sidebar task. The sheet shows the task title. Swipe up in the action list to reach actions such as **Archive**. Choose **Priority**, **Link**, or **Move to** to see its choices. Use **Back** to return to the action list or **Close** to dismiss the sheet.

To flag a task, right-click its sidebar row and choose **Add flag**. Enter a note and choose **Save**. A red flag appears beside the title. Anyone who can see the task can read the note. The limit is 1,024 UTF-16 code units. Most characters count as one unit, and many emoji count as two or more.

To read a saved note, hover over the flag or focus it with the keyboard on desktop. On a phone, tap the flag. Both previews are read-only.

To edit a note, right-click the row on desktop or open **Task actions** on a phone. Choose **Change flag** → **Edit flag**, then **Save** or **Cancel**. To clear the flag immediately, choose **Change flag** → **Remove flag**. For an unflagged task, the phone’s **Task actions** menu offers **Add flag**.

Each sidebar view shows up to 100 task rows at a time. Views with more than 100 matching rows show **Previous** and **Next** controls. Filters, grouping, and collapsed groups are applied before paging, so headings do not use task slots. Paging keeps the open task and conversation in place. This applies to active and archived tasks in built-in, saved, and draft views.

An active plugin can add **Plugin groupings** to the saved-view selector. On a
phone, open the navigation menu's **Tasks** section and tap **Plugin groupings**;
the same chooser is available in the task switcher. Selecting a grouping creates
a normal saved view or reuses its unchanged generated view. Save or discard an
existing draft before selecting one. Renamed/custom views are not overwritten.

Plugin grouping covers all authorized matching roots before pagination, not just
the currently loaded page. A root with multiple values appears in each matching
colored group, with its subtasks beneath each occurrence. **Untagged** contains
roots without a value. The footer reports unique tasks separately from pages of
display occurrences; repeated rows still navigate, select, and act on the same
task. Group collapse belongs to the saved workspace view, while subtask collapse
applies to the canonical task.

Changing a draft's grouping starts its groups expanded. Collapse choices made
in that preview belong to the draft: **Discard** leaves the saved view unchanged,
while **Save** and **Save as** retain the preview's choices. A copied view's
collapse choices remain independent of its source.

If the plugin is disabled, unavailable, or returns an incomplete classification,
the saved view remains selected with its original grouping. Enable the plugin,
use **Retry**, or choose another view. Recovery restores the grouping without
rewriting your settings. This is separate from plugin Sort/Group choices in the
main **List** view, which still apply only to its loaded page.

Views already covered by the current homepage data appear immediately, without
another sidebar request. Larger covered views also page through the data already
loaded. Archived views and incomplete data use bounded server pages.

Returning to a recently opened server-backed view can show its first page while
it refreshes in the background. Refreshing keeps the list in place; no updating
banner shifts the rows. These pages are kept only in the current browser session,
for up to five minutes. Task changes, workspace changes, and signing out invalidate
the relevant pages. Switching views leaves your open conversation in place,
including in the phone **Tasks** drawer.

Collapsing a repository group or a task's subtasks keeps the other rows visible
while its page refreshes. Expanding shows already available rows immediately;
any additional rows appear when the refresh finishes. This also applies in the
phone **Tasks** drawer and navigation menu.

If a temporary sidebar read fails, Kandev retries it automatically for up to
about thirty seconds. The current rows stay in place, and no warning appears
while those retries continue. If recovery stops, the sidebar shows one message,
and **Retry** starts another bounded attempt. Rows already shown remain visible.
A temporary problem that clears during the retry window needs no action. Access
or missing-resource failures are reported immediately without automatic retries.
If a filter is invalid, use **Filters** to correct the indicated selection
instead.
Repository and workflow selections support up to 1,000 values per filter; the
limits apply to each selected value, not to the combined selection.

- Search matches tasks without changing their state.
- On Kanban and Pipeline boards, selecting a repository includes tasks linked to it, including tasks whose primary repository is different.
- The display menu groups its controls into collapsible sections. Board **Filters** cover **Workflow**, **Repository**, and **Priority**. Workflow and Repository accept any number of selections; selecting none means all, and the collapsed summary lists the selections. With two or more workflows selected the board shows only those swimlanes. List has its own workflow and repository controls above the rows, and the same multiple selections apply to them. Registered plugin filters remain in display settings when available. **Sort**, **Preview panel**, and **List rows** appear where applicable. Each section shows its current values while collapsed.
- In Kanban/Pipeline, each workflow lane has a **Columns** menu to hide individual steps. Unticking a step hides its column and tasks on that board, scoped to its own workflow. Tick it again to show it.
- The optional **Auto-hide empty columns** setting collapses unoccupied steps without changing manual choices. Auto-hidden steps return as move destinations while a task is being moved. Manually hidden steps remain unavailable for pointer and bulk moves.
- On phones, tap the listing-title dropdown to open **View options**. Change display settings or columns for the focused workflow there.
- In **List**, the display menu can enable **Show task details** to include available repository, description, pull-request, session, parent, review, and archive context in each row. This option is off by default and follows the user across devices.
- **List** can group by **Workflow step**, **Workflow**, **Repository**, or **None**. Workflow step uses configured step names and order, such as Backlog, Work, or Review. The icon on each task still shows its runtime status, which can differ from its workflow step. Old State grouping preferences and links open workflow step grouping.
- **List** can sort by updated time, created time, or title in either direction.
- **Archived** shows archived tasks only. **All** combines active and archived tasks.
- List page sizes are 10, 25, or 50; the default is 25.
- Parent tasks and direct subtasks are indented as a tree.
- A subtask's action menu can detach it into a top-level task. Detaching preserves its workflow position and descendants; an inherited workspace remains shared with the former parent.

On desktop and tablet, drag a card up or down within its column to reorder it relative to the other cards in that step. You can also focus a card and press **Space** or **Enter** to pick it up, **Arrow Up**/**Arrow Down** to move it, **Space**/**Enter** again to drop it, or **Escape** to cancel. The new order is saved immediately and shown to other viewers of the same board.

On phones, Kanban focuses one workflow and one step at a time. The board navigator always names both; open it to choose either level, or use the previous/next controls and horizontal swipe to move between steps. Choosing a workflow makes it the active workflow for board actions and task creation. Tap a card to open that task directly. Its **More options** menu opens as a touch-sized bottom surface; **Move to** changes the task's step, workflow, or workspace. **Edit** can still rename a task after work starts, while its original prompt remains locked.

### Color several tasks

Use a bulk color when a group of tasks should share the same personal marker:

1. On desktop, select sidebar rows with `Cmd/Ctrl`-click or select cards on the board. On a phone, choose **Select tasks** above the Kanban board, then tap the cards.
2. Open **Color** from the menu for a selected sidebar row or from the board selection bar.
3. Choose one of the seven colors. Choose **None** to clear existing manual colors from the selection.

The selection and active task remain in place, and the colors persist across reloads. Automatic color rules still take precedence over a manual color in the visible sidebar marker; the picker explains this while preserving the saved manual choice. If part of a large selection cannot be saved, Kandev keeps the completed changes, restores the unsaved tasks, and leaves the selection available to retry.

Regular Kanban does not currently expose label editing or label filters. Do not design a supported Kanban process around labels.

<details>
<summary>Configure a workflow</summary>

## Configure a workflow

A workflow sets task steps, prompts, agent profiles, session rules, and automatic transitions. Configure it in **Settings → Workspaces → _workspace_ → Workflows**.

- Start with **Kanban** for basic task tracking.
- Choose **Custom** to set step prompts, agent profiles, session behavior, auto-start actions, transitions, and WIP limits.
- Keep a **Review** or **Do nothing** step when a person must approve the work.

[Workflow Tips](workflow-tips.md#build-a-custom-workflow) explains templates,
step settings, transitions, and safe authoring, including [pull-request
completion conditions and blocked-step
recovery](workflow-tips.md#gate-step-completion-with-pull-request-evidence).
For reset recovery, see [Workflow Tips](workflow-tips.md#recover-from-a-context-reset-failure).
Use [Workflow import and export](workflow-import-export.md) to copy definitions,
or [Workflow sync](workflow-sync.md) to keep them in a GitHub repository.

### Choose a reviewer based on the initial agent

Open the review step and select **Add agent rule** below the agent selector.
Choose the family that started the task, then the profile to use for review.
For example, send tasks started by any Codex profile to Claude. Add a second
rule for Claude to send those tasks to Codex.

A matching rule takes priority over a replacement chosen when creating the task.
Without a match, the usual replacement or step default applies. An **Agent**
picked while moving the task takes priority over the rule. Choose **Workflow
default** to return to the rule.

Tasks keep the rules that were in place when their first agent started. Later
edits affect tasks that have not started an agent.

The initial agent is the first one that runs on the task. Opening a task without
running its agent does not count. The step where that agent first ran always uses
its normal agent, even on return. Tasks started before Kandev recorded the
initial family ignore rules. Dynamic counts as its own family.

Choose an agent instead of a conversation, and remove agent overrides, before
adding rules. If a selected profile is unavailable, edit or remove the rule. A
disabled profile can still resume an existing session. Import skips unmatched
rules with a warning. Repository sync leaves the affected workflow unchanged.

### Read and edit steps at a glance

Each step card shows its agent, whether it starts automatically, and its changed
settings. Arrows show where tasks move and what triggers each move. On a phone,
the cards are stacked and list other moves as text.

- Select a card to edit its step.
- Select the step name to rename it.
- Select **Start step** beside the name to create new tasks in that step.
- Select **Add option** under **Step settings** to change a default. The list
  shows only options that the step uses. Remove an option to restore its default.
- Agent overrides appear below the agent selector. Select **Edit** to change them.

### Continue the conversation of an earlier step

Open the agent selector and choose a step under **Continue a conversation**. You
can choose any earlier step that starts its own conversation, including one that
uses the default agent or agent rules. For example, let **Review** use a rule to
pick another agent, then let **Fix** continue **In Progress**.

### Queue and session limits

Workflow WIP limits and the instance-wide session limit control different things:

| Limit             | Scope and effect                                                                                                                                                                         |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **WIP limit**     | Caps active, non-archived, non-ephemeral tasks in one step. Kandev keeps overflow visible and queued. See [Workflow Tips](workflow-tips.md#build-a-custom-workflow) for feeder behavior. |
| **Session limit** | Caps automatic agent starts and new message turns across the instance. When reached, Kandev keeps the selected destination or pending message and retries later.                         |

The session limit is off by default. Explicit **Start**, **Resume**, and
**Send Now** can override it. Ordinary messages, including chat and
`message_task_kandev`, wait when the limit is full: Kandev keeps the accepted
input in the existing prompt queue and starts one new turn when capacity
becomes available. After a backend restart, later authorized session activity
re-registers the pending queue. Auto-run OFF keeps that input pending. Set a positive limit
in **Settings → Preferences → Task Behavior → Runtime**.
`KANDEV_MAX_CONCURRENT_SESSIONS` overrides the saved value; `0` disables the
limit. Change the environment variable and restart Kandev.

If session capacity blocks a start, Kandev keeps the selected destination and retries automatically. See [Agents and profiles](agents-and-profiles.md) for profile compatibility and recovery.

Sessions parked by workflow transitions share the task workspace. Opening one
can resume it when recovery rules and session capacity allow. This does not
change the selected workflow step or primary session. Multiple sessions can
write to the same workspace at the same time, so review their activity before
resuming a session while another session is active.

### Change session options by workflow step

When a workflow keeps the same conversation across steps, it can change that session's model and provider options:

- Add one rule for each agent family that needs an override. Kandev applies only the rule for the active conversation's matching agent family.
- Use **Set**, **Keep**, **Restore original**, or **Restore user settings** to select each step's behavior.
- **Set** changes only the fields named by the rule; those changes remain active in later steps until another action changes them. **Keep** leaves the current values unchanged. **Restore original** reapplies the conversation's starting model and selectable options. **Restore user settings** uses your latest manual choice for each field and falls back to the conversation's starting value for fields you have not chosen.
- Each conversation keeps its own starting configuration and latest manual choices. Chat edits and workflow rules share the same effective session settings without erasing those choices. A start-step **Set** is excluded from the starting values.
- Kandev applies the rule before the step's automatic prompt. A rejected field shows one warning with the failed fields while accepted fields remain active and the step continues. An existing session without a trustworthy starting configuration skips both restoration actions and warns instead of guessing.
- A fixed agent profile creates a separate session and cannot use these rules. Explicit session targets also remain mutually exclusive with conditional session options.
- Synced workflows show the rules but cannot edit them.

A conditional rule is stored in the step's `on_enter` action. For example:

```json
{
  "type": "configure_session",
  "config": {
    "rules": [
      {
        "agent_name": "codex",
        "operation": "set",
        "model": "gpt-5.6-luna",
        "config_options": { "reasoning_effort": "max" }
      },
      {
        "agent_name": "claude",
        "operation": "restore_user_settings"
      }
    ]
  }
}
```

Existing `restore_original` rules retain their meaning and now also apply to later reused conversations of the matching agent family. Upgraded sessions that predate per-session starting snapshots do not infer starting values from older overrides; they warn that restoration is unavailable.

For event actions, completion signals, and human gates, see [Workflow Tips](workflow-tips.md#events-and-actions).

</details>

## Use the task plan

Regular tasks have one shared Markdown plan, not a collection of named documents.

<DocsVideo
  webm="./media/feature-guides/plan-review-implement.webm"
  mp4="./media/feature-guides/plan-review-implement.mp4"
  poster="./media/feature-guides/plan-review-implement.webp"
  title="Review a plan before implementation"
  caption="A plan step receives human feedback before the approved plan moves into implementation."
/>

1. In the task workbench, select **Add panel (+) → Plan**.
2. Write the plan or let an agent write it through task MCP.
3. Edit it directly. The panel autosaves after 1.5 seconds.
4. Use plan history to preview, compare, or restore a revision. Restore creates a new revision and keeps earlier history.
5. Select plan text to add feedback. Comments appear above every session composer.
   - **Send** includes visible comments in a message to the selected session.
   - **Run** sends only that comment in plan mode to the task's primary session.
   - After Kandev accepts either action, it removes the delivered comments from the plan and every composer.
6. Choose **Implement** in chat or the Plan panel. In **Plan & Build**, this moves the task from **Plan** to **Implementation**. The Plan panel saves your edits first.

On a planning step, **Implement** uses the next step if it starts an agent automatically with plan mode off. The workflow chooses the session and prompt. Unsent chat text stays in the composer. If workflow details are unavailable or the move fails, check the error and retry.

Without an eligible next step, **Implement** sends the plan to the current session. Use **Implement in fresh agent** to start with a clean context. When sending from chat, wait for attachments to finish uploading. Kandev clears only the text and attachments accepted for delivery. Edits made while the request is in progress stay in the composer.

After the plan is sent, its Plan panel button stays disabled across reloads.

To attach evidence, open the paperclip in the plan comment and choose **Add files**. Wait for the upload to finish before saving. The files stay with the saved comment when you switch sessions. When you send or run the comment, the receiving agent gets a readable path for each file.

Each plan comment supports up to 64 KiB of feedback and 256 KiB of selected
text. A plan supports up to 100 pending comments and 1 MiB of combined feedback
and selected text. The complete message, including formatted comments, must
also fit within 1 MiB. If a limit is exceeded, shorten the feedback, selection,
or message and retry; rejected changes and deliveries do not remove pending
comments.

Kandev retries temporary connection issues in the background.

- If saved feedback needs attention, an inline notice offers **Retry**.
- Your message stays in the composer while Kandev restores feedback. Recovery does not send it.
- **Run** stays available when the selected comment and primary session are eligible.
- A recovered comment must finish browser-draft cleanup before you can run it.

Agents use `create_task_plan_kandev`, `get_task_plan_kandev`, `edit_task_plan_kandev`, `update_task_plan_kandev`, and `delete_task_plan_kandev`. Human edits are therefore visible to the next agent that reads the plan. A plan records intent; verify that code and review still match it. For safe agent corrections, see [Protect task plan writes](automation-and-mcp.md#protect-task-plan-writes).

Large plans support bounded reads through `get_task_plan_kandev(offset, limit)`.
Ranges count Unicode code points and return exact fragments with a version and
continuation offset. Pass that version as `expected_version` on later pages
to detect intervening edits. Omit both range arguments to read the whole plan;
never use a fragment as a replacement document. See
[Read only the relevant part of a plan](automation-and-mcp.md#read-only-the-relevant-part-of-a-plan)
for bounds, pagination, and a fragment-edit example.

### Protect agent plan writes

Every agent plan read returns an opaque `version`. The version changes after a
title or content write. Comment and implementation-marker changes do not change
the version.

Use `expected_version` for a whole-document replacement. Kandev rejects the
write when the stored version differs. The rejection happens before Kandev
changes the title, content, history, or events.

Kandev also rejects a replacement that looks like accidental truncation. Use
`edit_task_plan_kandev` for a local text change. Set `allow_truncation` only
when the reduction is intentional and the current version matches. Kandev
keeps the previous snapshot in plan history.

Use `update_task_plan_kandev` with `mode="append"` to add a section without
reading the plan first. The server adds one blank line before the new section.
Append is not idempotent, so a repeated call adds the section again.

If an agent loses a write response, read the plan before retrying. Use the
returned version as the next `expected_version`. Do not repeat a whole-document
replacement with an old version.

## Arrange task panels

On desktop and tablet, use the right-panel button in the task header to hide or
restore the rightmost workbench pane. In the Default layout, this pane contains
**Files**, **Changes**, and **Terminal**. In Plan Mode it contains **Plan**; in
Preview Mode it contains **Browser**; and in VS Code mode it contains the editor.
Custom layouts follow their current rightmost split. The button stays beside
**Layouts**, and the conversation keeps the released width while the pane is
hidden. Kandev restores the same pane, tabs, and internal split arrangement in
the current task environment on the current device.

If the workbench has one region, the button is disabled because there is no
separate right pane to hide. Kandev does not create a default sidebar in this
state. Selecting a preset, applying a custom layout, or resetting the layout
clears the previous hidden-pane target.

On a phone, tap **Views** in the task header and select **Chat**, **Plan**,
**Terminal**, or another available view. The sheet marks the view you are
using. A task canvas also has **Views** in its header, so you can switch
back to the task directly.

When switching tasks, available task details and cached conversations appear
while the selected task refreshes. Loading settings or another panel does not
cover the conversation. A task or conversation that has not loaded yet still
needs to be fetched.

In **Files**, you can open available files while other expanded folders finish
loading. If a folder refresh fails, available rows remain usable and **Retry**
appears below the tree.

Revision history is not an immutable record of every autosave. Consecutive writes from the same author name and author kind coalesce into the latest revision for five minutes by default. Operators can set `KANDEV_PLAN_COALESCE_WINDOW_MS`; `0` disables coalescing, while an invalid or negative value falls back to five minutes.

## Office documents, labels, and blockers

> [!EXPERIMENTAL]
> Office is feature-flagged, disabled in the production profile by default, and still in progress. Its named documents, labels, and blocker controls are not stable regular-Kanban features.

| Capability                            | Regular Kanban                                         | Office                                              |
| ------------------------------------- | ------------------------------------------------------ | --------------------------------------------------- |
| One versioned task plan               | Available                                              | Available in Office-specific surfaces where enabled |
| Multiple named task documents         | Not exposed                                            | In-progress Office capability                       |
| Task label editor and label filters   | Not exposed                                            | In-progress Office capability                       |
| Blocked-by / blocking property editor | Set at task creation or over MCP; read-only afterwards | In-progress Office capability                       |

Regular Kanban reads and enforces blocker relationships (see [Task dependencies](#task-dependencies)) but has no blocker filter and no in-place editor: dependencies are declared when the task is created or over MCP. Office additionally exposes named documents, labels, and its own blocker property editor. Do not treat those Office surfaces as a stable public contract yet.

For the experimental Office setup and delivery path, use the [Office guide](office.md) and [Manage Office tasks](office-tasks.md).

## Archive, unarchive, and delete

On a phone, archive uses a confirmation step in the open Tasks sheet or a
bottom sheet. See [Phone confirmation controls](mobile-remote-access.md#confirm-an-action-on-a-phone)
to review an action and return to your list.

**Archive**

- Kandev removes archived tasks from active views. Saved views that include archived tasks still show them.
- On the sidebar and phone picker, the task shows a spinner in its row while pending without a progress toast. The desktop Tasks list keeps the row visible without a busy state until the archive settles. A successful archive updates the active views without a success notification. If the archive fails, the task returns to its normal state and Kandev reports the error, including inline in an open phone picker.
- Several archives can be pending at once. Each row keeps its own spinner and ignores repeated archive requests until its own request settles, and Kandev does not switch you to a task that is also being archived.
- Runtime stop and cleanup run in the background with a 60-second timeout. Cleanup failure does not undo the archive. Kandev preserves a runtime or environment when it cannot stop a nonterminal session, or while another active task uses a shared environment or worktree.

A damaged Git checkout or a timed-out workspace inspection does not block
archiving the task or its selected subtasks. Kandev records the cleanup failure
and preserves the affected workspace and enclosing task folder. Independently
verified workspaces can still be cleaned up. Missing original identity evidence
can require manual repair before cleanup is safe. Access checks and database
writes must still succeed.

For Git worktrees, archive deletes Kandev-owned checkouts and their local
changes during background cleanup, including staged, unstaged, untracked, and
ignored files. Commit and push work you need before archiving. Kandev does not
create an automatic commit or wait for the checkout to become clean.
Previously archived worktrees retained for local changes are also reconsidered
after upgrade without the old 24-hour cleanliness delay. Runtime, ownership,
and shared-workspace checks still apply; cleanup failures remain retryable.

After the last worktree is reclaimed and the task environment is no longer in
use, Kandev also removes the enclosing task folder and everything inside it,
including files or nested folders created beside the worktrees. A retained
worktree keeps that task folder until reclamation can finish.

| Executor      | Archive cleanup                                                                                                                                                                                                                                                                |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Local         | Attempts to stop the agent runtime; leaves the local folder, files, and branch untouched.                                                                                                                                                                                      |
| Git worktree  | Removes Kandev-owned worktrees and all local changes during archive cleanup. Kandev removes a managed local branch only when its exact head is integrated; unpublished, external, ambiguous, shared, or borrowed work remains. Remote branches are untouched.                  |
| Local Docker  | Attempts to stop and remove the container; the host repository remains.                                                                                                                                                                                                        |
| Kubernetes    | Deletes only the recorded Pod and Kandev-managed PVC after exact UID and ownership checks. An existing claim is retained.                                                                                                                                                      |
| Remote Docker | Attempts to stop and remove the remote container; the host checkout remains untouched, and uncommitted work inside the container is lost.                                                                                                                               |
| Sprites       | Attempts to destroy the sandbox; if cleanup succeeds, uncommitted sandbox work is lost.                                                                                                                                                                                        |
| SSH           | Attempts to stop the remote session runtime. The task directory stays by default; an enabled profile can reclaim it after terminal archive or delete. Reclamation can remove ignored files, including secrets. See [SSH cleanup](executors.md#repository-sources-and-cleanup). |

The archive confirmation is on by default in **Settings → Preferences → Task Behavior → Tasks → Archiving**.

- For a Git worktree, expand **What happens to branches?** to see which branches Kandev keeps or may remove. Archiving deletes local changes in the worktree.
- When you archive one parent task, **Also archive all subtasks** is off by default. Choose **Archive task** to leave subtasks active. Select the checkbox and choose **Archive all** to include every subtask, including nested ones.
- Task MCP archive and delete actions affect only the selected task. They do not offer the cascade option.
- MCP delete does not reparent a parent's children. Use the UI to delete a parent that still has children.

**Restore**

1. Open **List**, select **Archived**, and choose **Unarchive**. Cmd/Ctrl+K also offers **Go to archived tasks**. You can unarchive an open task on desktop or phone.
2. If the parent was archived with its children, Kandev restores those children too.
3. After unarchive, Kandev checks the existing session once and follows the normal start preference. It can resume that session or restore the worktree while keeping the session and environment identity.

If **Prevent auto-start on open** is on, select **Start agent** to begin recovery.

While archived, a task keeps its history. Kandev does not start its agent or restore its workspace. If unarchive fails, the task stays archived.

Select an archived task to read its saved conversation in the current page. Archived conversations are read-only. Kandev does not launch, prepare, or resume an agent while you browse them. Unarchive the task to use its normal start or resume actions.

If task or workspace preparation fails, select **Show details** in the error strip above the session tabs. It opens the available recovery actions. The strip stays visible when you switch sessions and disappears after recovery succeeds. Archiving during recovery stops that recovery path without starting a fallback restore. For first-startup prompt replay and session recovery behavior, see [Sessions and review](sessions-and-review.md).

Quick Chat creation can take longer than the request. If the result is uncertain, the setup keeps your submitted draft and shows **Check status**. Checking status does not start another chat or send the opening message.

If Kandev has not found the creation, select **Retry creation** to continue the same creation. Kandev opens only the matching conversation and shows its preparation progress. Use the recovery controls in that conversation if startup or message delivery needs attention.

After a reload, Quick Chat checks the saved creation status but does not submit the request again or replay an opening message whose delivery was already attempted. If creation is incomplete and has no prepared session, Kandev keeps the draft and requires the existing delete confirmation before you discard the task.

<details>
<summary>Worktree recovery after archive</summary>

For worktree tasks, Kandev keeps the environment identity and either retains the local branch or records its exact integrated head before safe compaction. A later session restores a missing managed branch from that head, then tries `origin`. If neither source has the branch, it starts from the base branch. Recovery does not rewrite ambiguous multi-row repository attachments. Kandev recreates removed worktree directories, containers, and sandboxes on a later launch.

Unarchiving a task cancels a pending worktree recheck. If the recheck is already running, Kandev rejects the unarchive because removal is active; retry once cleanup stops.

</details>

**Delete**

- While deletion is pending, the task stays dimmed with a spinner in the sidebar and phone task picker. It disappears when deletion succeeds without a generic success toast. If deletion fails and the task is still available, the row returns to its normal state and the failure remains visible. Retained-file and pending-cleanup notices still appear when applicable.
- Delete is permanent. If **Also delete _N_ subtasks** is off, direct children become root tasks. If it is on, Kandev deletes the descendants. If a new child arrives before deletion finishes, Kandev keeps the parent and reports a conflict. Refresh the deletion preview before retrying. Ephemeral and automation-created children may be excluded from the cascade preview, so refreshing alone may return the same conflict while one retains its parent relationship.
- Executor cleanup follows the same asynchronous retry and restart-reconciliation rules as archive.
- If normal verified deletion cannot confirm that the agent stopped, the task remains available and deletion reports an error. Retry after resolving the reported problem.
- When a task has a `RUNNING` agent, the dialog warns that deletion discards in-progress work. Delete always shows this warning. Archive shows it only when confirmation is on.

Deleting an ordinary Quick Chat also attempts to remove its Claude Code or Codex session files for agents that ran on the Kandev host. Archiving keeps those files. Cleanup
leaves other conversations and the agent's shared indexes and history databases in place.
It uses the host's home and config-directory settings; overrides set only in an agent or
executor profile are outside this cleanup.

### Delete a task when its workspace cannot be checked

1. Open the task's **Delete** dialog.
2. Select **Delete even if workspace changes cannot be checked**. Local changes may be lost.
3. Select **Delete** after the confirmation finishes loading.

Kandev deletes the task and records the resources that still need cleanup.
It removes resources only after their ownership and identity checks pass.
A damaged resource does not block cleanup of an independent healthy workspace.
Files that cannot be safely removed remain protected from automatic maintenance.
Kandev retries cleanup. Missing original ownership evidence can require manual repair.
Access checks and database operations must still succeed.

### Delete a task and keep its workspace files

1. Open the task's **Delete** dialog.
2. Select **Keep workspace files**. This option is also available after a failed workspace check.
3. Select **Delete task and keep files**.

Kandev deletes the task and conversation, but keeps workspace files, Git branches,
and file-bearing provider resources. It does not need to read the workspace to
confirm this choice. Access checks and database operations must still succeed.
The same choice is available for bulk deletion and selected subtasks.

Retained resources are excluded from automatic cleanup. They can continue to use
disk space or incur provider charges. If Kandev cannot stop a runtime without
risking those files, the task is still deleted and runtime shutdown stays pending.
The deletion result reports this state.

Do not downgrade to a Kandev version without workspace retention support while
retained resources exist. Older cleanup code cannot enforce that protection.

## Troubleshooting

- **A task or task list shows as temporarily unavailable:** Kandev retries the task, session, and sidebar reads automatically while the tab stays visible. Keep the tab open for up to about 30 seconds. Warnings appear only after those automatic retries stop. Then select **Retry**, or use **Back to task overview**. Task details and rows that already appeared stay visible while a refresh retries.
- **A task edit fails to save:** the editor stays open so you can correct the error and retry with your current title and editable instructions. A successful save closes the editor. **Cancel** discards the current draft. If the error reports a saved task or runner change followed by another failure, that completed change remains; retry only the remaining operation.
- **No workflow is available:** open the workspace's **Workflows** page. Newly added workspaces have none by default.
- **No agent starts:** the empty-description **Start Plan Mode** path does not use the normal start-agent submission. To begin an agent immediately, enter a description and use **Start task** or **Start task in plan mode**; also confirm the selected profiles are healthy and compatible.
- **Task starts in the wrong step:** the destination depends on whether an agent starts immediately. **Create without starting agent** uses **Start step** with first-step fallback. **Start task** and **Start task in plan mode** use the first **Auto-start agent** step, then fall back to **Start step**. An explicit `workflow_step_id` from the creator outranks these defaults.
- **A task moves unexpectedly:** inspect **On Turn Start**, **On Turn Complete**, child completion, entry actions, and the destination step's entry actions.
- **A task stays after a cancel:** check for a pending clarification, the cancelled-turn completion policy, an absent or blocked transition, a queued WIP card, or an invalid target left by an older definition.
- **Move rejected:** check the target WIP limit and whether the task is already counted there.
- **Pull does nothing:** configure a nonzero WIP limit, remove cycles, and confirm feeder candidates are not running, starting, or blocked by a dependency.
- **Child completion does not move the parent:** confirm every active direct child is terminal and the parent still has a session in `CREATED`, `STARTING`, `RUNNING`, or `WAITING_FOR_INPUT`.
- **Completion signal appears ignored:** it is asynchronous; also check whether a user message canceled it or whether the task already left the step.
- **Remote source cannot clone or fetch:** verify provider credentials and access to every repository and base branch.
- **Attachment is rejected below the picker limit:** encoded size is subject to the backend's stricter 10 MB item/batch checks.
- **Resources remain after archive or delete:** physical cleanup is asynchronous and retryable. Check for an active task sharing the environment, a failed runtime stop, and server cleanup logs before removing anything manually. A cleanup identity conflict reports `cleanup_condition=reconciliation_required`; inspect it first using [Inspect cleanup identity conflicts](git-operations.md#inspect-cleanup-identity-conflicts). Restarting Kandev lets queued cleanup work resume; do not manually remove a shared environment while another active task uses it.
- **An unarchived worktree starts fresh:** an external action or an older Kandev version removed the branch, and no matching branch exists on `origin`.
- **A synchronized workflow is read-only:** edit the workflow file in its GitHub source and let sync apply the change.

Related: [Coordinate work](coordination.md), [Sessions and review](sessions-and-review.md), [Agents and profiles](agents-and-profiles.md), and [Automation and MCP](automation-and-mcp.md).
