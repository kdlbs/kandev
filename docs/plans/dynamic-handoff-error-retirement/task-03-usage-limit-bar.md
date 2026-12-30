---
id: "03-usage-limit-bar"
specification_version: 1
title: "Show the slim usage-limit bar"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
acceptance_criteria:
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.13
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.15
system_design:
  - ../../specs/agents/system-design/claude-session-limit-classification.md
---

# Task 03: Show the slim usage-limit bar

## Summary

Replace the large usage-limit card with a slim bar that shows when the limit
resets and offers Resume and Use another agent.

## In scope

- The bar, its reset text and its More actions menu.
- The rule that selects the bar or the full card.
- Use another agent through the existing handoff dialog.
- Copy in every supported locale and one public documentation paragraph.

## Out of scope

- Automatic resume at the reset time and new backend actions.
- Cards for other failures and for retained turn failures.

## Acceptance

- A usage limit shows the bar with the same actions on desktop and phone.
- Use another agent is primary before the reset, and Resume is primary after it.
- A failed or refused attempt keeps the bar and explains the failure.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

```text
UI-02 (after): usage limit without a handoff, desktop

  +------------------------------------------------------------------------+
  | (o) Claude usage limit reached        [Resume] [Use another agent] ... |
  |     Resets today at 3:50 AM, in 2 hr                                   |
  +------------------------------------------------------------------------+

UI-02 (after): phone

  +----------------------------------------+
  | (o) Claude usage limit reached         |
  |     Resets today at 3:50 AM, in 2 hr   |
  | [ Resume ] [ Use another agent ]  ...  |
  +----------------------------------------+

  ... opens: Start fresh session, Technical details

UI-02 (after): a failed resume, desktop and phone keep the same layout

  +------------------------------------------------------------------------+
  | /!\ Couldn't resume the session    [Try again] [Use another agent] ... |
  |     The executor plugin is unavailable.                                |
  +------------------------------------------------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/provider-quota-recovery-bar.tsx",
    "apps/web/components/task/chat/provider-quota-outcome.ts",
    "apps/web/components/task/chat/provider-quota-outcome.test.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/session-recovery-card-state.ts",
    "apps/web/components/task/chat/use-recovery-focus.ts",
    "apps/web/components/task/handoff-profile-menu-items.tsx",
    "apps/web/components/task/recovery-actions.tsx",
    "apps/web/components/task/session-error-details.tsx",
    "apps/web/lib/provider-quota-reset.ts",
    "apps/web/lib/provider-quota-reset.test.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/e2e/helpers/usage-limit.ts",
    "apps/web/e2e/helpers/session-error-recovery-ui.ts",
    "apps/web/e2e/tests/session/provider-quota-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-quota-recovery.spec.ts",
    "apps/web/e2e/tests/session/provider-remediation-link.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-remediation-link.spec.ts",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "bar-actions",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.13", "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14"],
      "owner": "03-usage-limit-bar",
      "setup": "A waiting session at a usage limit that resets later, and another agent profile",
      "action": "Open the task, open More actions and the details, then choose another agent",
      "expected": "The bar shows the title, reset time and actions; the menu has the fresh start and details; the handoff dialog opens for the other profile; nothing overflows",
      "check": "provider-quota-recovery.spec.ts, mobile-provider-quota-recovery.spec.ts, provider-remediation-link.spec.ts and mobile-provider-remediation-link.spec.ts",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "failed-attempt",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14", "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.15"],
      "owner": "03-usage-limit-bar",
      "setup": "A usage limit whose reset time has passed",
      "action": "Select Resume, let the recovery be refused, open the details and try again",
      "expected": "The bar keeps its place and size, names the failure and its reason, offers Try again and Use another agent, and keeps the limit in the details",
      "check": "provider-quota-outcome.test.ts, provider-quota-recovery.spec.ts and mobile-provider-quota-recovery.spec.ts",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "reset-text",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14"],
      "owner": "03-usage-limit-bar",
      "setup": "Missing, invalid, past, same-day and later reset times",
      "action": "Read the reset state at a fixed time",
      "expected": "The state is unknown, passed or upcoming, with the correct day and remaining time",
      "check": "provider-quota-reset.test.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run lib/provider-quota-reset.test.ts components/task/chat/provider-quota-outcome.test.ts components/task/chat/session-recovery-card.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps/web && pnpm e2e:run tests/session/provider-quota-recovery.spec.ts tests/session/provider-remediation-link.spec.ts tests/session/session-error-recovery-ui.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts tests/session/mobile-provider-remediation-link.spec.ts tests/session/mobile-session-error-recovery-ui.spec.ts)
git diff --check
```

