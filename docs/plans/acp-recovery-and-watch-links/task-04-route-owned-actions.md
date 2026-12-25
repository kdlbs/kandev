---
id: "04-route-owned-actions"
specification_version: 1
title: Let the route own its recovery actions
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-002
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.3
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Let the route own its recovery actions

## Summary

While a dynamic route waits for a decision, the recovery card still offers Resume
and Start fresh session, which the backend rejects. Offer only accepted actions.

## In scope

Add one module in `apps/web/lib/` that decides notice visibility and whether the
route owns a recovery action. Use it in `DynamicRouteRecovery`, on every return
path of `useRecoveryChoices`, and in the stopped banner.

| Route state | Resume, fresh start, new branch, runtime retry | Continue from history |
| --- | --- | --- |
| action_required | Omit | Keep |
| waiting, waiting_for_reset, retry_wait | Omit | Omit |
| retrying, starting, active, empty, unknown | Keep | Keep |

Without a `route_generation` the notice is hidden, so keep every action.

## Out of scope

The backend route gate, route actions, new copy, layout, managed clone
relocation, connection retry and the New session dialog.

## Acceptance

1. Each state in the table offers exactly the listed actions in the card and the stopped banner, including the inspection-busy and authentication paths.
2. Cause, details, authentication help and read-only restore remain. Starting a different session remains possible.
3. Actions return when the route becomes active, without a reload. Sessions without a route are unchanged.
4. Desktop and phone keep the route controls reachable with no horizontal overflow.

## ASCII UI preview

UI-01 and UI-02 from the [plan](plan.md#ascii-ui-preview), after the change.

```text
UI-01 desktop
+--------------------------------------------------------------------+
| ! This route needs a recovery action.                              |
|   <reason>                     [Retry now] [Skip now] [Stop]       |
+--------------------------------------------------------------------+
| ! Session recovery failed                                          |
|   <cause>                                                          |
|   > Technical details                                              |
+--------------------------------------------------------------------+

UI-02 phone
+------------------------------+
| ! This route needs a         |
|   recovery action.           |
|   <reason>                   |
| [Retry now] [Skip now]       |
| [Stop]                       |
+------------------------------+
| ! Session recovery failed    |
|   <cause>                    |
|   > Technical details        |
+------------------------------+
```

Required: route notice first, cause and details kept, rejected actions absent.
Read-only restore and eligible Continue from history stay in the card. Wording
and spacing are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/agents/system-design/session-recovery-guidance.md",
    "apps/web/lib/dynamic-route-recovery.ts",
    "apps/web/lib/dynamic-route-recovery.test.ts",
    "apps/web/components/task/chat/dynamic-route-recovery.tsx",
    "apps/web/components/task/chat/session-recovery-model.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/session-recovery-model.test.ts",
    "apps/web/components/task/chat/session-stopped-banner.tsx",
    "apps/web/components/task/chat/session-stopped-banner.test.tsx",
    "apps/web/components/task/preview-plan-recovery.tsx",
    "apps/web/components/task/preview-plan-recovery.test.tsx",
    "apps/web/e2e/helpers/dynamic-unclassified-fallback.ts",
    "apps/web/e2e/tests/session/dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-unclassified-fallback.spec.ts"
  ],
  "scenarios": [
    {
      "id": "state-matrix",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2"
      ],
      "owner": "04-route-owned-actions",
      "setup": "Every route state, with and without a generation.",
      "action": "Ask the shared module about each recovery action.",
      "expected": "Results match the table in scope.",
      "check": "Table test in lib/dynamic-route-recovery.test.ts",
      "surfaces": []
    },
    {
      "id": "surface-choices",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.3"
      ],
      "owner": "04-route-owned-actions",
      "setup": "A failed session in the store with action_required, including inspection-busy, authentication, recovery-error and history cases.",
      "action": "Read the choices from the card hook and the stopped banner, then set the route active.",
      "expected": "Rejected actions are absent, restore and history follow the table, and the actions return after the update.",
      "check": "New cases in session-recovery-model.test.ts and session-stopped-banner.test.tsx",
      "surfaces": []
    },
    {
      "id": "rendered-route",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.3"
      ],
      "owner": "04-route-owned-actions",
      "setup": "The existing dynamic fallback fixture fails into action_required.",
      "action": "Open the task on desktop and phone, check the recovery region, then use Retry now.",
      "expected": "Route controls are visible and usable. No Resume or Start fresh session control is present. The successful retry restores the composer. The phone page has no horizontal overflow.",
      "check": "Assertions in both dynamic-unclassified-fallback specs through the shared helper",
      "surfaces": [
        "desktop",
        "mobile"
      ]
    }
  ]
}
```

## Verification

Observe the hook regressions fail first. Also run the desktop browser assertion
before the fix. If the fixture does not render the recovery card, seed the
failure so that it does; an absent card cannot prove this fix.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/preview-plan-recovery.test.tsx lib/dynamic-route-recovery.test.ts components/task/chat/dynamic-route-recovery.test.tsx components/task/chat/session-recovery-model.test.ts components/task/chat/session-recovery-choice-kinds.test.ts components/task/chat/session-stopped-banner.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run tests/session/dynamic-unclassified-fallback.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-dynamic-unclassified-fallback.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/lib/dynamic-route-recovery.ts` (new) and its test
- `apps/web/components/task/chat/dynamic-route-recovery.tsx`
- `apps/web/components/task/preview-plan-recovery.tsx` and its test
- `apps/web/components/task/chat/session-recovery-model.ts` and its test
- `apps/web/components/task/chat/session-recovery-card.tsx`
- `apps/web/components/task/chat/session-stopped-banner.tsx` and its test
- `apps/web/e2e/helpers/dynamic-unclassified-fallback.ts`
- `apps/web/e2e/tests/session/dynamic-unclassified-fallback.spec.ts`
- `apps/web/e2e/tests/session/mobile-dynamic-unclassified-fallback.spec.ts`

