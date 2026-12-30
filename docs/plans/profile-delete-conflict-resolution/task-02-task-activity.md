---
id: "02-task-activity"
specification_version: 1
title: "Show task activity and links"
status: done
wave: 2
depends_on: ["01-conflict-dialog-in-place"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-001
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-003
acceptance_criteria:
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.1
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.2
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.3
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.4
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.6
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.2
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.3
system_design:
  - ../../specs/agents/system-design/profile-delete-conflict-workspaces.md
---

# Task 02: Show task activity and links

## Summary

Show each affected task's status and last activity, and make the row open the
task in a new tab, so users can tell stale tasks from active ones.

## In scope

- `session_state` and `last_active_at` in the 409 task rows.
- Task rows in a new `agent-profile-delete-tasks.tsx`, with localized copy.
- Compatibility when the new fields are missing.

## Out of scope

- Archiving.
- Changes to quick chat rows or to the blocking predicate.

## Acceptance

- The conflict response has one row per task, with the most active state across all of its active sessions.
- Each task row links to its task and shows only the facts available.
- Workspace grouping, ordering, and fallbacks are unchanged.

## ASCII UI preview

```text
UI-01 excerpt: task rows
| Tasks:                                               |
|   Backend                                            |
|   Update onboarding guide                        [^] |
|     Waiting for input - Last active Sep 25           |
|   Check dashboard data                           [^] |
|     Running                                          |
```

Full preview: [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/agent-profile-delete-dialog.test-helpers.tsx",
    "apps/web/components/settings/agent-profile-delete-dialog-archive.test.tsx",
    "apps/web/components/settings/agent-profile-delete-conflict-details.tsx",
    "apps/backend/internal/agent/dto/dto.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/agent_profile_blockers_activity_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_profile_blockers_workspace_test.go",
    "apps/web/lib/types/agent-profile-errors.ts",
    "apps/web/components/settings/agent-profile-delete-dialog.tsx",
    "apps/web/components/settings/agent-profile-delete-dialog.test.tsx",
    "apps/web/components/settings/agent-profile-delete-tasks.tsx",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json"
  ],
  "scenarios": [
    {
      "id": "activity-inventory",
      "ac": [
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.6",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1"
      ],
      "owner": "02-task-activity",
      "setup": "seed one task with a waiting session on the target profile and a running session on another profile",
      "action": "read the profile blockers",
      "expected": "one row reports RUNNING and the latest activity; a task without a target-profile session is absent",
      "check": "Go repository test",
      "surfaces": []
    },
    {
      "id": "activity-rows",
      "ac": [
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.1",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.2",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.3",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.4",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.2",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.3"
      ],
      "owner": "02-task-activity",
      "setup": "render tasks in two workspaces with and without activity facts",
      "action": "inspect the rows and links",
      "expected": "grouping is preserved; available facts and new-tab links are shown; missing facts are omitted",
      "check": "Vitest component boundary; rendered layouts are owned by 03",
      "surfaces": []
    }
  ]
}
```

## Verification

- `activity-inventory` (AC 001.6, 003.1): the likely failure is reporting only the
  target profile's session, which would hide that archiving stops other work.
- `activity-rows` (AC 001.1 to 001.4, 003.1 to 003.3): includes a response
  without the new fields.

```bash
(cd apps/backend && go test -tags fts5 -trimpath ./internal/task/repository/sqlite/ -run 'TestAgentProfileBlockers' -count=1)
(cd apps/web && pnpm exec vitest run lib/settings/agent-profile-delete-conflict.test.ts components/settings/agent-profile-delete-dialog.test.tsx)
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

- `apps/backend/internal/agent/dto/dto.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/agent_profile_blockers_activity_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_profile_blockers_workspace_test.go`
- `apps/web/lib/types/agent-profile-errors.ts`
- `apps/web/components/settings/agent-profile-delete-dialog.tsx`
- `apps/web/components/settings/agent-profile-delete-dialog.test.tsx`
- `apps/web/components/settings/agent-profile-delete-tasks.tsx`
- `apps/web/src/locales/*/agents.json`

## Dependencies

Task 01, which settles the shared dialog.

## Risks

- Joining sessions multiplies rows; fold by task ID.
- Scan plain `updated_at` columns, not a SQL aggregate, for SQLite and PostgreSQL.

## Parallelism

`sequential`

## Inputs

- System design, Task activity.
- `agent_profile_blockers_workspace_test.go` for fixtures.

## Results

