---
id: "03-feedback"
specification_version: 1
title: "Show progress and recover in place"
status: done
wave: 3
depends_on: ["02-ownership"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
---

# Task 03: Show progress and recover in place

## Summary

Share pending state and localized recovery across session tabs, dropdown, preview and phone. Reconcile lost replies and bind Retry to the original action and eligible session.

## In scope

Use all supported locales. Keep inline and toast feedback consistent, exercise desktop menus and phone sessions, and preserve selection and restart exclusions.

## Out of scope

Quick Chat task deletion and unrelated toast redesign.

## Acceptance

- Progress and retry remain accessible after menu closure.
- Reload confirms the requested outcome without duplicate mutation.

## ASCII UI preview

### UI-01 Desktop session actions

From the tab menu, preview or dropdown. Current failure toast and proposed replacement shown in order.

```text
Before   Deleting session failed
         Failed to delete session... (internal error)

Pending  OpenCode   Deleting session...    [Resume disabled]
Failure  OpenCode   Could not confirm shutdown.  [Retry]
Success  Codex      [Actions]
```

### UI-02 Phone sessions

From the Sessions list. Keep the list scrollable and the feedback visible after the action menu closes.

```text
< Sessions
  OpenCode
  Stopping session...

  OpenCode
  Could not confirm shutdown.
  [         Retry          ]

  OpenCode    Stopped   [...]
```

The phone blocks show successive states of one row. Use the same verbs on both surfaces. Stop retains the row, delete selects the surviving session or existing empty view. During reconnect show "Checking session status..." with Refresh if offline. Use polite announcements, keyboard access and a full-width touch action. Keep other rows interactive.

[Full preview](plan.md#ascii-ui-preview) covers .1 through .5.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/mobile/mobile-sessions-section-shutdown.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/mobile/session-actions-menu.tsx",
    "apps/web/components/task/preview-session-tab-menu.tsx",
    "apps/web/components/task/session-shutdown-feedback.tsx",
    "apps/web/components/task/session-tab-menu.test.tsx",
    "apps/web/components/task/session-tab-menu.tsx",
    "apps/web/components/task/session-tab-visibility.ts",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/toast-provider.test.tsx",
    "apps/web/components/toast-provider.tsx",
    "apps/web/components/task/sessions-dropdown.test.ts",
    "apps/web/components/task/sessions-dropdown.tsx",
    "apps/web/components/task/use-session-tab-delete.test.ts",
    "apps/web/components/task/use-session-tab-delete.ts",
    "apps/web/e2e/helpers/session-removal.ts",
    "apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts",
    "apps/web/e2e/tests/task/session-shutdown.spec.ts",
    "apps/web/hooks/domains/session/session-shutdown-controller.ts",
    "apps/web/hooks/domains/session/session-shutdown-effects.ts",
    "apps/web/hooks/domains/session/session-shutdown-types.ts",
    "apps/web/hooks/domains/session/use-session-actions.recovery.test.ts",
    "apps/web/hooks/domains/session/use-session-actions.removal-proof.test.ts",
    "apps/web/hooks/domains/session/use-session-actions.restart.test.ts",
    "apps/web/hooks/domains/session/use-session-actions.test.ts",
    "apps/web/hooks/domains/session/use-session-actions.ts",
    "apps/web/hooks/domains/session/use-session-restart.ts",
    "apps/web/lib/session/session-shutdown-state.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "slow-success",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5"
      ],
      "owner": "03-feedback",
      "setup": "Seed two agents and delay real responses via the session-removal helper",
      "action": "Stop one, then delete an eligible agent from the session menu and reload after each",
      "expected": "One request per action, progress without error, history retained on stop, only deleted session disappears and sibling remains usable",
      "check": "slow shutdown in both Playwright specs with before/after screenshots, frame counts and reload readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "retry",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5"
      ],
      "owner": "03-feedback",
      "setup": "Return a recoverable failure for the first stop or delete, keep session live",
      "action": "Close menu, retry via keyboard or touch, dismiss or expire the toast, start a fresh action after refusal, dismiss checking status and use Refresh from the session menu or inline feedback, switch targets and repeat with denied action",
      "expected": "One readable error, safe focus, successful retry on original only, no retry for denial or replacement, fresh eligible actions use current identity after failure, dismissal, expiry or refusal, and checking status keeps read-only Refresh reachable with pending interlocks and no mutation replay",
      "check": "retry original in both specs plus focused unit tests for dismissal, expiry, inline refusal, dismissed checking menu Refresh and unresolved Refresh, with before/after screenshots, frame counts and reload readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "lost-reply",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5"
      ],
      "owner": "03-feedback",
      "setup": "Drop the reply after commit and repeat offline before commit",
      "action": "Reconnect, refresh and check request count plus selection after reload",
      "expected": "No automatic resubmission, no stale tab, unresolved stop stays unconfirmed until authoritative read",
      "check": "reconcile reply in both specs and use-session-actions.test.ts with before/after screenshots, frame counts and reload readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. The scenarios above specify the setup, action, check and observable outcome for each criterion. A timeout could invite a duplicate destructive action. Drop a successful reply and verify one mutation across reconnect. Review both viewports against UI-01 and UI-02 using the [UI review](../../../.agents/skills/qa/references/ui-review.md). Capture pending, failure and refreshed success.

