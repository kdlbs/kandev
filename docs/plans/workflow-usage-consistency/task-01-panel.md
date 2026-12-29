---
id: "01-panel"
specification_version: 1
title: "Open Workflow usage from task navigation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.1
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 01-panel: Open Workflow usage from task navigation

## Summary

Add the existing singleton panel action beside Plan and preserve a phone Usage entry even before any measurements exist. Extend the existing rendered panel tests for close/reopen, focus and empty-state access.

## In scope

The boundary and scenarios below, plus corresponding localization and focused tests.

## Out of scope

Historical import, native ledger repair, live user installations and unrelated settings.

## Acceptance

- All owned scenarios pass against current source and linked contracts.
- No duplicated usage, implicit opt-in migration or unsafe scope expansion.
- Visible outcomes use shared data and accessible desktop/phone surfaces.

## ASCII UI preview

UI-01: Desktop plus menu and panel (AC .1)
```text
[Conversation] [Workflow usage] [+]
                              Plan
                              Workflow usage
                              ...
```
Workflow usage remains selectable when already open: focus one panel. It also
opens an empty report. Place it next to Plan; spacing and icons are illustrative.

UI-02: Desktop saved usage states (AC .3-.6)
```text
Conversation | Workflow                  [Close]
Est. cost $1.22       Tokens 1.2M         Saved
Analysis             $1.22
Unattributed         $0.00
[Full breakdown]

Live estimate $1.30   Saving...
Last saved $1.22      Waiting for publication
Last saved $1.22      Could not update [Retry]
Live estimate $1.30   Tracking off; not saved
No measurement       Unavailable
Measured zero        $0.00
```
Alternative states, not simultaneous rows. Keep source/coverage visible; an
unknown step is not zero. Partial known totals retain the existing partial marker.

UI-03: Phone entry and full-height report (AC .1, .5)
```text
Task actions
[Usage]
  Conversation | Workflow
  [Full breakdown]

[Back] Workflow usage
Whole task, all time
Est. cost       $1.22
Tokens          1.2M
Agent time      3m 36s
Turns           3
Analysis        $1.22
Unattributed    $0.00
```
Reuse PhoneTaskNavigation, Usage drawer and MobileWorkflowUsage. Keep the header
fixed, body as the single vertical scroll owner, safe-area clearance and 44px
touch actions. Close the entry drawer before opening the full-height view.
Empty, preparing, partial and retry states use the same hierarchy. Returning to
desktop preserves its layout. These structural choices are required; copy and
amounts are illustrative and must be localized.

Full combined preview: [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
    "apps/web/components/task/dockview-header-actions.tsx",
    "apps/web/components/task/dockview-add-panel-items.tsx",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/web/components/task/mobile/phone-task-navigation.tsx",
    "apps/web/components/task/usage/mobile-workflow-usage.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/native-workflow-usage-fixture.ts"
  ],
  "scenarios": [
    {
      "id": "panel-entry",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.1"
      ],
      "owner": "01-panel",
      "setup": "Task with and without usage; another dock group",
      "action": "Open plus menu by keyboard, select Workflow usage twice, close and reopen; use phone Usage and Full breakdown",
      "expected": "One focused correct-task panel; empty state reachable; focus/back restored; no overflow",
      "check": "Existing workflow-usage-panel desktop and mobile specs plus UI review",
      "surfaces": [
        "desktop/plus-menu",
        "desktop/panel-empty",
        "phone/usage-drawer",
        "phone/full-breakdown"
      ]
    }
  ]
}
```

## Verification

Run from core root. In a fresh workspace install dependencies once with
`(cd apps && pnpm install --frozen-lockfile)`. Managed E2E must rebuild affected
inputs; do not reuse stale binaries. Use synthetic data, private provider homes,
loopback services and disposable PostgreSQL, never a production DSN. Repeat
storage cases with KANDEV_TEST_POSTGRES_DSN set to that disposable database;
a skipped PostgreSQL case is not passing proof. Read scoped instructions and
TDD test-value gate before extending tests. Newly named tests below are planned,
not existing proof. Existing tests should be extended where sufficient.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run -- --project=chromium e2e/tests/chat/workflow-usage-panel.spec.ts)
(cd apps/web && pnpm e2e:run -- --project=mobile-chrome e2e/tests/chat/mobile-workflow-usage-panel.spec.ts)
git diff --check
```

The most consequential failure is overlapping native and plugin usage appearing
twice after a concurrent refresh/restart. The selected-usage and installed-flow
fixtures must assert independent readback, not merely a successful response.
Also inspect source eligibility and opt-out side effects. Keep every failure,
record exact commands, test counts, dirty revisions and capture hashes. Run
focused changed-file formatting/lint and the applicable type/build checks before
handoff. Broad CI is supplementary; no required local scenario is deferred.

