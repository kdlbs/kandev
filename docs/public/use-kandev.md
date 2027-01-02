---
title: "Get Started"
description: "Install Kandev, add a repository, configure an agent, run a first task, and diagnose startup failures."
---

# Get Started with Kandev

Use this guide to run one agent on one local Git repository. Start with the built-in Worktree profile so the agent works in a separate checkout.

## Quick path

1. Install and start Kandev.
2. Add a local repository and review its scripts and trust boundary.
3. Configure an agent profile and keep Worktree selected for the first task.
4. Start the example task, review its change, and move the task to **Done**.

## Prerequisites

- Git and filesystem access to the repository.
- Credentials for at least one supported coding-agent CLI. Kandev can run an advertised installer on the Kandev host, but it does not create the provider account or subscription.
- npm 7 or newer only for the npm/`npx` distribution.
- Docker only for Docker executor profiles. SSH and Sprites profiles have their own host or token requirements.

Kandev runs the selected agent with the access exposed by its executor, profile, environment, MCP policy, and credentials. Use a test repository and scoped credentials while learning the product.

## Install and start

Standalone Kandev listens on `127.0.0.1` by default. On v0.104.0 and earlier, set `KANDEV_SERVER_HOST` to `127.0.0.1` before starting Kandev. See [Security and trust](security.md) for remote access.

Choose one install method on Linux or macOS.

**Homebrew**

```bash
brew install kdlbs/kandev/kandev
kandev
```

**Run once with npm**

```bash
npx kandev@latest
```

**Global npm installation**

```bash
npm install -g kandev@latest
kandev
```

