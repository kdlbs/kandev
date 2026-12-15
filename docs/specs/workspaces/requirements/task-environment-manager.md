---
status: active
system: workspaces
created: 2026-12-14
owners:
  - kandev
---

# Task Environment Manager Requirements

## Overview

A task's environment comes from Workspace secrets, repository bindings,
executor and agent profiles, and repository env files. These live on separate
Settings pages or only on disk, so a user in a task cannot see which values
apply, where each comes from, or what a change affects.

The task environment manager is a task panel, opened from the task chat
window, that lists every environment source for the current task, labels its
origin, edits Workspace secrets, repository bindings, and repository env files,
and states the reach of each change before it is saved.

The workspaces system owns this contract because it owns secret scope,
repository bindings, and repository configuration. It reuses, and does not
redefine, the [repository secrets](repository-secrets.md) and
[shared secrets](shared-secrets.md) contracts for scope, authorization,
deletion references, and environment resolution.

## Terminology

- **Environment manager:** The task panel defined by this document.
- **Source group:** One origin of environment values: Workspace secrets,
  Repository bindings, Env files, Global secrets, Executor profile, or Agent
  profile.
- **Section:** One of three panel sections that order source groups by
  precedence: **Launch environment**, **Workspace files**, and **Secret
  stores**.
- **Launch record:** A per-session fingerprint of the user-manageable
  environment that the session's latest successful launch received. It holds
  key names and one-way digests, never values.
- **Reset-needed key:** A key whose current definition differs from the
  session's launch record; the session lacks it until a reset.
- **Git status:** Whether Git tracks an env file, ignores it, or neither.
- **Editable source:** Workspace secrets, repository bindings, and env files.
- **Context source:** Global secrets, executor profile environment, and agent
  profile environment. The manager shows them read-only.
- **Env file:** A file in an attached repository named `.env` or `.env.<suffix>`.
- **Worktree env file:** An env file that is a regular file inside the task
  workspace.
- **Shared env file:** An env file in the task workspace whose path, through a
  symbolic link to it or a parent directory, resolves to a regular file outside
  the task workspace, such as one linked by a `:symlink` Copy files entry.
- **External env file:** An env file that is a symbolic link that does not
  resolve to a regular file.
