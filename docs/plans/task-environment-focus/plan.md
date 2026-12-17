---
created: 2026-12-16
status: implemented
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-009
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
legacy_specs: []
---

# Implementation Plan: Focus the task Environment panel

## Overview

Revise [PR 5943](https://github.com/kdlbs/kandev/pull/5943) on point-source/kandev branch `feature/task-chat-secrets-ma-17b`. Reviewed head `9dc0bb220854dec6497b223d649949a49c7b226f`, base `a238eeaed126cea5fa21d28a21683375e23d9893`. Recheck both before editing or pushing. Preserve intervening contributor work, use a normal fast-forward push to the verified fork branch after implementation and checks, and confirm the PR head. Maintainer edits are enabled. No merge or force push.

[Requirements](../../specs/workspaces/requirements/task-environment-focus.md) and [design](../../specs/workspaces/system-design/task-environment-focus.md) supersede the scope of the [original](../task-environment-manager/plan.md), [clarity](../task-environment-panel-clarity/plan.md) and [follow-up](../task-environment-panel-followups/plan.md) packages. Keep their results as history only.

## Scope

### In scope

Remove unrelated capabilities first. Build the safe binding flow on the remaining inventory. Then use its selection rules for session comparisons and chat warnings.

### Out of scope

No new task secret scope, file management, global editing, lifecycle repair or hot reload. The secret model has no task scope. The ACP restart in manager_interaction.go retains agentctl and prepared launches can reuse RuntimeEnvironment. A separate [reload discussion](https://github.com/kdlbs/kandev/issues/5890) must address removed keys and continuity before promising reload.

## Technical approach

1. Trim useTaskEnvironmentSources and environment-sources-model.ts. Delete PR-specific env file routes and promotion. Restore existing reset behavior without reverting unrelated task service changes. Revise docs/public/executors.md, docs/public/git-operations.md and .changelog/pr-5943.json alongside visible behavior.
2. Keep the existing APIs and settings authorization. In save-repository-bindings.ts preserve original identity through versioned writes. Share strictEnvironmentDefinitions selection with task.environment.conflicts. Do not add a separate frontend resolver.
3. Version the JSON payload in task_session_launch_environments without schema changes. Match it to the registered execution and effective environment. Drive ComposerStatusNotices and the panel from the same task.environment.pending result. Cover secret.changed identity routing, reconnect and warm resume.

| Runtime | Selection and identity | Proof and fallback |
| --- | --- | --- |
| Local or worktree | Session and execution, normal tier selection | Actual launch plus rotation. Unknown if unmatched |
| Remote managed | Same WebSocket contract, agent provider literal precedence | Compare selected keys to launch in policy fixtures |
| Executor-owned or proxy | Apply launch exclusions, including prefixes | Excluded values cannot warn. Missing policy gives unknown |
| Warm or inherited environment | Reuse verified original identity | Preserve differences or show unknown. Never infer freshness from resume |

## ASCII UI preview

Before, the contributor panel includes Workspace files, promotion, all secret stores and a Reset action. The revised views below require source grouping, warning placement, disclosure and navigation. Labels and widths are illustrative. Keep the header and editor actions fixed and the body scrollable. Use existing dock and Views navigation, a desktop dialog and phone drawer. Localize all copy and keep state readable without color.

### UI-01: Limit the panel to task configuration

```text
Desktop dock                         Phone / Views > Environment
Environment             [Add binding] < Environment       [+]
Repository / billing                  Repository / billing
STRIPE_KEY   Stripe    ****           STRIPE_KEY   ****
Agent profile          [Settings]     Agent       [Settings]
Unavailable                   [Retry] Unavailable   [Retry]
```

AC-WORKSPACES-TASK-ENV-MANAGER-008.1 through AC-WORKSPACES-TASK-ENV-MANAGER-008.4. Dock or Views. Replace the former file and store sections with scoped rows. Retry replaces only the failed group.

### UI-02: Protect binding changes and scoped creation

```text
Desktop dialog                        Phone / bottom sheet
Add binding                           Add binding
Workspace: Team / Repository: billing Team / billing
Key [STRIPE_KEY]                      Key [STRIPE_KEY]
[Choose secret] [Create Workspace]    [Choose] [Create]
Applies to other repository tasks     Other tasks affected
Binding changed. [Reload]             Changed. [Reload]
                [Cancel] [Save]       [Cancel] [Save]
```

AC-WORKSPACES-TASK-ENV-MANAGER-009.1 through AC-WORKSPACES-TASK-ENV-MANAGER-009.4. From Add binding. Show the reload row only on conflict. On partial failure replace Save with Retry binding.

### UI-03: Warn when the active agent has old settings

```text
Desktop chat and dock                 Phone chat
Agent needs a fresh environment       Agent needs a fresh environment
[View environment]                    [View environment]
Environment / 2 changes               < Environment / 2 changes
STRIPE_KEY      Value changed         STRIPE_KEY   Value changed
OLD_KEY         Removed               OLD_KEY      Removed
Status unknown  [Retry]               Unknown      [Retry]
```

AC-WORKSPACES-TASK-ENV-MANAGER-010.1 through AC-WORKSPACES-TASK-ENV-MANAGER-010.4. From chat to Environment. Unknown replaces the list on failure. Show Checking during load, Up to date after a verified match or No environment before launch.

## Tests

Extend the named suites. Scenario names below specify proposed cases. Each order lists the fixture, exact command and evidence. The highest-risk case is a false current result after a failed write. Force a successor launch, retain the previous record and verify unknown before a successful recovery.

| Criterion | Target case |
| --- | --- |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.1 | environment-sources-model.test.ts / scopes inventory to attached sources and both Playwright projects / inventory |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.2 | environment-sources-model.test.ts / separates failed metadata from missing references and both Playwright projects / visibility |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.3 | task-environment-panel.spec.ts / opens without file access plus route search and both Playwright projects / no-files |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.4 | mobile-task-environment-panel.spec.ts / navigates the editor and both Playwright projects / navigation |
| AC-WORKSPACES-TASK-ENV-MANAGER-009.1 | save-repository-bindings.test.ts / respects scoped creation plus permission integration test and both Playwright projects / scope |
| AC-WORKSPACES-TASK-ENV-MANAGER-009.2 | save-repository-bindings.test.ts / protects the original pair and both Playwright projects / stale |
| AC-WORKSPACES-TASK-ENV-MANAGER-009.3 | save-repository-bindings.test.ts / reconciles an uncertain binding and both Playwright projects / partial |
| AC-WORKSPACES-TASK-ENV-MANAGER-009.4 | environment_conflicts_test.go / TestTaskEnvironmentConflictPolicyParity and both Playwright projects / selection |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.1 | launch_environment_record_test.go / TestPendingSurvivesWarmResume and both Playwright projects / compare |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.2 | environment-pending.test.ts / retains verified differences and both Playwright projects / warning |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.3 | session_launch_environment_test.go / TestLaunchRecordIdentityRecovery and both Playwright projects / identity |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.4 | environment-live-refresh.test.ts / ignores previous sessions and recovers missed changes and both Playwright projects / refresh |

## E2E tests

Under `apps/web/e2e/tests/task/` run task-environment-panel.spec.ts on chromium and mobile-task-environment-panel.spec.ts on mobile-chrome. Use the same named scenarios in both projects. Assert visible results and request boundaries, capture each specified state and never include live credential values.

## Work orders

- [x] [Task 01: Limit the panel to task configuration](task-01-inventory.md)
- [x] [Task 02: Protect binding changes and scoped creation](task-02-bindings.md)
- [x] [Task 03: Warn when the active agent has old settings](task-03-freshness.md)

## Verification results

All three orders passed on the revised contributor branch. The full Go suite passed with an isolated cache after the shared cache lost build files. Changed Go packages passed lint. The final web run passed 85 tests across 15 files, type checking, translation checks, lint and formatting. Managed Playwright passed 12 desktop cases in run 45 and 12 emulated phone cases in run 46. The runs used the same host build. The phone keyboard check used a resized viewport. The order results include failure history, recovery steps and private evidence references.

Run from the repository root.

```bash
set -e
GOMAXPROCS=4 GOCACHE="$HOME/.cache/k5943-go-build" make -C apps/backend test GOFLAGS='-p=3 -timeout=40m'
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment components/task/chat/composer-status-notices.test.tsx lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
git diff --check
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
```

## Risks

The contributor may push between review and delivery. A broad revert could remove unrelated fixes. Compare hunks against the merge base. A partial create can leave an unused Workspace secret. Show the confirmed state and a binding-only retry. Keep identity checks conservative when a runtime cannot prove its baseline.
