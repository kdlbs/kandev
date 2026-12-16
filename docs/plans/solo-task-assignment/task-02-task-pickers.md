---
id: "02-task-pickers"
specification_version: 1
title: "Adapt assignment controls to the workspace"
status: done
wave: 2
depends_on: [01-workspace-candidates]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-HUMAN-ASSIGNEE-001
system_design:
  - ../../specs/tasks/system-design/human-assignee.md
acceptance_criteria:
  - AC-TASKS-HUMAN-ASSIGNEE-001.11
  - AC-TASKS-HUMAN-ASSIGNEE-001.12
  - AC-TASKS-HUMAN-ASSIGNEE-001.13
  - AC-TASKS-HUMAN-ASSIGNEE-001.14
---

# Task 02: Adapt assignment controls to the workspace

## Summary

Use the new read for both task surfaces. Preserve unrelated settings and card lookups.

## In scope

Resolve the task workspace, share visibility and options, implement compact triggers and recovery, update team-access guidance and recapture both affected screenshots.

## Out of scope

No new preferences, permissions, automatic assignment, agent changes or database changes.

## Acceptance

- No human row, trigger, gap or tab stop remains and agent controls work.
- Each person occurs once and the named avatar and Office value match the persisted owner.
- Former owners remain clearable. Failed reads and rejected saves preserve the saved owner, and reopening restores valid choices.

## ASCII UI preview

UI-01. Desktop task, fixed top bar. AC-TASKS-HUMAN-ASSIGNEE-001.11 through .14.
The screenshot shows the first row. Keep neighboring controls adjacent.

```text
Before     [97%] [Unassigned v] [#5930]
Solo       [97%] [#5930]
Team       [97%] [person+] [#5930]
Assigned   [97%] [CF] [#5930]
Expanded         [Search people]
                  Unassigned
                  Assign to me
                  Bruno Costa
```

UI-02. Office properties on desktop and phone, same scrolling rows.
AC-TASKS-HUMAN-ASSIGNEE-001.11 through .14.

```text
Solo                  Shared
Assignee    [Agent]   Assignee    [Agent]
Priority    [High]    Assigned to [Unassigned v]
                      Priority    [High]
```

UI-03. Both pickers with a former owner during a failed lookup (.13 and .14).

```text
Desktop [CF]       Office [Carlos Florencio v]
        [Unassigned]      [Unassigned]
```

