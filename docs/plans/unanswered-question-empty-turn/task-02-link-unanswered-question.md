---
id: "02-link-unanswered-question"
specification_version: 1
title: "Link the empty notice to the unanswered question"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-EMPTY-TURN-NOTICE-001
acceptance_criteria:
  - AC-UI-EMPTY-TURN-NOTICE-001.18
  - AC-UI-EMPTY-TURN-NOTICE-001.19
  - AC-UI-EMPTY-TURN-NOTICE-001.20
system_design:
  - ../../specs/ui/system-design/empty-turn-notice.md
---

# Task 02: Link the empty notice to the unanswered question

## Summary

When the latest prompt ends without a reply and an earlier question is still
unanswered, say so in the notice and offer a jump to that question.

## In scope

- A pure projection after `projectTurnReplyOutcomes` that marks the notice.
- One predicate shared with `canAnswerAsNewMessage` in
  `clarification-request-message.tsx`, without changing that surface.
- The extra line and button in `StatusMessage`, with `onScrollToMessage` passed
  from the `MessageRenderer` adapter.
- Copy in every locale: “An earlier question is still unanswered.” and
  “Show question”.

## Out of scope

- A second answer form, backend fields or a request for unloaded history.

## Acceptance

- The newest empty notice links to the newest eligible question, live and after
  reload. Other notices do not change.
- The button only scrolls. Every exclusion in .20 keeps the ordinary notice.

## UI mocks

Mock source is kept out of the repository by request. `UI-01` (desktop) and `UI-02`
(phone) define .18 and .19.
Keep the existing notice text first, then the question line, then the button. On
phones the button has its own line and a 44 px touch target.

## Scenarios

```json
{"version":1,"inputs":["apps/web/hooks/processed-turn-reply-outcomes.ts","apps/web/hooks/processed-unanswered-question.ts","apps/web/components/task/chat/messages/unanswered-question-link.tsx","apps/web/components/task/chat/messages/branch-recreated-warning.tsx","apps/web/hooks/use-processed-messages.ts","apps/web/hooks/use-processed-messages-reply-outcome.test.ts","apps/web/lib/utils/pending-clarification.ts", "apps/web/lib/utils/can-answer-as-new-message.test.ts","apps/web/components/task/chat/message-renderer.tsx","apps/web/components/task/chat/messages/clarification-request-message.tsx","apps/web/components/task/chat/messages/clarification-request-message.test.tsx","apps/web/components/task/chat/messages/status-message.tsx","apps/web/components/task/chat/messages/status-message.test.tsx","apps/web/src/locales/en/chat.json", "apps/web/src/locales/ru/chat.json","apps/web/src/locales/fr/chat.json","apps/web/src/locales/ja/chat.json","apps/web/src/locales/ko/chat.json","apps/web/src/locales/pseudo/chat.json","apps/web/src/locales/pt-pt/chat.json","apps/web/src/locales/zh-cn/chat.json","apps/web/src/locales/zh-hk/chat.json","apps/web/src/locales/zh-tw/chat.json","docs/public/tasks-and-workflows.md","apps/web/e2e/tests/chat/empty-turn.spec.ts","apps/web/e2e/tests/chat/mobile-empty-turn.spec.ts","apps/web/e2e/tests/chat/empty-turn-helpers.ts"],"scenarios":[{"id":"eligibility","ac":["AC-UI-EMPTY-TURN-NOTICE-001.18","AC-UI-EMPTY-TURN-NOTICE-001.20"],"owner":"02-link-unanswered-question","setup":"transcripts with pending, expired, resolved, closed, merged, late-answered and missing questions, plus several empty turns","action":"project the transcript","expected":"only the newest empty notice links, and only to the newest eligible bundle's first question","check":"Vitest projection cases","surfaces":[]},{"id":"jump-to-question","ac":["AC-UI-EMPTY-TURN-NOTICE-001.18","AC-UI-EMPTY-TURN-NOTICE-001.19","AC-UI-EMPTY-TURN-NOTICE-001.20"],"owner":"02-link-unanswered-question","setup":"a superseded question above enough messages to scroll it out of view","action":"send e2e:empty-turn, select Show question, reload, then send a prompt that gets a reply","expected":"the question and its answer action come into view, no message is sent, the link survives reload and disappears after the next prompt","check":"Playwright chromium and mobile-chrome","surfaces":["desktop/notice","phone/notice"]}]}
```

## Verification

Write the projection cases first. They fail because the metadata does not exist.
The likely failure is linking a question that a late message already answered.

