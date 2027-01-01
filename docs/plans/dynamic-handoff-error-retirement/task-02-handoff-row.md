---
id: "02-handoff-row"
specification_version: 1
title: "Show the handoff row"
status: done
wave: 2
depends_on: ["01-retire-preceding-error"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Task 02: Show the handoff row

## Summary

Replace the old error message with one quiet row that says which agent failed,
why, and what Kandev did. The provider's message opens with Show details.

## In scope

- A validated reader for `automatic_handoff` and the `AutomaticHandoffRow` component.
- Selection of the row in `MessageRenderer`.
- Six sentences and the details labels in every supported locale.
- One sentence about the row in `docs/public/agents-and-profiles.md`.

## Out of scope

- The usage-limit bar (Task 03), the recovery card, the route notice and other history messages.

## Acceptance

- A recorded handoff shows one row and no recovery card or status badge, and the composer accepts a message.
- Show details reveals the original provider message, by pointer, touch and keyboard.
- Missing or invalid data shows the existing recovery history.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). Covers AC 001.6 and 001.7.

```text
UI-01 (before): session after a successful handoff, desktop and phone

  This is the first agent's last message.
  This is the new agent's reply.

  +----------------------------------------------+
  | ! Claude usage limit reached                 |
  |   Capacity resets Dec 31, 3:50 AM.           |
  |   [Resume session]  [Start fresh session]    |
  +----------------------------------------------+   <- replaces the composer

UI-01 (after): desktop

  This is the first agent's last message.
  <-> Claude reached its usage limit. Continued with Codex.   Show details
  This is the new agent's reply.

  +----------------------------------------------+
  | Continue working on the task...              |
  +----------------------------------------------+

UI-01 (after): phone, the sentence wraps

  <-> Claude reached its usage limit.   Show details
      Continued with Codex.

UI-01 (after): details open

  <-> Claude reached its usage limit. Continued with Codex.   Hide details
      | You've hit your 5-hour limit - resets 3:50am (UTC)
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/message-renderer.tsx",
    "apps/web/components/task/chat/message-renderer.test.tsx",
    "apps/web/components/task/chat/messages/automatic-handoff-row.tsx",
    "apps/web/lib/automatic-handoff.ts",
    "apps/web/lib/automatic-handoff.test.ts",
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
    "apps/web/e2e/tests/session/automatic-handoff-row.spec.ts",
    "apps/web/e2e/tests/session/mobile-automatic-handoff-row.spec.ts",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "handoff-row",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6", "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7"],
      "owner": "02-handoff-row",
      "setup": "A waiting session with two recorded handoffs, a retired error and long profile names",
      "action": "Open the task, open the details of one row, reload and send a message",
      "expected": "Both rows keep their own text, details show the provider message, no recovery card appears, the message is sent and nothing overflows",
      "check": "automatic-handoff-row.spec.ts and mobile-automatic-handoff-row.spec.ts",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "handoff-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7"],
      "owner": "02-handoff-row",
      "setup": "Messages with valid, missing and invalid handoff data",
      "action": "Read the handoff data",
      "expected": "Only valid data selects the row; an unknown failure code uses the unavailable sentence",
      "check": "automatic-handoff.test.ts and message-renderer.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the tests first.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run lib/automatic-handoff.test.ts components/task/chat/message-renderer.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps/web && pnpm e2e:run tests/session/automatic-handoff-row.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-automatic-handoff-row.spec.ts)
git diff --check
```

Also run the locale check named in `docs/i18n.md`.

## Files likely touched

- The files in the scenario inputs, plus `chat.json` in the other supported locales.

## Dependencies

Task 01 defines and writes the record.

## Risks

- `message-renderer.tsx` is large. Keep the reader and the row in their own files.

## Parallelism

`sequential`

## Inputs

- AC 001.6 and 001.7, the plan's sentence table and UI-01.
- `apps/web/LOCALIZATION.md` and the `/mobile-parity` skill.
- The "Environment prepared" row as the visual pattern.

