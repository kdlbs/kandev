---
id: "01-resolve-plugin-executor-profile"
title: "Resolve the plugin executor profile"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.1
  - AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.2
  - AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.3
  - AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4
system_design:
  - ../../specs/tasks/system-design/quick-chat-opening-composer.md
---

# Task 01. Resolve the plugin executor profile

## Summary

Bind a usable plugin executor profile before preparing ordinary Quick Chat.
Give users setup guidance when the profile cannot be chosen. Explain the
local Worktree executor where users select repositories.

## In scope

- Resolve the executor in `httpStartQuickChat` using the current precedence.
  Add the profile ID to `quickChatParams`. After the task-write scope check,
  use `ListExecutorProfiles` for the selected plugin executor. Store the ID in
  task metadata and pass it to `LaunchSessionRequest.ExecutorProfileID` on
  prepare.
- On a keyed retry, read the saved executor profile from task metadata or
  reuse the prepared session. For an older incomplete task without either,
  resolve a profile only when preparing its first session. Return its
  incomplete receipt if preflight cannot resolve the profile.
- Return definitive HTTP 400 rejections for zero or multiple authorized
  profiles on fresh creation. Add a localized message for each reason to
  the current setup error path. Reuse the repository help key in the desktop
  popover and the phone sheet.
- Document repo-free plugin profile selection and local Worktree under the
  existing Quick Chat help in `docs/public/tasks-and-workflows.md`.

## Out of scope

- New settings, an executor profile picker, or a request field for selecting a profile.
- Configuration Chat, provider internals, and historical session rewrites.

## Acceptance

- Repo-free Quick Chat passes the sole authorized profile of the effective
  plugin executor into preparation. The task and the session retain its ID.
  Retrying a keyed creation with a recorded profile keeps that binding.
- A new request with zero or multiple authorized profiles creates no task
  or session. The setup shows the correct recovery guidance and keeps its
  prompt and attachments. A profile lookup failure has its own error path.
- A repository selection uses Worktree even when the workspace default is
  a plugin. Both pickers show the Worktree note before selection.

## ASCII UI preview

```text
UI-01  Quick Chat setup
[Prompt and attachments]
[Add repository] [Attach] [Send]
Failed to start Quick Chat
Add a profile for this plugin in Settings > Executors.
[Agent profile]

UI-02  Add repository
Desktop popover / phone bottom sheet
[Search repositories]
Uses Worktree on the Kandev host.
[Repository options]
```

The phone uses the existing setup scroll area and picker sheet.
The previews show the affected regions for
`AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.2` and `.4`.
[Complete desktop and phone previews](plan.md#ascii-ui-preview)

## Regression coverage

- Add `TestHTTPStartQuickChatPluginExecutorProfile` in
  `task_http_quick_chat_executor_profile_test.go`. Assert the task metadata
  and prepare request on the success path. Include a visible profile next to
  a private profile the actor cannot use. Check an explicit plugin executor
  that differs from the workspace default. Also cover zero usable profiles,
  two usable profiles, a profile-list error, and Worktree with a plugin
  workspace default. Assert the rejection envelope and no allocation on
  rejection.
- Extend `TestQuickChatCreationIdentity`. Retry after task creation with a
  recorded profile and a changed profile list or workspace default. Cover an
  older task with no session or profile and check that its creation ID remains
  intact. Keep the existing accepted-receipt and deferred-start assertions.
- Use the packaged plugin in the desktop test for the zero-to-one profile
  transition. Check that the editor keeps the draft and its attachments
  after rejection. Use the session API to check the stored executor profile
  after resubmission. Exercise the real rejection on phones with two choices.
  Extend the existing repository tests in each project to check the picker
  note.

## Verification

Run from the repository root. After editing the locale source catalogs,
regenerate the Traditional Chinese and pseudo catalogs. The managed E2E
runner builds its fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestQuickChat|TestHTTP(StartQuickChat|QuickChatOpeningPayload|QuickChatRejectsAttachmentsWithoutPrompt)|TestPluginExecutorLaunch$|TestPreparePluginExecutorLaunch)' ./internal/task/handlers ./internal/agent/runtime/lifecycle)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/quick-chat-plugin-executor.spec.ts tests/chat/quick-chat.spec.ts -- --grep 'missing plugin profile|explains quick chat and starts with repository context')
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-quick-chat-plugin-executor.spec.ts tests/chat/mobile-quick-chat-repository.spec.ts -- --grep 'ambiguous plugin profile|selects an agent and repository branch without hidden actions')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/quick_chat_creation.go`
- `apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go`
- `apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go`
- `apps/web/components/quick-chat/use-quick-chat-agent-selection.ts`
- `apps/web/components/quick-chat/quick-chat-repository-action.tsx`
- `apps/web/src/locales/*/chat.json`
- `apps/web/e2e/tests/chat/quick-chat-plugin-executor.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-plugin-executor.spec.ts`
- `apps/web/e2e/tests/chat/quick-chat.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

None. Reuse `installFixtureExecutorProvider`, `apiClient.createExecutorProfile`,
and the existing Quick Chat E2E helpers.

## Risks

- A fresh rejection has no prior task to recover. An incomplete receipt owns
  a task and must retain that identity through a failed profile lookup.
- A successful preparation check with the packaged fixture proves selection
  and persistence. It cannot prove a real agent turn on a remote provider.

## Parallelism

`sequential`

## Inputs

- [Quick Chat requirements](../../specs/tasks/requirements/quick-chat-repository-context.md)
- [Executor selection design](../../specs/tasks/system-design/quick-chat-opening-composer.md#executor-selection-for-ordinary-quick-chat)
- [Repository isolation decision](../../decisions/0038-quick-chat-repository-isolation.md)
- [GitHub issue #5779](https://github.com/kdlbs/kandev/issues/5779)

## Results

Implemented the plugin-profile preflight in `httpStartQuickChat`, the recorded
profile binding for retries and older incomplete tasks, the localized setup
errors, and the shared repository-picker note. Added
`TestHTTPStartQuickChatPluginExecutorProfile`, extended
`TestQuickChatCreationIdentity`, added quick-chat setup error and repository
note coverage, and added desktop and phone Playwright scenarios. Public
documentation now explains repo-free plugin profile selection and the Worktree
executor. Review remediation made the Worktree binding authoritative for
preparation and start, stopped preparation when a binding cannot be persisted,
and updated the repository-picker help to name the Kandev host. All task-01
verification commands pass.
