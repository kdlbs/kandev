---
created: 2026-12-16
status: implemented
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-001
  - REQ-TASKS-QUICK-CHAT-SETUP-002
  - REQ-TASKS-QUICK-CHAT-SETUP-003
  - REQ-TASKS-QUICK-CHAT-SETUP-004
  - REQ-TASKS-QUICK-CHAT-SETUP-005
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
  - ../../specs/agents/system-design/session-authentication-recovery.md
legacy_specs: []
---

# Implementation Plan: Quick Chat setup and environment

## Overview

This package fixes a user-reported failure and reworks the Quick Chat setup.

A user's task, created from a Quick Chat, failed Copilot authentication on the
chat's inherited executor. After that, **Restart session** kept failing with
`workflow route dispatch is already committed`, because a task-level dispatch
commit was never released. The user also could not see where the chat or its
task ran.

Order:

1. **Wave 1, independent:**
   - Unblock retry after an authentication failure (01). This ships first
     because it blocks real users.
   - Name the environment in auth guidance (02).
   - Show the opening message in the transcript (03).
   - Remember the Quick Chat setup (04).
   - Show the environment of chat-created tasks (07).
2. **Wave 2:** the environment chooser (05). It needs remembered executor
   values from 04, and the environment label and `executor_profile_name`
   from 02.
3. **Wave 3:** the New Task source picker (06). It needs 05's executor
   compatibility, because folders and remote sources depend on the executor.

## Scope

### In scope

- Release of the dispatch commit on startup failure; environment-named auth guidance.
- Opening message rendered as a pending transcript message, delivered through the startup queue.
- Backend-owned remembered setup per user and workspace, with workspace-default fallback.
- Toolbar environment chooser honoring every executor kind New Task supports.
- Agent profile picker moved into the composer toolbar, next to Send.
- New Task Repositories/Folders/Sets picker in Quick Chat via `workspace_sources`.
- Environment names on the create-task result shown in chats.

### Out of scope

- **Session cost chip before a session exists.** Fix this in
  `kdlbs/kandev-plugin-session-cost`: `SessionCostAction` returns `null`
  without `activeSessionId`. This is a separate repository and release.
- Pre-launch provider login probing.
- Choosing a chat-created task's environment from the chat.
- Syncing prompt drafts across devices.
- Configuration-chat sources.
- Remote folder transfer.

## Decision history

The authorized corrections below were confirmed in Kandev session
`233b680e-084a-4270-939c-296124522eb9` and recorded in the accepted
[Quick Chat sources and executors ADR](../../decisions/2026-12-16-quick-chat-task-sources-and-executors.md).
They supersede the Kubernetes-only executor gate and separate destination UI
from [ADR 2026-12-15](../../decisions/2026-12-15-quick-chat-kubernetes-repositories.md):

- Quick Chat uses every executor kind New Task supports. The active criteria
  are AC-TASKS-QUICK-CHAT-SETUP-003.2 and 004.1–004.3; they replace the former
  Worktree-or-Kubernetes-only selection boundary.
- Successful setup precedence is last-used, then workspace defaults, then the
  existing fallback. AC-TASKS-QUICK-CHAT-SETUP-002.1–002.4 replace any
  browser-only or New Task-shared preference expectation.
- Repository sources use isolated Worktree by default; Local is available only
  by explicit choice. Folders follow New Task's live-source behavior. These
  rules in AC-TASKS-QUICK-CHAT-SETUP-003.2 and 004.2–004.5 replace the former
  Kubernetes repository destination picker while retaining the accepted
  no-host-fallback and binding-retry invariants.
- The session-cost chip plugin fix, provider login probing, chat-side executor
  changes for created tasks, and remote folder transfer remain outside this
  package as confirmed by the same user decision.
- A later direct user correction in the same Kandev session (message
  `5409c3e7-d523-4a40-b16f-8d6ee3d3659d`) moved the pre-launch agent/profile
  picker, including its model choice, into the composer toolbar immediately
  before Send. AC-TASKS-QUICK-CHAT-SETUP-003.7 and UI-01/UI-02 replace the
  earlier below-composer placement.
- An implementation clarification authorized in sibling Kandev session
  `233b680e-084a-4270-939c-296124522eb9` keeps WO-06's `folder-chat` scenario
  text and AC-TASKS-QUICK-CHAT-SETUP-004.1/004.3 unchanged. The real-launch
  proof runs `e2e:await_file("folder-source.txt")` as a relative path from the
  mock agent's working directory, then emits a sentinel only after that file
  is available to the agent process; this establishes access from the agent's
  own working directory and is not a directory-listing operation. The same
  session's executor profile is read back as Local through the API. WO-07's
  scenario text also remains unchanged: Docker inheritance is tested on the
  desktop-only `containers` project, while the phone run verifies the same
  inherited-label rendering with Worktree. This clarification replaces no
  acceptance criterion and changes no scenario contract.

