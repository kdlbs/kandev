---
status: current
system: tasks
created: 2026-12-16
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-001
  - REQ-TASKS-QUICK-CHAT-SETUP-002
  - REQ-TASKS-QUICK-CHAT-SETUP-003
  - REQ-TASKS-QUICK-CHAT-SETUP-004
  - REQ-TASKS-QUICK-CHAT-SETUP-005
owners:
  - kandev
---

# Quick Chat setup and environment design

## Purpose and boundaries

Quick Chat stops maintaining its own repository and destination model. It reuses
New Task's workspace sources, executor selector, and backend-owned last-used
preference pattern. The opening message moves from the composer into the
transcript.

These stay unchanged:
- the creation identity, retry, and settlement rules in the
  [opening composer design](quick-chat-opening-composer.md#startup-acceptance-amendment);
- binding retention from the
  [Kubernetes design](quick-chat-kubernetes-repositories.md#lifecycle);
- source rules from the [mixed repository design](mixed-repository-selection.md).

Decision: [ADR 2026-12-16](../../../decisions/2026-12-16-quick-chat-task-sources-and-executors.md).

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-TASKS-QUICK-CHAT-SETUP-001 | Opening message delivery |
| REQ-TASKS-QUICK-CHAT-SETUP-002 | Remembered setup |
| REQ-TASKS-QUICK-CHAT-SETUP-003 | Environment selection, Environment label, Composer layout, Toolbar triggers, Automatic setup environment |
| REQ-TASKS-QUICK-CHAT-SETUP-004 | Workspace sources, Composer layout, Toolbar triggers, Automatic setup environment |
| REQ-TASKS-QUICK-CHAT-SETUP-005 | Chat-created task environment |

## Opening message delivery

### Current behavior

- `useQuickChatInitialPrompt` copies the accepted structured payload into the
  session composer draft (`setChatDraftText`) and submits it once admission
  is ready.
- After a lost response and reload, `restoreAcceptedDraft` in
  `use-quick-chat-creation.ts` writes an attempted payload back into the
  composer.
- `isQuickChatComposerBlocked` in `quick-chat-content.tsx` disables the
  composer while `isQuickChatStartupPending` is true (`CREATED` or
  `STARTING`).

### Ownership and persistence

- **Store.** Persist one `OpeningMessageHandoff` per session in
  sessionStorage, scoped by auth identity, workspace, and session ID. Fields:
  text, attachment descriptors, `clientMessageId`, `clientQueueId`, and
  `attempted`. It contains no file bytes. The in-memory `QuickChatInitialPrompt`
  stays as a cache; the stored copy is authoritative after a reload.
- **Never the composer.** Remove the writes to the session composer draft.
  `restoreAcceptedDraft` becomes "create the handoff with `attempted = true`",
  so an accepted but uncertain payload renders without being sent again.
- **Admission.**
  - While the session is `CREATED`, wait. `deriveSessionInputMode` returns
    `direct` there, and a direct send would compete with the deferred start.
  - When the input mode is `queue` (`STARTING`), admit once through
    `message.queue.add` with `client_queue_id = clientQueueId`.
  - When the session is ready, use the direct path with `clientMessageId`.
  - Set `attempted` before sending, and keep the existing
    no-automatic-replay rule.
- **Auto-merge.** The opening entry is admitted while no other entry exists,
  and follow-ups are blocked until it is accepted (below). So queue
  auto-merge never combines another prompt with it.
- **Reconciliation.** The pending entry is replaced as soon as either:
  - a persisted user message has `client_message_id = clientMessageId`, or
    `metadata.queue_admission_ids` contains `clientQueueId`; or
  - the queue reports the entry as dispatched.

  After reconciliation, delete the handoff. Reload and status reads use the
  same matching.

### Rendering

- **Pending entry.** `PendingOpeningMessage` renders in `message-list.tsx`
  from the handoff, using the user-message bubble with a status line
  (waiting or failed). It suppresses the "No messages yet" empty state.
- **No duplicate.** `QueuedGhostList` skips the queue entry whose ID matches
  `clientQueueId`.
- **Failure.** A typed startup failure or admission rejection marks the entry
  failed. The recovery card keeps Retry. **Edit** writes the payload into the
  empty composer draft, cancels any matching queue entry, and deletes the
  handoff.
- **Passthrough.** Terminal-backed (`cli_passthrough`) profiles keep
  `PassthroughTerminal` and the backend-owned prompt-bearing start. They get
  no pending entry.

### Composer gating

`isQuickChatComposerBlocked` no longer blocks editing during startup.
Submission (button, shortcut, and the plugin composer capability) is disabled
while an unreconciled handoff exists for the session, and shows the localized
reason "Sends after your first message". After reconciliation, the existing
queue and direct rules apply unchanged.

## Remembered setup

### Storage

Add `QuickChatLastUsedByWorkspace map[string]QuickChatLastUsed` to the user
settings model next to `TaskCreateLastUsed`. Fields:
- `AgentProfileID`
- `ExecutorID`
- `ExecutorProfileID`
- `WorkspaceSources []TaskCreateLastUsedSource`, with set members expanded and
  no set IDs. A present, empty list means "no sources".

Mirror every `TaskCreateLastUsed` touchpoint:
- **Backend:** `internal/user/models/models.go` and `internal/user/dto/dto.go`.
  The store (`internal/user/store/sqlite.go`) needs SQLite JSON and Postgres
  JSONB targeted patch queries. `UpsertUserSettingsPreservingTaskCreateLastUsed`
  must also preserve `quick_chat_last_used_by_workspace`, so ordinary settings
  writes don't erase it.
- **Backend wiring:** the recorder in `internal/user/service/service.go`,
  `internal/user/controller/controller.go`,
  `internal/backendapp/boot_state_routes.go` and `helpers.go`, and the handler
  dependency in `internal/task/handlers/task_handlers.go`.
- **Web:** `lib/types/http-user-settings.ts`,
  `lib/state/slices/settings/types.ts` with the settings slice sync, and the
  merge in `hooks/use-ensure-user-settings.ts`, so a stale fetch can't
  overwrite a newer record.

Follow [ADR 0041](../../../decisions/0041-backend-owned-portable-user-settings.md).

### Writing

The Quick Chat POST handler writes the record after a new conversation is
allocated and settled, using the normalized sources and resolved bindings.
It mirrors `recordTaskCreateLastUsed` and `buildTaskCreateLastUsedPatch`.

It does not write on:
- keyed retries of an existing creation;
- rejections;
- configuration chats.

A write failure is logged and never affects the created chat.

### Hydration

`use-quick-chat-setup-draft.ts` keeps sessionStorage only for the unsent text
and attachments. Remove agent, destination, and repositories from
`persistQuickChatSetupDraft`. Closing a setup tab (`clear` /
`discardSetupDraft`) clears only text and attachments. Hydrate a fresh setup
with:

1. the current setup's explicit edits;
2. the workspace entry in `quick_chat_last_used_by_workspace`;
3. the workspace `default_agent_profile_id` and `default_executor_id`
   (workspaces have no default profile, so a multi-profile default executor
   needs a profile choice, per `AC-TASKS-QUICK-CHAT-SETUP-003.6`);
4. the existing fallback (Host worktree for repository sources).

Quick Chat is not attached to a workflow, and workflows define agent profiles
but not executors. "Workflow defaults" therefore resolve to workspace
defaults.

Hydration fills only untouched fields and rechecks when applied. Revalidation
reuses New Task's source revalidation and `isAgentConfiguredOnExecutor`.

### Staging

Task 04 ships before the environment chooser. Until Task 05:
- the remembered executor and profile are stored but only applied under the
  current rules: `use-quick-chat-agent-selection.ts` sends them only when
  repositories exist and the destination is Kubernetes;
- remembered agents and repositories apply fully.

Task 05 removes that limit.

## Environment selection

### Server

`httpStartQuickChatRequest` keeps `executor_id` and `executor_profile_id`.
- **`bindQuickChatProfile`** no longer requires repositories or a Kubernetes
  executor. It validates the explicit pair for every executor kind New Task
  supports, including plugin executors. It checks visibility, policy, profile
  ownership, and compatibility with the sources, using the task service
  checks New Task calls.
- **`resolveNewQuickChatExecutor`** keeps its default behavior when there is
  no explicit choice. Repository sources keep the Worktree fallback for host
  executors.
- **Missing or ambiguous profiles** keep their existing
  `quick_chat_creation_rejected` codes.

Recorded bindings, keyed retry, and resume rules are unchanged.

### Client

Replace `useRepositoryDestination` and `RepositoryDestination` (delete
`quick-chat-destination.tsx`) with an `EnvironmentAction` toolbar control.
- **Options.** The menu reuses the option derivation behind New Task's
  `ExecutorSelector` and `ExecutorProfileSelectorProps`. Policy comes from
  `useExecutorAvailabilityQuery`; compatibility comes from
  `isAgentConfiguredOnExecutor`.
- **Layout.** Desktop uses a popover; phone uses the shared mobile picker
  sheet.
- **Request.** `use-quick-chat-agent-selection.ts` always sends the chosen
  pair.

Explicit choices are tracked per setup:
- **Repository added while on Local.** If Local came from a remembered setup
  or a default, adding a repository switches to Worktree with a notice. If
  the user chose Local in this setup, it stays Local.
- **Folders only.** Folder-only contents apply
  `AC-TASKS-MIXED-REPOSITORIES-006.1`.
- **Agent switch.** If the new agent can't run on the selected environment,
  the selection stays, Send is blocked, and the user is offered compatible
  environments. Nothing is swapped silently.

## Environment label

A shared web helper `formatEnvironmentLabel(executorName, profileName)`
returns `Executor · Profile` when a profile name exists and differs from the
executor name, and `Executor` otherwise. Task 02 adds it; the chooser
(Task 05), the auth guidance, and `status-message.tsx` use it.

For the environment preparation entry, `status-message.tsx` currently prints
the raw `executor_profile_id`; it will print the label instead.

The session DTO already carries `executor_name`. Add `executor_profile_name`
to the session projection in `internal/task/dto/dto.go`, filled by the session
reads in `repository/sqlite/session.go` and `session_summary.go`.

## Workspace sources

### Server

- **Field.** Add optional `workspace_sources` to `httpStartQuickChatRequest`,
  parsed with `parseHTTPWorkspaceSources` (`allowFreshBranch: false`; Quick
  Chat does not create fresh branches).
- **Shapes.** It is mutually exclusive with `repositories` and the legacy
  singleton fields.
- **Rejections.** Every typed validation rejection carries
  `error_code: quick_chat_creation_rejected`. That includes mixed shapes,
  invalid sources, and the existing `validateRepositories` errors, which
  currently return a bare `{"error": …}`. The browser's
  `isDefiniteCreationRejection` then keeps the editable draft.
- **Creation.** Pass the parsed sources to `Service.CreateTask`. Convert
  existing `repositories` requests to the same input.
- **Retries.** `quickChatParamsForExisting` and
  `prepareExistingQuickChatProfile` rebuild parameters from the task's
  repositories and folders, so a folder-only or mixed incomplete creation
  retries with the same classification.

### Client

The browser always sends `workspace_sources`.
- **Replace** `quick-chat-repository-action.tsx`,
  `quick-chat-mobile-repository-chip.tsx`, and the quick-chat branches of
  `WorkspaceRepoChips` (delete the first two).
- **With** `DesktopWorkspaceSourceMenu` / `WorkspaceSourceMenuContent` and
  `DesktopMixedRepositoryChips` / `MobileMixedRepositoryChips`, inside the
  composer.
- **Fresh branch.** Add a prop that hides the fresh-branch controls.
- **Helper text.** New Task's bottom helper text appears under the composer
  only when sources exist. Remove the repository-context banner from the
  picker.

## Composer layout

Toolbar order: left section Add, Attach, Environment, Configuration toggle
(when available), plugin actions; right section Agent profile, Send. The
destination and warning rows below the composer are removed, and the agent
field moves into the toolbar (`AC-TASKS-QUICK-CHAT-SETUP-003.7`), so nothing
remains below the composer except helper text and errors.

- **Agent profile control.** `QuickChatAgentField` stops rendering a
  standalone section. `QuickChatSetupComposer` passes `QuickChatAgentPicker`
  together with `QuickChatSendButton` through `toolbarActions`. The trigger
  uses a compact ghost style that matches the session `ModelSelector` trigger
  (agent icon plus the profile's existing `renderTriggerLabel`), so the control
  keeps its position when the session view replaces the setup view. The
  session `ModelSelector` is not reused: it requires a session, and before Send
  the choice is a profile, not a live model.
- **Accessibility.** The visually hidden label and help text stay attached to
  the trigger through `aria-labelledby` and `aria-describedby`.
- **Phone.** The trigger takes `min-w-0 flex-[1_1_6rem]` like
  `toolbar-item-model` in `chat-input-toolbar-mobile.tsx`, truncates its label,
  and opens the existing touch drawer. Send keeps its size.
- **Configuration chats.** The same position holds the configuration agent
  picker.

### Toolbar triggers

Draft design for `AC-TASKS-QUICK-CHAT-SETUP-003.8`,
`AC-TASKS-QUICK-CHAT-SETUP-003.9`, `AC-TASKS-QUICK-CHAT-SETUP-004.6`,
and `AC-TASKS-QUICK-CHAT-SETUP-004.7`.

- `DesktopMixedRepositoryChips` requests an icon-only trigger from
  `DesktopWorkspaceSourceMenu` for Quick Chat's toolbar placement. Use
  `IconPlus` with the localized `task:addRepositoryFolder` accessible name
  and desktop tooltip. Compose the tooltip and popover around the same
  button and keep the existing portal target and picker. Keyboard dismissal
  and selection restore trigger focus; outside pointer dismissal preserves
  focus at the clicked control. The shared menu defaults to its labeled
  trigger for inline New Task use. `MobileMixedRepositoryChips` already
  displays a plus and owns add versus manage routing and its focus return.
- `useQuickChatEnvironment` derives chooser visibility from the loaded
  executor catalog. Count profiles returned for the signed-in user whose
  executor type matches the backend's remote-runtime classification. Reuse
  the matching frontend classification from `remote-session-metrics.ts`
  through a shared executor helper. Do not count provider registrations or
  executor entries without a visible profile. Use the catalog before
  filtering choices for the current agent, workspace sources, or executor
  availability so those checks can still explain disabled options.
- `QuickChatToolbarAttachmentActions` renders the chooser for ordinary
  Quick Chat when visibility is confirmed. `QuickChatEnvironmentAction`
  uses `IconDeviceDesktopCode` for its trigger. Reuse
  `chat:quickChatEnvironment` for the name and the current option label or
  existing placeholder for the accessible description and desktop tooltip.
  Derive this information from the effective choice so it reflects
  automatic changes and restoration. Keep the existing searchable popover and
  `MobilePickerSheet`, selected checkmark, and disabled reasons. Opening
  and closing these surfaces use the existing choice handlers and focus
  boundaries; keyboard dismissal and selection restore trigger focus, while
  outside pointer dismissal preserves focus at the clicked control.
- Use the shared icon control sizing for the two triggers. On phone use a
  36px visual face within a touch target of at least 44px. The shipped
  Quick Chat setup and its `MobilePickerSheet` are the phone exemplars.
  Keep the existing setup scroll owner, full-height dialog, inset picker
  sheets, and safe-area handling. The picker sheet owns its options scroll.
  Let the Quick Chat agent control shrink and truncate inside the toolbar
  if available width requires it. Keep the icon actions and Send fixed
  at their touch target sizes.
- Keep the Configuration Chat source action disabled under its existing
  contract.

### Automatic setup environment

Draft design for `AC-TASKS-QUICK-CHAT-SETUP-003.10` and
`AC-TASKS-QUICK-CHAT-SETUP-004.8`.

Derive the effective destination from the current draft and normalized
repository count in `useQuickChatEnvironment` and
`resolveQuickChatEnvironmentPreference`. Apply these rules in order:

1. Retain the current draft's explicit executor and profile and validate
   them against the current sources and agent.
2. With any repository, resolve a Worktree profile. A remembered Worktree
   profile is eligible. A workspace default or remembered choice of a
   different executor type does not take precedence.
3. With no repositories and the chooser hidden, resolve a Local profile
   for scratch and folder-only drafts.
4. With no repositories and the chooser shown, use the existing eligible
   remembered and workspace defaults, then the Local fallback.

Within an automatic host type, prefer a compatible remembered profile, then
the unique system-named profile (Local or Worktree), then the sole eligible
profile. Use the existing policy and compatibility checks. If no candidate
is suitable or the candidates remain ambiguous, block submission and choose
the existing missing-profile, unavailable, or ambiguous-profile guidance as
applicable. Ask for a profile in the chooser only when it is available.

Resolve the destination before deriving source helper text and submission
readiness. Use the current source count for both the last-repository removal
and first-repository addition instead of an effect that changes the draft's
executor after rendering. For an implicit destination, offer the first
repository using Worktree source eligibility even if the repository-free
default is remote. Keep Local's live-folder behavior for folder-only drafts
and the existing Worktree source notice and branch explanation where they
apply.

The browser sends the resolved executor and profile pair on creation.
Existing API request compatibility, server validation, and recorded bindings
for pending creations, retries, and sessions use their existing contracts.

## Chat-created task environment

`mcpCreateTaskResult` gains an optional `launch` object, set when
`start_agent` is true and the result is not deduplicated:
- **Fields:** `agent_profile_id`, `agent_profile_name`, `executor_id`,
  `executor_name`, `executor_profile_id`, `executor_profile_name`,
  `inherited`, `deferred`.
- **Source.** Filled from the final `mcpAutoStartConfig` after
  `resolveMCPFinalAgentProfile`.
- **`inherited`.** `resolveMCPInheritedExecutors` returns an explicit
  inherited flag: true when the source or parent session supplied the
  executor and the caller supplied none.
- **`deferred`.** True when `blocked_by` or `QueuedForStepID` skips the
  immediate `launchAutoStartTask`.

`CreateTaskRenderer` shows "Agent · Runs on" (or "Will run on" when
deferred) in the always-visible summary, plus "inherited from the creating
session" when `inherited` is set. The card renders in any task conversation,
not only Quick Chat. Results without `launch` render as today.

## Failure behavior and security

Server validation is authoritative for sources, executor policy, and profile
access. Remembered records and handoffs hold identifiers, display names, and
attachment descriptors only, never credentials or runtime paths. Folder paths
are stored as New Task already stores them. A rejected creation keeps the
draft and setup.

## Observability

Add the effective executor type and source-kind counts to the existing Quick
Chat creation log line.

## Verification

- **Go:**
  - explicit executor pairs across kinds, including repository-free and plugin
    executors;
  - typed rejection codes;
  - source conversion and folder-only retry;
  - last-used writes on success only, including the explicit empty value, and
    preservation under concurrent settings writes on SQLite and Postgres;
  - `launch` (inherited, deferred, deduplicated).
- **Vitest:**
  - hydration precedence and revalidation;
  - the remembered-Local to Worktree switch;
  - handoff reconciliation by both IDs;
  - Send gating, Edit, and passthrough exclusion.
- **Playwright, desktop and phone:**
  - opening message in the chat with an empty, editable composer during
    startup, then exactly one message after a reload and a dropped response;
  - remembered setup in a new browser context;
  - the environment chooser;
  - folder and set sources;
  - a chat-created task card.
