---
id: "01-resolve-builtin-executor-profile"
title: "Resolve built-in executor profiles for Quick Chat"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.5
system_design:
  - ../../specs/tasks/system-design/quick-chat-opening-composer.md
---

# Task 01: Resolve built-in executor profiles for Quick Chat

## Summary

Resolve executor profiles for every Quick Chat executor, not only plugin
executors. A built-in Docker executor with exactly one usable profile records
and prepares that profile, and multiple usable profiles reject before task
allocation.

## In scope

- `apps/backend/internal/task/handlers/quick_chat_executor_profile.go`:
  resolve for any executor, keep the host preparation path when a built-in
  executor has no profile, and reuse the same resolution for an existing
  incomplete creation.
- Regression tests in
  `apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go`
  and `apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go`.
- Requirement, system design, and public doc updates.

## Out of scope

Authentication and provider changes, the Quick Chat executor picker, and the
contents of any runtime image. The Pi CLI stays an image responsibility per
`docs/public/executors.md`.

## Acceptance

`AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.5`.

## Regression coverage

- `TestHTTPStartQuickChatBuiltInExecutorProfile` covers a built-in Docker
  executor with one visible profile, no profile, two profiles, and a workspace
  with no default executor.
- `TestHTTPStartQuickChatPluginExecutorProfile/built-in_executor_without_profiles_keeps_the_normal_preparation_path`
  replaces the former plugin-only lookup case.
- `TestQuickChatCreationIdentity/older_incomplete_built-in_task_resolves_its_profile_on_first_preparation`
  covers persistence for an existing incomplete task, and the sibling
  no-recorded-executor case covers the empty effective executor.

## Verification

```bash
cd apps/backend
go test -trimpath -tags fts5 -count=1 ./internal/task/handlers
go test -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/orchestrator
cd ../..
bash scripts/lint-go-changed apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go apps/backend/internal/task/handlers/quick_chat_executor_profile.go apps/backend/internal/task/handlers/task_http_handlers_test.go apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
git diff --check
```

## Verification results for the empty-executor follow-up

- The handler package passed.
- The task service package passed. The combined service and orchestrator command timed out after 10 minutes in `TestWorkflowAsyncStartFailure_PreservesPromptThroughRecovery`. The test passed alone with `-timeout=90s`.
- Changed-Go lint passed with 0 issues.
- Documentation validation passed. It validated 498 decisions and 2,285 specifications.
- Specification lint passed for all specification files.
- Public documentation validation passed. It validated 59 published pages.
- `git diff --check` passed after this verification record was added.