## Technical approach

**01 – Release the dispatch commit (backend).**
- Files: `internal/orchestrator/task_operations.go` (around
  `prepareResumeDispatch` and `releaseDispatchOnReturn`),
  `internal/orchestrator/session_launch.go` (`BeforeInitialPromptDispatch`,
  `RecoverSessionWithOptions`), `internal/orchestrator/ceiling_entry_lock.go`,
  `internal/orchestrator/dynamic_launch.go`, and
  `internal/agent/runtime/lifecycle/manager_startup.go`.
- The regression reproduces the leak when `startAgentProcess` rejects an auth
  bootstrap: the executor calls `handleAgentStartFailed` before initial-prompt
  callbacks can release the committed dispatch. That path now releases the
  exact commit carried by the failure context; the release remains one-shot and
  cannot remove a successor commit.
- Tests cover authentication failure followed by `fresh_start`, stale release
  against a successor commit, and the concurrent-dispatch fence.

**02 – Environment label (backend + web).**
- Backend: add `executor_profile_name` to the session DTO and projection
  (`dto.go`, `repository/sqlite/session.go`, `session_summary.go`).
- Web: a shared `formatEnvironmentLabel` (reused by 05), and an
  `{{environment}}` variant of the two `task:` auth strings in all locales.
- Thread the label from `SessionRecoveryCard` through
  `ActionMessageDetails` to `AuthMethodsPanel` and `GenericAuthPanel`.

**03 – Opening message (web).**
- **Handoff.** A per-session `OpeningMessageHandoff` lives in sessionStorage.
  `restoreAcceptedDraft` creates an attempted handoff instead of filling the
  composer.
- **Admission.** Wait while the session is `CREATED`, use `message.queue.add`
  with `client_queue_id` while `STARTING`, and send directly once ready.
- **Reconciliation.** Match by `client_message_id` or
  `metadata.queue_admission_ids`.
- **Rendering.** `PendingOpeningMessage` renders in `message-list.tsx`, and
  `QueuedGhostList` excludes the opening entry.
- **Gating.** `isQuickChatComposerBlocked` allows editing, but Send stays
  disabled until the opening message is accepted.
- **Passthrough** profiles are unchanged.

**04 – Remembered setup (backend + web).**
- **Backend:** `QuickChatLastUsedByWorkspace` across the user models, DTO,
  store (SQLite and Postgres patches), and service/controller. The new key is
  preserved by `UpsertUserSettingsPreservingTaskCreateLastUsed`. Wiring
  includes the boot routes/helpers and `task_handlers.go`. The record is
  written after settlement.
- **Web:** `http-user-settings.ts`, the settings slice, the
  `use-ensure-user-settings.ts` merge, and hydration in
  `use-quick-chat-setup-draft.ts`.
- **Staging:** until 05, the remembered executor applies only under the
  current rules.

**05 – Environment chooser (backend + web).**
- **Backend:** relax `bindQuickChatProfile` so it needs no repositories and
  accepts any New Task executor kind, including plugin executors.
- **Web:** delete `quick-chat-destination.tsx` and add a toolbar
  `EnvironmentAction`. It tracks explicit choices per setup: a remembered
  Local switches to Worktree when a repository is added. It blocks Send after
  an incompatible agent switch, and asks for a profile when one is needed.
- **Agent picker:** move `QuickChatAgentPicker` from below the composer into
  the toolbar's right section before Send, styled like the session
  `ModelSelector` trigger so the control keeps its place after the chat
  starts.
- **Label:** the preparation entry in `status-message.tsx` shows the
  environment label instead of the profile UUID.

**06 – Source picker (backend + web).**
- Backend: `workspace_sources` on `httpStartQuickChatRequest` through
  `parseHTTPWorkspaceSources` (no fresh branch). Every validation rejection
  gets the typed `quick_chat_creation_rejected` code. Same-token retries of
  incomplete creations become folder-aware. `repositories` is converted to the
  same input.
- Web: replace `quick-chat-repository-action.tsx` and the quick-chat branches
  of `WorkspaceRepoChips` with `DesktopWorkspaceSourceMenu`,
  `WorkspaceSourceMenuContent`, and the mixed chips.

