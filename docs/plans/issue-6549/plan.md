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
- Commits and cumulative diff from a live workspace.
- One public documentation sentence, included in this package.

### Out of scope

- Refusing dispatch when the recorded actor is ineligible. Today the prompt is
  still sent and only its chat record is denied. `AC-WORKSPACES-ORG-SECRETS-003.3`
  suggests it should be refused, which needs its own workflow failure design.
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
   bodies of `wsGitCommits` and `wsCumulativeDiff`. Keep the fallback check.

This needs no schema, configuration or new service. Rejected alternatives:

- **Allow every identity-less caller:** ignores revocation and deletion.
- **Pass the first caller's identity into the shared body:** viewers would lose
  diffs that `workspace.read` grants, and one caller's denial would reach others.
- **Use the read check for the whole resolver:** also opens six workspace file
  handlers to viewers and revoked accounts.

## Tests

| Criterion | Evidence |
| --- | --- |
| 003.6 | `internal/backendapp/org_secret_background_test.go`: `TestOrgSecretBackgroundAdmissionUsesRecordedActor` |
| 003.7 | `internal/agent/handlers/read_only_workspace_reuse_test.go`: `TestSharedGitReadsDoNotRequireExecAdmission` |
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

## Risks

- Tasks with no recorded actor stay denied for background work until an eligible
  account runs the session.
- A shared task follows its last session actor. If that account loses access,
  background work stops even when another member is eligible.
- PostgreSQL and Kubernetes were not exercised. The change adds one existing
  single-row read and no SQL.
