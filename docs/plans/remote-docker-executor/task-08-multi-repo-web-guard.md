---
id: "08-multi-repo-web-guard"
title: "Allow Remote Docker in the multi-repository web guard"
status: done
wave: 5
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-DOCKER-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-DOCKER-001.20
system_design:
  - ../../specs/executors/system-design/remote-docker-executor.md
---

# Task 08: Allow Remote Docker in the Multi-Repository Web Guard

## Summary

Remote Docker has created task containers and materialized every selected
repository since `#3783`, but the shared web capability guard still disabled
`remote_docker` profiles whenever two or more repositories were selected. This
left the New Task dialog, automation editor, and quick chat stricter than the
backend. Remove that stale client-side restriction and align the tests, copy,
and documentation with the backend.

## Scope

- Add `remote_docker` to `MULTI_REPO_SUPPORTED_EXECUTOR_TYPES` in
  `apps/web/components/task-create-dialog-multi-repo-guard.ts`.
- Remove the dead `remote_docker` disabled-reason branch and the obsolete
  `multiRepoUnavailableRemoteDocker` locale key from every locale bundle.
- Update the guard unit test so `remote_docker` is covered by the supported
  executor set; keep `local`, `local_pc`, and unknown executor handling intact.
- Update the Remote Docker executor requirements, system design, automation
  specs, public docs, and feature status to describe multi-repository support.

## Exclusions

- No backend runtime change: Remote Docker workspace projection, retained
  workspace verification, and multi-repository launch behavior already exist.
- No change to `local` or `local_pc` gating.
- No change to Remote Docker source rules: host folders and local-only checkout
  paths remain unsupported for a remote executor.

## Acceptance

- `getMultiRepoExecutorDisabledReason("remote_docker")` returns `null`.
- Multi-repository drafts keep Remote Docker profiles selectable in the shared
  consumers: New Task, automation editor, and quick chat.
- `local` and `local_pc` retain their explanatory disabled reason, and unknown
  executor types still report the unsupported-executor reason.
- Requirements, system design, and public docs no longer claim Remote Docker
  is unavailable for multi-repository tasks.

## Verification

```bash
cd apps/web
pnpm exec vitest run components/task-create-dialog-multi-repo-guard.test.ts
pnpm run typecheck
pnpm run lint
pnpm run i18n:check
```

- RED/GREEN unit evidence: the updated guard test fails against the old guard
  with `multiRepoUnavailableRemoteDocker` and passes with the new supported set.
- Full-stack Playwright coverage for this UI behavior change remains a follow-up
  in an environment with the managed runner and backend build prerequisites.

## Files touched

- `apps/web/components/task-create-dialog-multi-repo-guard.ts`
- `apps/web/components/task-create-dialog-multi-repo-guard.test.ts`
- `apps/web/src/locales/*/common.json`
- `docs/public/coordination.md`
- `docs/public/executors.md`
- `docs/public/feature-status.md`
- `docs/public/tasks-and-workflows.md`
- `docs/public/automation-and-mcp.md`
- `docs/specs/executors/requirements/remote-docker-executor.md`
- `docs/specs/executors/system-design/remote-docker-executor.md`
- `docs/specs/office/requirements/automations-settings.md`
- `docs/specs/office/system-design/automations-settings-01.md`
- `docs/specs/office/system-design/automations-settings-02.md`
- `docs/specs/tasks/system-design/remote-repository-options.md`
