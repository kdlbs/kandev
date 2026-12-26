---
status: active
system: tasks
created: 2026-12-16
owners:
  - kandev
---

# Quick Chat setup and environment requirements

## Overview

Users start many Quick Chats with the same agent, sources, and execution
environment. Today the setup forgets those choices, offers a narrower source
picker than New Task, hides the executor, and leaves the opening message in the
composer while the agent starts. Users also cannot tell where a task created
from a chat will run.

The task system owns this capability because it owns Quick Chat creation, its
task/session bindings, opening-message delivery, and task-create source rules.
Agent profiles, executors, repositories, and user settings remain owned by
their systems; this document defines how Quick Chat consumes them.

This document amends the following contracts. Their other criteria remain active.

- [Opening composer](quick-chat-opening-composer.md): replaces the exclusion of
  executor selection and the composer-resident opening payload described by
  its design.
- [Repository context](quick-chat-repository-context.md): replaces
  `AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4`, the folder and executor
  exclusions, and the repository-only source list.
- [Kubernetes repository context](quick-chat-kubernetes-repositories.md):
  replaces the destination presentation in
  `AC-TASKS-QUICK-CHAT-KUBERNETES-001.6` through `.8`. Its binding,
  retry, and remote-preparation criteria remain active.

## Terms

- **Setup:** The agent profile, executor/profile, and ordered workspace
  sources chosen before Send. It excludes prompt text and attachments.
- **Workspace sources:** The ordered repositories, folders, and set members
  defined by [mixed repository selection](mixed-repository-selection.md).
- **Environment:** The executor and, when present, executor profile that runs
  the chat's agent.

## Requirements

### REQ-TASKS-QUICK-CHAT-SETUP-001: Opening message in the transcript

**Intent:** After Send, the opening message reads like the first message of a
normal task while the agent starts.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-SETUP-001.1:** When an ordinary Quick Chat is accepted,
  the conversation shall show the opening text and attachments as the first
  user message, before preparation or agent startup completes. The composer
  shall be empty and editable.
- **AC-TASKS-QUICK-CHAT-SETUP-001.2:** While the agent has not accepted the
  opening message, that message shall show a localized waiting state. After
  acceptance it shall appear exactly once, in the same position, as an
  ordinary user message.
- **AC-TASKS-QUICK-CHAT-SETUP-001.3:** If startup or delivery fails before the
  agent accepts the opening message, the message shall remain visible with a
  failed state. The existing recovery card shall own retry. An Edit action
  shall move the text and attachments into an empty composer without
  creating another conversation.
- **AC-TASKS-QUICK-CHAT-SETUP-001.4:** Reload, reconnect, tab switches, and
  lost creation responses shall keep one opening message. They shall not
  duplicate it, move it back into the composer, or replay one whose delivery
  was attempted. The creation identity rules in
  `AC-TASKS-QUICK-CHAT-COMPOSER-001.14` and `.15` remain authoritative.
- **AC-TASKS-QUICK-CHAT-SETUP-001.5:** The composer shall accept typing during
  startup. Send shall stay disabled, with a localized reason, until the agent
  accepts the opening message. Afterwards the existing queue and direct-send
  contracts apply. A follow-up shall never be delivered before, or merged
  into, the opening message.
- **AC-TASKS-QUICK-CHAT-SETUP-001.6:** Terminal-backed (passthrough) profiles
  shall keep their terminal view. The opening payload shall stay in the
  backend-owned start and shall not be rendered as a transcript message.

### REQ-TASKS-QUICK-CHAT-SETUP-002: Remembered setup and defaults

**Intent:** A new Quick Chat starts with the setup the user last used
successfully, or with the workspace defaults.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-SETUP-002.1:** A new ordinary Quick Chat setup shall
  preselect, in this order: the user's last successfully started setup in the
  current workspace; otherwise the workspace default agent profile and
  default executor; otherwise the existing fallback. Explicit edits in the
  open setup take precedence over late-loading values.
- **AC-TASKS-QUICK-CHAT-SETUP-002.2:** A successful start shall record its
  agent profile, executor/profile, and ordered workspace sources with branch
  choices for that user and workspace. A start with no sources shall record
  an explicit empty selection. Cancelled, rejected, or failed-before-allocation
  starts shall not change the remembered setup.
- **AC-TASKS-QUICK-CHAT-SETUP-002.3:** The remembered setup shall survive
  browser restarts, new tabs, and other devices for the same user. It shall
  exclude prompt text, attachments, credentials, and runtime paths.
