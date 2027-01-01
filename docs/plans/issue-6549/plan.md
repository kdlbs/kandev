---
created: 2026-12-31
status: implemented
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-003
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
legacy_specs: []
---

# Fix plan for [#6549](https://github.com/kdlbs/kandev/issues/6549)

## Overview

After an Org secret reaches a task, Kandev's own work on that task is denied for
every account. One work order restores background admission and history reads.

## Evidence and root cause

`#5781` added `authorizeTaskScopeWithoutWorkspace` in
`apps/backend/internal/task/service/service_access.go`. For prompt and exec
scopes it calls `authorizeOrgSecretUse` with an empty user when the context has
no identity. `secrets.Service.orgIdentity` rejects that before reading policy.

- **Commits and diffs:** `wsGitCommits` and `wsCumulativeDiff` run their shared
  body on `context.Background()`. The body reaches the `session.exec` check in
  `ResolveReadOnlyWorkspaceExecution`.
- **Automatic prompts:** `recordAutoStartMessage` calls `CreateUserMessage`,
  which reaches the same check through `authorizeMessageCreate`. The error is
  logged and the prompt is still dispatched, so only the transcript loses it.
- **Same check, by code trace:** queued, CI, automation and wake messages, plus
  identity-less `GetOrEnsureExecution` calls.

A temporary test at `a26fdb844b80` used the real task and secret services on
SQLite. Before release, identity-less exec checks and message creation passed.
After release both returned `shared_secret_not_permitted` under `admins_only`
and `org`, while the same calls as an admin passed.

## Scope

### In scope

- Recorded-actor admission for identity-less work on exposed tasks.
- Session-actor precedence when a launch or workflow auto-start names a session.
- Refusing a workflow auto-start prompt when the recorded actor is ineligible.
- Commits and cumulative diff from a live or retained workspace execution.
- A test-only CI fix that keeps the subscription-check fixture session running
  while the queued wake is asserted.
- Test-only mobile E2E CI fixes for the row-removal timeout and responsive
  watch-chip hydration race.
- One public documentation sentence, included in this package.

### Out of scope

- Refusing CI auto-fix and already queued prompts before dispatch when the
  recorded actor is ineligible. By code trace, these senders log a denied chat
  record and continue. They own separate claim and checkpoint recovery.
- Identity-less admission on private executors.
- Secret resolution, schema, UI and gateway changes.
- Publication is deferred to the assigned PR step.

## Technical approach

1. In `internal/task/service/shared_secret_access.go`, add one helper that
   restores the recorded actor for the org check when the context has no
   identity. Use the session actor, then `GetTaskExecutorActor`. Reuse
   `ExecutorActorContext`. Call it from every identity-less path: session, task
   and session pair, task-only, and environment.
2. In `internal/agent/runtime/lifecycle/read_only_workspace_execution.go`, add a
   context marker for an authorized history read. `ResolveReadOnlyWorkspaceExecution`
   skips its exec check only when the marker is present. Set it in the shared
   bodies of `wsGitCommits` and `wsCumulativeDiff`. The resolver selects a live
   execution from the shared task environment, then an execution already
   registered for the requested session, including one whose agent has
   finished. Retained selection uses serialized cached-workspace admission and
   never starts compute. Before joining, each handler looks for a registered
   execution. If none exists, it calls `GetOrEnsureExecution` with the caller's
   own context, which checks `session.exec`. Map only a permission refusal to
   `ready: false`; keep other errors.
3. In `internal/orchestrator`, pass the known session to the task prompt checker
   and wire it to `AuthorizeTaskSessionPromptStart`. Run the checker before a
   workflow auto-start claims a queued handoff or writes to a passthrough
   terminal. Callers already return a failed auto-start to `WAITING_FOR_INPUT`.

This needs no schema, configuration or new service. Rejected alternatives:

- **Allow every identity-less caller:** ignores revocation and deletion.
- **Pass the first caller's identity into the shared body:** viewers would lose
  diffs that `workspace.read` grants, and one caller's denial would reach others.
- **Never recover for history reads:** callers with `session.exec` would lose
  history on every task without a live execution, including unexposed tasks.
- **Recover inside the shared body:** its context has no identity, so an eligible
  recorded actor would admit recovery for a viewer.
