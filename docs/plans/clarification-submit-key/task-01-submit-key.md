---
id: "01-submit-key"
specification_version: 1
title: "Follow the submit setting in custom answers"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.1
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.2
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.3
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.5
system_design:
  - ../../specs/tasks/system-design/clarification-response-reliability.md
---

# Task 01: Follow the submit setting in custom answers

## Summary

Make the custom answer in question forms use and show the key of the chat submit
setting, so that one key answers every question and sends the form.

## In scope

- The keys, hints, update placeholder and single-question Send key of the custom answer.
- Two texts in every supported locale, and one paragraph in `docs/public/sessions-and-review.md`.

## Out of scope

- The setting, its default, the composer and the header Submit button.
- A new action for Enter on the last answer when Enter is the submit key.

## Acceptance

- Under Cmd/Ctrl+Enter, Enter only adds a line, and the shown key saves, moves on and sends.
- Under Enter, the form works and looks as before.
- Touch devices are unchanged.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01. Custom answer row in a form with several questions, desktop. Covers
AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4.

```text
Setting Cmd/Ctrl+Enter
  [ Or type a custom answer...      @  [ <- Ctrl+Enter ] <- newline ]
Setting Enter (as before)
  [ Or type a custom answer...      @  [ <- Enter ] shift <- newline ]
```

UI-02. The same row for a single question, desktop. Covers
AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4.