Unassigned loading and failed reads use the solo layout. Failed saves keep the
saved trigger and show the existing error toast. The solo row has no spacer.
The search list scrolls within the viewport. Keep Office touch targets and
one self action inside the menu. Names, localized labels, neighboring fields
and spacing are illustrative. No new phone top bar. Compare UI-01 to team,
UI-02 to solo and team, and UI-03 to recovery and clear checks below.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/api/domains/team-access-api.ts",
    "apps/web/hooks/domains/users/use-task-assignees.ts",
    "apps/web/hooks/domains/users/use-assignable-people.ts",
    "apps/web/components/task/task-top-bar.tsx",
    "apps/web/components/task/task-assignee-control.tsx",
    "apps/web/components/task/task-assignee-control.test.tsx",
    "apps/web/components/task/human-assignee-options.tsx",
    "apps/web/components/task/simple/task-properties.tsx",
    "apps/web/components/task/simple/task-properties.test.tsx",
    "apps/web/components/task/simple/components/human-assignee-picker.tsx",
    "apps/web/components/task/simple/components/human-assignee-picker.test.tsx",
    "apps/web/components/combobox.tsx",
    "apps/web/hooks/use-restore-focus-when-picker-hides.ts",
    "apps/web/lib/focus-adjacent-control.ts",
    "apps/web/lib/auth/human-assignee.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/auth.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/task/human-assignee-auth-gate.spec.ts",
    "apps/web/e2e/tests/auth/task-assignees.spec.ts",
    "apps/web/e2e/tests/auth/task-assignees-helpers.ts",
    "apps/web/e2e/tests/auth/mobile-task-assignees.spec.ts",
    "apps/web/scripts/team-access-docs-shots.mjs",
    "docs/public/team-access.md",
    "docs/public/coverage.json",
    "docs/screenshots/team-access-kanban-assignee-topbar.png",
    "docs/screenshots/team-access-task-assignee.png"
  ],
  "scenarios": [
    {
      "id": "solo",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.11"
      ],
      "owner": "02-task-pickers",
      "setup": "Signed-in sole owner with unassigned task and unrelated directory account",
      "action": "Open desktop task and Office properties on both devices after candidates settle",
      "expected": "No human row, trigger, gap or tab stop remains and agent controls work.",
      "check": "Run solo, assert successful roster response then absent elements and inspect UI-01 and UI-02.",
      "surfaces": [
        "desktop/solo",
        "desktop/office-solo",
        "phone/solo"
      ]
    },
    {
      "id": "team",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.12"
      ],
      "owner": "02-task-pickers",
      "setup": "Grant a peer access and reopen an unassigned task",
      "action": "Search by own name, assign self then select peer by keyboard and Office touch",
      "expected": "Each person occurs once and the named avatar and Office value match the persisted owner.",
      "check": "Run team, check accessible names, tooltip and unique options, reload after each save and compare task GET.",
      "surfaces": [
        "desktop/icon",
        "desktop/menu",
        "desktop/avatar",
        "desktop/office-team",
        "phone/team",
        "phone/menu"
      ]
    },
    {
      "id": "clear",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.13"
      ],
      "owner": "02-task-pickers",
      "setup": "Remove the assigned peer from a private workspace",
      "action": "Reopen, clear on desktop, reseed and repeat in Office on phone",
      "expected": "Former owner remains readable, clear removes the picker and focus stays usable.",
      "check": "Run clear, check owner before clear, empty task GET and absent row after reload.",
      "surfaces": [
        "desktop/former",
        "phone/former",
        "desktop/cleared",
        "phone/cleared"
      ]
    },
    {
      "id": "recovery",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.14"
      ],
      "owner": "02-task-pickers",
      "setup": "Delay team response across switch to solo, fail next read then reject reassignment",
      "action": "Release old response, reopen with saved owner, retry after restoring service",
      "expected": "No stale options appear, owner survives failure and retry succeeds.",
      "check": "Run recovery, inspect pending and failed states, toast and saved ID before retry, then reload to verify new owner.",
      "surfaces": [
        "desktop/loading",
        "desktop/error",
        "phone/loading",
        "phone/error",
        "desktop/retry",
        "phone/retry"
      ]
    }
  ]
}
```

## Verification

A delayed shared-workspace response can populate a solo picker. Release it after navigation and inspect both triggers and the accessibility tree.

Run the named browser cases on auth and mobile-chrome. Save traces, before and after screenshots for every surface and task readbacks. Compare against UI-01 through UI-03 and the shared UI review for clipping, focus, contrast and touch. Retain the disabled-auth chromium regression.

```bash
(cd apps && pnpm --filter @kandev/web test components/task/task-assignee-control.test.tsx components/task/simple/task-properties.test.tsx components/task/simple/components/human-assignee-picker.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run tests/auth/task-assignees.spec.ts tests/auth/mobile-task-assignees.spec.ts tests/task/human-assignee-auth-gate.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/web/lib/api/domains/team-access-api.ts`
- `apps/web/hooks/domains/users/use-task-assignees.ts`
- `apps/web/hooks/domains/users/use-assignable-people.ts`
- `apps/web/components/task/task-top-bar.tsx`
- `apps/web/components/task/task-assignee-control.tsx`
- `apps/web/components/task/task-assignee-control.test.tsx`
- `apps/web/components/task/simple/task-properties.tsx`
- `apps/web/components/task/simple/task-properties.test.tsx`
- `apps/web/components/task/simple/components/human-assignee-picker.tsx`
- `apps/web/components/task/simple/components/human-assignee-picker.test.tsx`
- `apps/web/components/combobox.tsx`
- `apps/web/lib/auth/human-assignee.ts`
- `apps/web/e2e/fixtures/backend.ts`
- `apps/web/e2e/helpers/auth.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/tests/task/human-assignee-auth-gate.spec.ts`
- `apps/web/e2e/tests/auth/task-assignees.spec.ts`
- `apps/web/e2e/tests/auth/mobile-task-assignees.spec.ts`
- `docs/public/team-access.md`
- `docs/screenshots/team-access-kanban-assignee-topbar.png`
- `docs/screenshots/team-access-task-assignee.png`

## Dependencies

01-workspace-candidates

## Risks

A delayed shared-workspace response can populate a solo picker. Release it after navigation and inspect both triggers and the accessibility tree.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/human-assignee.md) and
[design](../../specs/tasks/system-design/human-assignee.md). See scenario inputs above.

## Results

```json
[
  {
    "id": "solo",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "5e5b943db05196b8fa268f96e41946f700d7eb115cd0949e743cd37213482cf2",
    "observed": "Solo desktop topbar omitted the person-plus trigger and its cluster space after a successful roster response; desktop and phone Office omitted the Assigned to row and trigger while the agent Assignee control remained visible. Component tests passed 23/23 and auth tests passed 4 desktop + 4 phone; disabled-auth Chromium regression passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-gate.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-solo-topbar.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-solo.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-solo-office.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt": "b13751001798f505f575b63f04cb88f85a4bd04798da4ed9c92b4e3589a7f02f",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt": "9dd795dc76cc1846e643a4bba5fc4d9616a48781608f049f8d8c4cc02c4e02d8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-gate.txt": "ddef19eb2c6adf7bc20e582c6552d8cc5cc48b82b24b79f624c57932fd00b190",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt": "00d2808e7dbf55d2e22215dabe0c4a09257c4dfec16dd8e698b1800e6b08cc97",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-solo-topbar.png": "7a85ce62c33ea0c71dbab4ddafbf049e8e7f4738a0b28ff64bd2b7612b381f4c",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-solo.png": "eead84a7af00dd572008045cbc2917b9fb9df5b0d9453d7816adcf01faf779b4",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-solo-office.png": "1d18f82d9495ad4ffd9961bef353795b8b000737b5bb317c161ccd47b70cf89a"
    },
    "verdict": "pass",
    "review": {
      "desktop/solo": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-solo-topbar.png",
        "simplicity_verdict": "pass",
        "simplicity": "Solo task omits the assignee control and its gap; topbar metrics stay adjacent to task tools.",
        "visual_verdict": "pass",
        "visual": "Topbar remains balanced with no empty assignee slot, stray tab stop, or clipping."
      },
      "desktop/office-solo": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-solo.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office omits both the Assigned to label and picker so no spacer or dead row remains; agent Assignee stays usable.",
        "visual_verdict": "pass",
        "visual": "Properties rows close up with consistent alignment and borders."
      },
      "phone/solo": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-solo-office.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone Office omits the human row entirely while the agent assignee and neighboring rows remain tappable.",
        "visual_verdict": "pass",
        "visual": "Properties rows remain aligned and readable at 393px with no empty row or clipped control."
      }
    }
  },
  {
    "id": "team",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "5e5b943db05196b8fa268f96e41946f700d7eb115cd0949e743cd37213482cf2",
    "observed": "With a peer granted access, the roster returned owner and peer only; desktop showed a person-plus icon and tooltip for unassigned, a searchable menu with Unassigned, one Assign to me, and Bruno Costa once, assigned self and then selected Bruno by keyboard, and reload persisted owner BC avatar. Office desktop and phone text triggers matched the persisted owner; phone touch targets measured at least 44px and reload persisted Bruno.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-unassigned.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-menu.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-self.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-assigned.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-team.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-office.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-menu.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-assigned.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt": "b13751001798f505f575b63f04cb88f85a4bd04798da4ed9c92b4e3589a7f02f",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt": "9dd795dc76cc1846e643a4bba5fc4d9616a48781608f049f8d8c4cc02c4e02d8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt": "00d2808e7dbf55d2e22215dabe0c4a09257c4dfec16dd8e698b1800e6b08cc97",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-unassigned.png": "f3fbfed3b970150cf6972b283f29085552ab1d76d313e003e153f3d8809d8537",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-menu.png": "dac50249e1a5f6cc6e9e24b7b130ebeb14267c36e2f45cfb368e44ee71a3680c",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-self.png": "31e8dc4eb3c42837b5f7b07ef8d65d63df4075c2040197d4bd62485a3e79af29",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-assigned.png": "c09d49cd338bc2b1ca3d744156f44228a243e2467b7d107e2efa764742630ba2",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-team.png": "b7277c754ced0379742d7491051bcca1f6a3f5e555158a8dddd8145bb5d0d5eb",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-office.png": "b2bffedd56033473401326979311c06755f720abb483bd22c010bf654a58a07c",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-menu.png": "438ec0217c1cce35f9823a738fbb64adc6852b3b0d4c2b5b7de071d64e0ea56e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-assigned.png": "16b9d63f01bb08574fb37f5a0f57d5bb1d0ea69e86918a0359733950e43757be"
    },
    "verdict": "pass",
    "review": {
      "desktop/icon": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-unassigned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unassigned team task shows one person-plus trigger whose next action opens the searchable menu.",
        "visual_verdict": "pass",
        "visual": "Compact icon aligns with adjacent topbar actions and its Unassigned tooltip is clear without crowding."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Menu offers Unassigned, one Assign to me with the viewer name searchable, and each colleague once.",
        "visual_verdict": "pass",
        "visual": "Popover is fully visible with a clear selected state, readable rows, and no tooltip overlap."
      },
      "desktop/avatar": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-team-assigned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Assigned state collapses to the owner initials avatar; accessible name and tooltip expose Bruno Costa.",
        "visual_verdict": "pass",
        "visual": "BC avatar matches the persisted owner and sits naturally beside neighboring topbar controls."
      },
      "desktop/office-team": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-office-team.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office keeps one Assigned to row with a text trigger reading Bruno Costa and removes the separate shortcut.",
        "visual_verdict": "pass",
        "visual": "Row aligns with Assignee and Priority columns and the selected name fits without clipping."
      },
      "phone/team": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-assigned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone Office shows the selected owner Bruno Costa in the row after touch assignment and reload.",
        "visual_verdict": "pass",
        "visual": "Touch target is at least 44px, text fits cleanly with ellipsis, and the properties panel stays readable; the pre-existing squeezed left detail column at phone width is unchanged."
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-team-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch menu exposes Unassigned, Assign to me, and Bruno Costa once with a search field and large rows.",
        "visual_verdict": "pass",
        "visual": "Menu fits within the viewport, options are readable and touch-sized, and the selected row state is clear."
      }
    }
  },
  {
    "id": "clear",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "5e5b943db05196b8fa268f96e41946f700d7eb115cd0949e743cd37213482cf2",
    "observed": "After removing the assigned peer from the workspace, desktop and phone Office kept the former owner readable by saved ID, truncated cleanly on phone, with Unassigned available. Clearing sent an empty assignee, removed the control and row, restored focus to an adjacent usable control, persisted an empty assignee, and reload kept the solo layout.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-former-owner.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-former-owner.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-cleared.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-cleared.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt": "b13751001798f505f575b63f04cb88f85a4bd04798da4ed9c92b4e3589a7f02f",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt": "9dd795dc76cc1846e643a4bba5fc4d9616a48781608f049f8d8c4cc02c4e02d8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt": "00d2808e7dbf55d2e22215dabe0c4a09257c4dfec16dd8e698b1800e6b08cc97",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-former-owner.png": "f48e54428efe57668c0d200ffdfce0a1b7706eda76510b280a7e6c8fc0bc6edc",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-former-owner.png": "c6c98d70d622770e58996e72acca6593e44242d9b797c8f9a18e572ebb93e964",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-cleared.png": "21b9f1b6e517edd0812e382538a1166ac2afed9a6fc4e23f66587c50b4a50334",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-cleared.png": "1d18f82d9495ad4ffd9961bef353795b8b000737b5bb317c161ccd47b70cf89a"
    },
    "verdict": "pass",
    "review": {
      "desktop/former": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-former-owner.png",
        "simplicity_verdict": "pass",
        "simplicity": "Saved owner remains visible as the topbar avatar trigger and stays clearable after losing workspace access.",
        "visual_verdict": "pass",
        "visual": "Compact avatar keeps topbar density without clipping, and the saved owner ID remains in the accessible name."
      },
      "phone/former": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-former-owner.png",
        "simplicity_verdict": "pass",
        "simplicity": "Former owner ID remains readable in the Office row with Unassigned available to clear it.",
        "visual_verdict": "pass",
        "visual": "Long saved ID truncates with ellipsis inside the trigger and stays within the panel and viewport bounds."
      },
      "desktop/cleared": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing removes the picker and its wrapper space and returns focus to an adjacent stable topbar control.",
        "visual_verdict": "pass",
        "visual": "Topbar returns to the solo layout with no empty gap, stray focus ring, or misalignment."
      },
      "phone/cleared": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing removes the Office row and returns focus to a usable neighboring control while agent Assignee remains.",
        "visual_verdict": "pass",
        "visual": "Properties rows close up cleanly without a blank spacer and remain aligned and readable."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "5e5b943db05196b8fa268f96e41946f700d7eb115cd0949e743cd37213482cf2",
    "observed": "Held and failed roster reads kept saved owners readable and clearable with no stale choices, including viewer-owned tasks: desktop kept the AF avatar and Ana Ferreira accessible name instead of showing Unassigned, and Office kept the Ana Ferreira text trigger on desktop and phone. Reopening refetched successfully, rejected saves showed the server error toast and restored the saved owner while refreshing candidates, and retry after removing the failure assigned Ana with reload persistence on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-typecheck-lint.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/docs-and-diff-checks.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-loading.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-error.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-rejected.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-retry.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-loading.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-error.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-rejected.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-retry.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-self-loading.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-self-error.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-self-loading.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-self-error.png",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-adjacent-tests.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-desktop.txt": "b13751001798f505f575b63f04cb88f85a4bd04798da4ed9c92b4e3589a7f02f",
      "/root/.cache/kdev-control/runs/solo-task-assignment/e2e-auth-mobile.txt": "9dd795dc76cc1846e643a4bba5fc4d9616a48781608f049f8d8c4cc02c4e02d8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-component-tests.txt": "00d2808e7dbf55d2e22215dabe0c4a09257c4dfec16dd8e698b1800e6b08cc97",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-typecheck-lint.txt": "b8750bae747cd77305de5576e6745a0560fcb1a547f49c9ac38e7545baf18663",
      "/root/.cache/kdev-control/runs/solo-task-assignment/docs-and-diff-checks.txt": "4d262146eb43aa5ef9a93bc17fbab966aec50228d4f2b98b184f9390d5b71c5b",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-loading.png": "f48e54428efe57668c0d200ffdfce0a1b7706eda76510b280a7e6c8fc0bc6edc",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-error.png": "bb28a83a85ff2919e8fd03c73eda13e9774c9d66834327be613a9ff62b881267",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-rejected.png": "4fc45a6d6d9a2c739d8a4157478342d8b291bba908395720bc2b6a96fa1910dd",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-retry.png": "31e8dc4eb3c42837b5f7b07ef8d65d63df4075c2040197d4bd62485a3e79af29",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-loading.png": "c6c98d70d622770e58996e72acca6593e44242d9b797c8f9a18e572ebb93e964",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-error.png": "85bb6223708ac75bbf269082cc0a65c04b5bc517a6ffea988ef5ba3f1f1a4d5e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-rejected.png": "12ab2f52577615f5b5e028a9972529fbbbfae331c24dc4693b86e71c3f9cd9a7",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-retry.png": "11c7a8ccb2eb1f15c3644de9fce4c37564d05e716ddc3b8f34e25cd5d1144450",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-self-loading.png": "bd2d855af5f801f6921611e253fdd32c8d7a61de152c2f7f37b9bd045aec02f3",
      "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-self-error.png": "bd2d855af5f801f6921611e253fdd32c8d7a61de152c2f7f37b9bd045aec02f3",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-self-loading.png": "11c7a8ccb2eb1f15c3644de9fce4c37564d05e716ddc3b8f34e25cd5d1144450",
      "/root/.cache/kdev-control/runs/solo-task-assignment/phone-self-error.png": "27235c844b2e9a355b490a0187e207bbba9e624ba5d755d1ac98b1b078faacfc",
      "/root/.cache/kdev-control/runs/solo-task-assignment/web-adjacent-tests.txt": "ed50b4de8cc32b1e316a6fa35be5906849bf68247f6709501eaedd58e6bd3ced"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending roster preserves the saved owner trigger; for a viewer-owned task the AF avatar and clearable self choice stay visible with no Unassigned flash.",
        "visual_verdict": "pass",
        "visual": "Owner avatar remains stable in the topbar while loading, with no skeleton or layout shift."
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed read keeps the saved owner trigger and clearing path; a viewer-owned task retains the AF avatar and only Ana Ferreira plus Unassigned options.",
        "visual_verdict": "pass",
        "visual": "Topbar remains unchanged and readable with no error layout shift or clipped control."
      },
      "phone/loading": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending phone Office roster shows the saved owner rather than hiding it or offering stale choices; a viewer-owned task keeps Ana Ferreira visible.",
        "visual_verdict": "pass",
        "visual": "Office row remains in place with the saved ID truncated cleanly and the touch trigger intact."
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed phone Office read keeps the saved owner and clearing path; a viewer-owned task keeps Ana Ferreira instead of Unassigned with no stale candidates.",
        "visual_verdict": "pass",
        "visual": "Row layout stays stable with readable truncation and touch-sized controls."
      },
      "desktop/retry": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/desktop-recovery-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rejected save surfaced the toast, restored Bruno, and retry after restoring service updated to Ana with reload persistence.",
        "visual_verdict": "pass",
        "visual": "Topbar shows the AF avatar cleanly after retry; the error toast is fully visible in the rejected-state capture."
      },
      "phone/retry": {
        "capture": "/root/.cache/kdev-control/runs/solo-task-assignment/phone-recovery-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry after restoring service updates the Office row to Ana Ferreira and reload keeps the new owner.",
        "visual_verdict": "pass",
        "visual": "Text trigger reads Ana Ferreira cleanly within the panel with the touch size preserved."
      }
    }
  }
]
```
