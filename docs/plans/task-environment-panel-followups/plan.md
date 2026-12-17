---
status: implemented
created: 2026-12-15
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task environment panel follow-ups

## Overview

This record covers the original contributor implementation at `9dc0bb220854`. The [focused panel plan](../task-environment-focus/plan.md) supersedes its scope and evidence for the revised PR.

Follow-up to [task-environment-panel-clarity](../task-environment-panel-clarity/plan.md),
from hands-on testing on a secondary instance on 2026-12-15. Four changes:

1. **Secret marks follow value changes only:** binding a key to an unchanged
   Global secret shaded that secret. A stored secret row is now marked only
   when its value changed (AC-004.8).
2. **No environment, nothing to reset:** after a reset, the panel showed the
   fallback notice and offered a reset that failed with "no environment exists
   for this task". With no task environment, the panel shows no notice, no
   marks, and no reset action, and says the next message starts a fresh
   environment (AC-004.1).
3. **Live refresh:** profile variables added in Settings showed in the notice
   but not in the profile rows, and nothing refreshed on its own. The panel
   reloads on profile and secret change events (AC-003.5).
4. **Visual hierarchy:** section headings were the weakest text and variable
   keys the strongest. Sections become bands, groups are spaced instead of
   divided, and rows recede (AC-007.6).

A second test round added [Task 05](task-05-labels-and-reset-relaunch.md):
agent profile variables were missing (wrong field name), profile groups were
told apart only by icon, and reset left the idle agent running in the deleted
environment, so the next message failed. Reset now stops the agent and
detaches the session; groups name their kind (AC-002.1, AC-004.9).

Renaming a stored secret does not mark its key; that is the existing contract
(AC-004.6), confirmed with the user.

## Settled decisions

- The visual hierarchy follows the proposal the user asked about: section
  bands, space between groups, quieter indented rows, dimmed repository
  prefixes. `DESIGN.md` governs ("full-width bands, not cards").
- The value-change cause comes from a second per-key digest that leaves value
  revisions out. The record format moves to version 2; version 1 was never
  released and is treated as absent.
- `secret.changed` carries only a secret ID and workspace ID. Organization
  secrets get no event; they refresh on visibility and refresh.

## Delivery order

| Wave | Work order | Depends on |
| --- | --- | --- |
| 1 | [Task 01: Secret marks follow value changes](task-01-secret-value-cause.md) | none |
| 1 | [Task 03: Live refresh](task-03-live-refresh.md) | none |
| 1 | [Task 04: Visual hierarchy](task-04-visual-hierarchy.md) | none |
| 2 | [Task 02: No-environment state](task-02-no-environment-state.md) | 01 |
| 3 | [Task 05: Kind labels, profile env, reset relaunch](task-05-labels-and-reset-relaunch.md) | 02 |

Waves mark parallel-safe candidates only; they do not authorize subagents.
Tasks 01 and 02 both change the pending response, so 02 follows 01.

## ASCII UI preview

Legend as in the [clarity plan](../task-environment-panel-clarity/plan.md#ascii-ui-preview).
`==` marks a section band.

### UI-01: Desktop hierarchy (after)

Entry: task page, Environment panel, launch record present, the Workspace
secret behind `SHARED_TOKEN` changed its value, and `NEW_KEY` was bound to an
unchanged Global secret.

```text
+--------------------------------------------------------------+
| (!)2                                                     [R] |
| (!) This session runs without 2 changes: NEW_KEY,            |
|     SHARED_TOKEN.                    [Reset environment] [x] |
|==============================================================|
|== Launch environment                                    (i) ==|  band, 12px semibold, bright
|                                                              |
| v [1] E2E Repo             2  (!)2                (i)  [+]   |  group, medium, bright
|::      NEW_KEY        ~ demo-global-key   (!)              ::|  row: indented, 80% key
|::      SHARED_TOKEN   ~ demo-shared-token (!)              ::|
|                                                              |  space, no divider
| v [1] Worktree             1  [L]                 (i)  [S]   |
|        API_URL        ******                                 |
|==============================================================|
|== Workspace files                                       (i) ==|
| v E2E Repo/.env            3                      (i)  [+]   |  "E2E Repo/" muted
|        API_URL        ******                                 |
|==============================================================|
|== Secret stores                                         (i) ==|
| v Workspace secrets        1  (!)1                (i)  [+]   |
|::      demo-shared-token  ******   (!)                     ::|  value changed: marked
| v Global secrets           1  [L]                 (i)  [S]   |
|        demo-global-key    ******                             |  unchanged: not marked
+--------------------------------------------------------------+
```

### UI-02: No task environment (after a reset)

```text
+--------------------------------------------------------------+
|                                                          [R] |
| The next message starts a new environment with the current  |  muted line, no outline,
| values.                                                      |  no Reset action
|== Launch environment                                    (i) ==|
| v [1] E2E Repo             1                      (i)  [+]   |  no marks
|        SHARED_TOKEN   ~ demo-shared-token                    |
+--------------------------------------------------------------+
```

### UI-03: Kind labels and notice action

Entry: task page, Environment panel, an agent profile variable added after
launch. Kind labels are dimmed (`text-muted-foreground`, normal weight).

```text
+--------------------------------------------------------------+
| (!) This session runs without 1 change: E2E_AGENT_FLAG.  [x] |
|     Reset tears down the worktree; uncommitted changes and   |
|     worktree env file edits are lost.                        |
|                                       [Reset environment]    |  lower right
|== Launch environment                                    (i) ==|
| v [1] Repository E2E Repo          1              (i)  [+]   |
| v [2] Executor profile Worktree    0              (i)  [S]   |
| v [3] Agent profile mock-fast      1  (!)1        (i)  [S]   |
|::      E2E_AGENT_FLAG   on   (!)                           ::|
+--------------------------------------------------------------+
```

The phone layout keeps its two-line rows and 44px targets; section bands and
group spacing apply unchanged.

## Verification

Each work order lists its targeted commands. After all four:

```bash
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```