**07 – Create-task result (backend + web).**
- Backend: an optional `launch` object on `mcpCreateTaskResult`, with an
  explicit `inherited` flag from `resolveMCPInheritedExecutors` and `deferred`
  for blocked or queued starts. It is omitted when the result is
  deduplicated.
- Web: `CreateTaskRenderer` in
  `components/task/chat/messages/kandev/task-renderers.tsx`.

This approach reuses New Task's components and backend validation instead of
growing Quick Chat's own picker. That's less code than extending the
Kubernetes destination model to every executor kind and source type.

## ASCII UI preview

Labels are illustrative. Structure and order are requirements. All copy is
localized.

UI-01: Setup composer, desktop (AC-TASKS-QUICK-CHAT-SETUP-002.1, -003.1, -003.5, -003.7, -004.1)

```text
Chat with an agent about an idea, question, or codebase.
+--------------------------------------------------------------+
| [web-app · main  x] [~/notes (folder)  x]                    |
| Write a prompt for the agent...                              |
|                                                              |
| [+] [clip] [env: Worktree v] [gear]  [@ Copilot · Sonnet v] [Send] |
+--------------------------------------------------------------+
  Repositories run in an isolated worktree from the selected branch.
(nothing else below the composer; after Send the session model
 selector appears in the same toolbar position)

env menu (popover):
+-------------------------------+
| Run on                        |
| * Worktree (isolated)         |
|   Local (uses your checkout)  |
|   Docker · default            |
|   K8s · Dev                   |
|   SSH · build-box  (disabled: |
|     agent not configured)     |
+-------------------------------+
```

UI-02: Setup composer, phone (AC-TASKS-QUICK-CHAT-SETUP-003.1, -003.7, -004.5)

```text
+-----------------------------+
| web-app · main          [x] |
| ~/notes (folder)        [x] |
| Write a prompt...           |
| [+][clip][Worktree v][@ Cop…v][>] |
+-----------------------------+
--- bottom sheet (Run on) ---
| < Back        Run on        |
| * Worktree (isolated)       |
|   Local                     |
|   Docker · default          |
```

UI-03: Conversation during startup (AC-TASKS-QUICK-CHAT-SETUP-001.1, -001.2, -001.3)

```text
Before (current)                    After
+-----------------------------+    +-----------------------------+
| No messages yet.            |    |                 [ hello   ] |
| Environment prepared        |    |        Waiting for Copilot… |
| Starting Copilot ::: 2s     |    | Environment prepared        |
|                             |    | Starting Copilot ::: 2s     |
| [hello                    ] |    | [                         ] |
+-----------------------------+    +-----------------------------+
Composer is editable; Send is disabled ("Sends after your first message")
until the agent accepts the opening message.
Failed: bubble shows "Not sent" + [Edit]; the recovery card keeps Retry.
Passthrough profiles keep the terminal view (no bubble).
```

UI-04: Create-task result, always-visible summary (AC-TASKS-QUICK-CHAT-SETUP-005.1, .2)

```text
[+ Create task  "Fix login" · #a1b2  · Copilot · Runs on K8s · Dev (inherited from the creating session) v]
deferred:      ... · Copilot · Will run on K8s · Dev
```

UI-06: Environment preparation entry (AC-TASKS-QUICK-CHAT-SETUP-003.4)

```text
[>_] Environment prepared · K8s · Dev                    Show details
```

UI-05: Auth recovery card (AC-AGENTS-SESSION-AUTHENTICATION-001.7)

```text
! The agent could not start
  Copilot authentication is required. Sign in on K8s · Dev before retrying.
```

## Tests

| AC | Evidence |
| --- | --- |
| AGENTS-SESSION-AUTHENTICATION-001.4, .7 | `internal/orchestrator` regression test `TestFreshStartAfterAuthBootstrapFailureReleasesDispatchCommit` (01) |
| AGENTS-SESSION-AUTHENTICATION-001.7 | recovery projection test + `session-recovery-card` Vitest (02) |
| TASKS-QUICK-CHAT-SETUP-001.* | `use-quick-chat-initial-prompt.test.ts`, `pending-opening-message.test.tsx` (03) |
| TASKS-QUICK-CHAT-SETUP-002.* | `quick_chat_last_used_test.go`, `use-quick-chat-setup-draft.test.ts` (04) |
| TASKS-QUICK-CHAT-SETUP-003.* | `task_http_quick_chat_executor_profile_test.go`, `quick-chat-environment-action.test.tsx` (05) |
| TASKS-QUICK-CHAT-SETUP-004.* | `quick_chat_workspace_sources_test.go`, `quick-chat-setup.test.tsx` (06) |
| TASKS-QUICK-CHAT-SETUP-005.* | `mcp/handlers` create-task launch test, `task-renderers.test.tsx` (07) |