- **Tracked env file:** An env file that Git tracks, such as `.env.example`.
- **Environment snapshot:** The environment a running execution received when
  it was provisioned. See
  [repository secrets runtime lifecycle](repository-secrets.md#runtime-lifecycle).
- **Promotion:** Moving one env file entry into a new Workspace secret and a
  repository binding of the same key.

## Requirements

### REQ-WORKSPACES-TASK-ENV-MANAGER-001: Environment inventory in the task

**Intent:** Show every environment source that applies to the task in one
place, with its origin.

**User story:** As a developer in a task chat, I want to see the task's
secrets and environment variables grouped by origin, so that I know where a
value comes from without opening Settings or the file tree.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-001.1:** When a user opens a task with an
  active session, Kandev shall offer an **Environment** panel from the desktop
  add-panel menu and from the phone **Panels** navigation. The panel shall stay
  in the task page and shall not navigate to Settings.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.2:** The panel shall show three
  sections in this order, each listing its groups strongest first:
  1. **Launch environment:** Repository bindings (one group per attached
     repository) and Executor profile, which have equal precedence, then Agent
     profile. Each group shall show its precedence rank.
  2. **Workspace files:** Env files (one group per file).
  3. **Secret stores:** Workspace secrets, then Global secrets.

  Each group header shall show a source icon, its name, and its row count.
  Each row shall show its key or secret name.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.3:** Secret values, env file values, and
  profile literal values shall be masked by default. A user shall reveal a
  secret value only through the existing secret reveal authorization. Profile
  literal values shall not be revealed in the panel.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.4:** A repository binding whose secret
  is missing or not visible to the user shall appear as a missing reference
  that names its key, not as a removed row.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.5:** When the same key is defined by
  more than one source in a way that the
  [environment resolution rules](repository-secrets.md#environment-resolution)
  reject, the panel shall mark each conflicting row and state that the next
  launch or reset will fail until the conflict is removed.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.6:** Context sources shall be
  read-only and shall link to their Settings page. A source the user is not
  authorized to read shall show a not-visible state instead of an error.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.7:** The Workspace files section shall
  explain, through its info control, that Kandev does not load env files into
  the process environment and that tools in the workspace read env files
  themselves. The Secret stores section shall explain, through its info
  control, that a stored secret reaches the process only through a binding or
  a profile reference.
- **AC-WORKSPACES-TASK-ENV-MANAGER-001.8:** The Launch environment section's
  info control shall state that a higher-ranked source overrides a
  lower-ranked one, and that equal-ranked sources that define one key with
  different values conflict.

### REQ-WORKSPACES-TASK-ENV-MANAGER-002: Change impact disclosure

**Intent:** Make the reach of each change clear before the user saves it.

**User story:** As a developer, I want to know who and what a change affects,
so that a fix for my task does not break other tasks or colleagues.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-002.1:** Each editable group shall offer
  its impact statement from an info control in the group header, and each
  editor shall show it as text:
  - Workspace secret: stored for this workspace; it reaches a task only through
    a repository binding; shared profiles cannot use it.
  - Repository binding: applies to every task that attaches this repository
    when its environment is next provisioned, for every user who launches it.
    The statement shall include the repository's current active session
    count.
  - Worktree env file: changes only this task's workspace copy and is removed
    by Reset Environment.
  - Shared env file: changes the link target and every place that links to
    it, such as the main checkout and other task workspaces.
  - Tracked env file: the change appears in Changes and can be committed and
    pushed.
  - Executor or agent profile: names the profile and its kind; every task
    using it gets the values at its next launch or environment reset.

  **Launch environment** group headers shall show the source kind before the
  source name.
- **AC-WORKSPACES-TASK-ENV-MANAGER-002.2:** Before saving a changed value or
  name, or deleting a Workspace secret, the panel shall show the number and
  names of visible repository bindings that reference it, using the existing
  secret references contract.
- **AC-WORKSPACES-TASK-ENV-MANAGER-002.3:** Before saving a change to a shared
  env file or a Shared Workspace secret, the panel shall require an explicit
  confirmation that names the wider reach.
- **AC-WORKSPACES-TASK-ENV-MANAGER-002.4:** Before saving a repository binding
  whose key conflicts with another source, the panel shall warn that launch and
  reset will fail with that conflict. The user may still save.

### REQ-WORKSPACES-TASK-ENV-MANAGER-003: Edit Workspace secrets and repository bindings

**Intent:** Let a user fix the task's secrets without leaving the task.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-003.1:** The panel shall create, rename,
  change the value of, and delete Workspace secrets of the task's workspace
  through the existing secret API and its authorization. Shared ownership and
  use policy shall follow the shared secrets contract.
- **AC-WORKSPACES-TASK-ENV-MANAGER-003.2:** Deleting a Workspace secret shall
  reuse the existing reference check and conflict dialog. The panel shall not
  offer forced deletion.
- **AC-WORKSPACES-TASK-ENV-MANAGER-003.3:** For each attached repository, the
  panel shall add, replace, and remove environment bindings to a Global or
  same-workspace secret, with the validation rules of repository secrets. A save
  shall preserve every other binding of that repository.
- **AC-WORKSPACES-TASK-ENV-MANAGER-003.4:** When the user cannot edit a secret
  or repository, the panel shall show the affected rows read-only with a text
  reason.
- **AC-WORKSPACES-TASK-ENV-MANAGER-003.5:** A change made elsewhere, in
  Settings, another tab, or by another user, shall appear in the panel and
  re-run the reset-needed check without a page reload or refresh action when it
  changes a repository binding, the session's executor or agent profile, a
  Workspace secret of the task's workspace, or a Global secret the user owns.
  Organization secrets and env files shall reload when the panel becomes
  visible and from a refresh action.

### REQ-WORKSPACES-TASK-ENV-MANAGER-004: Applying changes to the running session

**Intent:** Show which variables the running session does not have yet, and
offer the way to apply them.

**User story:** As a developer, I want each variable that changed since my
session started to stand out, so that I know a reset is needed and what it
will apply.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-004.1:** While any key is reset-needed, the
  panel shall show a notice that the running session keeps its environment
  snapshot until the environment is reset. The notice shall show the count
  and the key names. A session without a launch record shall show the notice
  without a key list after a saved secret or binding change in the panel.
  When the task has no environment, such as after a reset and before the next
  launch, nothing is reset-needed: the panel shall show no notice, no row
  marks, and no **Reset environment** action, and shall state that the
  session restarts in a new environment with the current values.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.2:** The notice shall offer **Reset
  environment**, which opens the existing reset confirmation. The notice shall
  state that reset tears down the task's container, sandbox, or worktree, that
  uncommitted and unpushed changes are lost, and that worktree env file edits
  are lost. The action sits at the notice's lower right, after the text.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.3:** The notice and row marks shall
  clear when a later launch records the current definitions, such as after a
  reset, or when the user reverts the change. Dismissing the notice shall hide
  it until the set of reset-needed keys changes; row marks remain.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.4:** After an env file change, the panel
  shall state that running processes that already read the file keep their old
  values until they restart. It shall not mark the entry and shall not offer
  reset for an env file change.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.5:** At each successful launch, Kandev
  shall store a launch record for the session that covers every key defined by
  a repository binding, the executor profile, or the agent profile. The record
  shall not contain secret values, literal values, or secret IDs.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.6:** The panel shall mark each row whose
  key is reset-needed with a shaded background and a reset-needed icon, and
  each group header shall show its reset-needed count. Only the notice is
  outlined. A key is reset-needed when it was added, removed, or changed since
  the launch record. Changes include a
  binding target, a profile literal, the value of a Workspace or Global secret
  behind a binding or profile reference, and the winning source. They count
  whether made in the panel, in Settings, or by another user. A secret rename
  alone shall not mark a key. The reset-needed icon shall not resemble the
  reset action; **Reset environment** appears only in the notice.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.8:** A stored secret row in Secret
  stores shall be marked only when its value changed since the launch record
  and a reset-needed key references it. A new, changed, or removed reference
  to a secret whose value did not change shall mark only the key's row.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.7:** A removed key has no row in its
  source group. The notice shall list it with the other reset-needed keys.
- **AC-WORKSPACES-TASK-ENV-MANAGER-004.9:** Reset shall stop the task's idle
  agent first, and fail without teardown if it cannot. The session shall then
  restart in a new environment with the current values. Until then, open
  Terminal and Files panes shall show that the environment was reset.

### REQ-WORKSPACES-TASK-ENV-MANAGER-005: Detect, edit, and promote env files

**Intent:** Manage repository env files next to Kandev secrets and move a
plain-text value into a secret.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-005.1:** The panel shall list env files in
  each attached repository of the task workspace, including files that Git
  ignores. Discovery shall skip `.git`, dependency, and build directories, and
  shall stop at documented depth, count, and size limits. The panel shall state
  when a limit truncated the list.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.2:** Each env file shall show its
  repository-relative path and one kind icon: worktree, linked (shared), or
  broken link (external). The icon's tooltip shall name the kind and, for a
  linked file, its target.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.3:** For worktree and shared env files,
  the panel shall add a key, change a value, and remove a key. A save shall
  change only the edited lines and preserve comments, order, blank lines, and
  other entries.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.4:** An external env file shall be
  listed read-only without its contents. An entry with a multiline value shall
  be shown read-only with a note to edit it in the file editor.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.5:** When the file changed after the
  panel read it, a save shall fail without writing and the panel shall offer to
  reload the file.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.6:** **Promote to secret** on an env
  file entry shall create a Workspace secret with that value and bind the key
  on the file's repository. An option, on by default, shall also remove the
  entry from the file. Before saving, the panel shall state that the value will
  reach the process environment after the next environment reset, and that
  tools that read only the file will no longer find it there.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.7:** When the repository already binds
  the key, promotion shall be refused before any secret is created. When the
  binding save fails, the panel shall delete the secret it just created. When
  only the file update fails, the panel shall report that the secret and the
  binding exist and that the file still contains the key.
- **AC-WORKSPACES-TASK-ENV-MANAGER-005.8:** A worktree env file that Git
  neither tracks nor ignores shall show a warning icon whose tooltip states
  that Git does not ignore the file and that anything saved in it could be
  committed. A tracked worktree env file shall show a warning icon whose
  tooltip states that saved changes appear in Changes and can be committed.
  The file editor shall show the same warning as text. Linked and broken-link
  files, and files whose Git status is unknown, shall show no Git warning.

### REQ-WORKSPACES-TASK-ENV-MANAGER-006: Phone and accessibility

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-006.1:** On a phone, the panel shall have
  the same capabilities as desktop. Groups stack in one column, row actions use
  touch-sized controls, editing opens a sheet with save and cancel reachable
  without horizontal scrolling, and the panel is the single scroll owner.
- **AC-WORKSPACES-TASK-ENV-MANAGER-006.2:** Kind, Git, conflict, missing,
  read-only, and reset-needed states shall each use a distinct icon shape, not
  color alone, and shall have a localized accessible name. Icon-only actions
  shall have localized accessible labels.
- **AC-WORKSPACES-TASK-ENV-MANAGER-006.3:** On a coarse pointer, tapping a
  state icon or info control shall open its explanation, because hover
  tooltips are not available. Row actions shall stay visible without hover.

### REQ-WORKSPACES-TASK-ENV-MANAGER-007: Compact presentation

**Intent:** Keep the panel scannable: hierarchy from structure and icons,
explanations on demand.

**User story:** As a developer, I want to scan keys and their states at a
glance, so that I find the variable I need without reading paragraphs.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-007.1:** Each row shall use one line on
  desktop: key, masked value, state icons, and actions. Rows shall not be
  framed as separate cards.
- **AC-WORKSPACES-TASK-ENV-MANAGER-007.2:** Explanatory copy, including impact
  statements, kind and Git status details, and precedence, shall be available
  from tooltips or info controls and shall not be shown as standing text in
  the panel. Read-only groups shall show a lock icon and an icon link to their
  Settings page.
- **AC-WORKSPACES-TASK-ENV-MANAGER-007.3:** Copy that blocks or risks an
  action shall stay visible as text: the reset notice, conflict and launch
  failure warnings, save errors, truncation, unavailable states, and the
  confirmations of REQ-002.
- **AC-WORKSPACES-TASK-ENV-MANAGER-007.4:** The panel toolbar shall show one
  count per state (reset-needed, conflict, missing reference, Git warning),
  each with its state icon, and a refresh icon button. A state with a zero
  count shall not show.
- **AC-WORKSPACES-TASK-ENV-MANAGER-007.5:** Selecting a toolbar count shall
  filter the panel to the rows in that state, or to the env files with a Git
  warning, and show which filter is active with a way to show all rows.
  Selecting the active count again, or a different count, shall clear or
  replace the filter. Groups and sections without a matching row shall be
  hidden, and group counts shall show matches of the total. The notice stays
  visible while a filter is active.
- **AC-WORKSPACES-TASK-ENV-MANAGER-007.6:** The panel's visual hierarchy shall
  run section, then group, then row:
  - Section headings are the most prominent text: sentence case at full
    contrast on a full-width band, with more space above each section than
    between groups.
  - Groups within a section are separated by space, not dividers.
  - Rows are indented to their group name. Keys use regular weight at reduced
    contrast, so they read below group names.
  - An env file group dims its repository prefix and keeps the file path at
    full contrast.

## Out of scope

- Applying a change to a running process or open terminal without a reset.
  Tracked in [kdlbs/kandev#5890](https://github.com/kdlbs/kandev/issues/5890).
- Editing Global secrets, executor profile environment, or agent profile
  environment in the panel.
- Per-task or per-session secret overrides.
- Env files outside attached repositories, and editing an external env file.
- Loading env files into the process environment.
- Variable interpolation, multiline value editing, or a full dotenv editor.
- Forced secret deletion from the panel.
- Marking env file edits as reset-needed; tools read env files themselves.
- Marking changes to managed sources (managed runtime, managed credentials,
  managed agent defaults), which the user cannot edit.
- A launch record for a session launched before launch records existed.
- Marking a change to the secret behind a workspace secret slot; only a change
  to the slot reference itself marks the key.
