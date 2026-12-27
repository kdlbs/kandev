---
status: implemented
created: 2026-12-15
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task environment panel clarity

## Overview

This record covers the original contributor implementation at `9dc0bb220854`. The [focused panel plan](../task-environment-focus/plan.md) supersedes its scope and evidence for the revised PR.

Follow-up to [task-environment-manager](../task-environment-manager/plan.md),
from hands-on testing of the Environment panel. Three changes:

1. **Layout:** order sections by precedence, use dense one-line rows, and move
   explanations into icons with tooltips (REQ-001, REQ-007, REQ-006).
2. **Reset-needed marks:** record the user-manageable environment at each
   launch and mark every variable the running session does not have yet
   (REQ-004).
3. **Git warning:** warn when a worktree env file is not ignored by Git, or is
   tracked, because its contents could be committed (AC-005.8).

Requirements:
[task-environment-manager.md](../../specs/workspaces/requirements/task-environment-manager.md).

## Settled decisions

- `DESIGN.md` governs the layout; `@ui-rules` and `@judgement` apply where it
  is silent.
- Sections follow launch precedence: Launch environment (Repository bindings
  and Executor profile at rank 1, Agent profile at rank 2), then Workspace
  files, then Secret stores.
- Reset-needed state comes from a server-side launch record per session that
  stores key names and salted digests, never values (user choice "Record at
  launch").
- Env file edits are not marked as reset-needed (user choice "Don't mark").
- Linked env files get no Git warning: a symlink commit stores only its path.

## Technical approach

Backend: a pure fingerprint function over launch definitions, a non-decrypting
secret value revision, a new `task_session_launch_environments` table written
after each successful launch, and a read-only `task.environment.pending` WS
action. agentctl adds `ignore_status` from `git check-ignore`. Frontend:
restructure the panel into sections with `EnvironmentHint` (tooltip on fine
pointers, drawer on touch), then wire pending marks and Git warnings.

## Delivery order

| Wave | Work order | Depends on |
| --- | --- | --- |
| 1 | [Task 01: Launch environment record](task-01-launch-environment-record.md) | none |
| 1 | [Task 03: Env file Git status](task-03-env-file-git-status.md) | none |
| 1 | [Task 04: Compact panel layout](task-04-compact-panel-layout.md) | none |
| 2 | [Task 02: Reset-needed check](task-02-reset-needed-check.md) | 01 |
| 3 | [Task 05: Reset-needed marks and Git warnings](task-05-reset-needed-marks-and-git-warnings.md) | 02, 03, 04 |
| 4 | [Task 06: E2E, docs, and status](task-06-e2e-docs-and-status.md) | 05 |

Waves mark parallel-safe candidates only; they do not authorize subagents.

## ASCII UI preview

Legend for all views. The drawings are ASCII; the implementation uses
`@tabler/icons-react` icons that differ by shape.

```text
[R] refresh          (i) info control       [+] add           [S] open Settings
(!) reset-needed (hourglass; never the reset icon)   /!\ conflict           (x) missing ref   [L] read-only lock
[=] multiline        [~] linked file        [?] broken link   [G] Git warning
[1] [2] rank badge   [v] reveal  [e] edit   [^] promote       [-] remove
:: ... ::            shaded row (reset-needed; no outline)
{(!)2}               toolbar count chip, pressed when its filter is active
```

The previews were reviewed as rendered HTML mockups on 2026-12-15. The user
asked for shaded rows instead of outlined rows (only the notice keeps an
outline), for toolbar counts that filter the list, and for the reset action
to appear only on the notice, so the state icon is an hourglass.

### UI-00: Current panel (before)

Entry: task page, Environment panel, session running, after one binding save.
Source evidence: `apps/web/components/task/environment/` at `d1cd28eb7a`.

```text
+--------------------------------------------------------------+
|                                                    [Refresh] |  refresh-only band
| Saved changes reach this session after Reset environment...  |  notice (no key list)
|   [Reset environment] [Dismiss]                              |
| +----------------------------------------------------------+ |
| | Repository bindings: api                 [Repository]    | |  bordered card
| | Applies to every task that attaches this repository the  | |  standing impact text
| | next time its environment is provisioned... 2 sessions.  | |
| | +------------------------------------------------------+ | |
| | | API_URL   ********   [Conflict]   [Edit] [Remove]    | | |  text badges
| | +------------------------------------------------------+ | |
| +----------------------------------------------------------+ |
| +----------------------------------------------------------+ |
| | Workspace secrets                        [Workspace]     | |
| | Stored for this workspace. It reaches a task only...     | |
| ...  Env files, Executor profile, Agent profile, Global      |
+--------------------------------------------------------------+
```

### UI-01: Environment panel, desktop (after)

Entry: task page, Environment panel, session running, launch record present,
one changed binding (`API_URL`), one removed key (`OLD_FLAG`), one conflict.
The toolbar and notice are fixed; the section list scrolls.

```text
+--------------------------------------------------------------+
| (!)2  /!\1  (x)1  [G]1                                   [R] |  toolbar chips (fixed)
| /!\ This session runs without 2 changes: API_URL, OLD_FLAG.  |  apply notice (fixed)
|     Reset rebuilds the worktree; uncommitted work and env    |
|     file edits are lost.          [Reset environment]  [x]   |
+--------------------------------------------------------------+
| LAUNCH ENVIRONMENT                                       (i) |  scroll region starts
| v [1] api                   3  (!)1               (i)  [+]   |  group header
|::  API_URL      -> api-url     (!)          [e]  [-]     ::|  reset-needed: shaded
|    NPM_TOKEN      -> npm-token   /!\          [e]  [-]       |
|    SENTRY_DSN     (x) missing secret          [e]  [-]       |
| v [1] Local Docker          2  [L]                (i)  [S]   |  read-only executor profile
|    NPM_TOKEN      ********       /!\                         |
|    LOG_LEVEL      ********                                   |
| > [2] Claude default        0  [L]                (i)  [S]   |  collapsed agent profile
|--------------------------------------------------------------|
| WORKSPACE FILES                                          (i) |
| v api/.env                  4  [G]                (i)  [+]   |  not ignored by Git
|    DB_HOST        ********              [v] [e] [^] [-]      |
|    CERT           ********       [=]                         |
| v api/config/.env           1  [~]                (i)  [+]   |  linked, no Git warning
|--------------------------------------------------------------|
| SECRET STORES                                            (i) |
| v Workspace secrets         2  (!)1               (i)  [+]   |
|::  api-url        ********      (!)     [v] [e]      [-]   ::|
|    npm-token      ********              [v] [e]      [-]     |
| > Global secrets            5  [L]                     [S]   |
+--------------------------------------------------------------+
```

Hover or focus on `(!)` beside `API_URL`:

```text
+-------------------------------------------+
| Not in this session. Changed since the    |
| session started. Reset environment to     |
| apply it.                                 |
+-------------------------------------------+
```

Hover or focus on `[G]` beside `api/.env`:

```text
+-------------------------------------------+
| Not ignored by Git. Anything saved here   |
| could be committed.                       |
+-------------------------------------------+
```

### UI-02: Environment panel, phone (after)

Entry: bottom navigation **Panels**, **Environment**. Same state as UI-01.
The panel content is the only scroll owner. Rows take two lines; controls are
44px targets and stay visible.

```text
+------------------------------+
| (!)2 /!\1 (x)1 [G]1      [R] |
| /!\ This session runs        |
| without 2 changes: API_URL,  |
| OLD_FLAG. Reset rebuilds the |
| worktree; uncommitted work   |
| and env file edits are lost. |
| [Reset environment]      [x] |
|------------------------------|
| LAUNCH ENVIRONMENT       (i) |
| v [1] api  3  (!)1  (i)  [+] |
|::API_URL               (!) ::|  shaded
|::-> api-url     [e]   [-]  ::|
|  NPM_TOKEN               /!\ |
|  -> npm-token   [e]   [-]    |
| ...                          |
+------------------------------+
```

Tapping `(!)` opens a bottom drawer instead of a tooltip:

```text
+------------------------------+
| Not in this session          |
| Changed since the session    |
| started. Reset environment   |
| to apply it.                 |
|                    [Close]   |
+------------------------------+
```

### UI-03: Filtered by a toolbar count, desktop

Entry: UI-01, then select the reset-needed chip. Phone uses the same
composition with 36px chips inside the 44px toolbar.

```text
+--------------------------------------------------------------+
| {(!)2}  /!\1  (x)1  [G]1                                 [R] |  chip pressed
| Filter: not in this session                        Show all  |  filter status
| /!\ This session runs without 2 changes: ...                 |  notice stays
|--------------------------------------------------------------|
| LAUNCH ENVIRONMENT                                       (i) |
| v [1] api                   1 of 3  (!)1          (i)  [+]   |
|::  API_URL      -> api-url     (!)          [e]  [-]     ::|
| SECRET STORES                                            (i) |
| v Workspace secrets         1 of 2  (!)1          (i)  [+]   |
|::  api-url        ********      (!)     [v] [e]      [-]   ::|
+--------------------------------------------------------------+
```

Workspace files and groups without a match are hidden.

### Structural requirements versus illustration

Required: section order and names, rank badges, one-line desktop rows without
row cards, icons with tooltips or drawers in place of standing explanations,
the shading and icon on reset-needed rows (no row outline), the key list in
the outlined notice, the Git warning icon on the file header, and toolbar
count chips that filter, next to refresh. Illustrative:
exact copy, spacing, icon choice, and column alignment. Copy is localized in
every supported locale.

Mapping: UI-01 and UI-02 cover AC-001.2, AC-001.7, AC-001.8, AC-002.1,
AC-004.1 to AC-004.3, AC-004.6, AC-004.7, AC-005.2, AC-005.8, AC-006.2,
AC-006.3, and AC-007.1 to AC-007.5. UI-03 covers AC-007.5. Task 06 checks them in rendered E2E.

## Risks

- A launch record write that fails silently leaves marks stale. The write is
  logged at warn level, and the next launch overwrites it.
- Value revisions depend on every secret value write generating a new nonce.
  Task 01 adds a test that fails if an update path reuses a nonce.
- Hover-only row actions can hide capability. Actions stay visible on focus
  and on coarse pointers.
- The layout change is broad; per `@ui-rules`, Task 04 shows one desktop and
  one phone render on a test instance before its E2E work.
