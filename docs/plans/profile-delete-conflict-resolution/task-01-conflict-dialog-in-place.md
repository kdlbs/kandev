---
id: "01-conflict-dialog-in-place"
specification_version: 1
title: "Open the conflict dialog from profile rows"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-002
acceptance_criteria:
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.1
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.2
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.3
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.4
  - AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.5
system_design:
  - ../../specs/agents/system-design/profile-delete-conflict-workspaces.md
---

# Task 01: Open the conflict dialog from profile rows

## Summary

Replace the toast and redirect on profile rows with the conflict dialog that the
profile page already uses. Both entry points share one deletion hook.

## In scope

- `useAgentProfileDelete` and its two callers.
- A dialog title that names the profile, and the tasks-only introduction.
- Focus return for profile rows, and localized copy.

## Out of scope

- Task status, links, and archiving.
- Backend changes.

## Acceptance

- A conflict from a profile row opens the dialog with no toast or navigation; Delete anyway works from there.
- The profile page behaves as before, apart from the named title and introduction.
- No second delete handler remains in `ProfileRow`.

## ASCII UI preview

```text
UI-01 excerpt: title, introduction, and actions (task 02 adds status and links)
+------------------------------------------------------+
| Delete "3.7 Flash"?                                  | fixed
| 2 tasks still use this profile. If you delete it,    | scrolls
| they can't continue with it.                         |
| Tasks:                                               |
|   Backend                                            |
|   Update onboarding guide                            |
|   Check dashboard data                               |
|                          [Cancel]  [Delete anyway]   |
+------------------------------------------------------+
```