## Files likely touched

- The files in the scenario inputs, plus `chat.json` in the other supported locales.

## Dependencies

None.

## Risks

- The bar hides guidance if its selection rule misses a recovery state. The rule
  allows only known actions, and unknown errors point to the technical details.

## Parallelism

`sequential`

## Inputs

- Criteria .13 to .15 and UI-02.
- `apps/web/LOCALIZATION.md` and the `/mobile-parity` skill.

## Results

```json
[
  {
    "id": "bar-actions",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "7acc3d564f5b5c3fb883d0fdc346d770d5f7cffaf5969c93f435f3adc0f8fe3a",
    "command": "cd apps/web && pnpm e2e:run --host --no-build tests/session/provider-quota-recovery.spec.ts tests/session/provider-remediation-link.spec.ts tests/session/session-error-recovery-ui.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts",
    "observed": "Desktop and phone passed with the shared bar. The dialog opened for the other profile and nothing overflowed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop-quota.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop.log": "addfc90b843b915eba1a8b0ff0190c415a54deeabffa780c3a52428458952ab6",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop-quota.log": "fe51a98d94e470cff20c22bcd60ea5582d79fa8987a04f74b539dbaec2847103",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log": "479a78fb526ccbea5099c8367718a53aafdbb0483536a73adb5be0a9f13be05d",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-desktop.png": "899961c2998ecff020b2110a27315f19820bf010420661a0133d1e9441cb4bef",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-phone.png": "c68d7317af587b6c528a2b0249d1e28908860aa9b474891670207e43cc0e1b87"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Title, one reset line, one primary action, one secondary action and a menu.",
        "visual": "Slim neutral bar aligned with the composer position."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-bar-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same content and actions as desktop.",
        "visual": "Text first, then two equal buttons and the menu on one row."
      }
    }
  },
  {
    "id": "failed-attempt",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "7acc3d564f5b5c3fb883d0fdc346d770d5f7cffaf5969c93f435f3adc0f8fe3a",
    "command": "cd apps/web && pnpm e2e:run --host tests/session/provider-quota-recovery.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts",
    "observed": "The bar kept its place and height, named the failure and each new reason, and offered Try again and Use another agent. The details kept the limit and provider message.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop-quota.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log": "b8117e5ef6850580180782d686b0e0e7c566be526b6196548924d5b6dbd51c67",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop-quota.log": "fe51a98d94e470cff20c22bcd60ea5582d79fa8987a04f74b539dbaec2847103",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log": "479a78fb526ccbea5099c8367718a53aafdbb0483536a73adb5be0a9f13be05d",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-desktop.png": "fc12d96de7adfc8f3ed0b5bacf9638ced9a7d9c63f24c938c27819fb8fa29b80",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-phone.png": "2573ab3449b01e413b823188cd09fff50ccb67e239b34adc8a79d671277f6fd4"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One title, one short reason and the same three controls.",
        "visual": "Same slim bar and position as before the attempt."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/quota-failed-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same content and actions as desktop.",
        "visual": "Same height and button row as before the attempt."
      }
    }
  },
  {
    "id": "reset-text",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "7acc3d564f5b5c3fb883d0fdc346d770d5f7cffaf5969c93f435f3adc0f8fe3a",
    "command": "cd apps/web && npx vitest run lib/automatic-handoff.test.ts lib/provider-quota-reset.test.ts components/task/chat/provider-quota-outcome.test.ts components/task/chat/message-renderer.test.tsx components/task/chat/session-recovery-card.test.tsx components/task/session-error-details.test.tsx components/task/recovery-actions.test.tsx",
    "observed": "Unknown, passed, same-day and later resets gave the expected state and remaining time.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log": "b8117e5ef6850580180782d686b0e0e7c566be526b6196548924d5b6dbd51c67"
    },
    "verdict": "pass"
  },
  {
    "id": "bar-actions",
    "attempt": 2,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "fce5872e3a5be6e0e1e761e0b182ade98714a48625c3b1243261a6ffe9b62ce4",
    "command": "cd apps/web && pnpm e2e:run --host --no-build tests/session/provider-quota-recovery.spec.ts tests/session/provider-remediation-link.spec.ts tests/session/session-error-recovery-ui.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts",
    "observed": "Desktop and phone passed with the shared bar. The dialog opened for the other profile and nothing overflowed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop-quota.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop.log": "1b46d44aa605b662231299ef70081f192e9af18a202c394733e2c5afddfe6209",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop-quota.log": "41fbc8b21f1c8343d6b4ce72a0d349f73320cfba592cf50d17b18f470100196a",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log": "e8c52b46e1898f08fc93f30b32a52380fd358c4aeb8d5328237b25342d4737c5",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-desktop.png": "45c2c31ea4080ee5bdbe0d5d27f38be490598880059e947a04ab231c5dd68f9c",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-phone.png": "4526f1ffab96bfffc96104d24d4c26b21f882b89b0ed0024cd259105a76e5403"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Title, one reset line, one primary action, one secondary action and a menu.",
        "visual": "Slim neutral bar aligned with the composer position."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-bar-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same content and actions as desktop.",
        "visual": "Text first, then two equal buttons and the menu on one row."
      }
    }
  },
  {
    "id": "failed-attempt",
    "attempt": 2,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "fce5872e3a5be6e0e1e761e0b182ade98714a48625c3b1243261a6ffe9b62ce4",
    "command": "cd apps/web && pnpm e2e:run --host tests/session/provider-quota-recovery.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts",
    "observed": "The bar kept its place and height, named the failure and each new reason, and offered Try again and Use another agent. The details kept the limit and provider message.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/vitest.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop-quota.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/vitest.log": "8ebf17a9b7422610053144bda36ddaf18de726f6e637ddcb9511c01b7bd23798",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop-quota.log": "41fbc8b21f1c8343d6b4ce72a0d349f73320cfba592cf50d17b18f470100196a",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log": "e8c52b46e1898f08fc93f30b32a52380fd358c4aeb8d5328237b25342d4737c5",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-desktop.png": "14aba9e2a7d73302d0a15377871a8e721c5c4a955c85032508a9c67e921bcc16",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-phone.png": "2573ab3449b01e413b823188cd09fff50ccb67e239b34adc8a79d671277f6fd4"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One title, one short reason and the same three controls.",
        "visual": "Same slim bar and position as before the attempt."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/quota-failed-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same content and actions as desktop.",
        "visual": "Same height and button row as before the attempt."
      }
    }
  },
  {
    "id": "reset-text",
    "attempt": 2,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "fce5872e3a5be6e0e1e761e0b182ade98714a48625c3b1243261a6ffe9b62ce4",
    "command": "cd apps/web && npx vitest run lib/automatic-handoff.test.ts lib/provider-quota-reset.test.ts components/task/chat/provider-quota-outcome.test.ts components/task/chat/message-renderer.test.tsx components/task/chat/session-recovery-card.test.tsx components/task/session-error-details.test.tsx components/task/recovery-actions.test.tsx",
    "observed": "Unknown, passed, same-day and later resets gave the expected state and remaining time.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/vitest.log": "8ebf17a9b7422610053144bda36ddaf18de726f6e637ddcb9511c01b7bd23798"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits."
  }
]
```