## Files likely touched

- `apps/web/components/task/dockview-add-panel-items.tsx`
- `apps/web/lib/state/dockview-extra-panel-actions.ts`
- `apps/web/components/task/mobile/phone-task-navigation.tsx`
- `apps/web/components/task/usage/mobile-workflow-usage.tsx`
- `apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts`

## Dependencies

None; independent implementation may start after explicit authorization.

## Risks

Canonical publication can lag admission. Preserve source/coverage instead of
filling gaps with zero. Plugin and core ship separately; exact package proof is
required and missing local prerequisites block affected verification.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/costs/requirements/workflow-usage-consistency.md),
[design](../../specs/costs/system-design/workflow-usage-consistency.md), existing
usage tests and the scenario source list. Add newly discovered inputs before
recording proof. No subagents authorized.

## Results

Two desktop and one phone Chromium tests passed. Desktop verified keyboard entry, focus return, placement in another dock group, repeated selection, and the empty report on an archived task with zero sessions. Phone verified the drawer, full-height view, tap targets, containment and Back. Earlier fixture attempts used unstable group locators and allowed the task page to attempt session creation. The final candidate used a stable group position and an archived task for the empty case.

```json
[
  {
    "id": "panel-entry",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5-dirty",
    "digest": "d2f5c8bd5b67d39a2f947a6bc89051fe60e9759f1b9772eeffe9209304e034b4",
    "observed": "2026-12-29T12:04:52Z",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/chromium-dock-archive.log",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-panel-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/chromium-dock-archive.log": "c6c8306c1e78cc5ff259a3e5736c5a25e48e21b8aa115db14f2f76564676236e",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-panel-final.log": "415fe391474495becea544108e2d5e3e76a00031bed6480e63b580bcc120e97d",
      "apps/web/.pr-assets/workflow-usage-panel--workflow-usage-plus-menu.png": "0675062744b9a785a103ad33b53dcf5719b617cc1cebf8906875631fe072ad9c",
      "apps/web/.pr-assets/workflow-usage-panel--workflow-usage-panel-empty.png": "69a2161b03a0e3a4a9e1decfce5841b0daedf75660dd0b4398a21c4e471be9da",
      "apps/web/.pr-assets-history/run.7JKyWIf4/assets/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png": "4b3d261297615a2fe56d3dbd845c4ce1394e58bf816e187e31ca437b58d786ea",
      "apps/web/.pr-assets-history/run.7JKyWIf4/assets/mobile-workflow-usage-panel--workflow-usage-phone-panel.png": "9ed8c7b31dd6a11c5640af20916dca162f69b212d36dab6b26b0c10fbd2894b8"
    },
    "review": {
      "desktop/plus-menu": {
        "capture": "apps/web/.pr-assets/workflow-usage-panel--workflow-usage-plus-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing plus menu opens one report from either tab group and restores keyboard focus when dismissed.",
        "visual_verdict": "pass",
        "visual": "The menu row is readable, uses the chart icon and sits immediately after Plan."
      },
      "desktop/panel-empty": {
        "capture": "apps/web/.pr-assets/workflow-usage-panel--workflow-usage-panel-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same menu opens a report on a task verified to have zero sessions.",
        "visual_verdict": "pass",
        "visual": "The no-work message fits inside the panel and the plus button retains its focus outline."
      },
      "phone/usage-drawer": {
        "capture": "apps/web/.pr-assets-history/run.7JKyWIf4/assets/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage opens from task navigation and Full breakdown is available in the existing drawer.",
        "visual_verdict": "pass",
        "visual": "The totals and Full breakdown action fit the phone viewport."
      },
      "phone/full-breakdown": {
        "capture": "apps/web/.pr-assets-history/run.7JKyWIf4/assets/mobile-workflow-usage-panel--workflow-usage-phone-panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full view keeps a single Back action and the existing step controls.",
        "visual_verdict": "pass",
        "visual": "The captured breakdown fits the viewport and the test checks touch target size and containment."
      }
    }
  },
  {
    "id": "panel-entry",
    "attempt": 2,
    "revision": "f4b8de6b47f946697e6b02c4304c416ab3048dc2",
    "digest": "288b2de6dd6a2bb59fe6a0862587b493cbed4a71ffb60eefbedc510f935e8b33",
    "observed": "2026-12-29T13:52:01Z",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/desktop-merged.log",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-merged.log"
    ],
    "sha256": {
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/desktop-merged.log": "eb67b29eb00f7b53237b6c0a012ca62e8098e2150e2296ffe07f02b1c4ad1578",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-merged.log": "93411979dd523b2da6f019bc017a0bbb2b644d16ee26d764429045992dd62aad",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/workflow-usage-panel--workflow-usage-plus-menu.png": "3803bb37268dd90bbd71ee188c3242d2a92e638eaa1a42acbae5b1682d4d2448",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/workflow-usage-panel--workflow-usage-panel-empty.png": "69a2161b03a0e3a4a9e1decfce5841b0daedf75660dd0b4398a21c4e471be9da",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png": "4b3d261297615a2fe56d3dbd845c4ce1394e58bf816e187e31ca437b58d786ea",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/mobile-workflow-usage-panel--workflow-usage-phone-panel.png": "1ff75e9d63f9d0acc38d093974fb68af1e9e66db94c950ab96dcb905cda76229"
    },
    "review": {
      "desktop/plus-menu": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/workflow-usage-panel--workflow-usage-plus-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing plus menu opens one report from either tab group and restores keyboard focus when dismissed.",
        "visual_verdict": "pass",
        "visual": "The menu row is readable, uses the chart icon and sits immediately after Plan."
      },
      "desktop/panel-empty": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/workflow-usage-panel--workflow-usage-panel-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same menu opens a report on a task verified to have zero sessions.",
        "visual_verdict": "pass",
        "visual": "The no-work message fits inside the panel and the plus button retains its focus outline."
      },
      "phone/usage-drawer": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage opens from task navigation and Full breakdown is available in the existing drawer.",
        "visual_verdict": "pass",
        "visual": "The totals and Full breakdown action fit the phone viewport."
      },
      "phone/full-breakdown": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/merged/mobile-workflow-usage-panel--workflow-usage-phone-panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full view keeps a single Back action and the existing step controls.",
        "visual_verdict": "pass",
        "visual": "The captured breakdown fits the viewport and the test checks touch target size and containment."
      }
    },
    "resolution": "Rerun after shared usage views changed and main was merged."
  },
  {
    "id": "panel-entry",
    "attempt": 3,
    "revision": "00641867311b6d83c7f43831ad1a26bd5cea8b55-dirty",
    "digest": "91f250de660bf98d7fdca89150a0bf622f644f3fc1790bdd508a3a0727cdf097",
    "observed": "2026-12-29T15:09:57Z",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/desktop-review.log",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-review.log"
    ],
    "sha256": {
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/desktop-review.log": "bbdba74121d10659c7f31dcd8935d70d288eef6e0f360550989619b8276b18ce",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/phone-review.log": "f8e37a1660f129e705a94e02d7a46f20e919be19786b930ddb0e1d9e5a21a109",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/workflow-usage-panel--workflow-usage-plus-menu.png": "3803bb37268dd90bbd71ee188c3242d2a92e638eaa1a42acbae5b1682d4d2448",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/workflow-usage-panel--workflow-usage-panel-empty.png": "69a2161b03a0e3a4a9e1decfce5841b0daedf75660dd0b4398a21c4e471be9da",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png": "4b3d261297615a2fe56d3dbd845c4ce1394e58bf816e187e31ca437b58d786ea",
      "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/mobile-workflow-usage-panel--workflow-usage-phone-panel.png": "4fe5d3cace7af2d44121d3190763d0bee8879851b451ed1022306ac487c767e5"
    },
    "review": {
      "desktop/plus-menu": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/workflow-usage-panel--workflow-usage-plus-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing plus menu opens one report from either tab group and restores keyboard focus when dismissed.",
        "visual_verdict": "pass",
        "visual": "The menu row is readable, uses the chart icon and sits immediately after Plan."
      },
      "desktop/panel-empty": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/workflow-usage-panel--workflow-usage-panel-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same menu opens a report on a task verified to have zero sessions.",
        "visual_verdict": "pass",
        "visual": "The no-work message fits inside the panel and the plus button retains its focus outline."
      },
      "phone/usage-drawer": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/mobile-workflow-usage-panel--workflow-usage-phone-drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage opens from task navigation and Full breakdown is available in the existing drawer.",
        "visual_verdict": "pass",
        "visual": "The totals and Full breakdown action fit the phone viewport."
      },
      "phone/full-breakdown": {
        "capture": "apps/web/.pr-assets-history/workflow-usage-panel-proof/review/mobile-workflow-usage-panel--workflow-usage-phone-panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full view keeps a single Back action and the existing step controls.",
        "visual_verdict": "pass",
        "visual": "The captured breakdown fits the viewport and the test checks touch target size and containment."
      }
    },
    "resolution": "PR review follow-up changed the phone task navigation. Panel specs passed again on rebuilt desktop and phone, and the new captures were reviewed."
  }
]
```

Review follow-up on 2026-12-29: the phone menu now offers Usage for a task with no
session. `mobile-workflow-usage-panel.spec.ts` covers an archived task with zero
sessions on a phone, and it passed with the other phone usage specs.