## E2E tests

| Flow | AC | Spec / project |
| --- | --- | --- |
| Opening message shows in transcript, composer empty | SETUP-001.1–.4 | `tests/chat/quick-chat-opening-composer.spec.ts` chromium + `tests/chat/mobile-quick-chat-opening-composer.spec.ts` mobile-chrome |
| Remembered setup survives reload | SETUP-002.1–.4 | `tests/chat/quick-chat-setup-memory.spec.ts` chromium + `tests/chat/mobile-quick-chat-setup-memory.spec.ts` mobile-chrome |
| Environment chooser | SETUP-003.* | `tests/chat/quick-chat-environment-flow.ts` via `quick-chat.spec.ts`, `mobile-quick-chat-repository.spec.ts` |
| Docker environment binding | SETUP-003.2–.3 | `tests/docker/quick-chat-environment.spec.ts` (`containers`) |
| Folder and set sources | SETUP-004.* | `tests/chat/quick-chat-sources.spec.ts` chromium + mobile-chrome |
| Auth failure → login → restart succeeds | AGENTS-AUTH-001.4, .6, .7 | `tests/chat/quick-chat-auth-recovery.spec.ts` chromium + `tests/chat/mobile-quick-chat-auth-recovery.spec.ts` mobile-chrome |
| Chat-created task shows its inherited environment | SETUP-005.1–.2 | `tests/chat/quick-chat-created-task-environment.spec.ts` chromium + `tests/chat/mobile-quick-chat-created-task-environment.spec.ts` mobile-chrome |

## Work orders

- [x] [Task 01: Release dispatch commit after startup failure](task-01-auth-retry-reservation.md)
- [x] [Task 02: Name the environment in auth guidance](task-02-auth-environment-label.md)
- [x] [Task 03: Opening message in the transcript](task-03-opening-message-transcript.md)
- [x] [Task 04: Remembered Quick Chat setup](task-04-remembered-setup.md)
- [x] [Task 05: Environment chooser](task-05-environment-chooser.md)
- [x] [Task 06: New Task source picker in Quick Chat](task-06-shared-source-picker.md)
- [x] [Task 07: Environment of chat-created tasks](task-07-chat-created-task-environment.md)

## Verification results

The seven work orders have current passing scenario results. The result records
below include each scenario's input digest, command log or readback, SHA-256
proof, and desktop/phone review where a surface is declared.

- Backend build and targeted tests passed. Evidence logs cover dispatch release
  and concurrent fencing (`wo01-dispatch-auth.log`,
  `wo01-dispatch-auth-race.log`), startup lifecycle
  (`wo01-lifecycle-startup.log`), session projection
  (`wo02-session-projection.log`), ordered startup queue
  (`wo03-ordered-queue.log`), remembered setup and settings preservation
  (`wo04-remembered-setup.log`, `postgres-last-used-check.log`), Quick Chat
  handlers including folder retry and mixed-source rejection
  (`wo05-quick-chat-handlers.log`), and create-task launch modes
  (`wo07-mcp-create-task.log`); these are in
  `/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/`.
- The backend build passed and changed Go files are gofmt-clean. The extended
  changed-package lint command passed with 0 issues; its exact package list,
  base revision, timeout, concurrency and output are recorded in
  `golangci-lint-extended-final.log` in the same run directory.
- Web lint, typecheck, i18n validation, and `build:e2e` passed. The focused
  feature Vitest run passed 116 files and 1,263 tests. A targeted renderer and
  environment chooser Vitest run passed 2 files and 5 tests. Logs are
  `web-lint-final.log`, `web-typecheck-final.log`, `web-i18n-final.log`,
  `web-build-e2e-after-result-wrap.log`,
  `web-focused-vitest-final.log`, and
  `web-renderer-and-chooser-tests-final.log` in the same run directory.
- Managed Playwright batches passed 36 desktop tests and 12 phone tests. The
  refreshed source flows passed 28 desktop tests and 8 phone tests; the
  separate startup acceptance suite passed 2 phone tests, and its lost-response
  retry passed with the same creation identity and one persisted message.
  The auth recovery browser scenario passed on desktop and phone. Logs are
  retained under `/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/`
  and the current implementation run directory.
