---
id: 02-approve-fork-ci
title: Approve fork CI from opted-in workflows
status: completed
wave: 2
depends_on:
  - 01-collapse-pr-automation
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.1
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.2
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.3
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.1
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.2
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.3
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.4
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
---

# Task 02. Approve fork CI from opted-in workflows

## Summary

Deliver the workflow Save path, approval evaluation, GitHub action, and visible
result together. Exercise the flow with the test GitHub provider.

## In scope

- Store and authorize the workflow opt-in on both registered update transports.
  Show it under the collapsed **Advanced settings** section on the workflow card.
- Reuse normal PR sync and CI automation to approve the exact run once with
  the workspace connection. Use the existing PR notice to report failure.
- Extend test provider run fixtures so approval can move a blocked run to
  queued. Simulate denial to prove that manual action stays visible.

## Out of scope

- Repository policy changes, credential setup automation, and review or merge
  mutations. The targeted checks use a mock provider.

## Acceptance

1. An authorized user can save **Auto-approve CI** from **Advanced settings**
   for one workflow. A linked PR displays the policy and its source workflow.
2. A qualifying public fork run is approved once with current evidence.
   Duplicate wakes, changes to the task link, and wrong-head or ambiguous runs
   cannot approve unintended work.
3. The existing notice shows the hold and run link. If approval fails, add a
   brief reason. After successful approval, normal sync shows CI progress.

## ASCII UI preview

UI-01 through UI-03 in the [plan](plan.md#ascii-ui-preview). This order fills
the policy row and uses the existing CI notice for approval feedback.

```text
Workflow card / PR Review
  [Advanced settings                        v]
    Auto-approve CI                      [Off]
    Starts GitHub Actions runs for linked fork PRs
    when GitHub requires maintainer approval.
                                  [Discard] [Save]

PR popover / phone PR drawer
  Awaiting maintainer approval
  GitHub connection lacks Actions write access.
  [View on GitHub]
  [ Automation                          1 enabled > ]

Expanded on either surface
  Auto-approve CI   On via PR Review
```

## Files likely touched

- Workflow model, DTO, handler, service, and field update storage under
  `apps/backend/internal/task/`. Include the existing schema upgrade fixtures.
- Existing PR CI automation in `apps/backend/internal/orchestrator/`, plus
  the workflow attention, GitHub client, and store code in
  `apps/backend/internal/github/`.
- `apps/web/components/settings/workflow-card.tsx`, `workflow-card-actions.ts`,
  the workspace workflow client and settings hook, and workflow API types.
- The GitHub CI options types, `pr-ci-automation-controls.tsx`,
  `pr-workflow-attention-notice.tsx`, existing tests, and locale catalogs.
- `docs/public/integrations.md` for workflow setup, scope, and manual recovery.

## Dependencies and risks

Requires Task 01. The positive path must cover the common empty fork-run PR
association. A denied or uncertain submission needs fresh provider evidence
before it can appear as progress. The GitHub API controls run acceptance.

## Verification

Use the `TestForkCIApproval` prefix for the policy, client, store, and worker
cases. Extend the workflow update tests for partial writes. Cover collapsed
Advanced settings, Save, and workflow isolation on desktop and phone. Extend
the existing PR tests for approval and permission denial.

| Lifecycle case | Acceptance | Evidence to record |
| --- | --- | --- |
| Enable, disable, move, archive, or unlink | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.2` | Monitor follows current workflow and live link. |
| PR already waits when user enables the setting | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.1` | The workflow save rechecks the waiting run. |
| Credential change or ambiguous provider evidence | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.2` | No provider write. The UI offers the GitHub run link. |
| Concurrent candidates or restart after submission | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.3` | One attempt record and one request per run attempt. |
| Head changes or a run is rerun | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.3` | The monitor selects the current eligible execution. |
| Successful, denied, or uncertain response | `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.4` | Current notice reconciles against a later provider observation. |

```bash
(cd apps/backend && go test -trimpath ./internal/github ./internal/orchestrator ./internal/task/handlers ./internal/task/service ./internal/task/repository/sqlite -run 'Test(ForkCIApproval|RegisteredWorkflowForkCIOptIn|RegisteredWorkflowFieldUpdates|WorkflowAutoApproveForkCIOptInPresence|WorkflowFieldUpdatesPresence)' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps && pnpm --filter @kandev/web test components/github/pr-ci-popover.automation.test.tsx hooks/domains/settings/use-workflow-settings.test.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --project chromium tests/workflow/workflow-settings.spec.ts tests/pr/ci-automation-options.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --project mobile-chrome tests/workflow/mobile-workflow-settings.spec.ts tests/pr/mobile-ci-automation-options.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

Run the store conformance command with `KANDEV_TEST_POSTGRES_DSN` set for the
PostgreSQL upgrade cases. Use the same `go test` command for SQLite without a
PostgreSQL instance. Reuse workspace dependencies from Task 01.

## Results

Implemented the workflow field across the model, DTO, HTTP and WebSocket
transports, field-update storage, SQLite migration, workflow events, and the
settings card. **Auto-approve CI** starts collapsed under **Advanced settings**
and is off for existing, new, duplicated, and imported workflows.

The GitHub service now loads the task's current workflow and link, resolves the
workspace automation connection, requires `actions: write` for App
installations, fetches the current PR head and Actions runs, classifies only
jobless fork approval holds, verifies the associated or uniquely matched PR,
claims one row per workspace/base repository/run attempt, and calls the fork
run approval endpoint. Workflow saves recheck held PRs, and normal PR updates
drive the same path. The PR notice shows the stored rejection reason and keeps
the run link; the Automation row shows the saved policy and source workflow.

```bash
(cd apps/backend && go test -trimpath ./internal/github ./internal/orchestrator ./internal/task/handlers ./internal/task/service ./internal/task/repository/sqlite -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps && pnpm --filter @kandev/web typecheck)
(cd apps && pnpm --filter @kandev/web lint)
(cd apps && pnpm --filter @kandev/web test components/github components/settings/workflow-advanced-settings.test.tsx hooks/domains/settings/use-workflow-settings.test.ts lib/ws/handlers/workflows.test.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

Passed. The PostgreSQL store-conformance matrix ran without
`KANDEV_TEST_POSTGRES_DSN`; PostgreSQL-specific upgrade coverage still requires
that DSN.

Fixup verification also passed:

- `go test -trimpath ./internal/github ./internal/backendapp ./internal/orchestrator ./internal/task/handlers ./internal/task/service`
- `bash scripts/lint-go-changed` on the changed Go files
- `go run ./cmd/sqlguard ./internal` and the SQLite store-conformance suite
- web typecheck, lint, and the focused Vitest suites
- Chromium workflow and PR specs (26 passed) and mobile-chrome workflow and PR
  specs (14 passed)
- public-doc validation, the specification catalog, and the specification linter

Static review follow-up tightened the implementation: approval now checks the
workspace repository scope and public GitHub host, revalidates the active
workflow, link, head, and connection immediately before submission, verifies
unassociated runs against a complete all-state fork-branch listing, wakes
unchanged unclaimed holds, and rechecks only linked tasks after an opt-in
change. PostgreSQL receives native boolean values and a `BIGINT` run ID. App
registration keeps `Actions: read`; write access is required only on the
approval path. Deferred local dispatch releases its claim while uncertain
provider calls retain it. Approval feedback has its own localized, run-scoped
state instead of sharing the auto-merge/auto-fix error slot. The settings save
omits an unchanged policy, each card has a unique switch label, and the mobile
control has a measured 44px target.
