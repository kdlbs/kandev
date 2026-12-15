---
created: 2026-12-15
status: complete
requirements:
  - REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002
system_design:
  - ../../specs/tasks/system-design/quick-chat-opening-composer.md
legacy_specs: []
---

# Fix plan for Quick Chat on built-in executors

## Overview

Quick Chat prepared a built-in Local Docker executor with an empty
`executor_profile_id`. An agent without a baked-in runtime image, such as Pi,
therefore reached the container manager with an empty image and the create
call failed with `config.Image or Image is required`.

Quick Chat now resolves the sole usable executor profile for any selected
executor, built-in or plugin, and rejects multiple usable profiles before
task or session allocation.

## Root cause

`applyQuickChatExecutorProfile` returned early for any executor whose ID did not
carry the plugin prefix (`models.ExecutorProviderIDPrefix`). Only plugin
executors were resolved, so a built-in Docker executor kept an empty profile.
The executor then built its container request from the profile image, which is
empty for an agent that relies on the executor profile instead of a shipped
image. `prepareExistingQuickChatProfile` repeated the same plugin-only guard,
so an older incomplete creation could not resolve a built-in profile either.

## Scope

In scope:

- Resolve the sole usable profile for the effective executor regardless of
  executor kind.
- Keep the existing preparation path when a built-in executor has no usable
  profile.
- Reject more than one usable profile before task allocation for every
  executor kind.
- Persist a resolved profile for an existing incomplete creation.
- Requirement, system design, public doc, and regression test updates.

Out of scope:

- Adding the Pi CLI or any runtime image to the Dockerfile. The image stays an
  executor responsibility per `docs/public/executors.md`.
- Authentication, provider, or executors settings changes.
- Quick Chat picker behavior.

## Technical approach

Change `applyQuickChatExecutorProfile` to resolve whenever the profile ID is
empty and the effective executor is concrete. An empty effective executor and
repository context are not looked up. A missing-profile selection on a
built-in executor returns `nil` so the host preparation path continues
unchanged. A missing profile on a plugin executor and multiple profiles on any
executor still return the existing `quickChatExecutorProfileSelectionError`,
which the HTTP layer maps to `quick_chat_creation_rejected` with the existing
`code` values. Lookup failures still propagate to the lookup-failure response.

Remove the plugin-only guard from `prepareExistingQuickChatProfile`. It keeps
the repository/Worktree early return, applies the same resolution for an older
task without a recorded profile, and persists the resolved ID so a retry keeps
the binding. When no profile resolves, it returns without a metadata write.

## Selection behavior

| Effective executor | Usable profiles for the user | Result |
| --- | --- | --- |
| Built-in, no repository | exactly one | Use that profile in task metadata and `IntentPrepare` |
| Built-in, no repository | none | Continue on the existing preparation path |
| Built-in, no repository | more than one | HTTP 400 `quick_chat_creation_rejected` with `quick_chat_executor_profile_ambiguous`; no task created |
| Plugin, no repository | exactly one | Use that profile |
| Plugin, no repository | none | HTTP 400 with `quick_chat_executor_profile_missing` |
| Plugin, no repository | more than one | HTTP 400 with `quick_chat_executor_profile_ambiguous` |
| Any executor with repository context | not resolved | Worktree executor, empty executor profile |
| No executor configured | not resolved | Continue on the existing preparation path |

## Delivery order

1. [Task 01: Resolve built-in executor profiles for Quick Chat](task-01-resolve-builtin-executor-profile.md)

## Verification

- `cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/task/handlers` passed.
- The service package passed. The combined service and orchestrator command timed out after 10 minutes in `TestWorkflowAsyncStartFailure_PreservesPromptThroughRecovery`. The test passed alone with `-timeout=90s`.
- `bash scripts/lint-go-changed` with all four changed Go files passed with 0 issues.
- `python3 scripts/list-docs.py validate` passed. It validated 498 decisions and 2,285 specifications.
- `python3 scripts/lint-spec-files.py --all` passed. All specification files passed.
- `node scripts/validate-public-docs.mjs` passed. It validated 59 published documentation pages.
- `git diff --check` passed after the verification record was added.

## References

- Requirement: [REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002](../../specs/tasks/requirements/quick-chat-repository-context.md)
- Design: [Quick Chat opening composer](../../specs/tasks/system-design/quick-chat-opening-composer.md#executor-selection-for-ordinary-quick-chat)
- Public doc: [Tasks and workflows](../../public/tasks-and-workflows.md)
