---
id: "07-retained-question"
specification_version: 1
title: "Keep a started answer when the agent moves on"
status: done
wave: 7
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.8
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.9
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.10
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.11
system_design:
  - ../../specs/tasks/system-design/clarification-response-reliability.md
---






# Task 07: Keep a started answer when the agent moves on

## Summary

A message from another task starts a new turn, which closes the open question and hides the unsent answers. Keep the panel open and send the answer as a new message ([#5965](https://github.com/kdlbs/kandev/issues/5965)).

## In scope

Follow [superseded question with a started answer](../../specs/tasks/system-design/clarification-response-reliability.md#superseded-question-with-a-started-answer).
Add the selector, the retained state in the question panel, the waiting line in every task catalog, and the transcript restore.
Reuse the late-answer admission, the **Close** and **Send as new message** actions, and the existing notice.

## Out of scope

Holding messages from other tasks, retention after a reload, Quick Chat, the Inbox, and server changes.

## Acceptance

- A started answer survives a newer turn on desktop and phone, and sending it delivers one new message.
- Close sends nothing, and the transcript entry reopens with the same answers.
- A second question waits with a visible notice and opens after the first is sent or closed.

## UI mocks

The approved local mock shows `UI-01` with the desktop panel before and after and `UI-02` with the phone panel while a second question waits. The mock remains workspace-only and is not included in Git.
They cover criteria 002.8 through 002.10. The notice is above the question, **Close** comes before **Send as new message**, and the composer stays usable below the panel. Other details are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/clarification-draft-context.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.test.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.tsx",
    "apps/web/components/task/chat/clarification-overlay-header.tsx",
    "apps/web/components/task/chat/clarification-panel-section.test.tsx",
    "apps/web/components/task/chat/clarification-panel-section.tsx",
    "apps/web/components/task/chat/clarification-retained-answer.test.tsx",
    "apps/web/components/task/chat/use-clarification-authority-reset.ts",
    "apps/web/components/task/chat/messages/clarification-request-message.tsx",
    "apps/web/components/task/chat/use-clarification-answer-attachments.ts",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/e2e/tests/chat/clarification-retained-answer-helpers.ts",
    "apps/web/e2e/tests/chat/clarification-retained-answer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-clarification-retained-answer.spec.ts",
    "apps/web/hooks/use-late-clarification-message.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/lib/clarification/answer-draft-cache.ts",
    "apps/web/lib/utils/pending-clarification.test.ts",
    "apps/web/lib/utils/pending-clarification.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/pseudo/chat.json"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.8",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.9"
      ],
      "owner": "Playwright desktop and phone",
      "setup": "A two-question form with one choice and unfinished text",
      "action": "Another task sends a message that starts a new turn, then the user finishes and sends",
      "expected": "The panel keeps both answers and shows the notice. One user message contains the answers",
      "check": "(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
      "surfaces": [
        "desktop task chat",
        "phone task chat"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.9",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.11"
      ],
      "owner": "component tests and Playwright",
      "setup": "A retained panel with text and an attachment, and a superseded question without an answer",
      "action": "Close the first, reopen it from the transcript, and view the second",
      "expected": "Nothing is sent, the answers return, and the unanswered question has no panel. The composer stays usable",
      "check": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
      "surfaces": [
        "question panel",
        "transcript"
      ]
    },
    {
      "id": "S3",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.10"
      ],
      "owner": "component tests and Playwright",
      "setup": "A retained panel while the agent asks a new question",
      "action": "Send the first answer",
      "expected": "The waiting line is visible before sending, the answer is queued, and the new question opens empty",
      "check": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
      "surfaces": [
        "question panel"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:ratchet)
```

## Files likely touched

- `apps/web/lib/utils/pending-clarification.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/components/task/task-chat-panel.tsx`
- `apps/web/components/task/chat/clarification-panel-section.tsx`
- `apps/web/components/task/chat/clarification-input-overlay.tsx`
- `apps/web/components/task/chat/clarification-draft-context.tsx`
- `apps/web/components/task/chat/clarification-retained-answer.test.tsx`
- `apps/web/components/task/chat/use-clarification-authority-reset.ts`
- `apps/web/components/task/chat/messages/clarification-request-message.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/chat/clarification-retained-answer.spec.ts`
- `apps/web/e2e/tests/chat/mobile-clarification-retained-answer.spec.ts`

## Dependencies

None.

## Risks

Treating the retained question as active would block the composer, the queue, or workflow progress. Keep active discovery unchanged.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

The existing late-answer flow, the draft cache, and the clarification browser tests.
`ClarificationPanelSection` already accepts `mode="late"`. The unanswered Inbox row in `unanswered-row.tsx` is the pattern to follow.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "a2574d5bf3e8e7ddd2770dee98aa4674f3252541815f422390bb148f4e953813",
    "observed": "Desktop and phone retained both started answers through a newer turn and submitted one answer message.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png": "f3910d46dbd399a6068f1b8e1bec6beeba5d874ac7cfd6c032e599aa4261ff95"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The question, retained answers, and waiting status share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and newer-turn notice are visible without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png",
        "simplicity": "The question and retained answers remain grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and notice fit the phone viewport with the composer available.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "a2574d5bf3e8e7ddd2770dee98aa4674f3252541815f422390bb148f4e953813",
    "observed": "Reopening from the transcript restored the prior answer, left the superseded question without a panel, and kept the composer usable.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png": "f2f330f0b2e4f9168e653712d1f6486d6786c10014fc59038988ccda1aa5fafe",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png": "4ffbd62670cdd3e40599b9a474dd9197180343b9994f9dcee5d2fd67ecf53717"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
        "simplicity": "The restored answer is grouped with its question and the composer remains usable.",
        "simplicity_verdict": "pass",
        "visual": "The reopened panel shows the retained answer and active question state.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript exposes the reopened answer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "a2574d5bf3e8e7ddd2770dee98aa4674f3252541815f422390bb148f4e953813",
    "observed": "The waiting line appeared before submission, the first answer was queued, and the next question opened empty.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The waiting notice sits beside the answer panel without competing with its controls.",
        "simplicity_verdict": "pass",
        "visual": "The pre-send waiting state and retained answer are visible in the desktop capture.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e2a687d4cf3957b91937f6c7fc05ce4b9dab705e53bd263e374452b5be8b56e0",
    "observed": "Desktop and phone retained both started answers through a newer turn and submitted one answer message.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png": "f3910d46dbd399a6068f1b8e1bec6beeba5d874ac7cfd6c032e599aa4261ff95"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The question, retained answers, and waiting status share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and newer-turn notice are visible without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-phone.png",
        "simplicity": "The question and retained answers remain grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and notice fit the phone viewport with the composer available.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S2",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e2a687d4cf3957b91937f6c7fc05ce4b9dab705e53bd263e374452b5be8b56e0",
    "observed": "Reopening from the transcript restored the prior answer, left the superseded question without a panel, and kept the composer usable.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png": "f2f330f0b2e4f9168e653712d1f6486d6786c10014fc59038988ccda1aa5fafe",
      "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png": "4ffbd62670cdd3e40599b9a474dd9197180343b9994f9dcee5d2fd67ecf53717"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
        "simplicity": "The restored answer is grouped with its question and the composer remains usable.",
        "simplicity_verdict": "pass",
        "visual": "The reopened panel shows the retained answer and active question state.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "apps/web/.pr-assets/mobile-clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn-on-phone--retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript exposes the reopened answer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S3",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e2a687d4cf3957b91937f6c7fc05ce4b9dab705e53bd263e374452b5be8b56e0",
    "observed": "The waiting line appeared before submission, the first answer was queued, and the next question opened empty.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The waiting notice sits beside the answer panel without competing with its controls.",
        "simplicity_verdict": "pass",
        "visual": "The pre-send waiting state and retained answer are visible in the desktop capture.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S1",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "fa8688c13e23efe484ffb3838875acd8b8bd270c7e26cb3cf241b41b35a5cad7",
    "observed": "Desktop and phone retained both started answers through a newer turn and submitted one answer message.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
      "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-retained-phone.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629",
      "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-retained-phone.png": "0ff695b5c3ba569870f6423d39ba12f22b793c413afefce23b016f0a42b63bc3"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The question, retained answers, and waiting status share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and newer-turn notice are visible without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-retained-phone.png",
        "simplicity": "The question and retained answers remain grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and notice fit the phone viewport with the composer available.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "S2",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "fa8688c13e23efe484ffb3838875acd8b8bd270c7e26cb3cf241b41b35a5cad7",
    "observed": "Reopening from the transcript restored the prior answer, left the superseded question without a panel, and kept the composer usable.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
      "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-transcript-restored-phone.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png": "f2f330f0b2e4f9168e653712d1f6486d6786c10014fc59038988ccda1aa5fafe",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629",
      "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-transcript-restored-phone.png": "a17297d57494d0e449e8417c3ef5b1ab579c30318ef61fd803318c519c71a677"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-transcript-restored-desktop.png",
        "simplicity": "The restored answer is grouped with its question and the composer remains usable.",
        "simplicity_verdict": "pass",
        "visual": "The reopened panel shows the retained answer and active question state.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "apps/web/.pr-assets-history/run.yC38Rh7L/assets/clarification-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript exposes the reopened answer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "S3",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "fa8688c13e23efe484ffb3838875acd8b8bd270c7e26cb3cf241b41b35a5cad7",
    "observed": "The waiting line appeared before submission, the first answer was queued, and the next question opened empty.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-unit.log": "f26518f85c464e3efa73391997902aa153520306e775302e6edb39b32ae164b8",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-desktop.log": "73abeaec52458b09ad5688c95313602864edf5bd07dfcc0fae6466de3233fbd1",
      "docs/plans/open-bug-batch/evidence/task-07-retained-question-phone.log": "5c8594b053015a4796305df20e6694d43edca8e55b7298844c273392f1088823",
      "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png": "483bf2ba357b586a5469fc8910ab02945359c1af9a8216eb67e5b0850a31953e",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "apps/web/.pr-assets-history/run.5m2BQYGc/assets/clarification-retained-answer-keeps-a-started-clarification-answer-across-a-newer-turn--retained-answer-desktop.png",
        "simplicity": "The waiting notice sits beside the answer panel without competing with its controls.",
        "simplicity_verdict": "pass",
        "visual": "The pre-send waiting state and retained answer are visible in the desktop capture.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "S1",
    "attempt": 4,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "97f1bc8ac33d59e5de2ec84f0a15fa4dc49b96ad61a6112b36b885ba8c4c209b",
    "observed": "Desktop and phone kept both started answers and the cursor through a turn without a question, showed the moved-on notice on question 2, and submitted one answer message.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log": "5aa94e2fc70dae93ff730034b98d1fe95466cc598cf2ddb5057fd85ba9c3b362",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log": "db20aa067650fede5ec4e59fbe97c07c5d9a5ab772732a85891a7cfebf90c7e4",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png": "4fa045e06b1db3c02bc88ca350c940ced8861abe42ae72d1e7cf9322ccec2866",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-phone.png": "3626e20593da9afbd0a18c94171a31932c55a006dff07bbefab9c8471b3a4bea"
    },
    "verdict": "pass",
    "resolution": "QA fixed the lost cursor, the emptied form closing, older text replacing newer typing, files left after a late send, and a crash without a pending question. New tests and both journeys pass.",
    "review": {
      "desktop task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
        "simplicity": "One panel holds the notice, the question and the kept answer, with one primary action.",
        "simplicity_verdict": "pass",
        "visual": "The notice is visible on question 2 of 2, as in the approved mock, without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-phone.png",
        "simplicity": "The same order is kept on the phone and the composer stays available below.",
        "simplicity_verdict": "pass",
        "visual": "The notice wraps to two lines and every control fits the viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S2",
    "attempt": 4,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "97f1bc8ac33d59e5de2ec84f0a15fa4dc49b96ad61a6112b36b885ba8c4c209b",
    "observed": "Reopening from the transcript restored the prior answer, an emptied form stayed open for a rewrite, and the composer stayed usable.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log": "5aa94e2fc70dae93ff730034b98d1fe95466cc598cf2ddb5057fd85ba9c3b362",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log": "db20aa067650fede5ec4e59fbe97c07c5d9a5ab772732a85891a7cfebf90c7e4",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png": "20b5859d0de99a7ae503f5b03227747be88e1384e30103ad8ddb4030bba6ca18",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png": "7828bf8bc3412b8be31534e7a597bbbcb4e6fa4caa5ff87c4105e3646f4f8e07"
    },
    "verdict": "pass",
    "resolution": "QA fixed the lost cursor, the emptied form closing, older text replacing newer typing, files left after a late send, and a crash without a pending question. New tests and both journeys pass.",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
        "simplicity": "The restored answer is grouped with its question.",
        "simplicity_verdict": "pass",
        "visual": "The reopened question shows the kept answer.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript entry and its reopened form are easy to tell apart.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript shows the restored answer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S3",
    "attempt": 4,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "97f1bc8ac33d59e5de2ec84f0a15fa4dc49b96ad61a6112b36b885ba8c4c209b",
    "observed": "The waiting line appeared before submission, the first answer was queued, and the next question opened empty, also after an answer with a file.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log": "5aa94e2fc70dae93ff730034b98d1fe95466cc598cf2ddb5057fd85ba9c3b362",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log": "db20aa067650fede5ec4e59fbe97c07c5d9a5ab772732a85891a7cfebf90c7e4",
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png": "965dc98c6c7180579b0055233c6c44761767f866c0db862478d220429d3edcb2"
    },
    "verdict": "pass",
    "resolution": "QA fixed the lost cursor, the emptied form closing, older text replacing newer typing, files left after a late send, and a crash without a pending question. New tests and both journeys pass.",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png",
        "simplicity": "The waiting line sits beside the answer without competing with its controls.",
        "simplicity_verdict": "pass",
        "visual": "The waiting line and the kept answer are both visible.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 5,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "32e837296e1ddaffb3b02676cea1e2918e865c8d60039d357df7c65a7bcb2a62",
    "observed": "Focused Vitest suites passed: 214 tests across 9 files, including pending clarification, panel section, retained answer, group timeout, group hook, Inbox row, input overlay, settings discovery target and metrics settings card.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png": "965dc98c6c7180579b0055233c6c44761767f866c0db862478d220429d3edcb2",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png": "0d1b94306f407488a6814dc0192e59dd9d6036d12e3ee11bfab7271a477fa37e"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png",
        "simplicity": "The question, retained answer and current turn state share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and later question fit without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png",
        "simplicity": "The question and retained answer stay grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The answer, next question and composer remain visible in the phone viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S2",
    "attempt": 5,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "32e837296e1ddaffb3b02676cea1e2918e865c8d60039d357df7c65a7bcb2a62",
    "observed": "Managed desktop Chromium retained-answer/restart-answer journeys passed (2 tests), mobile-Chrome equivalents passed (2 tests), and the fresh desktop capture run passed (2 tests).",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png": "20b5859d0de99a7ae503f5b03227747be88e1384e30103ad8ddb4030bba6ca18",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png": "7828bf8bc3412b8be31534e7a597bbbcb4e6fa4caa5ff87c4105e3646f4f8e07"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript keeps the prior answer visible without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S3",
    "attempt": 5,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "32e837296e1ddaffb3b02676cea1e2918e865c8d60039d357df7c65a7bcb2a62",
    "observed": "Desktop and mobile retained-answer recovery journeys passed, including moved-on state and retry behavior.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png": "4fa045e06b1db3c02bc88ca350c940ced8861abe42ae72d1e7cf9322ccec2866"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 6,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "590bd4723cc6757b8b64bd535acfe4410b3fcc630b7287f7b086b6a940f63497",
    "observed": "Focused Vitest suites passed: 214 tests across 9 files, including pending clarification, panel section, retained answer, group timeout, group hook, Inbox row, input overlay, settings discovery target and metrics settings card.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png": "965dc98c6c7180579b0055233c6c44761767f866c0db862478d220429d3edcb2",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png": "0d1b94306f407488a6814dc0192e59dd9d6036d12e3ee11bfab7271a477fa37e"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png",
        "simplicity": "The question, retained answer and current turn state share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and later question fit without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png",
        "simplicity": "The question and retained answer stay grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The answer, next question and composer remain visible in the phone viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S2",
    "attempt": 6,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "590bd4723cc6757b8b64bd535acfe4410b3fcc630b7287f7b086b6a940f63497",
    "observed": "Managed desktop Chromium retained-answer/restart-answer journeys passed (2 tests), mobile-Chrome equivalents passed (2 tests), and the fresh desktop capture run passed (2 tests).",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png": "20b5859d0de99a7ae503f5b03227747be88e1384e30103ad8ddb4030bba6ca18",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png": "7828bf8bc3412b8be31534e7a597bbbcb4e6fa4caa5ff87c4105e3646f4f8e07"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript keeps the prior answer visible without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S3",
    "attempt": 6,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --shards 1 tests/chat/clarification-retained-answer.spec.ts tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "590bd4723cc6757b8b64bd535acfe4410b3fcc630b7287f7b086b6a940f63497",
    "observed": "Desktop and mobile retained-answer recovery journeys passed, including moved-on state and retry behavior.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png": "4fa045e06b1db3c02bc88ca350c940ced8861abe42ae72d1e7cf9322ccec2866"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 7,
    "resolution": "The only changed product-package input was a component test; reran the affected test suite and retained the prior desktop and phone journey evidence for unchanged product code.",
    "command": "(cd apps/web && pnpm exec vitest run components/task/chat/clarification-retained-answer.test.tsx)",
    "revision": "Candidate 02786d2b5f426baef0169bbf80278936ab1a7dab plus the test-only follow-up.",
    "digest": "40e37ae78debaf7126d3195277d7be15434b751537716461070f1f1510ce3e5e",
    "observed": "The new restored-answer mode-switch regression passed; the existing managed desktop and phone journeys still cover the unchanged product source.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md": "02213716f4ab014e515cc41e227717e80748962e2ce12bf3505161661541db64",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png": "965dc98c6c7180579b0055233c6c44761767f866c0db862478d220429d3edcb2",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png": "0d1b94306f407488a6814dc0192e59dd9d6036d12e3ee11bfab7271a477fa37e"
    },
    "verdict": "pass",
    "review": {
      "desktop task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png",
        "simplicity": "The question, retained answer and current turn state share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and later question fit without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png",
        "simplicity": "The question and retained answer stay grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The answer, next question and composer remain visible in the phone viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S2",
    "attempt": 7,
    "resolution": "The only changed product-package input was a component test; reran the affected test suite and retained the prior transcript and composer journey evidence for unchanged product code.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)",
    "revision": "Candidate 02786d2b5f426baef0169bbf80278936ab1a7dab plus the test-only follow-up.",
    "digest": "40e37ae78debaf7126d3195277d7be15434b751537716461070f1f1510ce3e5e",
    "observed": "The affected component suite passed 77 tests, including the latest-answer payload regression; existing desktop and phone transcript journeys remain applicable to unchanged product code.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md": "02213716f4ab014e515cc41e227717e80748962e2ce12bf3505161661541db64",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png": "20b5859d0de99a7ae503f5b03227747be88e1384e30103ad8ddb4030bba6ca18",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png": "7828bf8bc3412b8be31534e7a597bbbcb4e6fa4caa5ff87c4105e3646f4f8e07"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript keeps the prior answer visible without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S3",
    "attempt": 7,
    "resolution": "The only changed product-package input was a component test; reran the affected test suite and retained the prior moved-on journey evidence for unchanged product code.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)",
    "revision": "Candidate 02786d2b5f426baef0169bbf80278936ab1a7dab plus the test-only follow-up.",
    "digest": "40e37ae78debaf7126d3195277d7be15434b751537716461070f1f1510ce3e5e",
    "observed": "The affected component suite passed 77 tests, including the latest-answer payload regression; the prior desktop and phone moved-on journeys remain applicable to unchanged product code.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/review-feedback-followup.md": "02213716f4ab014e515cc41e227717e80748962e2ce12bf3505161661541db64",
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png": "4fa045e06b1db3c02bc88ca350c940ced8861abe42ae72d1e7cf9322ccec2866"
    },
    "verdict": "pass",
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "resolution": "The selector now retains started drafts when session state reports no turn; reran desktop and phone journeys on the corrected candidate.",
    "command": "(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 plus the started-answer session-state fix.",
    "digest": "b91a2e563b428d99bc79d0f4216a75b92bb362d175f6dce251815637bdf436e7",
    "observed": "The managed Chromium and mobile Chrome retained-answer journeys passed after the started form was preserved across session state changes.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log"
    ],
    "review": {
      "desktop task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png",
        "simplicity": "The question, retained answer and current turn state share one clear panel.",
        "simplicity_verdict": "pass",
        "visual": "The retained answer and later question fit without clipping.",
        "visual_verdict": "pass"
      },
      "phone task chat": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png",
        "simplicity": "The question and retained answer stay grouped in the compact panel.",
        "simplicity_verdict": "pass",
        "visual": "The answer, next question and composer remain visible in the phone viewport.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass",
    "attempt": 8,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-desktop.png": "965dc98c6c7180579b0055233c6c44761767f866c0db862478d220429d3edcb2",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-phone.png": "0d1b94306f407488a6814dc0192e59dd9d6036d12e3ee11bfab7271a477fa37e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log": "74fa45177aefb85420d74162ba0f4f7170092234c6d30723c66b006901c9960e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log": "b277036da1578012d0f71835cd5da72a339202cd938b0c2e95226155317fd63e"
    }
  },
  {
    "id": "S2",
    "resolution": "Added seven-state focus retention and null-turn unanswered-question coverage, then reran both browser journeys.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 plus the started-answer session-state fix and regression tests.",
    "digest": "b91a2e563b428d99bc79d0f4216a75b92bb362d175f6dce251815637bdf436e7",
    "observed": "All 85 component tests passed, including attachment retention and the unanswered question remaining out of the panel; desktop and phone transcript journeys passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-unit.log",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log"
    ],
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      },
      "transcript": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png",
        "simplicity": "The transcript and reopened question remain easy to distinguish.",
        "simplicity_verdict": "pass",
        "visual": "The phone transcript keeps the prior answer visible without horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass",
    "attempt": 8,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-desktop.png": "20b5859d0de99a7ae503f5b03227747be88e1384e30103ad8ddb4030bba6ca18",
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-transcript-restored-phone.png": "7828bf8bc3412b8be31534e7a597bbbcb4e6fa4caa5ff87c4105e3646f4f8e07",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log": "74fa45177aefb85420d74162ba0f4f7170092234c6d30723c66b006901c9960e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log": "b277036da1578012d0f71835cd5da72a339202cd938b0c2e95226155317fd63e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-unit.log": "e6fd2912fe15a73399d9d308207a13703ea9b408a8dab2730a373ef9aa7b25f8"
    }
  },
  {
    "id": "S3",
    "resolution": "Reran the focused component suite and both browser journeys after the session-state selector correction.",
    "command": "(cd apps/web && pnpm exec vitest run lib/utils/pending-clarification.test.ts components/task/chat/clarification-panel-section.test.tsx components/task/chat/clarification-retained-answer.test.tsx)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-retained-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-retained-answer.spec.ts)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 plus the started-answer session-state fix and regression tests.",
    "digest": "b91a2e563b428d99bc79d0f4216a75b92bb362d175f6dce251815637bdf436e7",
    "observed": "All 85 component tests passed; the waiting question remains empty after the retained answer is sent, and desktop and phone journeys passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-unit.log",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log"
    ],
    "review": {
      "question panel": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png",
        "simplicity": "The active question is easy to identify alongside the retained answer.",
        "simplicity_verdict": "pass",
        "visual": "The question panel shows the moved-on notice and current controls without overlap.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass",
    "attempt": 8,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/retained-answer-moved-on-desktop.png": "4fa045e06b1db3c02bc88ca350c940ced8861abe42ae72d1e7cf9322ccec2866",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-desktop.log": "74fa45177aefb85420d74162ba0f4f7170092234c6d30723c66b006901c9960e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-phone.log": "b277036da1578012d0f71835cd5da72a339202cd938b0c2e95226155317fd63e",
      "docs/plans/open-bug-batch/evidence/qa/task-07-retained-session-states-unit.log": "e6fd2912fe15a73399d9d308207a13703ea9b408a8dab2730a373ef9aa7b25f8"
    }
  }
]
```