- **Use the read check for the whole resolver:** also opens six workspace file
  handlers to viewers and revoked accounts.

## Tests

| Criterion | Evidence |
| --- | --- |
| 003.6 | `internal/backendapp/org_secret_background_test.go`: `TestOrgSecretBackgroundAdmissionUsesRecordedActor` and `TestOrgSecretBackgroundLaunchUsesSessionActor` |
| 003.6 | `internal/orchestrator/workflow_auto_start_permission_test.go`: `TestAutoStartDeniedPromptIsNotSentOrClaimed` |
| 003.7 | `internal/agent/handlers/read_only_workspace_reuse_test.go` and `internal/agent/handlers/read_only_workspace_retained_history_test.go`: live and retained history admission, caller-owned recovery, no borrowed admission, and surfaced infrastructure errors |
| 003.3 | Existing `TestOrgSecretMCPDeliveryRevocationAndDeletionAdmission` and `TestOrgSecretTransferUsesCurrentWorkspaceWithoutRewritingExposure` |

No rendered UI changes. The integration tests cover the failed boundary with the
real services, so no browser test is added.

## Work orders

- [x] [Task 01: Restore background work on exposed tasks](task-01-background-admission.md)

## Verification results

The recorded-actor integration regression and live shared-history regression
pass with their denial cases. Both work-order Go commands, changed-file Go lint,
documentation validation, specification lint, public-doc validation,
formatting, and the changed-file pre-commit hooks passed. The work order records
the initial red attempts and final evidence. Full backend CI remains responsible
for broad backend coverage.

Review found two gaps in 003.6 and fixed both. Launch admission checked the task
creator even when it knew the session. A denied workflow prompt still ran
without a chat record. An isolated instance with real accounts then confirmed
that eligible automatic prompts are recorded, denied prompts do not run, and an
explicit prompt works after access is restored. Commits and diffs loaded for the
owner, a collaborator and a viewer, including after revocation. A removed member
was denied.

Delivery fixup merged the current main tip `dfd513564072af83630cb2f52ac0b41eb83f7faf`.
The focused tests for workflow session selection, damaged-journal resume and
mobile composer keyboard viewports passed locally with retries disabled. The
subscription checks test now holds its fixture session in `RUNNING` so the
queued wake remains observable; its focused Go test and all four work-order Go
groups passed. This CI repair changes test setup only and does not change the
product contract.

Retained-history tests now cover a completed registered execution and a
registered execution for a session without an environment, for both history
actions and viewer and exec-capable callers. A viewer with no registered
execution receives `ready: false` without starting recovery. The focused
history/lifecycle tests, all work-order Go groups, changed-file Go lint, and
documentation validators passed on the updated implementation.

Full CI run `53058337375` on candidate `43a6933c` failed in E2E Shard 8/28 on
two existing mobile subscriptions tests. The row-removal journey timed out at
varying steps after repeated reloads; the responsive summary's watch chip was
missing while the conversation was still loading. The subscriptions response
arrived before the chip because the chip also depends on the chat composer; CI
traces showed the chip could render 3.2–4.3 seconds after the response, leaving
little margin under Playwright's default 5-second visibility timeout. Both
failures also appear in base run `53047881315`. The test-only fix separates
retry-state assertions from the row-removal journey, removes a redundant first
retry-state page load, waits for the matching subscriptions GET on each
responsive navigation, and allows 15 seconds for the chip. The affected mobile
spec passed 7 tests with retries disabled before the final timing adjustment.
After that adjustment, the three affected journeys passed 9 executions across
three repeats with retries disabled. The reviewer also passed two 8x responsive
runs and an 8x retry-state run in 41 seconds. The replacement PR head still
needs Full CI.

## Risks

- Tasks with no recorded actor stay denied for background work until an eligible
  account runs the session.
- A shared task follows its last session actor. If that account loses access,
  background work stops even when another member is eligible.
- A refused automatic prompt leaves the task waiting in its new step. The reason
  is only in the backend log, as for other failed auto-starts.
- PostgreSQL and Kubernetes were not exercised. The change adds one existing
  single-row read and no SQL.
- Cumulative diff includes uncommitted changes to tracked files, so it can
  contain a delivered value an agent wrote to one. Live Git status events
  already carry working-tree patches under the same `workspace.read` scope.
  Limiting either requires one policy for both.