## Results

```json
[
  {
    "id": "handoff-row",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "c74fcea83d42bea8c957ef436a7621ded1fa4f7d8704a4d1ca69bbeba8aff31b",
    "command": "cd apps/web && pnpm e2e:run --host tests/session/automatic-handoff-row.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-automatic-handoff-row.spec.ts",
    "observed": "Both rows kept their own text after reload, details showed the provider message, no recovery card appeared, a message was sent and nothing overflowed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-desktop.log": "addfc90b843b915eba1a8b0ff0190c415a54deeabffa780c3a52428458952ab6",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/e2e-phone.log": "479a78fb526ccbea5099c8367718a53aafdbb0483536a73adb5be0a9f13be05d",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-desktop.png": "68fc06d074827c5b9c11cc17ca581d11dfc2880d0ceb0161f2731daaaaf6fefc",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-phone.png": "d4bf3e6c1139cf8d7855c477de76994b81a3196120714aba3b8168c2392adc75"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One muted sentence and one details control per handoff. The composer stays available.",
        "visual": "Same icon column and text size as Environment prepared. A long name wraps cleanly."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/handoff-row-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same sentence and control as desktop.",
        "visual": "The sentence wraps beside the control without overflow."
      }
    }
  },
  {
    "id": "handoff-fallback",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "c74fcea83d42bea8c957ef436a7621ded1fa4f7d8704a4d1ca69bbeba8aff31b",
    "command": "cd apps/web && npx vitest run lib/automatic-handoff.test.ts lib/provider-quota-reset.test.ts components/task/chat/provider-quota-outcome.test.ts components/task/chat/message-renderer.test.tsx components/task/chat/session-recovery-card.test.tsx components/task/session-error-details.test.tsx components/task/recovery-actions.test.tsx",
    "observed": "Only valid data selected the row, with or without stored actions. An unknown code used the unavailable sentence.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/vitest.log": "b8117e5ef6850580180782d686b0e0e7c566be526b6196548924d5b6dbd51c67"
    },
    "verdict": "pass"
  },
  {
    "id": "handoff-row",
    "attempt": 2,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "c74fcea83d42bea8c957ef436a7621ded1fa4f7d8704a4d1ca69bbeba8aff31b",
    "command": "cd apps/web && pnpm e2e:run --host tests/session/automatic-handoff-row.spec.ts && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-automatic-handoff-row.spec.ts",
    "observed": "Both rows kept their own text after reload, details showed the provider message, no recovery card appeared, a message was sent and nothing overflowed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-desktop.png",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-desktop.log": "1b46d44aa605b662231299ef70081f192e9af18a202c394733e2c5afddfe6209",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/e2e-phone.log": "e8c52b46e1898f08fc93f30b32a52380fd358c4aeb8d5328237b25342d4737c5",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-desktop.png": "d19b0cae353b3d9d710f8d7ffb6e82a291df4e77869fab9e6e520d6d1555b90b",
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-phone.png": "d4bf3e6c1139cf8d7855c477de76994b81a3196120714aba3b8168c2392adc75"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One muted sentence and one details control per handoff. The composer stays available.",
        "visual": "Same icon column and text size as Environment prepared. A long name wraps cleanly."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/handoff-row-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same sentence and control as desktop.",
        "visual": "The sentence wraps beside the control without overflow."
      }
    }
  },
  {
    "id": "handoff-fallback",
    "attempt": 2,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "c74fcea83d42bea8c957ef436a7621ded1fa4f7d8704a4d1ca69bbeba8aff31b",
    "command": "cd apps/web && npx vitest run lib/automatic-handoff.test.ts lib/provider-quota-reset.test.ts components/task/chat/provider-quota-outcome.test.ts components/task/chat/message-renderer.test.tsx components/task/chat/session-recovery-card.test.tsx components/task/session-error-details.test.tsx components/task/recovery-actions.test.tsx",
    "observed": "Only valid data selected the row, with or without stored actions. An unknown code used the unavailable sentence.",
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