- **AC-TASKS-QUICK-CHAT-SETUP-002.4:** Restored values shall be revalidated.
  A missing, disabled, or incompatible agent profile or executor shall fall
  back to the next precedence level with a visible notice. An invalid source
  or branch shall stay visible with an error and removal action. Send shall
  stay blocked until the user fixes it. The setup shall not silently swap in
  another repository.
- **AC-TASKS-QUICK-CHAT-SETUP-002.5:** Configuration chats shall keep their
  existing configuration-profile default and shall not read or write the
  remembered ordinary setup.

### REQ-TASKS-QUICK-CHAT-SETUP-003: Environment chooser

**Intent:** Users see and change where a Quick Chat runs before Send.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-SETUP-003.1:** The ordinary setup composer toolbar
  shall contain an environment control beside Add and Attach. It shall show
  the effective environment name and open a chooser on desktop and a bottom
  sheet on phone.
- **AC-TASKS-QUICK-CHAT-SETUP-003.2:** The chooser shall offer the executors
  and profiles that New Task offers for the selected agent and current
  sources, under the same policy, compatibility, and profile-access rules.
  Unavailable entries shall stay visible but disabled with a reason.
- **AC-TASKS-QUICK-CHAT-SETUP-003.3:** An explicit environment choice shall be
  submitted with the creation request and bound to the conversation. Changing
  sources or the agent profile shall not silently replace it. An
  incompatibility shall block Send with a reason and recovery actions. The
  automatic changes are: the folder-only adjustment in
  `AC-TASKS-MIXED-REPOSITORIES-006.1`, and the repository rule in
  `AC-TASKS-QUICK-CHAT-SETUP-004.3`. Both shall be reported visibly.
- **AC-TASKS-QUICK-CHAT-SETUP-003.6:** When the default executor has several
  profiles usable by the user and none is remembered, the chooser shall ask
  for a profile and Send shall stay blocked until one is chosen.
- **AC-TASKS-QUICK-CHAT-SETUP-003.4:** Existing conversations shall keep their
  recorded environment. Retry and resume shall follow
  `AC-TASKS-QUICK-CHAT-KUBERNETES-001.3`. The conversation's environment
  preparation entry shall show the environment name instead of an
  identifier.
- **AC-TASKS-QUICK-CHAT-SETUP-003.5:** The inline destination row, host
  fallback warning, and repository-picker banner below the composer shall be
  absent. Their information moves into the environment chooser and the
  per-source helper text.
- **AC-TASKS-QUICK-CHAT-SETUP-003.7:** The agent profile picker shall sit in
  the composer toolbar's right section, immediately before Send, which is the
  position the session model selector occupies after the chat starts. It
  shall show the agent icon and profile name, including the model. No setup
  control shall remain below the composer. On phone the picker shall stay in
  the toolbar row, truncate its label, keep Send visible, and open as a bottom
  sheet.

#### Proposed toolbar refinement

These draft criteria refine the toolbar rules in
`AC-TASKS-QUICK-CHAT-SETUP-003.1` and `.003.6`. The latter's manual
profile choice applies when the chooser is available.

- **AC-TASKS-QUICK-CHAT-SETUP-003.8:** The Environment trigger in ordinary
  Quick Chat setup shall show a single monitor-with-code icon. Desktop hover
  and keyboard focus shall reveal the action name and the effective executor
  and profile, or the choose-environment hint while no profile is selected.
  Assistive technology shall receive the same information. The desktop
  chooser and phone bottom sheet shall identify the selected profile with
  a checkmark and show reasons beside unavailable profiles. Closing either
  picker by keyboard dismissal or selection shall return focus to the
  trigger; dismissing it by clicking outside shall preserve focus at the
  clicked control.
- **AC-TASKS-QUICK-CHAT-SETUP-003.9:** Ordinary Quick Chat shall show the
  Environment trigger only when the user's executor catalog contains a
  saved remote runtime profile visible to that user. A configured Docker
  profile on the Kandev host counts as a container runtime. Seeded executor
  entries without profiles do not count. A configured profile that is
  incompatible with the current agent or sources stays discoverable with
  its unavailable reason. The trigger shall be absent while the catalog has
  yet to confirm any remote profile.
- **AC-TASKS-QUICK-CHAT-SETUP-003.10:** When the loaded catalog has no remote
  profile, a new Quick Chat shall use Local for an empty or folder-only
  draft and Worktree for a draft with repositories. If the required host
  environment has no eligible, unambiguous profile, the setup shall preserve
  the draft, block Send, and explain how to recover without using the hidden
  chooser.

### REQ-TASKS-QUICK-CHAT-SETUP-004: New Task source picker in Quick Chat

**Intent:** Quick Chat accepts the same sources as New Task, with the same
isolation explanations.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-SETUP-004.1:** Add shall open the New Task contents
  picker with Repositories, Folders, and Sets tabs, local and eligible remote
  repositories, source filters, and supported URL entry. Selected sources
  shall appear as removable chips inside the composer.