For E2E, start a real agent task, then use `seedSessionMessage` with an earlier
`turnStartedAt` to add the question, as `clarification-lifecycle-turn-shadow.spec.ts`
does. Unit, type and i18n checks are independent and can run together after the
install. The runner takes one project per call, so the phone run reuses the desktop build.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/use-processed-messages lib/ws/handlers/empty-turn components/task/chat/messages/status-message components/task/chat/messages/clarification-request-message)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/empty-turn.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --reuse-build --project mobile-chrome tests/chat/mobile-empty-turn.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/hooks/processed-turn-reply-outcomes.ts` and its test
- `apps/web/hooks/processed-unanswered-question.ts`
- `apps/web/lib/utils/pending-clarification.ts`
- `apps/web/components/task/chat/messages/unanswered-question-link.tsx`
- `apps/web/components/task/chat/messages/branch-recreated-warning.tsx`
- `apps/web/components/task/chat/message-renderer.tsx`
- `apps/web/components/task/chat/messages/status-message.tsx` and its test
- `apps/web/components/task/chat/messages/clarification-request-message.tsx`
- `apps/web/src/locales/*/chat.json`
- `apps/web/e2e/tests/chat/empty-turn.spec.ts`, `mobile-empty-turn.spec.ts`

## Dependencies

None.

## Risks

- `StatusMessage` is memoized. Keep the callback stable and return the same array
  when no notice changes, or long transcripts re-render.
- `status-message.tsx` already exceeds 600 lines. Put the new element in its own
  file.

## Parallelism

`parallel-safe`

## Inputs

- [Requirements](../../specs/ui/requirements/empty-turn-notice.md#requirements)
- [Unanswered question link](../../specs/ui/system-design/empty-turn-notice.md#unanswered-question-link)
- `apps/web/hooks/processed-turn-reply-outcomes.ts`: `useProjectedMessages`, where the projection joins.
- `apps/web/components/task/chat/messages/clarification-request-message.tsx`: `canAnswerAsNewMessage`, the rule to share.
- `apps/web/hooks/use-late-clarification-message.ts`: the `late:<pending_id>:` message ID prefix.
- `apps/web/components/task/chat/messages/chat-message.tsx`: existing use of `onScrollToMessage`.
- `apps/web/hooks/use-processed-messages-reply-outcome.test.ts`: the cases to extend.

## Results

Passed on 2027-01-02. The new projection and row cases failed before the change.
Afterwards the Vitest run, `typecheck` and `i18n:check` passed, and each browser
spec passed 3 of 3 (chromium and mobile-chrome). The first browser run failed in
the seed helper: messages seeded without `newTurn` opened an active turn that the
prompt joined, so no empty-reply row appeared. The helper now seeds one completed
turn. That failed run's log was not retained, so no receipt records it; the receipts
below are the passing runs after the fix.

```json
[
 {
  "id": "eligibility",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: projection cases pass (210 tests in 17 files)",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "91b304c6a34acc9ec25211f95554e5251766c9da69851d05b05b6f5c19f3f34f",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest.log": "227666fb010cc5adfc5d3117c35d5995cfd94bb84703ef6549fe9c6253fa647e"
  }
 },
 {
  "id": "jump-to-question",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: chromium 3 passed and mobile-chrome 3 passed",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "91b304c6a34acc9ec25211f95554e5251766c9da69851d05b05b6f5c19f3f34f",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/typecheck.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/i18n.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-chromium.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-mobile.log"
  ],
  "review": {
   "desktop/notice": {
    "capture": "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/desktop-notice.png",
    "simplicity": "Existing notice text, one line and one outline button.",
    "visual": "Matches UI-01; captured at 1280px.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass"
   },
   "phone/notice": {
    "capture": "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/phone-notice.png",
    "simplicity": "Same content, button on its own line.",
    "visual": "Matches UI-02; captured at 393px with a touch-size button.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass"
   }
  },
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest.log": "227666fb010cc5adfc5d3117c35d5995cfd94bb84703ef6549fe9c6253fa647e",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/typecheck.log": "ac87430caf53180d0b4e0f1207a01ac6531f70c213906728fcb09750ee09ad58",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/i18n.log": "de7e06489715a5330179116308979efd1ae08e7c14b939c357bbe92b26762547",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-chromium.log": "cf44e84c6b06253e4016816df522ee7f26f1dec43124a836947ebd9a14800782",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-mobile.log": "444354f3896ce5104a17f5080df8c730ca4cc17409efa9c41798133c3e98e6a6",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/desktop-notice.png": "391230bc8faca49712ace308f5e81c557c9d4e741d677752cf2a3afe411c42e2",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/phone-notice.png": "6e13001ca01e18c806bdb74a5ae1e2033ba692204423af0f2f468c8e907051e4"
  }
 },
 {
  "id": "eligibility",
  "attempt": 2,
  "observed": "2027-01-02: fixup rerun of the projection suite after the missing-status fix: 108 files, 1213 tests pass",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "91b304c6a34acc9ec25211f95554e5251766c9da69851d05b05b6f5c19f3f34f",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/vitest-attempt2.log": "718299a0ee754b110ee62fed6bd7afb67f6a1693dc0dbf2da4b650590e9b1514"
  },
  "resolution": "Rerun after the missing-status classification fix in canAnswerAsNewMessage and its regression case."
 },
 {
  "id": "jump-to-question",
  "attempt": 2,
  "observed": "2027-01-02: fixup rerun of chromium and mobile-chrome empty-turn specs: 3 passed each. The notice render is unchanged by the fixup, so the attempt-1 captures are reused.",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "91b304c6a34acc9ec25211f95554e5251766c9da69851d05b05b6f5c19f3f34f",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-chromium-attempt2.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-mobile-attempt2.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/desktop-notice.png",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/phone-notice.png"
  ],
  "review": {
   "desktop/notice": {
    "capture": "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/desktop-notice.png",
    "simplicity": "Existing notice text, one line and one outline button.",
    "visual": "Matches UI-01; captured at 1280px.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass"
   },
   "phone/notice": {
    "capture": "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/phone-notice.png",
    "simplicity": "Same content, button on its own line.",
    "visual": "Matches UI-02; captured at 393px with a touch-size button.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass"
   }
  },
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-chromium-attempt2.log": "0b8befdb5f86a64999bb4a228d07f7d88def77256a5cb7abf4a10446f05dc6f5",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/e2e-mobile-attempt2.log": "160f1e56526e59faceb829b6a36a59592105292fb5128848a41da5a005813689",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/desktop-notice.png": "391230bc8faca49712ace308f5e81c557c9d4e741d677752cf2a3afe411c42e2",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/phone-notice.png": "6e13001ca01e18c806bdb74a5ae1e2033ba692204423af0f2f468c8e907051e4"
  },
  "resolution": "Rerun of both browser specs after the fixup; the attempt-1 captures still match the unchanged notice render."
 }
]
```