## Dependencies

None.

## Risks

Hiding too much could strand a session. Keep `retrying` and unknown states
permissive; the backend gate stays authoritative.

## Parallelism

Independent of the other tasks. Run in order in the shared session.

## Inputs

Use the design section "Recovery actions while a route is pending". Follow
`/mobile-parity`; the nearest phone exemplar is the existing inline composer
recovery region, which keeps its scroll owner and touch targets.

## Results

```json
[
  {
    "id": "state-matrix",
    "attempt": 1,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "c8eae35edf9817394a5760c93a0542f31972753b61f119a2b6779501af4d18ac",
    "observed": "Every state matched the table, including missing generations.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web.log": "ef5c7a970364bfc2eee35f25d9b9df8390ceee39fd3101fb235f808eb426abe6"
    },
    "verdict": "pass"
  },
  {
    "id": "surface-choices",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "Rejected actions were present in the card and the stopped banner.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Filter the final choices through the shared route rule.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt": "d7f07b67f7adb5a138e3a4f2e1cbe42c3ef6154fcd2f225fab126da105b7e543"
    }
  },
  {
    "id": "surface-choices",
    "attempt": 2,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "c8eae35edf9817394a5760c93a0542f31972753b61f119a2b6779501af4d18ac",
    "observed": "Rejected actions were absent on every path and returned when the route became active.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web.log": "ef5c7a970364bfc2eee35f25d9b9df8390ceee39fd3101fb235f808eb426abe6"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  },
  {
    "id": "rendered-route",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "The browser found Resume session next to the route notice.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/route-desktop-red.log"
    ],
    "verdict": "fail",
    "resolution": "Applied the route rule. A later capture showed an empty card footer, which is now hidden.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/route-desktop-red.log": "1207bbf03081a517c816d2bc932cb6e360702fd3f90c9f884ce420b316453c34"
    }
  },
  {
    "id": "rendered-route",
    "attempt": 2,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "c8eae35edf9817394a5760c93a0542f31972753b61f119a2b6779501af4d18ac",
    "observed": "Only the route controls were offered. Retry restored the composer. The phone page had no horizontal overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-route-desktop-2.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-route-mobile-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/dynamic-unclassified-fallback--route-recovery-desktop.png": "81cc51932cd57ffaf38e72446b1de82e3185e9400cf198ef880055e8f2482683",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/mobile-dynamic-unclassified-fallback--route-recovery-mobile.png": "828bc9260cb15729860741bce431eff001b61087a54da46ff91451183ce1ba8a",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-route-desktop-2.log": "3ef001048fd3c26d2afb907632f629eae4cd39b48fbc957dec73829222a9ed51",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-route-mobile-2.log": "87b72580f24c8c69ead33828dad6294f814fdce90afd541f1a7b1aac706b76e6"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/dynamic-unclassified-fallback--route-recovery-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One set of accepted controls remains.",
        "visual_verdict": "pass",
        "visual": "The card shows the cause with no empty footer."
      },
      "mobile": {
        "capture": "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/mobile-dynamic-unclassified-fallback--route-recovery-mobile.png",
        "simplicity_verdict": "pass",
        "simplicity": "One set of accepted controls remains above the cause.",
        "visual_verdict": "pass",
        "visual": "Buttons and text fit the width without clipping."
      }
    }
  },
  {
    "id": "surface-choices",
    "attempt": 3,
    "revision": "aef2dbd4da before the review fix",
    "digest": "Historical failing run before the review fix, input snapshot unavailable",
    "observed": "The preview Plan tab hid Resume but offered no route controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Render the route notice in the Plan tab recovery region.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt": "57250e29974de546e30882c9fffbd56cf2d5fb1938af2848f4581f6ef1c3b296"
    }
  },
  {
    "id": "surface-choices",
    "attempt": 4,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "c8eae35edf9817394a5760c93a0542f31972753b61f119a2b6779501af4d18ac",
    "observed": "The Plan tab offered the route controls, and nothing when no recovery was pending.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/web-2.log": "6a54766f94ca88c247bbf612f2c9c806975dfa8cf0d00057c06c3bfddddc2b2a"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  }
]
```