- **AC-TASKS-QUICK-CHAT-SETUP-004.2:** Source eligibility, branch selection,
  duplicate rules, folder rules, and remote-executor rules shall match
  `REQ-TASKS-MIXED-REPOSITORIES-001`, `-002`, `-004`, and `-006`. Server
  validation shall enforce them for Quick Chat requests.
- **AC-TASKS-QUICK-CHAT-SETUP-004.3:** Repository sources shall default to an
  isolated Worktree (or the remembered or explicit remote environment). They
  shall never modify the user's checkout unless the user explicitly chooses
  Local in the current setup. If Local came from a remembered setup or a
  default and the user adds a repository, the environment shall switch to
  Worktree with a visible notice. Folders are live sources, as in New Task.
  Each choice shall show New Task's helper text for isolation, live folders,
  Local checkout use, and remote cloning.
- **AC-TASKS-QUICK-CHAT-SETUP-004.4:** Configuration chats shall keep sources
  hidden and Add disabled.
- **AC-TASKS-QUICK-CHAT-SETUP-004.5:** Phone users shall use the New Task
  single bottom sheet with Back. Controls shall have at least 44px touch
  targets, keyboard and focus behavior shall match New Task, and the
  document shall have no horizontal overflow.

#### Proposed source trigger and toolbar fit

These draft criteria refine the trigger and phone presentation in
`AC-TASKS-QUICK-CHAT-SETUP-004.1` and `.004.5`, and the default
environment precedence in `AC-TASKS-QUICK-CHAT-SETUP-002.1` and `.004.3`.

- **AC-TASKS-QUICK-CHAT-SETUP-004.6:** The Quick Chat setup toolbar shall
  show a single plus icon for adding workspace sources, both with and without
  sources in the draft. The control shall have a localized accessible name
  and expose it on desktop hover and keyboard focus. Activation shall open
  the workspace source picker. Phone users with sources already selected
  shall enter the existing source management view. Closing the picker by
  keyboard dismissal or selection shall return focus to the plus;
  dismissing it by clicking outside shall preserve focus at the clicked
  control.
- **AC-TASKS-QUICK-CHAT-SETUP-004.7:** Each icon trigger shall have a touch
  target of at least 44 by 44 CSS pixels on phones and coarse-pointer
  devices. At default text size, the setup toolbar shall keep the plus,
  Attach, agent chooser, and Send in one row on a 320 CSS pixel viewport,
  alongside Environment and Configuration whenever those actions are shown.
- **AC-TASKS-QUICK-CHAT-SETUP-004.8:** When a new Quick Chat draft receives
  any repository, including from a set, a remote source, or a remembered
  selection, it shall default to an isolated Worktree. Workspace defaults
  and remembered choices for other executor types shall yield to Worktree.
  A compatible choice made explicitly in the current draft shall take
  precedence. The setup shall explain Worktree isolation when it applies and
  reevaluate the automatic environment after the last repository is removed.
  If Worktree is unavailable before Send, the draft shall remain editable
  with guidance and require recovery or a compatible explicit choice. It
  shall never start in the user's checkout as an automatic fallback.

### REQ-TASKS-QUICK-CHAT-SETUP-005: Environment of chat-created tasks

**Intent:** Users can see where a task created from a chat will run before
its agent fails there.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-SETUP-005.1:** When an agent creates a task and asks
  to start it, the create-task result in the conversation shall show the
  agent profile and environment names without expanding the card. It shall
  indicate when the environment was inherited from the creating session.
- **AC-TASKS-QUICK-CHAT-SETUP-005.2:** The result shall show the binding that
  launch uses, including workflow overrides. When the start is deferred
  (blocked by a dependency or a queue), it shall say "will run on".
  Deduplicated results and tasks not asked to start shall show no
  environment.

## Compatibility

API callers that omit new fields keep their current behavior. Existing
singleton and `repositories` request shapes remain accepted. Recorded
conversation bindings never migrate.

## Exclusions

Cross-device sync of prompt drafts; choosing the environment of chat-created
tasks from the chat; checking provider login state before launch; remote folder
transfer; configuration-chat sources; and changes to clone, worktree, or
executor admission semantics.

## Design and delivery

- [System design](../system-design/quick-chat-setup-environment.md)
- [Implementation plan](../../../plans/quick-chat-setup-environment/plan.md)
- [Toolbar refinement plan](../../../plans/quick-chat-toolbar/plan.md)
- Decision: [Quick Chat uses New Task sources and executors](../../../decisions/2026-12-16-quick-chat-task-sources-and-executors.md)