```text
Setting Cmd/Ctrl+Enter
  [ first line                      @  [ Send Ctrl+Enter ] ]
Setting Enter (as before)
  [ first line                      @  [ Send <- ] ]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/clarification-answer-attachment-submit.test.tsx",
    "apps/web/components/task/chat/clarification-custom-input.test.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.test.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.tsx",
    "apps/web/components/task/chat/clarification-overlay-parts.tsx",
    "apps/web/components/task/chat/clarification-panel-section.test.tsx",
    "apps/web/components/task/chat/messages/clarification-request-message.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-items.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-late.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-overlay.test.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/chat/clarification-submit-key.spec.ts",
    "apps/web/e2e/tests/chat/clarification.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "keys-by-setting",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.1",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.2",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.3",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.5"
      ],
      "owner": "01-submit-key",
      "setup": "One custom answer under each submit setting, with open and complete forms, and with empty, held and over-limit input. One form with two questions, and one with three where the second is skipped.",
      "action": "Press Enter, Shift+Enter, Ctrl+Enter and Cmd+Enter with a hardware keyboard, and Enter on a touch device.",
      "expected": "Under cmd_enter, Enter adds a line and the chord saves, moves on, goes back from the last question to a skipped one, then sends. Under enter, the keys work as before. No key saves an empty or over-limit answer.",
      "check": "Run clarification-custom-input.test.tsx and clarification-input-overlay.test.tsx.",
      "surfaces": []
    },
    {
      "id": "shown-keys",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4"
      ],
      "owner": "01-submit-key",
      "setup": "The answer row under each setting, with a saved answer, with a single question, and on a touch device.",
      "action": "Read the hint, the placeholder and the Send button.",
      "expected": "Each names the key that works, for the current platform. Touch shows no key.",
      "check": "Run clarification-custom-input.test.tsx and the locale checks.",
      "surfaces": []
    },
    {
      "id": "answer-journey",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.1",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.2",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.3",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.5"
      ],
      "owner": "01-submit-key",
      "setup": "Mock agent forms with three questions and with one question, under both settings on desktop, and the existing touch form on phone.",
      "action": "Type two lines, answer every question with the submit key, and wait for the agent's reply.",
      "expected": "UI-01 and UI-02 are shown. One key answers and sends the whole form, and every answer arrives in the chat.",
      "check": "Run clarification-submit-key.spec.ts, with clarification.spec.ts and mobile-clarification.spec.ts as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/several-questions",
        "desktop/single-question",
        "desktop/enter-setting"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat components/needs-you-inbox components/quick-chat app/coordinator)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/clarification-submit-key.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/clarification.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/chat/mobile-clarification.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The setting defaults to Cmd/Ctrl+Enter, so plain Enter in this form changes for
  people who never opened the setting. The hint in the same row names the new key.

## Parallelism

`sequential`

## Inputs

- [Answer keys requirement](../../specs/tasks/requirements/clarification-response-reliability.md#req-tasks-clarification-response-reliability-003-answer-keys-follow-the-chat-submit-setting)
  and [design](../../specs/tasks/system-design/clarification-response-reliability.md#answer-keys).
- `apps/web/components/task/chat/tiptap-submit-keymap.ts`: the composer's rule for both settings.
- `apps/web/components/task/chat/composer-prompt-suggestion-hint.tsx`: the pattern
  that names the submit key with `formatShortcut`.

## Results

```json
[
  {
    "id": "keys-by-setting",
    "attempt": 1,
    "revision": "f1d06123f8 + working tree",
    "digest": "13c97999f3508e9383e1cf0b9644244462afa8446a1d1b76ff4fd9bde467eacc",
    "command": "cd apps/web && pnpm exec vitest run components/task\ncd apps/web && pnpm exec vitest run components/needs-you-inbox components/quick-chat app/coordinator",
    "observed": "9724 tests in 998 files passed. Under cmd_enter, Enter reached the textarea, Ctrl+Enter and Cmd+Enter saved an answer while a question was open and requested the final submit once the form was complete. Two questions were answered and sent once with one key. The cases for the enter setting and touch passed unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-task.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-other.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-task.log": "d23c391abf0bf3c6476041d6b3fa225796df7e3ce4c0105da8be9b39353d1439",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-other.log": "f08217577eb96326e2bedf5b7cf6971722b276b8072f32bedcb3808df33beba9"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "shown-keys",
    "attempt": 1,
    "revision": "f1d06123f8 + working tree",
    "digest": "13c97999f3508e9383e1cf0b9644244462afa8446a1d1b76ff4fd9bde467eacc",
    "command": "cd apps/web && pnpm exec vitest run components/task\ncd apps/web && pnpm exec vitest run components/needs-you-inbox components/quick-chat app/coordinator\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "The row, the update placeholder and the single-question Send button named Ctrl+Enter under cmd_enter and Enter under enter. Touch showed no key. All locales have both new texts.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-task.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/web-task.log": "d23c391abf0bf3c6476041d6b3fa225796df7e3ce4c0105da8be9b39353d1439",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/static.log": "7ef52b4469ec1a79a8a39936bcba321db351fc8287369484283d4217e5c32295"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "answer-journey",
    "attempt": 1,
    "revision": "f1d06123f8 + working tree",
    "digest": "13c97999f3508e9383e1cf0b9644244462afa8446a1d1b76ff4fd9bde467eacc",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/clarification-submit-key.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/clarification.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/chat/mobile-clarification.spec.ts -- --retries=0",
    "observed": "One key answered three questions and sent them, and both lines of the first answer arrived in the chat. A single question kept Enter as a new line. Under enter, Enter saved the answer and moved on. The control files passed: 29 tests on desktop and 17 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/e2e-new.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/e2e-new.log": "ea60b71ed7e30f1212ba6731309a74ad520f1790410bd1c57f2891895854b8c3",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/control-desktop.log": "4cd4d3480c0d18fc45531f9adbcda9531d920cd3c2ab3c83542964a5d67e13a8",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/control-phone.log": "83688a02f7596368b845c8a1e96c337a5b1c6b22ccda9ee85078c451726f54f2",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-several.png": "0ea4885af5fd7cd8e764e10cd1304c2afd0227d19b93161e76c1f8decdfe1c04",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-single.png": "4eec3efe8a18c5380ba6d14514236fd2adaf907486407c391afda521c11c6745",
      "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-enter.png": "b5e2fb96e2bfa9fefd60721d05833ba82b5d892708709dad185b4cb1dd146f51"
    },
    "verdict": "pass",
    "review": {
      "desktop/several-questions": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-several.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new element. The existing hint names the key that works.",
        "visual_verdict": "pass",
        "visual": "Ctrl+Enter and the new line hint fit in the row beside a two-line answer."
      },
      "desktop/single-question": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-single.png",
        "simplicity_verdict": "pass",
        "simplicity": "The key replaces the Enter icon inside Send.",
        "visual_verdict": "pass",
        "visual": "Send Ctrl+Enter stays on one line and the answer keeps its width."
      },
      "desktop/enter-setting": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a1/desktop-enter.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row as before the change.",
        "visual_verdict": "pass",
        "visual": "Enter and the Shift+Enter hint are unchanged."
      }
    }
  },
  {
    "id": "keys-by-setting",
    "attempt": 2,
    "revision": "f1d06123f8 + working tree",
    "digest": "68c03ccc2656ff80764ea5e827345f86ba509f5f00f152dc4f5bee594d3691a2",
    "command": "cd apps/web && pnpm exec vitest run components/task\ncd apps/web && pnpm exec vitest run components/needs-you-inbox components/quick-chat app/coordinator",
    "observed": "9725 tests in 998 files passed. Under cmd_enter, Enter reached the textarea, Ctrl+Enter and Cmd+Enter saved an answer while a question was open and requested the final submit once the form was complete. Two questions were answered and sent once with one key. From the last question it went back to a skipped one. The cases for the enter setting and touch passed unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-task.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-other.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-task.log": "2efd95d2157670ce1d2aed9d5e74ae476d083db3b65845cce78699b15eeff5b8",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-other.log": "0e97da7f8ce10b02976b8a87070f9c721855c49945c04ee3ee9ea716bdc52a3e"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the submit key goes from the last question back to the first one without an answer. All checks ran again on the final code."
  },
  {
    "id": "shown-keys",
    "attempt": 2,
    "revision": "f1d06123f8 + working tree",
    "digest": "68c03ccc2656ff80764ea5e827345f86ba509f5f00f152dc4f5bee594d3691a2",
    "command": "cd apps/web && pnpm exec vitest run components/task\ncd apps/web && pnpm exec vitest run components/needs-you-inbox components/quick-chat app/coordinator\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "The row, the update placeholder and the single-question Send button named Ctrl+Enter under cmd_enter and Enter under enter. Touch showed no key. All locales have both new texts.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-task.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/web-task.log": "2efd95d2157670ce1d2aed9d5e74ae476d083db3b65845cce78699b15eeff5b8",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/static.log": "a1db55d30daa5f714657330b9ee5850d6cf2f0bd0461d785258a160020f2b53f"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the submit key goes from the last question back to the first one without an answer. All checks ran again on the final code."
  },
  {
    "id": "answer-journey",
    "attempt": 2,
    "revision": "f1d06123f8 + working tree",
    "digest": "68c03ccc2656ff80764ea5e827345f86ba509f5f00f152dc4f5bee594d3691a2",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/clarification-submit-key.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/clarification.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/chat/mobile-clarification.spec.ts -- --retries=0",
    "observed": "One key answered three questions and sent them, and both lines of the first answer arrived in the chat. A single question kept Enter as a new line. Under enter, Enter saved the answer and moved on. The control files passed: 29 tests on desktop and 17 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/e2e-new.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/control-desktop.log",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/e2e-new.log": "f4420aeb1a0d21f8858144a0f48494167aeb4db40ff96873145abeec6a6aa6e9",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/control-desktop.log": "4cd4d3480c0d18fc45531f9adbcda9531d920cd3c2ab3c83542964a5d67e13a8",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/control-phone.log": "83688a02f7596368b845c8a1e96c337a5b1c6b22ccda9ee85078c451726f54f2",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-several.png": "664ae816df983cc8a32c79fac7008e444a5d8080141600c69ad3ffeedff3f57f",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-single.png": "6dd99cbafdb23b6b49e85d1912d555580c3d978cd9ecd0a04016c28805b36fd8",
      "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-enter.png": "b5e2fb96e2bfa9fefd60721d05833ba82b5d892708709dad185b4cb1dd146f51"
    },
    "verdict": "pass",
    "review": {
      "desktop/several-questions": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-several.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new element. The existing hint names the key that works.",
        "visual_verdict": "pass",
        "visual": "Ctrl+Enter and the new line hint fit in the row beside a two-line answer."
      },
      "desktop/single-question": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-single.png",
        "simplicity_verdict": "pass",
        "simplicity": "The key replaces the Enter icon inside Send.",
        "visual_verdict": "pass",
        "visual": "Send Ctrl+Enter stays on one line and the answer keeps its width."
      },
      "desktop/enter-setting": {
        "capture": "~/.cache/kdev-control/runs/clarification-submit-key/a2/desktop-enter.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row as before the change.",
        "visual_verdict": "pass",
        "visual": "Enter and the Shift+Enter hint are unchanged."
      }
    },
    "resolution": "After a review, the submit key goes from the last question back to the first one without an answer. All checks ran again on the final code."
  }
]
```