- The desktop-only `containers` project passed the Docker Quick Chat launch
  and inherited-child case (1 passed). It checks the parent's profile and
  container, the rendered `Runs on Local Docker · E2E Docker (inherited from
  the creating session)` result, and the child's `executor_profile_id` through
  API readback. The new rendered-range assertion passed; the reviewed capture
  shows the inherited phrase wrapping to a visible second line inside the row.
  The Playwright log and capture are
  `docker-quick-chat-environment-rendered-bounds-playwright.log` and
  `evidence/desktop/quick-chat-environment-container--docker-inherited-created-task.png`.
- `python3 scripts/lint-spec-files.py --all`,
  `python3 scripts/list-docs.py validate`, `node scripts/validate-public-docs.mjs`,
  and `node --test scripts/validate-public-docs.test.mjs` passed after the spec
  promotions. The final package-specific validation and handoff run after these
  result records are written: `python3 scripts/plan.py validate
  docs/plans/quick-chat-setup-environment` validated all seven work orders;
  `python3 scripts/plan.py next docs/plans/quick-chat-setup-environment --json`
  reported `action=complete` with no evidence gaps; and
  `python3 scripts/plan.py handoff docs/plans/quick-chat-setup-environment
  --phase implement --base origin/main --json` reported `action=complete` at
  base `b6c93146a811d76e7157ae0e07c6406d72e99001` after the input manifests
  and result digests were corrected.

### Retained failed attempts and resolutions

- Three runs of `scripts/lint-go-changed` exceeded the script's five-minute
  timeout without lint findings. They remain at
  `/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/backend-lint-changed-final.log`.
  The authorized direct changed-package command with a 30-minute timeout and
  concurrency 6 passed with 0 issues; no Go lint findings remain.
- The first Dockerized Playwright attempt could not resolve the worktree's
  `.git` pointer inside the container; its failure is retained in
  `kandev-run.e2e.5VBFvgwX.log`. The first host assertion used the wrong
  executor display name and failed; its log and screenshot remain in
  `kandev-run.e2e.0h7CTtWy.log` and
  `prior-evidence/docker-inherited-launch-attempt-01/`. The corrected host
  `containers` run passes with the actual `Local Docker` label and rendered
  boundary assertion.
- Earlier mobile source-picker focus-return attempts and the repository-set
  fixture's missing bare origin are preserved under the run's `prior-evidence`
  directories. The current phone focus-return check passes; the desktop source
  flow now creates a local bare origin and verifies source branches and dirty
  files are unchanged after both worktrees are read by the mock agent.
- The initial WO-06 payload-only folder check is not counted as launch proof.
  The current real launch waits for `folder-source.txt` with a relative path in
  the mock agent's own working directory, then emits a sentinel; desktop and
  phone runs both pass and read back Local through the API. This is an
  agent-process accessibility probe, not a directory listing.
- A repository-wide `tsc` invocation for E2E files was invalid because the
  supported web TypeScript project excludes `e2e/`; the diagnostic remains at
  `e2e-typecheck-full-tree-diagnostic.log`. The supported typecheck and actual
  Playwright runs passed.

The `containers` project is desktop-only. As authorized for WO-07, Docker
inheritance is verified on desktop and phone evidence verifies inherited-label
rendering with Worktree. No acceptance criterion is omitted or changed.

## Risks

- **01 dispatch release is ownership sensitive.** Terminal startup cleanup
  releases only the commit carried by the failed attempt; the regression tests
  also prove a stale release leaves a successor commit intact.
- **Executors other than Kubernetes are new for repository chats.** Docker,
  SSH, Sprites, and plugin executors now run repository chats. 05 and 06
  require real Docker evidence; the others are covered by the shared path, and
  any gaps will be recorded.
- **Explicit Local choice modifies the user's checkout.** The helper text must
  say so before Send.
- **Opening-message reconciliation could duplicate or drop the message.** It
  touches delicate creation-recovery code, so 03 must keep every existing
  lost-response test passing.
- **Preference-write races.** These are mitigated by targeted SQLite and
  Postgres patches and by the preserving upsert, per ADR 0041.
- **Follow-up Send during startup.** Follow-ups stay disabled until the
  opening message is accepted. This is a deliberate trade-off that avoids
  ordering and auto-merge races; users can still type.

## Assumptions

The user approved "plan it" without answering the three open questions. My
suggestions were adopted:
- **Defaults precedence:** last-used, then workspace defaults, then fallback.
  "Workflow defaults" map to workspace defaults, because Quick Chat has no
  workflow.
- **Executor list:** every executor kind New Task offers.
- **Folders and local repositories:** isolated Worktree by default; Local only
  by explicit choice; folders live, as in New Task.
