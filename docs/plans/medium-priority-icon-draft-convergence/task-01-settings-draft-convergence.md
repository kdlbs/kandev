---
id: "01-settings-draft-convergence"
specification_version: 1
title: "Reconcile medium icon setting drafts"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-MEDIUM-PRIORITY-ICON-001
acceptance_criteria:
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.6
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
---

# Task 01: Reconcile medium icon setting drafts

## Summary

Keep the medium icon switch aligned with accepted settings from other clients.
Clear a stale draft when it matches the saved value. Preserve a different local
edit while its save is pending.

## In scope

- Reconcile local draft state in `MediumPriorityIconSettings`.
- Add the two-event cross-tab regression to the existing component test.
- Keep coverage for a local edit during a pending save.

## Out of scope

- Other settings controls, the backend, API contracts, and rendered layout.
- New browser navigation or a separate settings draft abstraction.

## Acceptance

- A draft that matches an accepted saved value becomes clean.
- A later remote value does not revive that stale draft.
- A distinct local edit during a pending save remains available after the save event.

## ASCII UI preview

UI-01 is shared by desktop and phone. It shows the final switch value after a
remote save matches the draft.

```text
Settings > Preferences > Task Behavior > Conversation

Show icon for medium priority                         [ off ]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/medium-priority-icon-settings.tsx",
    "apps/web/components/settings/medium-priority-icon-settings.test.tsx",
    "apps/web/components/settings/use-chat-input-settings-draft.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ws/handlers/users.ts",
    "apps/web/lib/ws/handlers/users.test.ts",
    "docs/plans/medium-priority-icon-draft-convergence/plan.md",
    "docs/specs/tasks/requirements/medium-priority-icon.md",
    "docs/specs/tasks/system-design/task-priority-visibility.md"
  ],
  "scenarios": [
    {
      "id": "draft-follows-accepted-settings",
      "ac": ["AC-TASKS-MEDIUM-PRIORITY-ICON-001.6"],
      "owner": "01-settings-draft-convergence",
      "setup": "The saved preference is off. Tab A has an unsaved draft set to on.",
      "action": "Tab B saves on and then saves off. Tab A accepts both settings updates.",
      "expected": "Tab A follows the accepted values. Its draft becomes clean after each matching saved value and does not return as dirty.",
      "check": "Run medium-priority-icon-settings.test.tsx. Assert the switch is off and the Save changes control is absent after both updates.",
      "surfaces": []
    },
    {
      "id": "local-edit-during-save",
      "ac": ["AC-TASKS-MEDIUM-PRIORITY-ICON-001.6"],
      "owner": "01-settings-draft-convergence",
      "setup": "The setting row starts with the preference off and submits a save for on.",
      "action": "Change the switch back to off while the request is pending, then deliver its WebSocket event and HTTP response.",
      "expected": "The local off choice remains dirty against the accepted saved on value.",
      "check": "Keep the existing deferred-save case in medium-priority-icon-settings.test.tsx passing.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && pnpm exec vitest run components/settings/medium-priority-icon-settings.test.tsx)
git diff --check
```

## Files likely touched

- `apps/web/components/settings/medium-priority-icon-settings.tsx`
- `apps/web/components/settings/medium-priority-icon-settings.test.tsx`
- `docs/specs/tasks/system-design/task-priority-visibility.md`

## Dependencies

None.

## Risks

- A draft can equal the old saved value while a save is pending. The test must
  still prove that an edit made during the save survives its WebSocket event.

## Results

The focused regression failed before the production change because the stale
draft kept the switch on after the second remote setting update. After draft
reconciliation was added, all six component tests passed. The existing deferred
save test still keeps an edit made during the save. `git diff --check` passed.

```json
[
  {
    "id": "draft-follows-accepted-settings",
    "attempt": 1,
    "revision": "a666eb0e0d5a07e5a9f6ba37382b1347dac30a22 + working tree before production fix",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "The new regression failed after receiveSetting(false, 13): the switch stayed on instead of following the accepted off value.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/initial-red-summary.txt"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/initial-red-summary.txt": "5e02d6889cc98f6b5ae85bea702ce93ac482e4697f1749cca7f6e7135b242843"
    },
    "verdict": "fail",
    "resolution": "Clear the draft when the current accepted setting matches it, and reconcile again after a pending save settles."
  },
  {
    "id": "draft-follows-accepted-settings",
    "attempt": 2,
    "revision": "a666eb0e0d5a07e5a9f6ba37382b1347dac30a22 + working tree",
    "digest": "3221c9ecd3b1d57c76db7933ed69c85593c19d1464a5c52a3cd1d7233170ed03",
    "observed": "All six component tests passed. The draft clears when the first remote value matches it; the second remote off value leaves the switch off and Save changes absent.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/final-vitest.log",
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/diff-check.txt"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/final-vitest.log": "11e8f5ee82ac3a779693af299789fdb8e4510ac940e0ddd041a9ebab12bab506",
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/diff-check.txt": "afea3a05c8be92c48c0e144c768f71891644880338c46a3feedd214d233d00ea"
    },
    "verdict": "pass",
    "resolution": "Reran after draft reconciliation was implemented and formatted."
  },
  {
    "id": "local-edit-during-save",
    "attempt": 1,
    "revision": "a666eb0e0d5a07e5a9f6ba37382b1347dac30a22 + working tree",
    "digest": "3221c9ecd3b1d57c76db7933ed69c85593c19d1464a5c52a3cd1d7233170ed03",
    "observed": "The existing deferred-save test passed: a local off edit remains dirty after the save's on echo and response.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/final-vitest.log",
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/diff-check.txt"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/final-vitest.log": "11e8f5ee82ac3a779693af299789fdb8e4510ac940e0ddd041a9ebab12bab506",
      "/root/.kandev/tasks/https-github-com-kdl_lyfdg1ow/.kandev-artifacts/runs/medium-priority-icon-draft-convergence-20261231/diff-check.txt": "afea3a05c8be92c48c0e144c768f71891644880338c46a3feedd214d233d00ea"
    },
    "verdict": "pass"
  }
]
```