On Windows, install [Scoop](https://scoop.sh/) first. Then run these commands in PowerShell.

```powershell
scoop bucket add kandev https://github.com/kdlbs/scoop-kandev
scoop install kandev
kandev
```

Scoop installs the native runtime bundle, so Node.js is not required to install or start Kandev. It
is still needed for the agent CLIs Kandev installs through its own interface.

Stable package-manager and Desktop installs use the standard runtime. Local work starts without a
remote-helper download. A remote task needs outbound HTTPS to `github.com` and
`release-assets.githubusercontent.com` the first time it uses a remote platform. See the [CLI guide](cli.md#release-archive)
for the full offline command-line archive and the [Desktop guide](desktop-app.md) for its network limits.

Stable is the default and is selected by npm's `latest` tag. To test the current prerelease from
`main` on Linux or macOS, use the npm-only `nightly` tag.

```bash
npx -y kandev@nightly
```

To replace a global Stable installation with Nightly, run these commands.

```bash
npm install -g kandev@nightly
kandev
```

The global command replaces the installed `kandev` channel. Return to Stable with
`npm install -g kandev@latest`.

Nightly builds may be unstable. They are best-effort daily snapshots, and a new version appears
only when `main` has commits after the latest Stable release. Homebrew, Scoop, Desktop, and
container installs have no Nightly channel.

The launcher selects the platform runtime, starts the Go backend and agent runtime, serves the web app, and opens its local URL. The preferred backend port is `38429`; if it is unavailable, the launcher chooses another free port and prints the actual URL. Use `kandev --headless` (or `KANDEV_NO_BROWSER=1`) when a browser must not open.

By default, persistent state is under `~/.kandev`, including the SQLite database, repository materializations, sessions, logs, and backups. `KANDEV_HOME_DIR` relocates that root. `KANDEV_DATABASE_PATH` overrides the database file and moves System snapshots to `backups/` beside that file. Kandev creates its data directory with owner-only permissions and rejects symlinked components in that path, but file permissions do not replace host access controls. Kandev does not move snapshots from another directory automatically.

See the [CLI reference](cli.md) for commands, port and logging flags, data paths, environment variables, and update behavior. Other supported entry points are the [desktop app](desktop-app.md), [service](run-as-a-service.md), and [Docker deployment](docker.md). Follow [Mobile Remote Access](mobile-remote-access.md) for a private phone connection. Read [Security and trust](security.md) before making any installation remotely reachable.

<details>
<summary>First-run records and onboarding details</summary>

## Know what a fresh database contains

Kandev creates these records when no prior workspace or executor configuration exists:

- **Default Workspace**.
- **Development**, materialized from the built-in Kanban (`simple`) workflow template.
- System **Local** and **Worktree** executors, plus matching Local and Worktree executor profiles.
- A Local Docker executor configured with the platform's default Docker host. The record is created even when no usable Docker daemon is available; task launch still requires one.
- A disabled Sprites executor entry.

When its browser-local completion marker is unset, the first-run dialog opens on Home at 768 CSS pixels or wider. **Show in graph** opens the focused task graph immediately. Phone visits and focused graph visits leave the marker untouched, so the tour can appear on a later ordinary Home visit at 768 CSS pixels or wider. Its **Your agents** step scans supported agent CLIs and groups installed agents under **Ready**, **Sign in to use**, and **Other agents**. A Ready row shows its current start model; activate the row to choose a model, its supported options inside the shared picker, and optional CLI passthrough for the saved profile. A signed-out agent shows one **Sign in** button and does not expand to model controls until sign-in is confirmed. The **Install more agents** section starts collapsed when an agent is installed and opens when none is installed; administrators can select **Install agents** inside it to open the catalog. The dialog also introduces executors, workflows, and the command panel. Its Executors step presents informational cards for Local, Worktree, Local Docker, Sprites.dev, SSH, and Kubernetes. It recommends Worktree for existing Git repositories and summarizes each option's setup needs. Configure full profiles in **Settings > Agents** and **Settings > Executors**, then choose one when starting a task. See [Executors](executors.md) for setup and trust-boundary details. **Skip** stores only a browser-local onboarding marker. Advancing/completing saves only edited model, model-option, and passthrough choices made in the dialog. Neither path creates another workspace. The dialog warns that default agent profiles can have **Auto Approve** enabled. Inspect every profile before assigning trusted code or credentials.

Hover over or focus a **Sign in** button to read any provider error detail. Its accessible description carries the same detail.

</details>

If model discovery requires authentication, the tour's **Settings** link opens the
saved agent profile without saving the tour draft or marking it complete. Use the
profile's authentication controls, then return to the tour.

## See which boards need attention

Open the workspace picker and choose **Kanban overview**. The entry appears independently at every Coordinator level when you can access at least two Kanban workspaces in the active organization or local installation. Office workspaces do not count toward the threshold or appear in the overview. On a phone, open the navigation menu first. The broader **Integrated control** destination follows the running Coordinator level.

**Needs your attention** lists tasks across eligible boards with each task's board and recorded reason. Select a task to open it. Boards with more matches link to the full task list. When no tasks need attention across all boards, one quiet-state message names the board count. If part of the overview cannot load, the available results stay visible; select **Retry** to refresh.

**Running** shows the distinct running-task count and the number of boards with running work. Expand it to see the matching tasks and open them. Idle boards stay collapsed until you expand them.

With **Office** enabled, **Recent activity (24 hours)** follows these sections for eligible boards. Choose a board to see its latest changes. Select **Show more** for older events from the same day-long window.

## Browse coordinator conversations across workspaces

Set the running **Coordinator level** to **Proposals**, **Control**,
**Autonomy**, or **Measured autonomy** in **Settings > System > Feature Toggles**,
restart Kandev if requested, then select **Integrated control** in the workspace
picker. Disabled (the production and development default) hides the destination
and denies its deep links without integrated reads; E2E retains Autonomy.
Pending level changes take effect only after restart. The standalone Integrated
control setting is retired: old saved or environment values are inert and stale
writes fail.

The destination lists available workspaces, coordinators and each coordinator's
existing current conversation. The phone navigation menu provides the same tree.
Select a conversation to open its original task and runtime sessions in the
center while keeping this navigation visible. The conversation keeps its source
workspace, permissions and draft; browsing it does not switch the active
workspace or start an agent. An unavailable conversation shows its state rather
than creating a replacement. This first view does not create additional
coordinator conversations or aggregate archived conversations.

The **Provider / model** and **History** views summarize the current coordinator
records available in this first slice. They do not provide provider usage totals
or a searchable archive of past conversations. When Coordinator is Disabled,
chat provider wait notices and the independent Kanban overview remain available
without the Integrated control dashboard.

## Find a setting

Open **Settings** and use **Search settings** at the top of its navigation tree. Search results are
grouped by area; selecting a specific control opens its owning page, scrolls it into view, focuses
it, and briefly highlights it without changing the saved value. The same search is available in
the Settings menu on phones.

To return to the page that opened Settings, select **Close settings** in the desktop
sidebar or the **X** in the phone header. This preserves the task and selected
session, even after visiting several Settings pages. Unsaved changes still require
a choice before leaving. Opening Settings directly or refreshing it uses Home as
the close destination.

From anywhere, press `Cmd/Ctrl+K` and begin typing a setting name or familiar alias. Individual
settings appear only after typing, while **Go to Settings** remains in the command menu at rest.
Discovery searches setting names and curated aliases, never saved values, secrets, paths, or other
configuration content.

Workspace managers can enable **Suspend idle ACP agents** in **Settings > Workspaces > Overview**.
The policy is off by default and keeps a saved timeout of 120 minutes. When enabled, Kandev may
stop an idle agent process after that timeout while preserving the task, workspace, and conversation.
Opening the task or sending it a message resumes the same conversation. The agent can be suspended
again after a new idle interval. The policy applies to ACP agents and uses activity Kandev can
observe; provider-internal work that is not reported to Kandev may not prevent suspension. It does
not apply to passthrough terminal sessions or manually stopped sessions.

## Customize the sidebar

Open **Settings > Layout > Sidebar** to customize the optional navigation for the active
workspace. You can hide or reorder Home, New Task, Inbox, Coordinators, Automations, Canvases,
Integrations, and available plugin links. Coordinators appears when its workspace feature is
enabled. Its visibility and position are independent of Automations. Settings retains your saved
choice while a feature is unavailable and restores it when the feature is enabled again. The
setting belongs to your account and workspace, so it follows you across clients without changing
another user's layout.

When Inbox is enabled, its sidebar entry opens the active workspace's Needs you list. See
[Inbox tabs and actions](sessions-and-review.md#use-inbox) for Updates, Snoozed, and History.

In regular workspaces, integration plugins, such as YouTrack, appear inside **Integrations** on desktop and phone.
Their visibility controls remain individual, and their move controls reorder them within that section.
Hiding Integrations hides its original plugin links without changing each link's visibility choice.
Explicit shortcuts in custom sections remain independent.

Create named shortcut sections for destinations, canvases, automations, and plugin links. Fold a
section to keep its header icons visible, or open the labelled list to use a shortcut. Automation
icons show running, idle, or paused activity. Tasks stays in its fixed navigation area, and hiding a shortcut does not disable the underlying feature.

On a phone, open the menu and choose **Customize sidebar** to edit the same layout. Use the move controls to
reorder entries or move a shortcut to another section. The workspace picker stays at the top.
**New Task**, Home, quick actions, workspace tools, and shortcut sections appear before the task
list. Coordinators follows its saved position among the workspace tools. If you hide New Task, the
Tasks heading keeps its create button. Expand **Integrations** to
see named provider links and integration settings, including when no provider is configured.
Choose **GitHub**, then **Issues** in its view menu to browse issues.
**Restore defaults** resets the draft for the
active workspace; the shared **Save changes** action persists it. If another client saves first, the
editor keeps your draft and reports the conflict so you can reconcile it.

Tasks is a contextual panel with its own view picker and filters. A primary-color dot marks an
applied filter, including filters saved in a view. An amber dot marks unsaved view changes.
Group headings have a leading collapse control, label, and count. Tasks sit
indented below each heading, with space between groups; subtasks remain nested one
level deeper. Grouping by state also shows the group's status icon. Plain task rows keep your
selected metadata and trailing details, with highlights for hover, selection, and keyboard focus.
New users get a small, centered **New Task** button, with **Quick Chat** and **Terminal** below it.
Existing users keep the compact New Task row with fast action icons. Choose **New Task button style**
and **Show fast action icons** in Sidebar settings to change these independently.
With fast icons enabled, Terminal and Quick Chat sit beside New Task, and the Coordinator list
action sits in its section header. When fast icons are hidden, the Coordinator list link stays in
the section body. Canvas settings and eligible integration shortcuts sit before their section
chevrons. Named settings and provider links remain available when fast icons are hidden.

Right-click a navigation entry or empty navigation space to open **Sidebar settings**.
Use this menu to show or hide entries, change the button style, or open Sidebar layout settings. Drag entries directly to reorder them. No drag handles appear.
You can also focus an entry and press **Alt + Up** or **Alt + Down**. These sidebar edits save immediately.
The settings editor keeps its shared Save and Discard controls.

Drag the divider above Tasks upwards to reduce navigation space. You can hide all navigation
buttons and leave only the small expansion chevron. Partially hidden entries fade at the bottom.
Click the small chevron to expand navigation; click it again to restore the compressed height.
Both the height and expansion state follow your saved workspace layout across reloads and clients.
On phones, use the Customize drawer's move buttons; it preserves the desktop divider position.

Settings, direct **Stats** access, theme switching, and the three-dot menu share the
single-row desktop footer, in that order. The three-dot menu contains plugin utilities,
Improve Kandev, and release notes.

Improve Kandev prepares its repository before it can create a contribution. If preparation fails,
choose **Retry** in the dialog. Your title and description stay in place. If the app restarts while
preparing, reopen Improve Kandev and retry; completed workspace setup is reused.

Expand **Automations** and choose **Open automations** below its entries to see the
full list. This labelled link sits inside the group on desktop and phones, like
**Integration settings** inside Integrations.

## Switch workspace

The workspace picker sits in the sidebar header, next to the Kandev brand. It lists every
workspace with a **Kanban** or **Office** badge and ends with the workspace-creation actions.
Selecting an Office workspace with Office switched off opens its core Home.

Each workspace has one app switch in **Settings > Workspaces > _workspace_ > Overview**:
**Kanban** for ordinary workspaces or **Office** for an Office workspace. **Settings > Apps**
lists each app that is on in at least one readable workspace and links to the existing
workspace pages and **Manage apps**. When all apps are off in a workspace, Home shows the core
Quick Chat composer. For Office, switching it off stops routines from starting, skips missed
runs, refuses manual and webhook routine fires, lets running work finish, and deletes nothing.

Office is experimental and disabled by default. To evaluate a persistent agent team,
follow [Get started with Office](office-getting-started.md); the [Office guide](office.md)
covers its separate project, task, review, routine, and operations flows.

From anywhere, press `Cmd/Ctrl+E` to open it with the keyboard: focus lands inside the menu,
so arrow keys move between workspaces and **Enter** switches to the highlighted one. If the sidebar
is collapsed, the shortcut expands it first. Rebind it under
**Settings > General > Keyboard Shortcuts** (**Open Workspace Picker**) if it clashes with a
browser or window-manager binding.

The shortcut does nothing on narrow windows and phones, where the sidebar is hidden. Switch
workspace there from the menu sheet instead.

## Add a local repository

1. Open **Settings > Workspaces > Default Workspace > Repositories**. If you created or renamed the workspace, choose that workspace instead.
2. Select **Add repository > Local repository**.
3. Choose a discovered repository, or enter an absolute path and select **Validate**. The backend accepts any existing Git repository the Kandev process can access. Configured discovery roots bound automatic scans; they do not restrict an explicit path.
4. Select **Use Repository**. This opens an unsaved repository card.
5. Review the repository name, worktree branch template, pull behavior, setup/cleanup/dev scripts, copied files, and custom commands. Then select **Save changes**.

If Save fails after some changes were accepted, keep the page open and select
**Retry save**. Accepted repositories and custom scripts keep their saved identities;
failed and newer edits stay available for retry. **Reset** restores the changes
already accepted by the server and discards the remaining draft edits.

If discovery cannot scan a root, the picker keeps repositories from successful
roots available and retains its normal **Refresh repositories** action. Failed
root paths stay in structured backend logs and are not shown in selectors. A
missing or inaccessible root does not prevent you from validating an absolute
repository path. On Desktop, a saved root that fails also offers **Reconnect**
and **Remove**. Kandev does not retry failed roots in the background or create
missing clone directories.

New local repository records default to:

- source type `local`;
- legacy worktree branch prefix `feature/`;
- worktree branch template `feature/{title}-{suffix}`;
- pull-before-worktree enabled;
- empty setup, cleanup, dev, copied-file, and custom-script configuration.

Scripts execute in agent workspaces and therefore belong to the trust boundary. Do not add an unreviewed command or copy pattern. Repository deletion is irreversible in the UI and is blocked while an active task session still references the repository.

Repositories saved by an older Kandev version may still contain a path spelling with symbolic-link components. If branch operations report that such a saved path resolves to a different location after upgrading, edit and save the repository path again to record its current canonical location. Kandev does not silently accept the new resolution because that would also accept a saved path whose symbolic-link target was changed after registration.

**Add repository > Remote repository** registers a provider-hosted repository without creating a task. Search configured GitHub and GitLab repositories or a connected plugin provider. You can also paste a supported provider URL. Choose a default base branch before saving. Kandev validates built-in provider URLs and resolves plugin repositories through the connected provider before saving. A self-managed GitLab picker selection or pasted project URL must match the scheme, host, and port configured for that workspace's GitLab connection; a URL without a scheme is treated as HTTPS. Optional branch-list lookups do not block a picked repository; pasted plugin URLs must finish provider inspection before registration. A repository the workspace already has is reused rather than duplicated. Issue and PR URLs are still added from **New Task**. See [Integrations](integrations.md) and [Tasks and workflows](tasks-and-workflows.md).

## Configure an agent profile

1. Open **Settings > Agents**.
2. Open the page actions menu and select **Rescan** if an installed CLI is missing. An available agent appears with its detected installation and authentication state.
3. If you need an agent, select **Install agents** to open the catalog. Select **Install** next to your agent. Kandev runs the install script on the Kandev host and shows its output. If you install the CLI yourself, return to **Settings > Agents**, open the page actions menu, and select **Rescan**.
4. Complete the provider sign-in shown in **Settings > Agents**. For agents without a sign-in action, use the login terminal or the provider's CLI as the operating-system user that runs Kandev.
5. Open the agent and its profile. Verify the selected model and mode, permission switches, CLI flags, environment variables, MCP configuration, and CLI-passthrough setting. Save changes.

Claude Code and Codex show sign-in readiness on the Kandev host. Select
**Sign in** on the agent row. Claude Code opens its login terminal; Codex
opens the native ChatGPT authorization flow and offers browser or device-code
options. Kandev checks the result after authorization. If the status remains
unverified, select the **Check sign-in** button on the agent row. The
native ChatGPT flow is available by default in open-source Kandev; see
[Agents and profiles](agents-and-profiles.md#check-sign-in-on-the-kandev-host)
for the hosted and commercial service eligibility limit.

Start Task shows a sign-in note in its footer when the selected profile uses
the default credentials on a Local or Worktree executor. Signing in keeps the
draft and does not submit the task. SSH and container executors use separate
credential contexts. The host Codex login is not copied to remote executors;
configure credentials through the selected executor's existing authentication
settings.

Detected capabilities come from the installed CLI and can change after an agent upgrade or login. A model or mode shown in documentation is not guaranteed for every account. If no built-in adapter fits, open the page actions menu and select **Add custom agent** to register the CLI as a Terminal or an ACP agent; Terminal passthrough has a different resume, usage, and MCP contract from an ACP-capable agent.

For the first task on an existing repository, keep the seeded **Worktree** executor profile. It creates a separate Git checkout so concurrent Kandev tasks do not edit the same working tree. A worktree is Git isolation, not operating-system isolation. Choose **Local** only when direct edits in the selected checkout are intentional. A repository initialized from **New Task** has one empty initial commit and no project files. Creation selects a direct Local profile for a single-row task when one is available and preserves the selected executor for multiple rows. Without a direct Local profile, single-row creation remains disabled. See [Agents and profiles](agents-and-profiles.md) and [Executors](executors.md) before using Docker, SSH, Sprites, custom scripts, or shared infrastructure.

## Create and start the first task

Use the example below with a test repository that has no `kandev-first-task.txt` file.

1. Select **New Task** from the sidebar or task board.
2. If the title field is visible, enter **Add a test note**. Paste this description into the task.

   ```text
   Create a file named kandev-first-task.txt in the repository root.
   Write one line: Hello from Kandev!
   Read the file. Report its contents in chat.
   Edit only this file. Leave the change uncommitted.
   ```

3. Open **Repositories**, select the test repository, and choose its base branch.
   The picker also supports multiple local and remote repositories with separate branch settings.
   To start a new project, choose **Create new repository** in the picker.
   Enter a folder name and select its parent folder. Kandev initializes `main` with one empty commit.
   Leave the picker empty for a task that needs only a scratch workspace.
4. If the workflow picker appears, choose **Development**. When the picker is hidden, Kandev selects the only available workflow automatically. Choose an agent profile. For an existing repository, choose the Worktree executor profile. For a newly initialized repository, keep the Local profile that Kandev selects automatically. Kandev remembers compatible recent choices, so re-check them after changing repository, agent, or trust boundary.
5. Select **Start task**. Its menu also offers **Start task in plan mode** and **Create without starting agent**. On an empty description, the primary action is **Start Plan Mode**.

Starting creates the task and its initial session. The preparation row in chat shows repository cloning or fetching and worktree creation when needed. During a clone, Git may also report a percentage and downloaded size. The percentage describes receiving Git objects, not the entire startup.

Workflow step configuration determines whether entry actions or later transitions start another session, inject a prompt, or stop at a human gate. With a structured ACP profile, create-only prepares the session/workspace without starting an agent turn. A passthrough/TUI profile is the exception: the backend upgrades prepare-only to a full launch because the native PTY must exist.

### Start from an empty remote

When the selected repository's remote has no refs, Kandev creates an empty local baseline during task preparation so the agent can use the normal Worktree executor. It adds no project files and does not publish the baseline during launch, resume, or worktree recovery.

After the agent creates and commits work, open **Changes** and choose **Push** or **Create pull request**. Kandev publishes the selected base branch before the task branch and uses the task runtime's Git credentials. Read or clone access alone does not authorize this first publication. Provider change-request creation starts only after both branches are available on the remote.

If another actor initializes the remote first, Kandev stops without replacing that history. Reconcile the remote with the task branch before retrying. If the base was published but the task branch was not, retry **Push**; Kandev keeps the local task branch. The same flow is available from the touch-sized **Changes** menu on phones.

The dialog also supports multiple repositories, remote GitHub rows, and a single-repository **Fork a new branch** option when the Local executor is selected. Important boundaries:

- Multi-repository tasks require the Worktree executor in the current task-create path.
- Every editable local repository row offers **Refresh repositories** and **Create new repository**, regardless of existing repositories or search results. Creation preserves the executor for multiple rows and selects a direct Local profile for a single row.
- No-repository tasks cannot use the Worktree executor.
- The local fork option is off by default and requires explicit consent before Kandev discards dirty source-checkout changes.
- Agent and executor choices can be disabled when their remote credential requirements are incompatible.

## Supervise and finish the task

In the default **Development** workflow, the task moves to **Review** when the agent finishes its turn.
For the example task, open **Changes**. Check that the agent added only `kandev-first-task.txt`.
Select the file. Check that it contains one line with `Hello from Kandev!`.
If both checks pass, open the task's **Move to** action. Select **Done** and confirm the move.
The task is complete when it reaches **Done** on the board. The example needs no pull request.

1. Watch chat and tool activity. Answer clarification or permission requests instead of assuming a stalled process is finished.
2. Inspect terminal output, files, preview, and **Changes** while the session runs.
3. Review the cumulative diff and any walkthrough. Add anchored review comments or another prompt when corrections are needed.
4. Run the repository's required checks. Agent completion does not prove that tests passed.
5. Inspect commits and branch state. Create or associate a pull request only after provider credentials and the target base branch are correct.
6. Move the task through the workflow's human review gate. Archive it only after deciding what should happen to its branch, worktree, and external issue or pull request.

When a clarification includes an image, select **Inspect image** to enlarge it.
Choices can also have images. Select a choice label to answer. Select its image
or **Inspect image** to examine it without selecting the choice.
Close inspection, answer each question, then submit the bundle. Image errors do
not prevent an answer. See [image questions](agent-communication.md#show-an-image-with-an-operator-question)
for supported files and reload behavior.

Large user messages keep their complete source for storage, agent input, copying, editing, and delivery. Kandev shortens the rendered transcript, raw text, workflow instructions, pinned prompt, and queued-message previews when they exceed the display limit. Select **Download full text** below a shortened preview to save the complete message.

See [Sessions and review](sessions-and-review.md) for the workbench and [Tasks and workflows](tasks-and-workflows.md) for transitions, plans, workflow automation, and the current document and label limitations.

## Ask a question with repository context

When all apps are off in a workspace, you can start a Quick Chat directly from **Home**. Choose an agent, type a message and send it to open the conversation. Home keeps your draft separate from other workspaces and the Quick Chat launcher. If starting fails, you can retry with the same text and attachments. Select one of the three most recent chats on Home to reopen it.

Open **Quick Chat** for questions, exploration, and small requests outside the tracked task workflow. Choose an agent, then use the **+** button to select repositories, folders, or repository sets. Adding any repository, including from a set or a pasted remote URL, selects an isolated **Worktree** by default, which keeps changes separate from the source checkout. Workspace defaults and remembered choices for other executor types yield to Worktree. When the **Environment** chooser is available, choose **Local** explicitly in the current setup only when direct changes in the selected checkout are intentional; with a host-only catalog and no chooser, repository drafts stay on Worktree. A compatible explicit choice stays selected. Folders are live sources in the selected environment.

The code-monitor **Environment** button appears only when your executor catalog contains a configured remote runtime profile visible to you, including a configured Local Docker profile. Select it to review the executor profiles available to **New Task** for the selected agent and sources; unavailable choices remain visible with a reason. On a phone, the chooser opens as a bottom sheet. Hover or focus the button on desktop to read the effective environment. Quick Chat uses Local for repository-free drafts when that button is absent. If the required host environment has no eligible, unambiguous profile, the draft stays editable and explains how to recover.

Quick Chat restores the last successfully started agent, environment, and ordered sources for the current user and workspace. If there is no saved setup, it uses workspace defaults and then the existing fallback for repository-free drafts. Configuration chats do not use or change this saved setup.

Retry and resume keep the conversation's recorded executor and profile when defaults or profile lists change. Restore access to an unavailable recorded executor or profile before recovering the conversation; changing the workspace default does not migrate existing chats. For executor setup and trust boundaries, see [Executors](executors.md#quick-chat-executor-selection).

## Credentials and security boundaries

- Prefer Kandev secret references and provider-native login over plaintext environment values. Scope tokens to the required repositories and API operations.
- **Auto Approve**, permission-skipping flags, and unrestricted passthrough remove human gates inside the agent CLI. They are security decisions.
- Local and worktree sessions run on the Kandev host. Worktree separation does not limit process, filesystem, network, or credential access.
- Containers and remote executors change the boundary, but their mounted files, copied credentials, environment, daemon/socket access, and prepare scripts can reintroduce host or provider access.
- **Managed GitHub task access** may remain the saved policy for historical workspaces. New workspaces default to **Inherit executor Git credentials**. Managed mode uses task/repository-bound broker leases; stored PATs and App private keys stay out of task processes.
- **Inherit executor Git credentials** uses host-visible credentials for Local and Worktree tasks, or credentials configured in remote executors. See [Choose task Git credentials](integrations.md#choose-task-git-credentials) for the credential paths and entry points.
- A profile-supplied `GITHUB_TOKEN` or `GH_TOKEN` is an explicit unmanaged override and bypasses workspace broker selection. Ambient backend tokens and the host-active `gh` account are used only by migration-only **Legacy shared** workspace connections.
- Repository, executor, and task action scripts are executable configuration. Review them like code.
- Authentication is opt-in. When it is disabled, treat anyone who can reach the backend as an operator. Keep the whole origin on loopback or a trusted network, or put it behind an authenticated TLS proxy.

Use the [Security and trust](security.md) guide to choose a local, remote, shared-team, or unattended-automation boundary and to review the deployment checklist.

<details>
<summary>Troubleshoot a task that will not start</summary>

## Troubleshoot a task that will not start

Check in this order:

1. **Settings > System > Status** for reported health issues, disk usage, and the running version.
2. **Settings > Agents** for CLI availability, probe errors, login state, profile model/mode, and permission configuration.
3. The repository card and branch. Run `git status` and `git fetch` as the same operating-system user that runs Kandev.
4. **Settings > Executors** for a disabled or incompatible profile and for Docker, SSH, Sprites, image, host, or prepare-script failures.
5. The task's session error and terminal output, then **Settings > System > Logs** for backend/runtime details.
6. Available disk space. Repositories, worktrees, session state, logs, and backups all consume the Kandev data root.

Common corrections:

- If an agent is absent after installation, run **Rescan** and inspect the host terminal's `PATH`.
- If a profile has no usable model or mode, authenticate the CLI, rescan, and reopen the profile. Capability probing can heal selections that an upgraded CLI removed.
- If repository validation fails, use an absolute path to an existing, accessible Git working tree. Discovery roots control automatic scans only; they do not restrict an explicit path.
- If a worktree cannot be prepared, resolve dirty/conflicting branch state, remote authentication, pull errors, setup-script failures, and disk exhaustion before retrying. If another actor initialized an empty remote, reconcile that history with the local task branch first.
- If the browser did not open, use the URL printed by the launcher or start with `--headless`; do not assume port `38429` when the launcher selected a fallback.

For backup, update, log, database, and recovery details, see [Operations](operations.md). For release-specific disagreement, record the version from **Settings > System > About** and compare it with the matching GitHub tag.

</details>

## Use task actions by keyboard

With a task open, press `Cmd/Ctrl+K` to find its sidebar actions. **Move to** lets you
choose a step, add instructions, and submit with `Cmd/Ctrl+Enter`. See
[task actions and move options](tasks-and-workflows.md#task-actions-from-the-command-palette).