Full preview: [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/agent-profile-delete-dialog.test-helpers.tsx",
    "apps/web/components/settings/agent-profile-delete-dialog-archive.test.tsx",
    "apps/web/components/settings/agent-profile-delete-tasks.tsx",
    "apps/web/components/settings/agent-profile-delete-conflict-details.tsx",
    "apps/web/hooks/domains/settings/use-agent-profile-delete.ts",
    "apps/web/hooks/domains/settings/use-agent-profile-delete.test.ts",
    "apps/web/components/settings/agent-profile-delete-dialog.tsx",
    "apps/web/components/settings/agent-profile-delete-dialog.test.tsx",
    "apps/web/components/settings/agent-profile-page.tsx",
    "apps/web/components/settings/agent-profile-page-state.ts",
    "apps/web/components/settings/agent-profile-page-state.test.ts",
    "apps/web/components/settings/agents/agent-profiles-section.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.test.tsx",
    "apps/web/components/settings/agents/agent-profiles-section-delete-inventory.test.tsx",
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
      "id": "row-conflict",
      "ac": [
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.1",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.2",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.3",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.5"
      ],
      "owner": "01-conflict-dialog-in-place",
      "setup": "render a profile row whose delete request returns a conflict",
      "action": "confirm deletion, inspect the dialog, then cancel",
      "expected": "the dialog names the profile and its blockers; no toast or navigation occurs; focus returns to the row; a tier blocker offers no delete action",
      "check": "Vitest component boundary; rendered layouts are owned by 03",
      "surfaces": []
    },
    {
      "id": "row-delete-success",
      "ac": [
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.2",
        "AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.4"
      ],
      "owner": "01-conflict-dialog-in-place",
      "setup": "render rows with an unrelated newer profile option",
      "action": "choose Delete anyway",
      "expected": "only the target leaves the list and selectors; the page caller still navigates to the agents page",
      "check": "Vitest hook and inventory boundary",
      "surfaces": []
    }
  ]
}
```

## Verification

- `row-conflict` (AC 002.1, 002.2, 002.3, 002.5): fails first on the current
  toast and redirect.
- `row-delete-success` (AC 002.2, 002.4): protects the write-time store update.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-agent-profile-delete.test.ts components/settings/agent-profile-delete-dialog.test.tsx components/settings/agent-profile-page-state.test.ts components/settings/agents/agent-profiles-section.test.tsx components/settings/agents/agent-profiles-section-delete-inventory.test.tsx)
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

- `apps/web/hooks/domains/settings/use-agent-profile-delete.ts`
- `apps/web/hooks/domains/settings/use-agent-profile-delete.test.ts`
- `apps/web/components/settings/agent-profile-delete-dialog.tsx`
- `apps/web/components/settings/agent-profile-delete-dialog.test.tsx`
- `apps/web/components/settings/agent-profile-page.tsx`
- `apps/web/components/settings/agent-profile-page-state.ts`
- `apps/web/components/settings/agent-profile-page-state.test.ts`
- `apps/web/components/settings/agents/agent-profiles-section.tsx`
- `apps/web/components/settings/agents/agent-profiles-section.test.tsx`
- `apps/web/components/settings/agents/agent-profiles-section-delete-inventory.test.tsx`
- `apps/web/src/locales/*/agents.json`

## Dependencies

None.

## Risks

- Dialog focus return can fail when the row's trigger lives in a closed menu; test both row action layouts.

## Parallelism

`sequential`

## Inputs

- System design, Shared deletion flow.
- `ProfileRow.handleDelete` and `useProfileDelete` for current behavior.

## Results

```json
[{"id": "row-conflict", "attempt": 1, "revision": "369316d8fe", "digest": "9ebbe23d0631c9640d6d19c8bbb6cfb7128f591abae7c28d8b7664dd3ad1429b", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 74 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log": "e3a66625a8c418320457f26363a10b756d3f11ef08e395918323cd51fb20cc27"}, "verdict": "pass"}, {"id": "row-delete-success", "attempt": 1, "revision": "369316d8fe", "digest": "9ebbe23d0631c9640d6d19c8bbb6cfb7128f591abae7c28d8b7664dd3ad1429b", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-final.log": "e3a66625a8c418320457f26363a10b756d3f11ef08e395918323cd51fb20cc27"}, "verdict": "pass"}, {"id": "row-conflict", "attempt": 2, "revision": "d9e92327d3", "digest": "9ebbe23d0631c9640d6d19c8bbb6cfb7128f591abae7c28d8b7664dd3ad1429b", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 74 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "227c85da19d445b2ffbd9428684f99d4aa00877289dc5d80eb0888d227058788"}, "verdict": "pass", "resolution": "Branch updated to the latest main; all checks were rerun on the new base"}, {"id": "row-delete-success", "attempt": 2, "revision": "d9e92327d3", "digest": "9ebbe23d0631c9640d6d19c8bbb6cfb7128f591abae7c28d8b7664dd3ad1429b", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "227c85da19d445b2ffbd9428684f99d4aa00877289dc5d80eb0888d227058788"}, "verdict": "pass", "resolution": "Branch updated to the latest main; all checks were rerun on the new base"}, {"id": "row-conflict", "attempt": 3, "revision": "f2c9b7a96c", "digest": "7fa50cc2dbc02cc5577a8fad30d1657dba35d061da31e63c62700a67063880f4", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 74 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "eeae53f46192fb79f3fbf29313b995d26d5755df898a108016f835437b4f97db"}, "verdict": "pass", "resolution": "Branch updated to newer main and the delete hook simplified; all checks were rerun"}, {"id": "row-delete-success", "attempt": 3, "revision": "f2c9b7a96c", "digest": "7fa50cc2dbc02cc5577a8fad30d1657dba35d061da31e63c62700a67063880f4", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "eeae53f46192fb79f3fbf29313b995d26d5755df898a108016f835437b4f97db"}, "verdict": "pass", "resolution": "Branch updated to newer main and the delete hook simplified; all checks were rerun"}, {"id": "row-conflict", "attempt": 4, "revision": "f2c9b7a96c", "digest": "e84e5d3434087c3cf21d5261341fa168323c01a359710fa176b9fb7be0f74d9b", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 74 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "2ebd0884ab9c36ad7772496dd965af19f5c16567a548fb9fa74da6c88b822e94"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "row-delete-success", "attempt": 4, "revision": "f2c9b7a96c", "digest": "e84e5d3434087c3cf21d5261341fa168323c01a359710fa176b9fb7be0f74d9b", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "2ebd0884ab9c36ad7772496dd965af19f5c16567a548fb9fa74da6c88b822e94"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "row-conflict", "attempt": 5, "revision": "f2c9b7a96c", "digest": "f27b2e506c65719542636110a3a30509a68297939eaeaa88b686830821d80013", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 74 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "e375aebd09aca403de325f59f8a4f47ff28f805a8302777b6a2221b6c956bda2"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "row-delete-success", "attempt": 5, "revision": "f2c9b7a96c", "digest": "f27b2e506c65719542636110a3a30509a68297939eaeaa88b686830821d80013", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-rebased.log": "e375aebd09aca403de325f59f8a4f47ff28f805a8302777b6a2221b6c956bda2"}, "verdict": "pass", "resolution": "Test fixture strings marked as non-product copy; unit tests rerun"}, {"id": "row-conflict", "attempt": 6, "revision": "f5eca253db", "digest": "492fc43fe20e17e188c947b92e0b38ff6380a0947d20c24357eb3a8bed7e9b3b", "observed": "Row conflict opens the named dialog in place, cancel returns focus, and a tier blocker offers no delete action; 77 focused tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log": "ec9750b9b7d7042b07f28097969552ca2a62d45590ff0dac9045eb67510a1cc8"}, "verdict": "pass", "resolution": "Review fixes: redirect follows the current URL, invalid timestamps are omitted, browser tests await responses; all checks rerun"}, {"id": "row-delete-success", "attempt": 6, "revision": "f5eca253db", "digest": "492fc43fe20e17e188c947b92e0b38ff6380a0947d20c24357eb3a8bed7e9b3b", "observed": "Only the target profile leaves the list and selectors; the hook, page and inventory tests pass", "evidence": ["~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log"], "sha256": {"~/.kandev/tasks/on-this-work-laptop_o0pf5jad/.kandev-artifacts/runs/profile-delete-conflict-implementation/vitest-fixup.log": "ec9750b9b7d7042b07f28097969552ca2a62d45590ff0dac9045eb67510a1cc8"}, "verdict": "pass", "resolution": "Review fixes: redirect follows the current URL, invalid timestamps are omitted, browser tests await responses; all checks rerun"}]
```

- **row-conflict**: the first behavior run failed because the row did not
  render `agent-profile-delete-conflict-dialog`; after the shared hook and row
  integration, the exact focused Vitest command passed (5 files, 59 tests).
- `pnpm install --frozen-lockfile` passed.
- `pnpm run i18n:check` passed.
- `pnpm run i18n:zh-hant` refused the all-catalog write because of four
  existing residual warnings in `executors` and `task`; the same generator
  passed for the changed `agents` namespace. `pnpm run i18n:pseudo` passed.
- Review corrections: `ProfileRow` no longer binds an unused `t`; its delete
  handler retains the write-time store read and selector-order invariants. A
  repository search found no `cannotDeleteAgentProfile` references, and the key
  is absent from every locale. The focused 01 Vitest command passed again
  (5 files, 61 tests).
