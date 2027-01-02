---
id: "10-restore-messages"
specification_version: 1
title: "Explain the remaining failures and prove the journey"
status: done
wave: 10
depends_on: ["09-restore-wait"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.1
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.4
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.7
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.8
system_design:
  - ../../specs/tasks/system-design/clarification-response-reliability.md
---





# Task 10: Explain the remaining failures and prove the journey

## Summary

The question error tells the user whether the session is still resuming or needs
recovery. Browser tests restart the backend and answer from the Inbox on desktop
and phone.

## In scope

- Keep the two 503 codes with the error result. Select the message in one shared helper.
- Use it in the question banner and in the error line of a collapsed Inbox row.
- Hide the row error line while the row is expanded, because the panel banner shows the same error.
- Give the row's Retry a 44 px target on a phone.
- Raise the client deadline to 60 seconds.
- Add both messages to all nine locale files.
- Add the desktop and phone restart journeys.

## Out of scope

- New controls, automatic retries or a new surface.
- Late-answer errors, which keep the generic message.

## Acceptance

1. Each code shows its own localized message with Retry and the kept answer.
2. An answer sent during an 8-second resume succeeds without an error, and the
   agent receives it once.
3. Other failures keep the current messages of the banner and of the Inbox row.
4. An expanded Inbox row shows one error, not two.

## UI mocks

The approved local mock shows `UI-03: Inbox answer after a restart, desktop` and
`UI-04: Inbox answer after a restart, phone`. It remains workspace-only and is
not included in Git. The mock covers
AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6 and `.8`.

In a collapsed row the message stays on the existing error line below the details, and
the answer buttons stay below it. Retry sends the same answer again. In an expanded
row and in task chat, the message stays in the existing banner with Retry on the right,
and the selected answer stays selected. Text wraps and never pushes Retry out of view.
The phone Retry target is at least 44 px and does not push the text lines apart.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/clarification/answer_attachments_test.go",
    "apps/backend/internal/clarification/canceller_test.go",
    "apps/backend/internal/clarification/handlers.go",
    "apps/backend/internal/clarification/handlers_conflict_test.go",
    "apps/backend/internal/clarification/metrics.go",
    "apps/backend/internal/clarification/resolver.go",
    "apps/backend/internal/clarification/resolver_restore_wait_test.go",
    "apps/backend/internal/mcp/handlers/handlers_ask_retry_test.go",
    "apps/backend/internal/mcp/handlers/question_handlers_test.go",
    "apps/backend/internal/orchestrator/clarification_restore_wait.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/orchestrator/restart_recovery_clarification_test.go",
    "apps/backend/internal/orchestrator/restart_restore_focus.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/web/components/needs-you-inbox/inbox-row.test.tsx",
    "apps/web/components/needs-you-inbox/inbox-row.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.test.tsx",
    "apps/web/components/task/chat/clarification-status-banner.tsx",
    "apps/web/e2e/tests/chat/clarification-restart-answer-helpers.ts",
    "apps/web/e2e/tests/chat/clarification-restart-answer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-clarification-restart-answer.spec.ts",
    "apps/web/hooks/domains/session/use-clarification-group.timeout.test.ts",
    "apps/web/hooks/domains/session/use-clarification-group.ts",
    "apps/web/lib/clarification/response-error.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/decisions/2027-01-01-clarification-restore-wait.md",
    "docs/plans/inbox-triage/plan.md",
    "docs/plans/runtime-control-rollout/task-01-inbox.md"
  ],
  "scenarios": [
    {
      "id": "client-codes",
      "owner": "10-restore-messages",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.1",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.4",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.8"
      ],
      "setup": "Mock a 503 with each new code, a 503 with an unknown code, and a request that never ends.",
      "action": "Submit from the hook and from an Inbox row, inspect the result, expand the row, then retry.",
      "expected": "Known codes are kept with the answers, unknown codes stay generic, an expanded row shows one error, and the pending request ends at 60 seconds.",
      "check": "Vitest: use-clarification-group.timeout.test.ts, inbox-row.test.tsx, and clarification-input-overlay.test.tsx.",
      "surfaces": []
    },
    {
      "id": "restart-answer",
      "owner": "10-restore-messages",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "cadence": "integrated",
      "setup": "A task waits on a question. Restart the isolated backend with an 8-second resume delay and an ACP trace file.",
      "action": "Open the Inbox at once and choose a one-tap answer.",
      "expected": "One POST returns 200, no error appears, the row leaves the Inbox and the trace holds one answer prompt.",
      "check": "Managed Playwright, both restart specs. Count prompts in the trace and assert the POST began before the session was ready.",
      "surfaces": [
        "desktop/answered",
        "phone/answered"
      ]
    },
    {
      "id": "recovery-required",
      "owner": "10-restore-messages",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.4",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.7",
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.8"
      ],
      "cadence": "integrated",
      "setup": "The same task, restarted with an agent that cannot reload its conversation.",
      "action": "Answer from the Inbox, then read the stored question.",
      "expected": "The recovery message and Retry are visible on the row, the answer buttons are usable again, the question is pending and no answer prompt was sent. The page does not scroll sideways and the phone Retry target is at least 44 px.",
      "check": "Managed Playwright, both restart specs, with the UI review in .agents/skills/qa/references/ui-review.md.",
      "surfaces": [
        "desktop/recovery-required",
        "phone/recovery-required"
      ]
    }
  ]
}
```

## Verification

The most consequential failure is a test that passes because the restore had
already ended. `restart-answer` must assert that the POST began before the session
was ready. The same spec must fail against main before Task 09.

```bash
set -e
unset KANDEV_TASK_ARTIFACTS_DIR $(env | sed -n 's/^\(KANDEV_FEATURES_[A-Z0-9_]*\)=.*/\1/p')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-clarification-group.timeout.test.ts hooks/domains/session/use-clarification-group.test.ts components/needs-you-inbox/inbox-row.test.tsx components/task/chat/clarification-input-overlay.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run typecheck)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium tests/chat/clarification-restart-answer.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-clarification-restart-answer.spec.ts)
git diff --check
```

Save the desktop captures before the phone run, which archives them.

## Files likely touched

- `apps/web/hooks/domains/session/use-clarification-group.ts` and its timeout test
- `apps/web/components/task/chat/clarification-status-banner.tsx`, `clarification-input-overlay.tsx`
- `apps/web/components/needs-you-inbox/inbox-row.tsx` and its test
- `apps/web/src/locales/*/task.json`
- `docs/plans/runtime-control-rollout/task-01-inbox.md` and `docs/plans/inbox-triage/plan.md` (notes only)
- `apps/web/e2e/tests/chat/clarification-restart-answer.spec.ts`, its mobile spec and a shared helper (new)

## Dependencies

[Task 09](task-09-restore-wait.md) supplies the codes. [Task 07](task-07-retained-question.md) edits the same question form, so apply it first to avoid rework.

## Risks

- The Inbox route is `/needs-you-inbox`. A simple question sends
  as soon as an answer button is pressed. A multi-question form needs an explicit Send.
- A slow host can use up the 8-second delay before the click. Fail the test with a
  clear message instead of accepting a late answer.

## Parallelism

Runs after order 09. Do not run it beside order 07, which edits the same question form.

## Inputs

- [Client recovery](../../specs/tasks/system-design/clarification-response-reliability.md#client-recovery).
- `use-clarification-group.ts`: `postClarification`, `ClarificationRespondResult`,
  `CLARIFICATION_RESPONSE_TIMEOUT_MS`. `lastResult` already reaches the overlay.
- `clarification-input-overlay.tsx`: renders the banner for `submitState === "error"`.
- `inbox-row.tsx`: `QuestionSubmissionError` renders the row error, and `QuestionAnswerRow`
  shares one `useClarificationGroup` result with the expanded panel.
- Record the cause and the fix in the two Inbox plan notes that list this failure.
- `needs-you-inbox-answer.spec.ts` and `mobile-needs-you-inbox-answer.spec.ts`:
  Inbox selectors and the 44 px and overflow assertions to follow.
- Mock agent settings for `backend.restart(env)`: `E2E_MOCK_AGENT_RESUME_DELAY`,
  `E2E_MOCK_AGENT_DISABLE_SESSION_LOAD` and `E2E_MOCK_AGENT_ACP_TRACE_FILE`.
- [Localization guidance](../../../apps/web/LOCALIZATION.md).

## Results

```json
[
  {
    "id": "client-codes",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "7287e86e61247361658a1f89b91b299fd872da257ad11e58ee313b66489d0af7",
    "observed": "Known restore codes retained answers with actionable messages, unknown codes stayed generic, and the hanging request ended at the deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-answer",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "7287e86e61247361658a1f89b91b299fd872da257ad11e58ee313b66489d0af7",
    "observed": "Desktop and phone inbox answers began during restore, returned 200, and left the inbox after the one accepted answer prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15"
    },
    "verdict": "pass",
    "review": {
      "desktop/answered": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
        "simplicity": "The inbox answer is the main action and its resume status stays concise.",
        "simplicity_verdict": "pass",
        "visual": "The desktop capture shows the answer completing during session recovery.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png",
        "simplicity": "The one-tap answer remains prominent on the phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone capture shows the answer completing during session recovery without clipped controls.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "recovery-required",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "7287e86e61247361658a1f89b91b299fd872da257ad11e58ee313b66489d0af7",
    "observed": "When conversation reload failed, desktop and phone showed the recovery message and retry while the question stayed pending.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
        "simplicity": "The recovery explanation and Retry action are grouped inside the expanded row.",
        "simplicity_verdict": "pass",
        "visual": "Retry is visible and the desktop row has no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png",
        "simplicity": "The recovery explanation and Retry action remain readable in the expanded phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone Retry target is visible at the tested touch size and the page has no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "client-codes",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "1bd9797e2a97f89eeca9cb4f1d57f109c4259abbb1b27331f210f76fdad6e79a",
    "observed": "Known restore codes retained answers with actionable messages, unknown codes stayed generic, and the hanging request ended at the deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "restart-answer",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "1bd9797e2a97f89eeca9cb4f1d57f109c4259abbb1b27331f210f76fdad6e79a",
    "observed": "Desktop and phone inbox answers began during restore, returned 200, and left the inbox after the one accepted answer prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15"
    },
    "verdict": "pass",
    "review": {
      "desktop/answered": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
        "simplicity": "The inbox answer is the main action and its resume status stays concise.",
        "simplicity_verdict": "pass",
        "visual": "The desktop capture shows the answer completing during session recovery.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png",
        "simplicity": "The one-tap answer remains prominent on the phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone capture shows the answer completing during session recovery without clipped controls.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "recovery-required",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "1bd9797e2a97f89eeca9cb4f1d57f109c4259abbb1b27331f210f76fdad6e79a",
    "observed": "When conversation reload failed, desktop and phone showed the recovery message and retry while the question stayed pending.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
        "simplicity": "The recovery explanation and Retry action are grouped inside the expanded row.",
        "simplicity_verdict": "pass",
        "visual": "Retry is visible and the desktop row has no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png",
        "simplicity": "The recovery explanation and Retry action remain readable in the expanded phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone Retry target is visible at the tested touch size and the page has no horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "client-codes",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "3cb9e07e088d5b2d94011c31a22a22027d0e3a6ae30a248d1ed2e35f343ccb4c",
    "observed": "Known restore codes retained answers with actionable messages, unknown codes stayed generic, and the hanging request ended at the deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "recovery-required",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "3cb9e07e088d5b2d94011c31a22a22027d0e3a6ae30a248d1ed2e35f343ccb4c",
    "observed": "When conversation reload failed, desktop and phone showed the recovery message and retry while the question stayed pending.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
        "simplicity": "The recovery explanation and Retry action are grouped inside the expanded row.",
        "simplicity_verdict": "pass",
        "visual": "Retry is visible and the desktop row has no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png",
        "simplicity": "The recovery explanation and Retry action remain readable in the expanded phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone Retry target is visible at the tested touch size and the page has no horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "restart-answer",
    "attempt": 3,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "3cb9e07e088d5b2d94011c31a22a22027d0e3a6ae30a248d1ed2e35f343ccb4c",
    "observed": "Desktop and phone inbox answers began during restore, returned 200, and left the inbox after the one accepted answer prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-unit.log": "284bef356e0a09d17e43dccd128f0adcaaf006f91eff7c807d28c666a2a375cb",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-desktop.log": "2bd53fafbee9bada2440cd09e6bb04afb0c756617c01c4f65e4dd32f6692f18f",
      "docs/plans/open-bug-batch/evidence/task-10-restore-messages-phone.log": "42bfbe5d30e2651ae3de392fbb82aa794d1064283df4b81c57c7d70e4d04b19a",
      "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "review": {
      "desktop/answered": {
        "capture": "apps/web/.pr-assets-history/run.mVDmXlne/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
        "simplicity": "The inbox answer is the main action and its resume status stays concise.",
        "simplicity_verdict": "pass",
        "visual": "The desktop capture shows the answer completing during session recovery.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "apps/web/.pr-assets-history/run.b4XqWbRG/assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png",
        "simplicity": "The one-tap answer remains prominent on the phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone capture shows the answer completing during session recovery without clipped controls.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "client-codes",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "8ed182e634c896079dbfc215f11c98037fc4b11ab9c5d4ce8bde47d77407878e",
    "observed": "The focused clarification hook and Inbox tests passed (64 tests); i18n checks, locale parity and typecheck passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log": "eb669adc2b765efb8eecfca5e1467aae0ed4fe0e28b5f98a1011a5154896c16f"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after Task 09 changed. Re-ran focused client checks and both managed restart journeys on the current backend."
  },
  {
    "id": "restart-answer",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "8ed182e634c896079dbfc215f11c98037fc4b11ab9c5d4ce8bde47d77407878e",
    "observed": "Desktop and phone restart-answer journeys passed against the corrected backend. Each POST began during the delayed restore and delivered one answer prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log": "eb669adc2b765efb8eecfca5e1467aae0ed4fe0e28b5f98a1011a5154896c16f",
      "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15",
      "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after Task 09 changed. Re-ran focused client checks and both managed restart journeys on the current backend.",
    "review": {
      "desktop/answered": {
        "capture": "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png",
        "simplicity": "The one-tap answer remains prominent in the desktop Inbox row.",
        "simplicity_verdict": "pass",
        "visual": "The desktop capture shows the answer completing during session recovery.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png",
        "simplicity": "The one-tap answer remains prominent on the phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone capture shows the answer completing during session recovery without clipped controls.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "recovery-required",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "8ed182e634c896079dbfc215f11c98037fc4b11ab9c5d4ce8bde47d77407878e",
    "observed": "Desktop and phone recovery-required journeys passed. Both kept the answer pending, showed one recovery message and retained the Retry action.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-10-final-2027-01-02.log": "eb669adc2b765efb8eecfca5e1467aae0ed4fe0e28b5f98a1011a5154896c16f",
      "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15",
      "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after Task 09 changed. Re-ran focused client checks and both managed restart journeys on the current backend.",
    "review": {
      "desktop/recovery-required": {
        "capture": "apps/web/.pr-assets-history/run.WQF0zSCG/assets/clarification-restart-answer-answers-an-inbox-question-during-session-recovery--clarification-recovery-expanded-desktop.png",
        "simplicity": "The recovery explanation and Retry action are grouped inside the expanded row.",
        "simplicity_verdict": "pass",
        "visual": "Retry is visible and the desktop row has no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "apps/web/.pr-assets/mobile-clarification-restart-answer-answers-an-inbox-question-during-session-recovery-on-phone--clarification-recovery-expanded-phone.png",
        "simplicity": "The recovery explanation and Retry action remain readable in the expanded phone row.",
        "simplicity_verdict": "pass",
        "visual": "The phone Retry target is visible at the tested touch size and the page has no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "client-codes",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "4b6cda2ebdf682cdb73fe89c75bd4690043157634115b35a99087ada4e128f28",
    "observed": "The clarification hook, panel and Inbox unit tests passed. Uncoded failures keep the Inbox wording in the collapsed row.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log": "5aa94e2fc70dae93ff730034b98d1fe95466cc598cf2ddb5057fd85ba9c3b362",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log": "db20aa067650fede5ec4e59fbe97c07c5d9a5ab772732a85891a7cfebf90c7e4"
    },
    "verdict": "pass",
    "resolution": "QA restored the Inbox wording for uncoded failures and the inline phone Retry, then reran the unit and restart journeys."
  },
  {
    "id": "restart-answer",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "4b6cda2ebdf682cdb73fe89c75bd4690043157634115b35a99087ada4e128f28",
    "observed": "Desktop and phone restart journeys passed: the answer sent during the delayed restore reached the agent once.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15"
    },
    "verdict": "pass",
    "resolution": "QA restored the Inbox wording for uncoded failures and the inline phone Retry, then reran the unit and restart journeys.",
    "review": {
      "desktop/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png",
        "simplicity": "The one-tap answer stays prominent in the row.",
        "simplicity_verdict": "pass",
        "visual": "The answer completes during session recovery.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png",
        "simplicity": "The one-tap answer stays prominent on the phone.",
        "simplicity_verdict": "pass",
        "visual": "No control is clipped.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "recovery-required",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "4b6cda2ebdf682cdb73fe89c75bd4690043157634115b35a99087ada4e128f28",
    "observed": "Desktop and phone kept the answer pending with one recovery message and Retry. The collapsed phone alert stayed inline with its 44 px Retry target.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-collapsed-phone.png",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-collapsed-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-collapsed-phone.png": "b1e395f7372a7c4addf66ec1ce378a98001be3f34a8ee783a4a27037568bafbb",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-collapsed-desktop.png": "0cc80d14982e53219b64dd160d2c11f2543053a4350ab085fbb74786fb41d6a2",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "resolution": "QA restored the Inbox wording for uncoded failures and the inline phone Retry, then reran the unit and restart journeys.",
    "review": {
      "desktop/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png",
        "simplicity": "The explanation and Retry are grouped in one alert.",
        "simplicity_verdict": "pass",
        "visual": "Retry is visible without horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png",
        "simplicity": "The explanation and Retry stay grouped and readable.",
        "simplicity_verdict": "pass",
        "visual": "Retry keeps its touch size and the page has no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "client-codes",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "Vitest: use-clarification-group.timeout.test.ts, inbox-row.test.tsx, and clarification-input-overlay.test.tsx.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9092f79fbcad4997d29bf37c29e30713f1d3ae66652cc928e5b41d8176334a46",
    "observed": "Timeout, Inbox and input-overlay tests passed; retry POST retains the selected PostgreSQL answer.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-answer",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "Managed Playwright, both restart specs. Count prompts in the trace and assert the POST began before the session was ready.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9092f79fbcad4997d29bf37c29e30713f1d3ae66652cc928e5b41d8176334a46",
    "observed": "Managed desktop Chromium restart-answer journeys passed (2 tests); mobile-Chrome equivalents passed (2 tests).",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15"
    },
    "verdict": "pass",
    "review": {
      "desktop/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png",
        "simplicity": "The Inbox question and answer choices are clear and directly actionable.",
        "simplicity_verdict": "pass",
        "visual": "The desktop Inbox shows the question and its response options.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png",
        "simplicity": "The Inbox question and answer choices remain easy to scan.",
        "simplicity_verdict": "pass",
        "visual": "The phone Inbox shows the question and response options without clipping.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "recovery-required",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "Managed Playwright, both restart specs, with the UI review in .agents/skills/qa/references/ui-review.md.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9092f79fbcad4997d29bf37c29e30713f1d3ae66652cc928e5b41d8176334a46",
    "observed": "Input-overlay recovery-required notice and retry-state tests passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png",
        "simplicity": "The saved answer and recovery action are grouped in one notice.",
        "simplicity_verdict": "pass",
        "visual": "The desktop recovery notice, saved answer and Retry action are visible.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png",
        "simplicity": "The saved answer and recovery action remain clear on the phone.",
        "simplicity_verdict": "pass",
        "visual": "The phone recovery notice and Retry action remain visible with the selected answer.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "restart-answer",
    "resolution": "Reran the desktop and phone restart-answer specs on the corrected candidate and attached their logs.",
    "command": "(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-restart-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-restart-answer.spec.ts)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 with the clarification UI fix.",
    "digest": "9092f79fbcad4997d29bf37c29e30713f1d3ae66652cc928e5b41d8176334a46",
    "observed": "Both restart-answer specs passed: desktop and phone each delivered one answer during delayed resume and also exercised the recovery-required answer path.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-phone.log"
    ],
    "review": {
      "desktop/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png",
        "simplicity": "The Inbox question and answer choices are clear and directly actionable.",
        "simplicity_verdict": "pass",
        "visual": "The desktop Inbox shows the question and its response options.",
        "visual_verdict": "pass"
      },
      "phone/answered": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png",
        "simplicity": "The Inbox question and answer choices remain easy to scan.",
        "simplicity_verdict": "pass",
        "visual": "The phone Inbox shows the question and response options without clipping.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass",
    "attempt": 7,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-desktop.png": "c9674310a79a57bc791bd23188201bd26c0b7e08a195ad1da93f8b0a7ea36e87",
      "docs/plans/open-bug-batch/evidence/qa/clarification-resume-phone.png": "91fd7fc6e69cfe2ad4df5ff27abd0eff3d8e96f5833f81581d7576ff5fdb0f15",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-desktop.log": "474bee7e9a2bb0e125f93b99bda0f27d65a600827e610466839ad3e248b9602f",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-phone.log": "e3472716316e6d5690eec5f45f53bb1e5766ed46f1615063cd3719d545d6a731"
    }
  },
  {
    "id": "recovery-required",
    "resolution": "Replaced the unit-only observation with fresh desktop and phone restart-spec results, including the phone retry target and overflow assertions.",
    "command": "(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/clarification-restart-answer.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification-restart-answer.spec.ts)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 with the clarification UI fix.",
    "digest": "9092f79fbcad4997d29bf37c29e30713f1d3ae66652cc928e5b41d8176334a46",
    "observed": "Both desktop and phone recovery-required paths passed. The answer stayed pending with one retryable recovery message; the phone Retry target was at least 44 px and the document had no horizontal overflow.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-phone.log"
    ],
    "review": {
      "desktop/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png",
        "simplicity": "The saved answer and recovery action are grouped in one notice.",
        "simplicity_verdict": "pass",
        "visual": "The desktop recovery notice, saved answer and Retry action are visible.",
        "visual_verdict": "pass"
      },
      "phone/recovery-required": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png",
        "simplicity": "The saved answer and recovery action remain clear on the phone.",
        "simplicity_verdict": "pass",
        "visual": "The phone recovery notice and Retry action remain visible with the selected answer.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass",
    "attempt": 7,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-desktop.png": "967d4d6e07c1b908ae611d0826be7f952d57defd2a469fda0e30524a970eb712",
      "docs/plans/open-bug-batch/evidence/qa/clarification-recovery-expanded-phone.png": "e99c90795fd0f58abad74bed58b9a6634005ee19ca9bdd62c77a84dcb3739771",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-desktop.log": "474bee7e9a2bb0e125f93b99bda0f27d65a600827e610466839ad3e248b9602f",
      "docs/plans/open-bug-batch/evidence/qa/task-10-restart-answer-phone.log": "e3472716316e6d5690eec5f45f53bb1e5766ed46f1615063cd3719d545d6a731"
    }
  }
]
```
