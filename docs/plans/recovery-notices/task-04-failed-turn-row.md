---
id: "04-failed-turn-row"
specification_version: 1
title: "Quiet the failed-turn row"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-TURN-CONTINUITY-005.9
  - AC-PLATFORM-TURN-CONTINUITY-005.10
  - AC-PLATFORM-TURN-CONTINUITY-005.12
  - AC-PLATFORM-TURN-CONTINUITY-005.15
system_design:
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
---

# Task 04: Quiet the failed-turn row

## Summary

A failed turn in a usable session becomes one quiet sentence with details,
Continue and Dismiss. The actions keep their current behavior.

## In scope

- The default retained-turn branch of `SettledFailureMessage`.
- Continue and Dismiss labels and layout in `TurnErrorActions`.
- The two public pages that name the old buttons.

## Out of scope

- Continuation, acknowledgement and badge behavior.
- Task-menu Dismiss turn error, usage-limit rows and the Codex policy notice.

## Acceptance

- The current failure shows one row whose details contain the original message.
- Continue sends one `continue` message and keeps the draft; Dismiss clears only that error.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview) for the required structure and criteria.

```text
UI-07 (before): one failed turn in the transcript
  ! provider error text in red
  [Dismiss and continue] [Dismiss turn error]
  v Technical details

UI-07 (after): desktop
  ! The agent couldn't finish this turn.  Show details  [Continue] [Dismiss]

UI-07 (after): phone
  ! The agent couldn't finish this turn.
    Show details   [ Continue ] [ Dismiss ]

UI-07 (after): an older failed turn
  ! The agent couldn't finish this turn.  Show details
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/action-message.tsx",
    "apps/web/components/task/chat/messages/action-message.test.tsx",
    "apps/web/components/task/chat/messages/turn-error-actions.tsx",
    "apps/web/components/task/chat/messages/turn-error-actions.test.tsx",
    "apps/web/components/task/chat/messages/turn-error-dismiss-button.tsx",
    "apps/web/components/task/chat/messages/action-message-turn-error-continue.test.tsx",
    "apps/web/components/task/chat/messages/action-message-details.tsx",
    "apps/web/e2e/helpers/acp-prompt-error-continuity.ts",
    "apps/web/e2e/tests/session/acp-prompt-error-continuity.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-prompt-error-continuity.spec.ts",
    "docs/public/sessions-and-review.md",
    "docs/public/tasks-and-workflows.md",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "failed-turn",
      "ac": [
        "AC-PLATFORM-TURN-CONTINUITY-005.9",
        "AC-PLATFORM-TURN-CONTINUITY-005.10",
        "AC-PLATFORM-TURN-CONTINUITY-005.12",
        "AC-PLATFORM-TURN-CONTINUITY-005.15"
      ],
      "owner": "04-failed-turn-row",
      "setup": "A retained prompt error with a saved draft and one older failed turn",
      "action": "Open details, choose Continue, reload; separately choose Dismiss",
      "expected": "One continue message, the draft stays, older rows have no actions, text is not red and nothing overflows",
      "check": "acp-prompt-error-continuity.spec.ts and mobile-acp-prompt-error-continuity.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "turn-variants",
      "ac": [
        "AC-PLATFORM-TURN-CONTINUITY-005.12",
        "AC-PLATFORM-TURN-CONTINUITY-005.15"
      ],
      "owner": "04-failed-turn-row",
      "setup": "Automatic recovery feedback, unavailable input, usage limit and Codex policy messages",
      "action": "Render each message",
      "expected": "Recovery feedback stays readable, Continue is absent when unavailable, and the two special rows are unchanged",
      "check": "action-message.test.tsx and turn-error-actions.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the failing tests first. Unset inherited
`KANDEV_FEATURES_*` variables before browser runs. Compare each capture with the
preview on both surfaces.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message.test.tsx components/task/chat/messages/turn-error-actions.test.tsx components/task/chat/messages/action-message-turn-error-continue.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run i18n:ratchet)
(cd apps/web && pnpm e2e:run tests/session/acp-prompt-error-continuity.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-acp-prompt-error-continuity.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs.
- A new row component beside `action-message.tsx`

## Dependencies

None.

## Risks

- `action-message.tsx` is already over 600 lines. Put the row in its own file.
- A non-retained settled failure uses the same branch. Keep its current presentation.

## Parallelism

`sequential`

## Inputs

- The listed criteria, their system design and this preview.
- `ProviderQuotaRecoveryBar` and `AutomaticHandoffRow` as shipped patterns.
- `apps/web/LOCALIZATION.md`, `apps/web/UI-COMPONENTS.md` and `/mobile-parity`.

## Results

Pending.
