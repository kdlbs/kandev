---
id: "01-history-row"
specification_version: 1
title: "Show the usage-limit history row"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
acceptance_criteria:
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17
system_design:
  - ../../specs/agents/system-design/claude-session-limit-classification.md
---

# Task 01: Show the usage-limit history row

## Summary

A usage limit in the transcript history becomes one quiet row that names the
limit. After a resume, the row offers **Continue** for the unfinished turn.

## In scope

- The row, its details and its selection in `RecoveryHistory`.
- **Continue** and its eligibility helper.
- One sentence in every locale, and the usage-limit paragraph in the public guide.

## Out of scope

- The usage-limit bar, **Resume**, retained turns and other history rows.
- Changes to `useContinueTurnError` or the backend.

## Acceptance

- The row and its details show the provider's limit instead of the generic error.
- **Continue** submits one `continue` message, whatever the reset time, and is
  present only when the resumed row still ends the conversation.

## UI views

- `ui-01`: desktop with details closed and open, criteria 001.16 and 001.17.
- `ui-02`: phone with details closed and open, then the row after Continue,
  criteria 001.16 and 001.17.

Required order: sentence, Show details, **Continue**. Details start closed. The
row has no badge or warning colour. Phone can wrap the two controls below the
sentence, with targets of at least 44 px.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/usage-limit-history-row.tsx",
    "apps/web/components/task/chat/messages/action-message-recovery-history.tsx",
    "apps/web/components/task/chat/messages/turn-error-actions.tsx",
    "apps/web/components/task/chat/messages/action-message-recovery.test.tsx",
    "apps/web/components/task/chat/messages/turn-error-actions.test.tsx",
    "apps/web/components/task/chat/messages/usage-limit-history-row.test.tsx",
    "apps/web/hooks/processed-message-filtering.ts",
    "apps/web/hooks/can-continue-after-recovery.test.ts",
    "apps/web/hooks/use-continue-turn-error.ts",
    "apps/web/e2e/helpers/usage-limit.ts",
    "apps/web/e2e/tests/session/provider-quota-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-quota-recovery.spec.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "docs/public/agents-and-profiles.md",
    ".changelog/pr-6570.json"
  ],
  "scenarios": [
    {
      "id": "continue-after-limit",
      "ac": [
        "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16",
        "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17"
      ],
      "owner": "01-history-row",
      "setup": "A usable mock-agent session with a stored usage limit whose reset time is in the future, a later resuming boot and a composer draft",
      "action": "Open details, choose Continue, then reload",
      "expected": "The row names the limit and its details show the provider message; one continue message starts a turn, the draft stays, Continue is absent afterwards and nothing overflows",
      "check": "provider-quota-recovery.spec.ts and mobile-provider-quota-recovery.spec.ts",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "continue-eligibility",
      "ac": [
        "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16",
        "AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17"
      ],
      "owner": "01-history-row",
      "setup": "Limit messages followed by a resume, a fresh start, a user message, agent output, a newer failure or no boot; also a rejected submission and another failure kind",
      "action": "Render each history row and activate Continue where present",
      "expected": "Only the resumed final row offers Continue, a rejected submission keeps it with feedback, and other failures keep their current view",
      "check": "can-continue-after-recovery.test.ts, usage-limit-history-row.test.tsx and turn-error-actions.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk journey: `continue-after-limit`. A likely failure is a button that
looks correct but sends nothing or sends twice. Read the stored messages after
the reload and require exactly one `continue` message from the user.

Run from the repository root. Write the failing tests first. Unset inherited
`KANDEV_FEATURES_*` variables before browser runs. Compare both captures with the
mocks.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run i18n:ratchet)
(cd apps/web && pnpm e2e:run tests/session/provider-quota-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs, except `use-continue-turn-error.ts`.

## Dependencies

None.

## Risks

- `RecoveryHistory` must keep its hooks unconditional when it selects the row.
- The browser session needs a live mock agent, so that `continue` starts a turn.

## Parallelism

`sequential`

## Inputs

- [Usage-limit history row design](../../specs/agents/system-design/claude-session-limit-classification.md#usage-limit-history-row).
- `action-message-recovery-history.tsx`: `RecoveryHistory`, `recoveryHistoryStatus`
  and `historicalRecoveryPresentation`, which select the row and supply its fields.
- `retained-turn-failure-row.tsx`: `RetainedTurnFailureRow`, the layout to follow.
- `turn-error-actions.tsx`: `TurnErrorActions`, which gets `showDismiss`.
- `use-continue-turn-error.ts`: `useContinueTurnError`, reused without changes.
- `processed-message-filtering.ts`: `isSuccessfulAgentBootMessage`,
  `isAgentBootResumeMessage` and `isRealAgentOutput`, for the new helper.
- `usage-limit-history-row.test.tsx`: history row and continuation behavior.
- `can-continue-after-recovery.test.ts`: successful boot, fresh start, newer output
  and newer failure eligibility.
- `e2e/helpers/usage-limit.ts`: `seedUsageLimitSession`; and
  `e2e/helpers/session-error-recovery-ui.ts`, which seeds `recovery_resolutions`.

## Results

Review correction TDD: the fresh-start then resumed-boot case first returned
`true`, and the Japanese whole-sentence assertion first showed the hard-coded
ASCII period. Both fail against the old implementation and pass with the new
boot check and whole-sentence translation key. The long unbroken diagnostic
first exceeded the chat bounds in both browser projects; moving the expanded
panel below the flex header fixed the layout. The initial ASCII diagnostic test
fixture was sanitized, so the final fixture uses a long Unicode token. One
phone rerun collided with a concurrent E2E server on port 18090 and failed
before the row assertion; the final full phone run used `E2E_PORT_OFFSET=28`.

```json
[
  {
    "id": "continue-after-limit",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "aa844b2360815567ccb44cbdfa324dea3bdc2be123f7f58f39b27cb511fd7c65",
    "observed": "The first desktop E2E attempt did not render the history row because the seeded recovery action metadata had no actions entry, so the timeline did not route through RecoveryHistory.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/attempt-1-fixture-gap.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/attempt-1-fixture-gap.md": "05ce9805fa09ff2a1a5c906d7344412f7909f413b01edb056a88bb30a9dfb09e"
    },
    "verdict": "fail",
    "resolution": "The helper now seeds a Resume action, which makes the renderer route through ActionMessage and RecoveryHistory."
  },
  {
    "id": "continue-after-limit",
    "attempt": 2,
    "revision": "a26fdb844b+dirty",
    "digest": "2a07eb0ec1b34b8ac48892fd472e1e356d23da14d734666b5df36e925e9e5b14",
    "commands": [
      "cd apps/web; pnpm e2e:run --host --reuse-build --project chromium tests/session/provider-quota-recovery.spec.ts",
      "cd apps/web; pnpm e2e:run --host --reuse-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "CAPTURE_PR_ASSETS=1; inherited KANDEV_FEATURES_* variables unset.",
    "observed": "All 4 desktop and all 4 phone provider-quota cases passed. The row names the limit and shows sanitized details. Continue submits one visible continue message; it disappears after the new turn, the unsent draft remains before reload, and the persisted message is present after reload. Both viewports have no horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-desktop-final.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-mobile-visible-continue.log",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-desktop-final.log": "b8248802ad6073533e3ffc4110a2de80b03fb16fcd6df8ef0ccf84470c176a33",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-mobile-visible-continue.log": "367cd99036f8a8cf7d9eb7740131371947e0dc4cb325e671feb0a1e916b78347",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png": "771b51b6b9f89fc381667c514be6ba4b5e193fb8974f677b94133dbc985163e4",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png": "707a64f6a010cf43be89a54ceb6f626e9cc7cfbeb835e909ceb2d91f177141a4",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png": "d60661c76081a56f7f28c9b61a52d84a7097c0efdc4f1703a50014d58b3b04e6"
    },
    "verdict": "pass",
    "resolution": "Seeded a Resume action, added a phone viewport visibility assertion for Continue and reran both browser projects.",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row states the unfinished turn once and keeps details and Continue next to it.",
        "visual_verdict": "pass",
        "visual": "The neutral row and expanded provider details are readable, with no warning badge or clipped text."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message, disclosure and Continue action remain together in the transcript.",
        "visual_verdict": "pass",
        "visual": "Continue wraps below the sentence with a 44px target; after use it disappears while the transcript and draft remain readable."
      }
    }
  },
  {
    "id": "continue-after-limit",
    "attempt": 3,
    "revision": "a26fdb844b+dirty",
    "digest": "36069885f572f6b483575668c33d0f89983b3fe293f64029f5764c570c04b42b",
    "commands": [
      "cd apps/web; pnpm e2e:run --host --reuse-build --project chromium tests/session/provider-quota-recovery.spec.ts",
      "cd apps/web; pnpm e2e:run --host --reuse-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "CAPTURE_PR_ASSETS=1; inherited KANDEV_FEATURES_* variables unset.",
    "observed": "All 4 desktop and all 4 phone provider-quota cases passed with the approved mock declared as an input. Continue is visible in the phone viewport, submits exactly one user message and disappears after the new turn; the unsent draft remains before reload and the persisted message is present after reload. Both viewports have no horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-desktop-receipt.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-mobile-receipt.log",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-desktop-receipt.log": "e7cba0b2fff2be9d36d322aa34d42cb4e8e7701a0cd237a1c79ef6e4d6da77a9",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/e2e-mobile-receipt.log": "08542cc682503f31f03221f622e0132740296a9b24ba57dc81b4913cb4201ede",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png": "60d7987739ea2c7b00f52ba1f9191895994ae112634a5d0b31de5c0717d660fd",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png": "c1b50197b130df03a87f414cf841aae48ae99ac51445a016ccb7c665a610dcd5",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png": "f87cf25f033d96b65ded1763338acfb78351f423a22b0b10e53cfa42d5f40966"
    },
    "verdict": "pass",
    "resolution": "The approved mock is now in the scenario inputs; reran both browser projects and reviewed the fresh desktop, compact-phone and after-Continue captures.",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row states the unfinished turn once and keeps details and Continue next to it.",
        "visual_verdict": "pass",
        "visual": "The neutral row and expanded provider details are readable, with no warning badge or clipped text."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message, disclosure and Continue action remain together in the transcript.",
        "visual_verdict": "pass",
        "visual": "Continue wraps below the sentence with a 44px target; after use it disappears while the transcript and draft remain readable."
      }
    }
  },
  {
    "id": "continue-eligibility",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "2a07eb0ec1b34b8ac48892fd472e1e356d23da14d734666b5df36e925e9e5b14",
    "command": "cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts",
    "observed": "All 4 focused files and 47 tests passed. Only the successfully resumed final limit row offers Continue; fresh-start, later user or agent output, a newer failure and missing boot cases do not. Rejected sends retain the action with feedback, and unrelated recovery rows keep their existing controls.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/unit-tests-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/unit-tests-final.log": "32149420c60d9ff1226a4a4d410fc33a1cd0970f0ce055a2bed17f2731ee9f82"
    },
    "verdict": "pass"
  },
  {
    "id": "continue-eligibility",
    "attempt": 2,
    "revision": "a26fdb844b+dirty",
    "digest": "36069885f572f6b483575668c33d0f89983b3fe293f64029f5764c570c04b42b",
    "command": "cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts",
    "observed": "All 4 focused files and 47 tests passed again against the scenario inputs including the approved mock. Eligibility, rejected-send feedback and unchanged unrelated recovery controls remain covered.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/unit-tests-receipt.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-history-row-20261231/unit-tests-receipt.log": "56b1f473f154ec99685e22890dd5c9bd0a0c185ceaed1a8a54ded85f729b8ab9"
    },
    "verdict": "pass",
    "resolution": "Added the approved mock to the shared scenario inputs and reran the focused unit suite."
  },
  {
    "id": "continue-after-limit",
    "attempt": 4,
    "revision": "99a7a89b8e270da58b8e656b3e702ba139b3d383+dirty",
    "digest": "0eb7aa7ee9222fb19e5bb04a94cb0b9262815c95ca4241e8dbd16ce66bae1be3",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/session/provider-quota-recovery.spec.ts",
      "E2E_PORT_OFFSET=28 pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "CAPTURE_PR_ASSETS=1; inherited KANDEV_FEATURES_* variables unset; mobile E2E_PORT_OFFSET=28.",
    "observed": "All 4 desktop and 4 phone provider-quota cases passed. The long unbroken diagnostic stayed inside the chat bounds on both viewports with no document overflow. Continue sent exactly one visible message, disappeared after the turn, and left the draft in the composer before reload; after reload the row remained and the persisted continue message was present.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-desktop-final.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-phone-final-isolated.log",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-desktop-final.log": "4537d8d2454963b9da699d7a86aa7e2c8ed9c763b86d22fc89821778daf1f5ff",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-phone-final-isolated.log": "625c0dc8a6d229cd52bbfa96c0beac22ee41411c8cb3a64d8a7220099746e666",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png": "b15e50d6dfee66bc19f4f7632807cd8dfb380af9f302a70fcd0aa3b85113e812",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png": "87802ffaa1308657fcf3e82e8679310bf50271d25f0aacb7ee177562b1530976",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png": "579fe6707289fe8269f53aa1187d4e664e872463418fa4b2fb31596d45610eeb",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png": "29282f8b959f33d5e90c2f003ce959925fb2cdddeadb73f69f927f849b995eb2"
    },
    "verdict": "pass",
    "resolution": "Moved the expanded panel below the flex header and captured the four intended desktop and phone states. The isolated phone E2E run passed after the shared host's default port was occupied.",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sentence, details toggle and Continue remain together in the row header; expanded details use the available row width.",
        "visual_verdict": "pass",
        "visual": "The long provider diagnostic wraps within the desktop chat, and the row controls stay visible."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The long diagnostic stays below the row header while Continue remains reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "The expanded diagnostic wraps within the phone chat; the captured details, closed row and after-Continue states have no horizontal overflow."
      }
    }
  },
  {
    "id": "continue-eligibility",
    "attempt": 3,
    "revision": "99a7a89b8e270da58b8e656b3e702ba139b3d383+dirty",
    "digest": "0eb7aa7ee9222fb19e5bb04a94cb0b9262815c95ca4241e8dbd16ce66bae1be3",
    "command": "cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts",
    "observed": "The fresh-start followed by resumed-boot regression first failed against the old helper; after the fix, all 4 focused files and 49 tests passed. The Japanese whole-sentence punctuation regression also passed with the full-sentence locale key.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/unit-final-latest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/unit-final-latest.log": "3695458357d158b6a1582c58ccb688f9d6aece4d897aea9e3929e0dbe05f0cb6"
    },
    "verdict": "pass",
    "resolution": "Reject continuation if any later agent boot is a fresh start and translate the whole history sentence per locale."
  },
  {
    "id": "continue-after-limit",
    "attempt": 5,
    "revision": "99a7a89b8e270da58b8e656b3e702ba139b3d383+dirty",
    "digest": "35eeaa097795dca93c0b77bac3df56ffdf49b24e0a2fe56d26354f9cbd52b0fe",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/session/provider-quota-recovery.spec.ts",
      "E2E_PORT_OFFSET=28 pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "CAPTURE_PR_ASSETS=1; inherited KANDEV_FEATURES_* variables unset; mobile E2E_PORT_OFFSET=28.",
    "observed": "All 4 desktop and 4 phone provider-quota cases passed. The long unbroken diagnostic stayed inside the chat bounds on both viewports with no document overflow. Continue sent exactly one visible message, disappeared after the turn, and left the draft in the composer before reload; after reload the row remained and the persisted continue message was present.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-desktop-current-inputs.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-phone-current-inputs.log",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-desktop-current-inputs.log": "93457618443dba722ad43a4522325fd7a5e9aa231cbe44789874620012637841",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/e2e-phone-current-inputs.log": "c1f5abee4681b50991d41ce496a02c9bed26e1ee58df43ecbb4d8ab966a561ca",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png": "b15e50d6dfee66bc19f4f7632807cd8dfb380af9f302a70fcd0aa3b85113e812",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png": "87802ffaa1308657fcf3e82e8679310bf50271d25f0aacb7ee177562b1530976",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png": "579fe6707289fe8269f53aa1187d4e664e872463418fa4b2fb31596d45610eeb",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png": "29282f8b959f33d5e90c2f003ce959925fb2cdddeadb73f69f927f849b995eb2"
    },
    "verdict": "pass",
    "resolution": "Moved expanded details below the flex header and confirmed both desktop and phone bounds with the seeded long diagnostic. Captured the four intended states.",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sentence, details toggle and Continue remain together in the row header; expanded details use the available row width.",
        "visual_verdict": "pass",
        "visual": "The long provider diagnostic wraps within the desktop chat, and the row controls stay visible."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The long diagnostic stays below the row header while Continue remains reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "The expanded diagnostic wraps within the phone chat; the captured details, closed row and after-Continue states have no horizontal overflow."
      }
    }
  },
  {
    "id": "continue-eligibility",
    "attempt": 4,
    "revision": "99a7a89b8e270da58b8e656b3e702ba139b3d383+dirty",
    "digest": "35eeaa097795dca93c0b77bac3df56ffdf49b24e0a2fe56d26354f9cbd52b0fe",
    "command": "cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts",
    "observed": "All 4 focused files and 49 tests passed. The fresh-start followed by resumed-boot regression is ineligible for Continue, and the Japanese whole-sentence punctuation regression passes with the full-sentence locale key.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/unit-final-current-inputs.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-review-fix-20261231/unit-final-current-inputs.log": "10b5fedca76e5d8ab253c8cb5028b967e7db4e580e09f5372dfb7f552f1b57e5"
    },
    "verdict": "pass",
    "resolution": "Reject continuation if any later agent boot is a fresh start and translate the whole history sentence per locale."
  },
  {
    "id": "continue-after-limit",
    "attempt": 6,
    "revision": "8e00c39464174d4fe0d0e4ad315ad36442ca7b35+dirty",
    "digest": "00cd0b8b5fde273c417e6413911a6468183d762db86d21ad78ca4c079ac0c3d6",
    "commands": [
      "cd apps/web; E2E_PORT_OFFSET=2 pnpm e2e:run --host --no-build tests/session/provider-quota-recovery.spec.ts",
      "cd apps/web; E2E_PORT_OFFSET=9 pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "Web bundle rebuilt with build:e2e before the runs; CAPTURE_PR_ASSETS=true; inherited KANDEV_* variables unset; fixed free ports.",
    "observed": "All 4 desktop and 4 phone cases passed. On the phone the sentence fits one line, and Show details and Continue share the next line, aligned with the text. The details stay in the chat bounds, one continue message is sent, the draft stays and Continue is absent afterwards.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-phone.log",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-desktop.log": "dfa1ed1452d77700ae988ab47e393b06fa508dde4150cb06476c97c2b5a98d44",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-phone.log": "67404b3adbd279881693481265fd59b4ba0de47d20bd555b2db8865a61062c99",
      "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png": "7de210dfe5d27a6a72a1cfce2973e49e58f57788d2a839084ebb2235d5ac7742",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png": "a08374875355c045e61838a73874edf121d57fdd9c4c9b1ec17b3f468162760d",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone.png": "5c136eb693eaf4525b8e87b92f683d9cbfce686b01ae9a4d1955d65f3aba152a",
      "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-after-continue.png": "7b74afc26176a5de79d49da74530d735e5addf42a073e04091086bb9b97fed7c"
    },
    "verdict": "pass",
    "resolution": "QA found that the phone layout differed from the approved mock. The new layout assertion failed on 8e00c39464 (toggle top 270.25 px, expected at least 307.25 px) and passes after the controls moved below the sentence. The extra copy button was removed.",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/provider-quota-recovery-desktop-usage-limit-history-explains-the-unfinished-turn-and-continues-once--usage-limit-history-row-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sentence, one disclosure and one action on a single line; the open details have no extra control.",
        "visual_verdict": "pass",
        "visual": "Matches ui-01: neutral row, right-aligned controls and quoted details inside the chat."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-provider-quota-recovery-phone-usage-limit-history-explains-and-continues-the-unfinished-turn--usage-limit-history-row-phone-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sentence reads first, then Show details and Continue on one line below it.",
        "visual_verdict": "pass",
        "visual": "Matches ui-02: controls align with the text, targets are at least 44 px and details wrap in the chat."
      }
    }
  },
  {
    "id": "continue-eligibility",
    "attempt": 5,
    "revision": "8e00c39464174d4fe0d0e4ad315ad36442ca7b35+dirty",
    "digest": "00cd0b8b5fde273c417e6413911a6468183d762db86d21ad78ca4c079ac0c3d6",
    "command": "cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/usage-limit-history-row.test.tsx components/task/chat/messages/turn-error-actions.test.tsx hooks/can-continue-after-recovery.test.ts",
    "observed": "All 4 focused files and 49 tests passed after the QA layout changes. The details contain no button.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/unit.log": "521570a2ac0033a40b89245afce9a3f4f28b62c90789115f768b5911a29c7de1"
    },
    "verdict": "pass",
    "resolution": "Removed a redundant latest-boot condition and reran the focused suite on the QA candidate."
  },
  {
    "id": "continue-after-limit",
    "attempt": 7,
    "revision": "a61d1938303030b555adff08c0202001252bfbaf",
    "digest": "00cd0b8b5fde273c417e6413911a6468183d762db86d21ad78ca4c079ac0c3d6",
    "commands": [
      "cd apps/web; E2E_PORT_OFFSET=2 pnpm e2e:run --host --no-build tests/session/provider-quota-recovery.spec.ts",
      "cd apps/web; E2E_PORT_OFFSET=9 pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-quota-recovery.spec.ts"
    ],
    "environment": "Web bundle rebuilt with build:e2e before the runs; CAPTURE_PR_ASSETS=true; inherited KANDEV_* variables unset; fixed free ports.",
    "observed": "All 4 desktop and 4 phone cases passed. On the phone the sentence fits one line, and Show details and Continue share the next line, aligned with the text. The details stay in the chat bounds, one continue message is sent, the draft stays and Continue is absent afterwards.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-desktop-head.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-phone-head.log",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-desktop.png",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone-details.png",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone.png",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone-after-continue.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-desktop-head.log": "e743194d8d24e59b82cebb0af2592f1a435d69b43eeb28c9bca1365042713c0e",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/e2e-phone-head.log": "36b04bfac1f333fa87f5399ce602e988383eabcbfcd68cb647f020bcc8167aa7",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-desktop.png": "c5a21e77746ce08f9b96b6a6a2d050ff35f3eac707e2eecf9b73932a944dcba1",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone-details.png": "e13b7fb0ac15caf54469ff4758eb6af89be7100a7b59d0a8d88e6896bfb3a99c",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone.png": "5c136eb693eaf4525b8e87b92f683d9cbfce686b01ae9a4d1955d65f3aba152a",
      "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone-after-continue.png": "7b74afc26176a5de79d49da74530d735e5addf42a073e04091086bb9b97fed7c"
    },
    "verdict": "pass",
    "resolution": "The captures of the previous attempt were removed from the ignored capture folder before publication. Reran both projects on the committed code and stored the captures in the run folder.",
    "review": {
      "desktop": {
        "capture": "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sentence, one disclosure and one action on a single line; the open details have no extra control.",
        "visual_verdict": "pass",
        "visual": "Matches ui-01: neutral row, right-aligned controls and quoted details inside the chat."
      },
      "phone": {
        "capture": "/home/worker/.kandev/tasks/task-idfc38facc-efc5_7gcew3k6/.kandev-artifacts/runs/usage-limit-qa-20261231/captures/usage-limit-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sentence reads first, then Show details and Continue on one line below it.",
        "visual_verdict": "pass",
        "visual": "Matches ui-02: controls align with the text, targets are at least 44 px and details wrap in the chat."
      }
    }
  }
]
```
