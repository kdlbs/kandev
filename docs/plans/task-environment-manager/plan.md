---
status: implemented
created: 2026-12-14
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task environment manager

## Overview

This record covers the original contributor implementation at `9dc0bb220854`. The [focused panel plan](../task-environment-focus/plan.md) supersedes its scope and evidence for the revised PR.

Add an **Environment** task panel that lists every environment source for the
task, labels its origin and reach, edits Workspace secrets, repository
bindings, and repository env files, and promotes an env file entry to a
Workspace secret binding. Requirements:
[task-environment-manager.md](../../specs/workspaces/requirements/task-environment-manager.md).
Feature request: [kdlbs/kandev#5899](https://github.com/kdlbs/kandev/issues/5899).

## Settled decisions

- "Project level" means repository environment bindings of the task's
  attached repositories.
- Global secrets and executor/agent profile environment are read-only context
  with links to Settings.
- Changes reach the running session only after Reset Environment. The panel
  shows a notice with a reset action and a warning about what reset destroys.
  Live application is tracked in
  [kdlbs/kandev#5890](https://github.com/kdlbs/kandev/issues/5890).
- Env files are edited in place (worktree or shared main-checkout target) and
  can be promoted to a Workspace secret plus repository binding.

## Technical approach

Backend adds a pure dotenv line editor and an env file service in agentctl,
exposed through two session WS actions, plus a read-only conflict check that
reuses launch's resolution rules. No schema change. The frontend composes
existing secret, repository, and profile APIs with the new actions. Each work
order is an independent, reviewable commit.

## Delivery order

| Wave | Work order | Depends on |
| --- | --- | --- |
| 1 | [Task 01: Env file parser and service](task-01-env-file-service.md) | none |
| 1 | [Task 03: Environment conflict check](task-03-environment-conflict-check.md) | none |
| 2 | [Task 02: Env file session actions](task-02-env-file-session-actions.md) | 01 |
| 3 | [Task 04: Environment panel inventory](task-04-environment-panel-inventory.md) | 02, 03 |
| 4 | [Task 05: Secret and binding editing](task-05-secret-and-binding-editing.md) | 04 |
| 4 | [Task 06: Env file editing and promotion](task-06-env-file-editing-and-promotion.md) | 04 |
| 5 | [Task 07: E2E and public docs](task-07-e2e-and-docs.md) | 05, 06 |

Waves mark parallel-safe candidates only; they do not authorize subagents.

## ASCII UI preview

Structural requirements: entry points, group order, per-group scope label and
impact statement, masked values, apply notice position, and the promotion
dialog content. Spacing and icons are illustrative.

### UI-01: Desktop Environment panel (right column, after a binding save)

Entry: task page, dockview add-panel menu (+) > Environment.

```text
+-- Environment ------------------------------------------- [refresh] --+
| ! Running session still uses its old environment.                     |
|   Reset environment rebuilds the container/worktree: uncommitted and   |
|   unpushed changes and worktree .env edits are lost.                   |
|   [Reset environment...]                                    [Dismiss] |
+-----------------------------------------------------------------------+
| v REPOSITORY BINDINGS  [Repository]                                   |
|   Applies to every task using this repository at its next launch or   |
|   reset. 2 active sessions use api-server.                            |
|   api-server                                                          |
|     NPM_TOKEN    -> npm-publish  [Workspace]   ******   [edit][x]      |
|     STRIPE_KEY   -> (missing secret)  [Missing]          [edit][x]      |
|     DB_URL       -> db-dev [Global]  [Conflict: executor profile]     |
|   [+ Add binding]                                                     |
+-----------------------------------------------------------------------+
| v WORKSPACE SECRETS  [Workspace: Acme]                                |
|   Stored for this workspace. Reaches a task only through a repository |
|   binding. Shared profiles cannot use it.                             |
|     npm-publish   [Personal]  used by 1 binding  ****** [eye][edit][x] |
|     team-sentry   [Shared: owner only]           ****** [eye][edit][x] |
|   [+ New secret]                                                      |
+-----------------------------------------------------------------------+
| v ENV FILES   Kandev does not load these; your tools read them.       |
|   .env  [Shared with main checkout]                                   |
|   Edits change the main checkout and every task linked to this file.  |
|     API_URL      ******                     [eye][edit][promote][x]    |
|     CERT         (multiline - edit in file editor)                    |
|   [+ Add key]                                                         |
|   .env.example  [Worktree] [Tracked by Git]                           |
|   Edits appear in Changes and can be committed.                       |
|   apps/web/.env.local  [External link - not shown]                    |
+-----------------------------------------------------------------------+
| > EXECUTOR PROFILE  Local Docker  [read-only]   Edit in Settings ->   |
| > AGENT PROFILE     Claude default [read-only]  Edit in Settings ->   |
| > GLOBAL SECRETS    [read-only]                 Edit in Settings ->   |
+-----------------------------------------------------------------------+
```

The panel body scrolls; the header and apply notice stay at the top.

### UI-02: Promotion dialog

```text
+-- Promote API_KEY to a secret ----------------------------------+
| Secret name   [api-key-api-server        ]                      |
| Ownership     (o) Personal  ( ) Shared      (Shared: managers)  |
| Binds API_KEY on repository api-server.                         |
| [x] Remove API_KEY from .env                                    |
|                                                                 |
| After the next environment reset, API_KEY comes from the        |
| process environment. Tools that only read .env will no longer   |
| find it there.                                                  |
|                                    [Cancel]  [Promote]          |
+-----------------------------------------------------------------+
```

### UI-03: Phone

Entry: bottom navigation **Panels** > Environment.

```text
+------------------------------+
| < Environment      [refresh] |
| ! Old environment in use.    |
|   [Reset...]     [Dismiss]   |
| v Repository bindings        |
|   api-server                 |
|   NPM_TOKEN                  |
|   npm-publish [Workspace]    |
|   ******            [ ... ]  |
| v Workspace secrets          |
|   ...                        |
+------------------------------+
| Chat Plan Changes Files Panels|
+------------------------------+
  [ ... ] opens a bottom sheet:
+------------------------------+
| NPM_TOKEN                    |
| Secret [npm-publish     v]   |
| Applies to every task using  |
| api-server. 2 active sessions|
|        [Cancel]   [Save]     |
+------------------------------+
```

Phone groups stack in one column; row actions collapse to one touch-sized
overflow button; editors use a bottom sheet.

## Risks

- Repository binding saves are complete-set writes; a concurrent Settings edit
  can be overwritten. The panel builds the set from the latest
  `repository.updated` data immediately before saving.
- Shared env file writes touch the main checkout. Writes are restricted to
  canonical targets inside workspace source roots and re-resolved at edit time.
- Docker executors mount the worktree; shared symlinks to host paths appear as
  `external` inside the container. This is the safe default.
- Frontend conflict display depends on the backend check; a check failure
  hides badges and shows a warning but does not block edits.

## Verification strategy

Unit tests per work order (Go and Vitest), Playwright desktop and phone specs
in Task 07, then `make fmt` and `make typecheck test lint` before commit.

## Exclusions

See [requirements out of scope](../../specs/workspaces/requirements/task-environment-manager.md#out-of-scope).