```json
[{"id": "activity-inventory", "attempt": 1, "revision": "369316d8fe", "digest": "9af60329636e42545ae40ba4cfefd5304a3786c598c4f62391e74f047bd20406", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-final.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-final.log": "4e5f8d65e9c25cc850d8479b6ee0fb1578f09ac8ee5c8be07cc7ebeee9ee3b38"}, "verdict": "pass"}, {"id": "activity-rows", "attempt": 1, "revision": "369316d8fe", "digest": "9af60329636e42545ae40ba4cfefd5304a3786c598c4f62391e74f047bd20406", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log": "e3a66625a8c418320457f26363a10b756d3f11ef08e395918323cd51fb20cc27"}, "verdict": "pass"}, {"id": "activity-inventory", "attempt": 2, "revision": "d9e92327d3", "digest": "c9299808cda8ffe920062a5389762920ee90ee61b600442a97e72112953c6749", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log": "44472750b90a9f9b99dad518eaf49d987457f61e87749dc123a8840aa59d2c84"}, "verdict": "pass", "resolution": "Branch updated to the latest main; all checks were rerun on the new base"}, {"id": "activity-rows", "attempt": 2, "revision": "d9e92327d3", "digest": "c9299808cda8ffe920062a5389762920ee90ee61b600442a97e72112953c6749", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "227c85da19d445b2ffbd9428684f99d4aa00877289dc5d80eb0888d227058788"}, "verdict": "pass", "resolution": "Branch updated to the latest main; all checks were rerun on the new base"}, {"id": "activity-inventory", "attempt": 3, "revision": "f2c9b7a96c", "digest": "c9299808cda8ffe920062a5389762920ee90ee61b600442a97e72112953c6749", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log": "10196025279cfa422f161aa43cada2ed812f46a5930928dfbc019bbc34a66a84"}, "verdict": "pass", "resolution": "Branch updated to newer main and the delete hook simplified; all checks were rerun"}, {"id": "activity-rows", "attempt": 3, "revision": "f2c9b7a96c", "digest": "c9299808cda8ffe920062a5389762920ee90ee61b600442a97e72112953c6749", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "eeae53f46192fb79f3fbf29313b995d26d5755df898a108016f835437b4f97db"}, "verdict": "pass", "resolution": "Branch updated to newer main and the delete hook simplified; all checks were rerun"}, {"id": "activity-inventory", "attempt": 4, "revision": "f2c9b7a96c", "digest": "208f96a3b570ec4b4a815fadf78f3697c8737705492235f1caec13ec4c1e131e", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log": "10196025279cfa422f161aa43cada2ed812f46a5930928dfbc019bbc34a66a84"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "activity-rows", "attempt": 4, "revision": "f2c9b7a96c", "digest": "208f96a3b570ec4b4a815fadf78f3697c8737705492235f1caec13ec4c1e131e", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "2ebd0884ab9c36ad7772496dd965af19f5c16567a548fb9fa74da6c88b822e94"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "activity-inventory", "attempt": 5, "revision": "f2c9b7a96c", "digest": "2a514e8cd4d1eaebade42450ccc109ecfc243fd606ad554e5bc3b951830335b7", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-rebased.log": "10196025279cfa422f161aa43cada2ed812f46a5930928dfbc019bbc34a66a84"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "activity-rows", "attempt": 5, "revision": "f2c9b7a96c", "digest": "2a514e8cd4d1eaebade42450ccc109ecfc243fd606ad554e5bc3b951830335b7", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "e375aebd09aca403de325f59f8a4f47ff28f805a8302777b6a2221b6c956bda2"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "activity-inventory", "attempt": 6, "revision": "f5eca253db", "digest": "31f63cc43ed4d599118a8e38ec9ff883450fadd1550190ed19215187a20ecfa5", "observed": "One row per task reports the most active state and latest activity; the Go repository tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-fixup.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/go-fixup.log": "f90b9d8039063d5820918a239cdaa3dafb097d98540bb828539b569f4747563e"}, "verdict": "pass", "resolution": "Review fixes: redirect follows the current URL, invalid timestamps are omitted, browser tests await responses; all checks rerun"}, {"id": "activity-rows", "attempt": 6, "revision": "f5eca253db", "digest": "31f63cc43ed4d599118a8e38ec9ff883450fadd1550190ed19215187a20ecfa5", "observed": "Workspace grouping is kept, rows link to a new tab, and missing facts are omitted", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log": "ec9750b9b7d7042b07f28097969552ca2a62d45590ff0dac9045eb67510a1cc8"}, "verdict": "pass", "resolution": "Review fixes: redirect follows the current URL, invalid timestamps are omitted, browser tests await responses; all checks rerun"}]
```

- **activity-inventory**: the first behavior run failed because the task row
  had no `session_state` or `last_active_at`; after the Go query change, the
  focused repository test passed. The test covers all four states, activity
  from another profile, latest activity, one row per task, and unchanged task
  selection.
- **activity-rows**: the first behavior run failed because task titles were
  not links; after adding linked task rows and optional activity facts, the
  exact focused Vitest command passed (2 files, 26 tests).
- The first full Vitest rerun found a stale layout assertion expecting task
  title text directly on the list item; the corrected semantic assertion
  passed on rerun.
- `pnpm run i18n:check` passed.
- `pnpm run typecheck` passed after adapting the profile-page confirmation
  callback to the shared hook's outcome type.
- The all-catalog `i18n:zh-hant` command refused to write because of four
  existing residual warnings in `executors` and `task`; the generator passed
  when scoped to the changed `agents` namespace. `pnpm run i18n:pseudo` passed.
- Review corrections: task rows now hide Last active for `STARTING` as well as
  `RUNNING`, and dates from earlier calendar years include the year. The exact
  02 Vitest command passed again (2 files, 24 tests).
- The focused SQLite repository command passed again (1 package, 2.4s).