```bash
(cd apps/web && pnpm test hooks/domains/session/use-session-actions.test.ts components/task/mobile/mobile-sessions-section.test.tsx && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/session-shutdown.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-session-shutdown.spec.ts)
```

## Files likely touched

- `apps/web/hooks/domains/session/use-session-actions.ts`
- `apps/web/hooks/domains/session/use-session-actions.test.ts`
- `apps/web/hooks/domains/session/use-session-restart.ts`
- `apps/web/components/task/sessions-dropdown.tsx`
- `apps/web/components/task/session-tab.tsx`
- `apps/web/components/task/preview-session-tab-menu.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.test.tsx`
- `apps/web/e2e/helpers/session-removal.ts`
- `apps/web/e2e/tests/task/session-shutdown.spec.ts`
- `apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

02-ownership

## Risks

A timeout could invite a duplicate destructive action. Drop a successful reply and verify one mutation across reconnect.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/session-shutdown-recovery.md) and [design](../../specs/tasks/system-design/session-shutdown-recovery.md). Extend the listed fixtures and existing regression cases first. Update scenario inputs to match actual changes before recording evidence.

## Results

```json
[
  {
    "id": "slow-success",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "cac55f787cb6518a735a9c091766da217f1ee527f7c5bf7f686b4103314f33be",
    "observed": "Desktop chromium 4-test spec and phone mobile-chrome 5-test spec passed with strict WebSocket assertions. Held real stop/delete requests showed polite pending feedback on only the target, kept menus/rows interactive, completed once with matching request session IDs, retained stop history, removed only the deleted target and selected a usable survivor; reload readback matched backend state. Unit/type/lint/i18n checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "91ca4246bf5be0c6956dd4db7833d4e9f83fee9d5b3405549a69aa8965eb8cd3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "bbfdedba3bfadbd1a6f00bc0ca19372c1d444a65cbeffdbff71a081100014bbd",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "dffcb7511f7f3a4a22dd34f329ea55b27aa5f9cd378958f6a1da8426aff1ae6d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "b60560831212f487586aeaea4b26c66c50cc552ae7158f2fed174291f1ce9d07",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png": "0375d3bde1a0c79f6b1e327862b2c1e256b65152c2ea956b09721df4e5d85245",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png": "758ebb4a5ea57e172cab8742b6bc6d9fd2490c94a865e6143e5d40853fda70a4",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png": "25879a2600d93ad6ef71b55f56a504c06ae14603a59c7a57101d6ac57b3ba6e8",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png": "e05b7b454668bf2dc1075ca1bcb1f04a19cbb869b11fd74762c678ea9bc3b168"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One inline progress/failure line plus one Retry action stays on the target tab without extra modal steps; competing actions are disabled only for that target.",
        "visual_verdict": "pass",
        "visual": "Pending spinner and Stopping session copy sit inline in the tab, failure copy and Retry remain legible without internal error text, and success removes feedback while the surviving conversation stays visible without clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Feedback appears directly under the affected row in the existing Sessions sheet with full-width Retry only for recoverable failures and other rows remain interactive.",
        "visual_verdict": "pass",
        "visual": "Pending row feedback stays readable inside the scrollable sheet, failure message and touch-sized Retry do not overlap neighbors, denied states omit Retry, and success selects or retains the survivor without horizontal overflow."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "cac55f787cb6518a735a9c091766da217f1ee527f7c5bf7f686b4103314f33be",
    "observed": "Desktop keyboard and phone touch retry of injected SESSION_SHUTDOWN_UNCONFIRMED showed one localized failure without leaked raw text, re-requested only the original target (2 requests, same session ID), and cleared after success. Denied delete showed the permission message with no Retry and retained the session after reload. Phone delete retry stayed bound to the original row after switching targets and met full-width/44px touch geometry.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "91ca4246bf5be0c6956dd4db7833d4e9f83fee9d5b3405549a69aa8965eb8cd3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "bbfdedba3bfadbd1a6f00bc0ca19372c1d444a65cbeffdbff71a081100014bbd",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "dffcb7511f7f3a4a22dd34f329ea55b27aa5f9cd378958f6a1da8426aff1ae6d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "b60560831212f487586aeaea4b26c66c50cc552ae7158f2fed174291f1ce9d07",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png": "a84c4f4da5c011839baa1f2344fc84d087f347fee592146cf896834a91000b76",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png": "a2b17e6071a08539ae27b279014e660da362cf102c497b5ec876cc09adf58da3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png": "a3c69308351a9064bd214ca7f85646b5f7f5ef0b01986dd6c804f8fdfa2a7e64",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png": "c23b6c532792a83ee59112146aac0adf9a5d9653bcc4626a329404cbfffd036c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png": "7ea76423fce65aa0f1e3668531db5d97dfc496bcb0476005f26d1eb096dd8139",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png": "4d19f27ddeee0ca4c2de54aadde2a2d54d42224ee665a02a1468d49ad1ac2380",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png": "11741507219d9d66ed5d9a646cb10e3d891ab32bfd1710b8a8f1523a739de415",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png": "6ee16cfc3e6325edeaea3dc737fda4c89bb5023cc71e84fa2c0a72972662f6a5"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recoverable failure offers exactly one keyboard-focusable Retry on the original target; denied action offers none and keeps the session.",
        "visual_verdict": "pass",
        "visual": "Localized Could not confirm shutdown copy and Retry are readable in the tab with no raw internal detail; denied message is distinct and unobscured."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch Retry appears full-width under the target row, survives picker close/reopen, and retries only the original session; denied states show no Retry.",
        "visual_verdict": "pass",
        "visual": "Failure copy and 44px+ full-width Retry button are clear and separate from neighboring rows; denied and retry-success states remain readable without overflow."
      }
    }
  },
  {
    "id": "lost-reply",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "cac55f787cb6518a735a9c091766da217f1ee527f7c5bf7f686b4103314f33be",
    "observed": "Dropped committed stop and delete replies on desktop and phone reconciled via reconnect/membership without resubmission: request count stayed 1 after a 500ms negative assertion, stop settled CANCELLED with retained history, delete removed the row and selected the survivor, and reload readback matched persisted state.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "91ca4246bf5be0c6956dd4db7833d4e9f83fee9d5b3405549a69aa8965eb8cd3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "bbfdedba3bfadbd1a6f00bc0ca19372c1d444a65cbeffdbff71a081100014bbd",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "dffcb7511f7f3a4a22dd34f329ea55b27aa5f9cd378958f6a1da8426aff1ae6d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "b60560831212f487586aeaea4b26c66c50cc552ae7158f2fed174291f1ce9d07",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png": "10fd1795553aa5ca246e93c315f5e5919a54e581380d2678fe5b1803e2b171e1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png": "cc83cca979358beec80e88138cd675d507a95a360772c7247773d73972a9868f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png": "7ea76423fce65aa0f1e3668531db5d97dfc496bcb0476005f26d1eb096dd8139",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png": "c3435eb8420351b8ee7a00e7934e232957b585f5a72bbe5bbaf0e81e3e9f305a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Lost stop/delete replies reconcile automatically on reconnect with no replay prompt or duplicate action.",
        "visual_verdict": "pass",
        "visual": "Reconciled stopped conversation remains visible with retained history and reconciled deletion shows the surviving session without stale tab or error toast."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone reconnect confirms the committed outcome in place and keeps deletion selection on the survivor without manual replay.",
        "visual_verdict": "pass",
        "visual": "Stopped row remains in the Sessions list with retained history after reload; deleted row disappears and survivor is selected with no horizontal overflow."
      }
    }
  },
  {
    "id": "slow-success",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "ffe6780ee059dee97de557d11b7a84ef14ffedde394decad6901e9e8ee9df7be",
    "observed": "Refreshed runs passed: required unit command 2 files/51 tests + typecheck; additional shutdown/restart suites 6 files/76 tests; lint/lint:i18n/i18n:check passed. Desktop chromium spec 5 passed (1.7m) and mobile-chrome spec 5 passed (1.7m) under strict gateway assertions. Held stop/delete requests showed desktop toast progress and mobile inline progress without squeezing the tab header, completed once with matching request session IDs, retained stop history, removed only the deleted target and selected a usable survivor; reload matched persisted state. No success notifications added.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "491835a4d9a5bfd8356f2b96cf72bc64d9da0c72c548e5abe78e7d2c342e296d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "1a8d9fd40b21c71fe80515c2f61bd851c56fdaf4dee3dbd64a27a97da02a606f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "1c8b49b2a6071c0b1e27df002f7b8977ecbf8e14de740768fe690224d4b6ae5b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "30d05715ee590164313678ca472183b3e95f46acb47b0a70939f3dc48a48c343",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png": "97983be21c64793e63145762afe22797e1ca3067f7965ce01d3fa54b1610d7c4",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png": "f24e606d7d83e305172b41d1a84a8756a1984560640d0b58222624a5cdc8c4bf",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png": "4c1bf8235a84de880920d2ec33e56018d216ae8400d4dc4406c39bbfc3f7d0c9",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png": "c3effbb4e1cf3d73d3e54d94d81f4ad1e030ef1454e9699bea39baab8b6dd1ad"
    },
    "verdict": "pass",
    "resolution": "Independent review found desktop failure feedback squeezed into the fixed tab header. Moved desktop session-action progress/failure back to the reviewed toast placement, kept mobile inline progress, and suppressed success toasts; refreshed unit/no-success assertions and both E2E specs pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop progress uses the reviewed bottom-left toast placement with no squeezed tab-header controls, no extra modal steps, and competing actions disabled only for the target.",
        "visual_verdict": "pass",
        "visual": "Pending loading toast and success removal leave the tab header clean; failure copy/Retry fit in the toast, denied states omit Retry, and success shows the surviving conversation without clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Feedback appears directly under the affected row in the existing Sessions sheet with full-width Retry only for recoverable failures and other rows remain interactive.",
        "visual_verdict": "pass",
        "visual": "Pending row feedback stays readable inside the scrollable sheet, failure message and touch-sized Retry do not overlap neighbors, denied states omit Retry, and success retains or selects the survivor without horizontal overflow or added toast."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "ffe6780ee059dee97de557d11b7a84ef14ffedde394decad6901e9e8ee9df7be",
    "observed": "Refreshed runs passed unit regressions: stale stop and delete retries with unchanged queue incarnation but replaced execution identity are rejected with only the first request, same-owner stop/delete retries keep captured identity and succeed, server CONFLICT/changed reports non-retryable Refresh guidance, and toast success dismisses without success notifications. Go handler test rejects stale stop/delete under admission with CONFLICT/changed and accepts same-owner identity. Desktop keyboard retry and phone touch retry of injected SESSION_SHUTDOWN_UNCONFIRMED showed localized failure without leaked text, re-requested only original target (2 total), and cleared on success; denied delete showed no Retry and retained session; French long-locale failure toast fit without overflow and retried by keyboard Enter; mobile Retry met full-width/44px geometry.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "491835a4d9a5bfd8356f2b96cf72bc64d9da0c72c548e5abe78e7d2c342e296d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "1a8d9fd40b21c71fe80515c2f61bd851c56fdaf4dee3dbd64a27a97da02a606f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "1c8b49b2a6071c0b1e27df002f7b8977ecbf8e14de740768fe690224d4b6ae5b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "30d05715ee590164313678ca472183b3e95f46acb47b0a70939f3dc48a48c343",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png": "44daa366c9e6ce0b9a5694b5aae25966455b7471eea118c71208c0795ce8d834",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png": "63bf3ffb5e5d44fd06c67d333daff2a5c34d0b37d4137921148452d108edde15",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png": "bc601e2ea7350969b5155e437dc8e34d302fba88d8974668ea77dfcf7da884a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png": "d52d0f470e4e5c52fed5a832c0d792fe3ec89772b6670972a19e75973ef5ad77",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png": "5bdcdf8105d25c1be606c5ca1fc204d62e042aa4517a509407f96c2a2bb2d05a",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png": "5ad96cdbc0bbad9abed20f931f87b1f38f4e47e7de6ba624daf7f394c5e354e6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png": "b328c823939c0de47022e44b649455e3f497bfe7774d7fecdaa3cff6160a8fa7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png": "b837d91cdd5f60dd89f7a1be5714a4e1cfe0054976748e11e8cea30bc24d9f2e",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png": "3d17108f8fc978d813eaca667c866c63506c10bbdffe602de80bc28da47c6d4d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png": "6ee16cfc3e6325edeaea3dc737fda4c89bb5023cc71e84fa2c0a72972662f6a5"
    },
    "verdict": "pass",
    "resolution": "Independent review found stale retry could stop/delete a successor with unchanged queue identity and new execution, and desktop failure UI was squeezed. Added execution identity capture/client rejection, server expected-identity validation under admission, desktop toast failure placement, keyboard/long-locale verification, and refreshed captures; all checks pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recoverable desktop failure uses the reviewed bottom-left toast with one keyboard-focusable Retry bound to the original target; denied action offers no Retry and keeps the session.",
        "visual_verdict": "pass",
        "visual": "English and French failure toasts wrap legibly within the toast width without clipping or overflow; Retry is visible/focusable and Enter activates it; no success notification is added after retry."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch Retry appears full-width under the target row, survives picker close/reopen, and retries only the original session; denied states show no Retry.",
        "visual_verdict": "pass",
        "visual": "Failure copy and 44px+ full-width Retry button are clear and separate from neighboring rows; denied and retry-success states remain readable without overflow or extra toast."
      }
    }
  },
  {
    "id": "lost-reply",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "ffe6780ee059dee97de557d11b7a84ef14ffedde394decad6901e9e8ee9df7be",
    "observed": "Refreshed runs passed both specs: dropping committed stop/delete replies reconciled via reconnect/membership without resubmission; request count stayed 1 after 500ms negative assertion; desktop toast/phone inline feedback cleared with no success toast; stop settled CANCELLED with retained history, delete removed row and selected winner, and reload matched persisted state.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "491835a4d9a5bfd8356f2b96cf72bc64d9da0c72c548e5abe78e7d2c342e296d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "1a8d9fd40b21c71fe80515c2f61bd851c56fdaf4dee3dbd64a27a97da02a606f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "1c8b49b2a6071c0b1e27df002f7b8977ecbf8e14de740768fe690224d4b6ae5b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "30d05715ee590164313678ca472183b3e95f46acb47b0a70939f3dc48a48c343",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png": "565a364580b3a1391965a4a8a6a38a3558a63571c2191086f3edb7806380e18a",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png": "3d64d68f9d6969e3fe3da6ba1cbd44175a0e49bbb1d5e909a15587b46013b51b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png": "7ea76423fce65aa0f1e3668531db5d97dfc496bcb0476005f26d1eb096dd8139",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png": "8a9cf9728045f26a0b16cb5c12014599f24c8f237d2f66dc20afbd2a18ea2778"
    },
    "verdict": "pass",
    "resolution": "Refreshed evidence after identity/toast corrections: reconnect reconciliation still performs no replay or success notification and both viewports pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Lost stop/delete replies reconcile automatically on reconnect with no replay prompt or duplicate action and no added success notification.",
        "visual_verdict": "pass",
        "visual": "Reconciled stopped conversation remains visible with retained history and reconciled deletion shows the survivor without stale tab or lingering toast."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone reconnect confirms the committed outcome in place and keeps deletion selection on the survivor without manual replay or added toast.",
        "visual_verdict": "pass",
        "visual": "Stopped row remains in the Sessions list with retained history after reload; deleted row disappears and survivor is selected with no horizontal overflow."
      }
    }
  },
  {
    "id": "slow-success",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2bda0c37eba9c606945d572ddc2151cb0b5eec225c2283c422bfb5333278cb37",
    "observed": "Refreshed runs passed: required unit command 2 files/51 tests + typecheck; additional shutdown/restart/recovery suites 8 files/98 tests; lint/lint:i18n/i18n:check passed. Desktop chromium spec 7 passed (2.6m) and mobile-chrome spec 7 passed (2.1m) under strict gateway assertions. Held stop/delete showed desktop toast and mobile inline progress, completed once with matching session IDs, retained stop history, removed only target and selected survivor; reload matched state; no success notifications added.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "11ed97e6c16897175758293e87b417e671ab9d85fd70344b186ff90f7033b6d8",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "5b5bfa9097e37004665135e07a7beb0e8991c37c60c51576c22228a3bae18538",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "91eb8c116985a9abd4225036a4584868e0e67fd767c7eb97c50401290be832ea",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "4dbe028702d38a8873f47fa9360cff66ea5fb5591a1f9b864360f83814bbccb6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png": "f4ba83d829fd30139b377f634ed36240d0c5ac862240a263523cfd2efc7e6f21",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png": "1c36b2cec5856f9ca383d6c39dcf62a6953200f63e130c32349fa94ac89586a3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png": "49373f78f56a5985a0c978e4bb83f5fb84bc91db180805d5eb9790b7a3731faa",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png": "4f3d2a5f81f2deda1a5f459f2f0783951e7ae72e475fe384dd2aeebde2aa59c1"
    },
    "verdict": "pass",
    "resolution": "Second review recheck separated pending/checking ownership from finished failures and kept toast feedback reachable after dismissal, expiry and Refresh; slow-success behavior revalidated on both viewports with refreshed evidence.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop progress/failure uses the reviewed bottom-left toast placement with one action for the target, no squeezed tab-header controls, no extra modal steps, and competing actions disabled only while pending/checking.",
        "visual_verdict": "pass",
        "visual": "Pending loading toast and success removal leave the tab header clean; failure copy/Retry and changed guidance/Refresh fit in the toast; success shows the surviving conversation without clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Feedback appears directly under the affected row in the existing Sessions sheet with full-width Retry only for recoverable failures, full-width Refresh for changed guidance, and rows remaining interactive for fresh actions.",
        "visual_verdict": "pass",
        "visual": "Pending row feedback stays readable inside the scrollable sheet, failure/changed copy and touch-sized actions do not overlap neighbors, denied and ineligible states omit Retry, and success retains/selects the survivor without horizontal overflow or added toast."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2bda0c37eba9c606945d572ddc2151cb0b5eec225c2283c422bfb5333278cb37",
    "observed": "Refreshed runs passed: stale retries still reject on replacement execution (client and server); same-owner original identity retry succeeds; desktop keyboard Retry and phone touch Retry passed; French locale toast fit and keyboard retry passed. New recovery proofs passed: desktop X-dismissed failed toast cleared entry and fresh Stop sent request 2 with current identity and settled CANCELLED; 15s auto-expired failed toast cleared entry and fresh Stop sent request 2 and settled CANCELLED; phone inline ineligible delete refusal offered no Retry yet allowed fresh Stop (delete count 1, stop count 1); desktop changed Refresh kept a fresh reachable toast with Refresh and stop count 1; phone inline changed Refresh remained reachable through two refreshes with stop count 1. Focused tests cover checking-pending, offline and changed toast Refresh plus inline changed Refresh, pending interlock preservation, fresh restart after failure, and real ToastProvider onDismiss for close and auto-expiry.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-dismissed-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-expired-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-refresh-changed-reachable.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-refresh-changed-reachable.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "11ed97e6c16897175758293e87b417e671ab9d85fd70344b186ff90f7033b6d8",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "5b5bfa9097e37004665135e07a7beb0e8991c37c60c51576c22228a3bae18538",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "91eb8c116985a9abd4225036a4584868e0e67fd767c7eb97c50401290be832ea",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "4dbe028702d38a8873f47fa9360cff66ea5fb5591a1f9b864360f83814bbccb6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png": "626ee7d517620a4fdbba8e0e198294ff1c6f76c189b0311484ac0ae6284a35fa",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png": "1c3187021f604465d3e396c263a24bfad13d8c50ee469213f62b78f9e89829f3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png": "1612af72f1de2b34a74cb6b1897aae9ba4af58c8d8c2196c3c8f5b88c82b58f0",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png": "190d4e87f0831e63af0f21b3a995c40221866dbe2d4c08c44672713e9c36fb74",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png": "69094481d0c925ca77fc5f343b4ac2d5289e071a716e0ead0f820223f0f003cd",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-dismissed-stop-success.png": "8d6a9ace828eae0430d82df640263c7f312de81ed70a0c1000c0eea358f5f1ed",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-expired-stop-success.png": "0e0a6d75cb4604262492e052dda60b0b6c41ad555407a2a133c4e6fc2ca32613",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-refresh-changed-reachable.png": "60b83efd441c1970b202e7136531ae4d7f9f33f7a5a1771465db7d38c139a105",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png": "04ae60a15577ead5d9430f629125bd3b60aca242eeb58fe1636de522f0afbc9a",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png": "9d4163c6effecff8fe47d9503397030f80d890251b782fbef54c4013e38f2c56",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png": "8c078e77822a651bbfdbf7d8f812001c36312a6790a8cab8708e7aec10995024",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png": "26b8837d9600ff8007d3f3e6ca170e2707f048c0c6760de9a9ff681db35436b2",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png": "1ea0c5303394a20baa30b51c4220a6b997886e3c13717f49912039d239b951c6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal.png": "3c1661fba9f32d5fa3d4a68feace9f8e75e5261e460a9b299225914b785ba363",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal-stop-success.png": "b328c823939c0de47022e44b649455e3f497bfe7774d7fecdaa3cff6160a8fa7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-refresh-changed-reachable.png": "776ffbf8e06a6ebdc8c45b59fd4deeae7d0c693bf2cfda0ce18020a88c0bd341"
    },
    "verdict": "pass",
    "resolution": "Second review recheck found finished failures locked targets and dismissed/expired failed toasts stranded feedback, while Refresh updated a dismissed toast ID. Pending/checking now owns the interlock, failed entries unlock fresh eligible actions with current identity after dismissal/expiry/refusal, ToastProvider onDismiss clears failed toasts on close/expiry, and ToastActionButton refresh presents fresh reachable feedback; all focused tests and both 7-test E2E specs pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recoverable desktop failure uses the reviewed bottom-left toast with one keyboard-focusable Retry or Refresh bound to the target; denied/ineligible feedback offers no Retry, and fresh actions are available after dismissal or expiry.",
        "visual_verdict": "pass",
        "visual": "English and French failure toasts wrap legibly within the toast width without clipping or overflow; Retry is visible/focusable and Enter activates it; changed guidance keeps a reachable Refresh in exactly one toast; no success notification is added."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch Retry and Refresh appear full-width under the target row, survive picker close/reopen, and operate only on the original session; denied/ineligible states show no Retry and fresh Stop is available after inline refusal.",
        "visual_verdict": "pass",
        "visual": "Failure, ineligible and changed copy plus 44px+ full-width actions are clear and separate from neighboring rows; denied/refusal and retry-success states remain readable without overflow or extra toast."
      }
    }
  },
  {
    "id": "lost-reply",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2bda0c37eba9c606945d572ddc2151cb0b5eec225c2283c422bfb5333278cb37",
    "observed": "Refreshed runs passed both specs: dropping committed stop/delete replies reconciled via reconnect/membership without resubmission; request count stayed 1 after 500ms negative assertion; desktop toast/phone inline feedback cleared with no success toast; stop settled CANCELLED with retained history, delete removed row and selected winner, and reload matched persisted state.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "11ed97e6c16897175758293e87b417e671ab9d85fd70344b186ff90f7033b6d8",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "5b5bfa9097e37004665135e07a7beb0e8991c37c60c51576c22228a3bae18538",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "91eb8c116985a9abd4225036a4584868e0e67fd767c7eb97c50401290be832ea",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "4dbe028702d38a8873f47fa9360cff66ea5fb5591a1f9b864360f83814bbccb6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png": "8f34665e4b5a0eac3d9c51d4db434c5c1b0b64baf2954d8d3d3b657619b48008",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png": "86fc4fcb4a404bacb76b71594651b163a7846fb268181dea1c880641bf88e86e",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png": "b328c823939c0de47022e44b649455e3f497bfe7774d7fecdaa3cff6160a8fa7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png": "aa9eec14ffc716d8d3a59db1392fc0bbbc155aa17b96149f4c8c502b61b8f8d4"
    },
    "verdict": "pass",
    "resolution": "Second review recheck refreshed evidence after finished-failure and Refresh reachability changes; lost-reply reconciliation still performs no replay or success notification and both viewports pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Lost stop/delete replies reconcile automatically on reconnect with no replay prompt or duplicate action and no added success notification.",
        "visual_verdict": "pass",
        "visual": "Reconciled stopped conversation remains visible with retained history and reconciled deletion shows the survivor without stale tab or lingering toast."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone reconnect confirms the committed outcome in place and keeps deletion selection on the survivor without manual replay or added toast.",
        "visual_verdict": "pass",
        "visual": "Stopped row remains in the Sessions list with retained history after reload; deleted row disappears and survivor is selected with no horizontal overflow."
      }
    }
  },
  {
    "id": "slow-success",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5230d8dcb25852efbb1dcb211c1a8dd4f284af5be814b4a9c71d10365b1b8c72",
    "observed": "Refreshed runs passed: required unit command 2 files/51 tests + typecheck; additional shutdown/restart/recovery suites 9 files/113 tests; lint/lint:i18n/i18n:check passed. Desktop chromium spec 8 passed (3.1m) and mobile-chrome spec 8 passed (2.3m) under strict gateway assertions. Held stop/delete showed desktop toast and mobile inline progress, completed once with matching IDs, retained stop history, removed only target and selected survivor; reload matched state; no success notifications added.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "8d802f3a0b7d81af68ba49aded5d9e7511b001a1fe42efcf945e2d73eb380a7e",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "edf70ad0cc6877c6b7431c305e9fe29154ca0112fccf3ca3d418af685f1e1f8f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "0bd94b209872ea3da83c1834ba16081fba1d4f95589f48874a9f3f83732174c2",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "51e636689a22289c0790c4f7de9e08a82f1227a30a4545683850ee6d3260066f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png": "0f3e47db67bc22f874e86d9b9a5e0e9662c28476a7f27c2368fc0223d74505c6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-delete-success.png": "9c1479e9c4f6935d40477192f3ef0d8680c07e6e9ee8bf2ebe86dbbda5d5700b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png": "25879a2600d93ad6ef71b55f56a504c06ae14603a59c7a57101d6ac57b3ba6e8",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-delete-success.png": "520c302930cf00ebac08cd019bfb2d9e3044789f39745de45c4ae19830d4a6d7"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck closed the checking-status dismissal reachability gap while preserving slow-success behavior; refreshed evidence passes.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop progress/failure uses the reviewed bottom-left toast placement with one action for the target, no squeezed tab-header controls, no extra modal steps, and competing actions disabled only while pending/checking.",
        "visual_verdict": "pass",
        "visual": "Pending loading toast and success removal leave the tab header clean; failure copy/Retry, changed guidance/Refresh and checking menu Refresh fit cleanly; success shows the surviving conversation without clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-slow-stop-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Feedback appears directly under the affected row in the existing Sessions sheet with full-width Retry only for recoverable failures, full-width Refresh for changed or checking guidance, and rows remaining interactive for fresh actions.",
        "visual_verdict": "pass",
        "visual": "Pending/checking row feedback stays readable inside the scrollable sheet, failure/changed copy and touch-sized actions do not overlap neighbors, denied/ineligible states omit Retry, and success retains/selects the survivor without horizontal overflow or added toast."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5230d8dcb25852efbb1dcb211c1a8dd4f284af5be814b4a9c71d10365b1b8c72",
    "observed": "Refreshed runs passed: stale target retries still reject; same-owner original identity retry, keyboard/touch Retry, French long-locale keyboard Retry, dismissed/expired failed-toast fresh stops, phone inline ineligible refusal then fresh Stop, desktop/phone changed Refresh all pass. New checking-status proof: desktop dismissed checking toast with X, tab menu kept Stop/Restart/Delete disabled and offered enabled Refresh, selecting menu Refresh applied confirmed status with no reload/reconnect and session.stop request count stayed 1; phone checking inline Refresh confirmed with stop count 1. Focused tests cover sequential checking dismissal then confirmed Refresh with one stop, tab/preview menu enabled Refresh beside disabled lifecycle actions, mobile row menu Refresh, unresolved checking/offline/changed Refresh, pending interlock preservation and ToastProvider onDismiss close/expiry.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-dismissed-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-expired-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-refresh-changed-reachable.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-checking-dismissed-menu-refresh.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-checking-refresh-confirmed.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal-stop-success.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-refresh-changed-reachable.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-checking-refresh.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-checking-refresh-confirmed.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "8d802f3a0b7d81af68ba49aded5d9e7511b001a1fe42efcf945e2d73eb380a7e",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "edf70ad0cc6877c6b7431c305e9fe29154ca0112fccf3ca3d418af685f1e1f8f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "0bd94b209872ea3da83c1834ba16081fba1d4f95589f48874a9f3f83732174c2",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "51e636689a22289c0790c4f7de9e08a82f1227a30a4545683850ee6d3260066f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png": "0da1b7002b1939edf867cb6d105c374c4ee14e863ffaded5b6d43df2375e643f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success.png": "96403541278823aced6d27187d018eaf8a2b7d9615891fb9e60c3f8547b3921c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-delete-denied.png": "ea255335299d340a846e8909ade1fa1246b26fbcd98556a9a6ef685b15c88166",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure-fr.png": "42026c69e4ebebb6ab6a8857f1f99ee2c485d6c56d4cb5c219d820bbd2fd765d",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-success-fr.png": "0a8d0267cbab141125f297c21a5fbe4d34b37af3c8b87593be8241578ebea58c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-dismissed-stop-success.png": "41ef51cd127d5501be513c4c673f6ce204b0a8d818b9779bbe59b2b9737b594c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-expired-stop-success.png": "b4010e97ca7379da08e047bf3c44a78561ec102acfee97b2ea86b11279010305",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-refresh-changed-reachable.png": "39e8825ad278982bb77e868584824d666d5fdc8971baae3fecc0938abc36ed50",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-checking-dismissed-menu-refresh.png": "c13b30b6330707df503fc15e9dbbe4becbab6e5829de00815b274d04482c3dd6",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-checking-refresh-confirmed.png": "30ac1eb31fb2f7f2f22e3d73b9b4a57979015b795acaff77a12f857dc2b49daa",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png": "1c0a662385b3974a3048ea423659b35432846e080885d8c74bf99b29093b7a7f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-success.png": "4f2fc858f86b58831a24905116deff87b820365929a4b9636dea00e1bbfe1855",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-denied.png": "9a84c5d6dead3fdfd25ed9e14071235e016a7e952dd8dbe8d1fd9ca21d40fe8b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-failure.png": "11741507219d9d66ed5d9a646cb10e3d891ab32bfd1710b8a8f1523a739de415",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-delete-success.png": "6ee16cfc3e6325edeaea3dc737fda4c89bb5023cc71e84fa2c0a72972662f6a5",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal.png": "3c1661fba9f32d5fa3d4a68feace9f8e75e5261e460a9b299225914b785ba363",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-inline-refusal-stop-success.png": "b328c823939c0de47022e44b649455e3f497bfe7774d7fecdaa3cff6160a8fa7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-refresh-changed-reachable.png": "a7e844b73683f32b63f13191f3a50071cbd9fee849f21962303b87977006bd03",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-checking-refresh.png": "52dbcbcc350ed435d0a8d72313d30befbf8fe7c2d1c7e83f4b809046a07bad01",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-checking-refresh-confirmed.png": "5d268edfbe7951e079608538b0e3c0c2774b7019494d0ee8936ba1a4d0523c96"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck found dismissing the checking-status toast left checking ownership with no reachable Refresh. Added an enabled read-only checking Refresh action in tab/preview context menus, mobile row menu and dropdown row actions while keeping lifecycle actions disabled and no mutation replay; desktop/phone E2E and focused tests pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recoverable desktop failure uses the reviewed bottom-left toast with one keyboard-focusable Retry or Refresh; denied/ineligible feedback offers no Retry; fresh actions work after dismissal/expiry; when checking status is dismissed the tab/preview/dropdown menus keep conflicting actions disabled and offer one enabled read-only Refresh.",
        "visual_verdict": "pass",
        "visual": "English and French failure toasts wrap legibly within toast width; Retry is visible/focusable and Enter activates it; changed/checking Refresh stays reachable with exactly one toast or an enabled menu item beside disabled Stop/Restart/Delete; no success notification is added."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-retry-stop-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch Retry and Refresh appear full-width under the target row, survive picker close/reopen, and operate only on the original session; denied/ineligible states show no Retry and fresh Stop is available after inline refusal; checking status also offers Refresh in the row menu.",
        "visual_verdict": "pass",
        "visual": "Failure, ineligible, checking and changed copy plus 44px+ full-width actions are clear and separate from neighboring rows; denied/refusal and retry/refresh-success states remain readable without overflow or extra toast."
      }
    }
  },
  {
    "id": "lost-reply",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5230d8dcb25852efbb1dcb211c1a8dd4f284af5be814b4a9c71d10365b1b8c72",
    "observed": "Refreshed runs passed both specs: dropping committed stop/delete replies reconciled via reconnect/membership without resubmission; request count stayed 1 after 500ms negative assertion; desktop toast/phone inline feedback cleared with no success toast; stop settled CANCELLED with retained history, delete removed row and selected winner, reload matched persisted state.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-web-tests.log": "8d802f3a0b7d81af68ba49aded5d9e7511b001a1fe42efcf945e2d73eb380a7e",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-desktop-e2e.log": "edf70ad0cc6877c6b7431c305e9fe29154ca0112fccf3ca3d418af685f1e1f8f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-mobile-e2e.log": "0bd94b209872ea3da83c1834ba16081fba1d4f95589f48874a9f3f83732174c2",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-03-observed.md": "51e636689a22289c0790c4f7de9e08a82f1227a30a4545683850ee6d3260066f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png": "55788de90d22855010fce73962dbd860bdec5bb454df1e9616e9f72c890290eb",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-delete-reconciled.png": "485baae2ea0678fd38c357c1feb04bec727d260b9bba47647616ec853d2c6ad9",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png": "b328c823939c0de47022e44b649455e3f497bfe7774d7fecdaa3cff6160a8fa7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-delete-reconciled.png": "8a9cf9728045f26a0b16cb5c12014599f24c8f237d2f66dc20afbd2a18ea2778"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck refreshed evidence after checking-status menu Refresh correction; lost-reply reconciliation still performs no replay or success notification and both viewports pass.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/desktop-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Lost stop/delete replies reconcile automatically on reconnect with no replay prompt or duplicate action and no added success notification.",
        "visual_verdict": "pass",
        "visual": "Reconciled stopped conversation remains visible with retained history and reconciled deletion shows the survivor without stale tab or lingering toast."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-shutdown-recovery/phone-lost-stop-reconciled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone reconnect confirms the committed outcome in place and keeps deletion selection on the survivor without manual replay or added toast.",
        "visual_verdict": "pass",
        "visual": "Stopped row remains in the Sessions list with retained history after reload; deleted row disappears and survivor is selected with no horizontal overflow."
      }
    }
  }
]
```
