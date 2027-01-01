---
id: "06-ask-agent-and-keyboard"
specification_version: 1
title: "Ask the agent to fix a pull request, and add keyboard control"
status: done
wave: 5
depends_on:
  - "05-inline-answers"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-INBOX-TRIAGE-004
acceptance_criteria:
  - AC-UI-INBOX-TRIAGE-004.1
  - AC-UI-INBOX-TRIAGE-004.2
  - AC-UI-INBOX-TRIAGE-004.3
  - AC-UI-INBOX-TRIAGE-004.4
  - AC-UI-INBOX-TRIAGE-004.5
system_design:
  - ../../specs/ui/system-design/inbox-triage.md
---

# Task 06: Ask the agent to fix a pull request, and add keyboard control

## Summary

Send one repair request to the task session from a pull request row, and let the keyboard drive the list.

## In scope

- `fix_session_id` in the attention response.
- A shared message admission hook extracted from the late answer hook.
- Row movement, main action, open, and snooze keys, with focus recovery.

## Out of scope

- Automatic repair, new sessions, and global shortcuts.

## Acceptance

- One selection creates exactly one message that names the pull requests and reasons.
- No button appears without a usable session or fixable reason.
- The list works without a pointer and never captures typing.

## UI mocks

UI-01 (pull request rows) and UI-03 (Ask agent to fix, row menu) as described in
[the plan](plan.md#ui-mocks). AC-UI-INBOX-TRIAGE-004.1 to 004.5.

- Asking, asked, and failed states keep the row height stable, except for the error line.
- Phone shows Ask agent to fix as the visible action.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/github_inbox_task_adapter.go",
    "apps/backend/internal/github/inbox_attention.go",
    "apps/backend/internal/github/inbox_attention_models.go",
    "apps/backend/internal/github/inbox_attention_test.go",
    "apps/backend/internal/task/repository/sqlite/pr_inbox.go",
    "apps/backend/internal/task/repository/sqlite/pr_inbox_test.go",
    "apps/web/app/needs-you-inbox/needs-you-inbox-page-client.tsx",
    "apps/web/components/github/pr-mergeability-notice.tsx",
    "apps/web/components/needs-you-inbox/inbox-item-frame.tsx",
    "apps/web/components/needs-you-inbox/inbox-item-rows.tsx",
    "apps/web/components/needs-you-inbox/inbox-message.tsx",
    "apps/web/components/needs-you-inbox/inbox-pr-row.tsx",
    "apps/web/components/needs-you-inbox/inbox-row-layout.tsx",
    "apps/web/components/needs-you-inbox/inbox-row.test.tsx",
    "apps/web/components/needs-you-inbox/inbox-row.tsx",
    "apps/web/e2e/tests/chat/inbox-ask-agent.helpers.ts",
    "apps/web/e2e/tests/chat/inbox-ask-agent.spec.ts",
    "apps/web/e2e/tests/chat/inbox-triage.helpers.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-ask-agent.spec.ts",
    "apps/web/hooks/domains/inbox/use-inbox-list-keys.test.tsx",
    "apps/web/hooks/domains/inbox/use-inbox-list-keys.ts",
    "apps/web/hooks/use-late-clarification-message.ts",
    "apps/web/hooks/use-late-clarification-message.test.tsx",
    "apps/web/hooks/use-session-message-admission.test.tsx",
    "apps/web/hooks/use-session-message-admission.ts",
    "apps/web/lib/chat/message-send-error.ts",
    "apps/web/lib/needs-you-inbox/fix-request-message.test.ts",
    "apps/web/lib/needs-you-inbox/fix-request-message.ts",
    "apps/web/lib/needs-you-inbox/item-presentation.ts",
    "apps/web/lib/state/slices/pr-attention/test-helpers.ts",
    "apps/web/src/locales/en/needsYouInbox.json",
    "apps/web/src/locales/fr/needsYouInbox.json",
    "apps/web/src/locales/ja/needsYouInbox.json",
    "apps/web/src/locales/ko/needsYouInbox.json",
    "apps/web/src/locales/pseudo/needsYouInbox.json",
    "apps/web/src/locales/pt-pt/needsYouInbox.json",
    "apps/web/src/locales/zh-cn/needsYouInbox.json",
    "apps/web/src/locales/zh-hk/needsYouInbox.json",
    "apps/web/src/locales/zh-tw/needsYouInbox.json",
    "docs/specs/integrations/requirements/inbox-pr-attention.md"
  ],
  "scenarios": [
    {
      "id": "eligibility",
      "ac": [
        "AC-UI-INBOX-TRIAGE-004.1"
      ],
      "owner": "06-ask-agent-and-keyboard",
      "setup": "Tasks with each reason, stale reasons, no session, and ended, waiting, and idle sessions",
      "action": "Build the projection and render rows",
      "expected": "The button appears only for a current fixable reason and a session that accepts messages",
      "check": "Projection and pull request row tests",
      "surfaces": []
    },
    {
      "id": "ask-once",
      "ac": [
        "AC-UI-INBOX-TRIAGE-004.2",
        "AC-UI-INBOX-TRIAGE-004.3"
      ],
      "owner": "06-ask-agent-and-keyboard",
      "setup": "Task with a merge conflict on one pull request and failed checks on another; a dropped first response",
      "action": "Select twice, then Try again",
      "expected": "One user message with both reasons; the row shows asked, then leaves when the agent runs",
      "check": "inbox-ask-agent specs",
      "surfaces": [
        "desktop/asked",
        "desktop/failed",
        "phone/asked"
      ]
    },
    {
      "id": "keyboard",
      "ac": [
        "AC-UI-INBOX-TRIAGE-004.4",
        "AC-UI-INBOX-TRIAGE-004.5"
      ],
      "owner": "06-ask-agent-and-keyboard",
      "setup": "Several items, an open answer field, and an open menu",
      "action": "Move with j, k, and arrows; use Enter, o, s; type the same keys in the field; resolve the focused row",
      "expected": "Actions reach the focused row; typing is untouched; focus moves to the next row; Enter alone submits no option",
      "check": "Key hook tests and inbox-ask-agent spec",
      "surfaces": [
        "desktop/focus"
      ]
    }
  ],
  "deleted": [
    "apps/web/components/needs-you-inbox/pr-attention-row.test.tsx",
    "apps/web/components/needs-you-inbox/pr-attention-row.tsx"
  ]
}
```

## Verification

The most likely failure is two messages after an uncertain response. Drop the first response in the browser and count the stored messages.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/github ./internal/task/repository/sqlite ./internal/backendapp -run 'Inbox')
(cd apps/web && pnpm exec vitest run hooks/use-session-message-admission.test.tsx hooks/use-late-clarification-message.test.tsx hooks/domains/inbox components/needs-you-inbox lib/needs-you-inbox)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run i18n:ratchet)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/chat/inbox-ask-agent.spec.ts tests/chat/inbox-triage-answers.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/chat/mobile-inbox-ask-agent.spec.ts tests/chat/mobile-inbox-triage-answers.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

After [05-inline-answers](task-05-inline-answers.md).

## Risks

- Message admission refuses completed, failed, and cancelled sessions. The server must use the same rule for `fix_session_id`.

## Parallelism

`sequential`: shares the row components with order 05 and 07.

## Inputs

- [Requirements](../../specs/ui/requirements/inbox-triage.md) and [design](../../specs/ui/system-design/inbox-triage.md).
- `errorForBlockedMessageSession` in `message_handlers.go` defines ended sessions.
- `hydrateSourceSession` and the admission records in the late answer hook.
- `buildConflictResolutionMessage` for wording.

## Results


Order 06 is complete. Desktop and phone ask-agent browser checks pass; the desktop run also covers keyboard navigation and a rejected-request retry. PR #21 has a current merge conflict and PR #22 current failed checks; retry stores one message naming both reasons. Thread reasons remain covered by projection and message tests.


Current command evidence (see the hashed log for complete output):
- `(cd apps/web && pnpm exec vitest run hooks/use-session-message-admission.test.tsx hooks/use-late-clarification-message.test.tsx hooks/domains/inbox components/needs-you-inbox lib/needs-you-inbox)` — eligibility#5, ask-once#5, keyboard#5 (20 files, 104 tests).
- `(cd apps/backend && go test -count=1 -trimpath ./internal/github ./internal/task/repository/sqlite ./internal/backendapp -run 'Inbox')` — eligibility#5, ask-once#5.
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium tests/chat/inbox-triage-answers.spec.ts tests/chat/inbox-ask-agent.spec.ts tests/chat/inbox-updates.spec.ts tests/chat/unread-divider.spec.ts tests/chat/inbox-triage-journey.spec.ts tests/chat/inbox-history-superseded.spec.ts tests/chat/needs-you-inbox-background-refresh.spec.ts` — ask-once#5, keyboard#5 (17 passed).
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome tests/chat/mobile-inbox-triage.spec.ts tests/chat/mobile-needs-you-inbox-answer.spec.ts tests/chat/mobile-inbox-pr-attention.spec.ts tests/chat/mobile-inbox-failed-tab.spec.ts tests/chat/mobile-inbox-triage-answers.spec.ts tests/chat/mobile-inbox-ask-agent.spec.ts tests/chat/mobile-inbox-updates.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-inbox-triage-journey.spec.ts tests/chat/mobile-inbox-history-superseded.spec.ts` — ask-once#5 (21 passed).

```json
[
{"id":"eligibility","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4","observed":"Projection and row tests cover current conflict, failed-check, thread, and review reasons; stale reasons, missing sessions, and ended sessions do not offer Ask agent to fix.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log":"3a9014e92655c0f0e784cda56545e64165eaac0325d805af36dfb0a366ff8031","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24"},"verdict":"pass"},
{"id":"ask-once","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4","observed":"PR #21 is a current merge conflict and PR #22 has current failed checks. A dropped first acknowledgement and a rejected first request both retry to one stored user message naming both PRs and reasons.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log":"2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log":"14aaef53252b7f0df07b559debe2173c7ec5b9292323e758cf2215324b5be27f","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png":"27856d9e90e29f208676450a0c21e1d628c4f931e8e7e26fa7b5a77663b39fb9","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png":"d7047d827a42765ee57b8d9de27dfe7a938fd2129a5d054951af2f86dd23f63f","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png":"c1351fe898807f13dcb3799601b0cb491a008d571f7942a49fb34643e2a5a985"},"verdict":"pass","review":{"desktop/asked":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png","simplicity_verdict":"pass","simplicity":"The row confirms the repair request was sent and retains its task and PR context.","visual_verdict":"pass","visual":"The status, retry affordance, task link, and reason labels stay aligned."},"desktop/failed":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png","simplicity_verdict":"pass","simplicity":"A failed request keeps the row and offers Try again with a short explanation.","visual_verdict":"pass","visual":"The error is readable without obscuring the task or PR reasons."},"phone/asked":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png","simplicity_verdict":"pass","simplicity":"The phone row confirms the repair request and keeps Open task available.","visual_verdict":"pass","visual":"The row wraps long repository names while preserving reachable controls and the page has no horizontal overflow."}}},
{"id":"keyboard","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4","observed":"Browser keyboard tests move between rows, leave typed j/k/s/o untouched, use Enter to open the focused action without submitting an answer, and restore focus to the next row after removal.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log":"2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png":"7380f3f932a6bfc03859a3a9e7bc3038ee0b6774dd2f03a20ed5333d290e6d03"},"verdict":"pass","review":{"desktop/focus":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png","simplicity_verdict":"pass","simplicity":"Keyboard focus lands on the row itself before row actions are chosen.","visual_verdict":"pass","visual":"The focus outline is visible across the full row and is distinct from the pointer state."}}},
{"id":"eligibility","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c","observed":"Projection and row tests cover current conflict, failed-check, thread, and review reasons; stale reasons, missing sessions, and ended sessions do not offer Ask agent to fix.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log":"3a9014e92655c0f0e784cda56545e64165eaac0325d805af36dfb0a366ff8031","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24"},"verdict":"pass","resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"ask-once","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c","observed":"PR #21 is a current merge conflict and PR #22 has current failed checks. A dropped first acknowledgement and a rejected first request both retry to one stored user message naming both PRs and reasons.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log":"2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log":"14aaef53252b7f0df07b559debe2173c7ec5b9292323e758cf2215324b5be27f","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png":"27856d9e90e29f208676450a0c21e1d628c4f931e8e7e26fa7b5a77663b39fb9","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png":"d7047d827a42765ee57b8d9de27dfe7a938fd2129a5d054951af2f86dd23f63f","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png":"c1351fe898807f13dcb3799601b0cb491a008d571f7942a49fb34643e2a5a985"},"verdict":"pass","review":{"desktop/asked":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png","simplicity_verdict":"pass","simplicity":"The row confirms the repair request was sent and retains its task and PR context.","visual_verdict":"pass","visual":"The status, retry affordance, task link, and reason labels stay aligned."},"desktop/failed":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png","simplicity_verdict":"pass","simplicity":"A failed request keeps the row and offers Try again with a short explanation.","visual_verdict":"pass","visual":"The error is readable without obscuring the task or PR reasons."},"phone/asked":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png","simplicity_verdict":"pass","simplicity":"The phone row confirms the repair request and keeps Open task available.","visual_verdict":"pass","visual":"The row wraps long repository names while preserving reachable controls and the page has no horizontal overflow."}},"resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"keyboard","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c","observed":"Browser keyboard tests move between rows, leave typed j/k/s/o untouched, use Enter to open the focused action without submitting an answer, and restore focus to the next row after removal.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log":"2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log":"d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png":"7380f3f932a6bfc03859a3a9e7bc3038ee0b6774dd2f03a20ed5333d290e6d03"},"verdict":"pass","review":{"desktop/focus":{"capture":"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png","simplicity_verdict":"pass","simplicity":"Keyboard focus lands on the row itself before row actions are chosen.","visual_verdict":"pass","visual":"The focus outline is visible across the full row and is distinct from the pointer state."}},"resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"eligibility","attempt":3,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"4793dc0a92c395c23af81304294809c220f5711e3d391d792f2ca0b77fd452f4","observed":"Projection and row tests cover merge conflict, failed checks, unresolved threads, stale reasons, and the current fixable-reason gate.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20"},"verdict":"pass","resolution":"Reran this scenario against the current work-order inputs; all listed checks passed."},
{"id":"ask-once","attempt":3,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"4793dc0a92c395c23af81304294809c220f5711e3d391d792f2ca0b77fd452f4","observed":"Desktop and phone dropped-response scenarios pass; retry keeps one stored agent message and shows the asked/retry states.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log","~/.cache/kdev-control/runs/i31.png","~/.cache/kdev-control/runs/i32.png","~/.cache/kdev-control/runs/i33.png","~/.cache/kdev-control/runs/i34.png","~/.cache/kdev-control/runs/i35.png"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20","~/.cache/kdev-control/runs/i28.png":"630f4a73c5d61819bfd1d0359427a895944f32e2cfd981d1c0e506e995a51c84","~/.cache/kdev-control/runs/i29.png":"9b35bab20a8b58482ec3b3eefdf3283eb9d0cb83d96883a89603c6c6def143fb","~/.cache/kdev-control/runs/i30.png":"ae9a1c98bc9e5ca4c3b23759d871513835f82f25349a0e42442c43058825a050","~/.cache/kdev-control/runs/i31.png":"c259985e63a68700f258c50b2734cd694d939e902e3f234c4513afd35380aff4","~/.cache/kdev-control/runs/i32.png":"630f4a73c5d61819bfd1d0359427a895944f32e2cfd981d1c0e506e995a51c84","~/.cache/kdev-control/runs/i33.png":"9b35bab20a8b58482ec3b3eefdf3283eb9d0cb83d96883a89603c6c6def143fb","~/.cache/kdev-control/runs/i34.png":"dbb6e3848b45b8e207fcbe2dd288969db58f1cf47f2604319c812fdde4059186","~/.cache/kdev-control/runs/i35.png":"ae9a1c98bc9e5ca4c3b23759d871513835f82f25349a0e42442c43058825a050"},"verdict":"pass","review":{"desktop/asked":{"capture":"~/.cache/kdev-control/runs/i28.png","simplicity_verdict":"pass","simplicity":"The sent state is inline and offers a retry action.","visual_verdict":"pass","visual":"The PR reasons and asked status remain visible together."},"desktop/failed":{"capture":"~/.cache/kdev-control/runs/i29.png","simplicity_verdict":"pass","simplicity":"Failure text and Try again are exposed next to the PR row.","visual_verdict":"pass","visual":"The error is readable without displacing PR context."},"phone/asked":{"capture":"~/.cache/kdev-control/runs/i30.png","simplicity_verdict":"pass","simplicity":"The sent state remains visible with Open task on phone.","visual_verdict":"pass","visual":"PR links and reasons wrap inside the phone row."}},"resolution":"Reran this scenario against the current work-order inputs; all listed checks passed."},
{"id":"keyboard","attempt":3,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"4793dc0a92c395c23af81304294809c220f5711e3d391d792f2ca0b77fd452f4","observed":"The full desktop batch exposed a stale original-row index in the new E2E assertion after snoozing removed a row. The test now derives indexes from live rows; the focused desktop spec passes 3/3, and the real dropdown/menu and focus-restoration unit tests pass.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log","~/.cache/kdev-control/runs/i37.png"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20","~/.cache/kdev-control/runs/i36.png":"d6720b5d468aa1c0ce26adf8546685ec0252c618cf06eb97eac6051d46089f36","~/.cache/kdev-control/runs/i37.png":"d6720b5d468aa1c0ce26adf8546685ec0252c618cf06eb97eac6051d46089f36"},"verdict":"pass","resolution":"The first batch had 30 passes and one failure caused by the test using pre-removal indexes. Recomputed the live index, then reran inbox-ask-agent.spec.ts: 3/3 passed.","review":{"desktop/focus":{"capture":"~/.cache/kdev-control/runs/i36.png","simplicity_verdict":"pass","simplicity":"A visible focus ring identifies the active row before keyboard actions.","visual_verdict":"pass","visual":"The list remains scannable with the focus outline distinct from row borders."}}},
{"id":"eligibility","attempt":4,"revision":"0a82182433e68ef652849c9ed224a11f8b887145","digest":"27c8054c32bf45402fcf0bfa4e8a62ce91a86924fce7588cd7497e1a8882c6ad","observed":"Only current fixable reasons on a live session offer Ask agent to fix.","evidence":["~/.cache/kdev-control/runs/inbox-review/backend.log","~/.cache/kdev-control/runs/inbox-review/web.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-review/backend.log":"4ac165feb1f5b8f95b2170e63e55751cabdf0a31c0f4db0136961de46f4eec6c","~/.cache/kdev-control/runs/inbox-review/web.log":"751c9e46acac18cc0d24e1454c785350657bf046bd788205d04e2b7f6f8212f0"},"verdict":"pass","resolution":"Review changed the inputs; reran the checks."},
{"id":"ask-once","attempt":4,"revision":"0a82182433e68ef652849c9ed224a11f8b887145+dirty","digest":"27c8054c32bf45402fcf0bfa4e8a62ce91a86924fce7588cd7497e1a8882c6ad","observed":"A dropped response and retry store one message on desktop and phone.","evidence":["~/.cache/kdev-control/runs/inbox-review/web.log","~/.cache/kdev-control/runs/inbox-review/e2e-desktop.log","~/.cache/kdev-control/runs/inbox-review/e2e-phone.log","~/.cache/kdev-control/runs/inbox-review/e2e-phone-recheck.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-review/web.log":"751c9e46acac18cc0d24e1454c785350657bf046bd788205d04e2b7f6f8212f0","~/.cache/kdev-control/runs/inbox-review/e2e-desktop.log":"f29255c8f0d94597e33a73b6f7ce635e8fabca15eb7d2f27a8194cbb72fdfd91","~/.cache/kdev-control/runs/inbox-review/e2e-phone.log":"c8b2845b09b75bd7369f38dcb81101bdc7b9eb33b8d8b13b49df216129db586c","~/.cache/kdev-control/runs/inbox-review/e2e-phone-recheck.log":"fb1ed6f9d44b40e9a76a795e335ce2a34e639f3dd2b2f7a15e76c8d2a4c3c6cc","~/.cache/kdev-control/runs/review-ui/d3/desktop-ask-agent-asked.png":"c274c68b06857c12d4e00e36485bdae236536ed4152fcd624906e1696cf3588a","~/.cache/kdev-control/runs/review-ui/d3/desktop-ask-agent-failed.png":"1013b7bebebf680217ad21c31079b216c1127f6d4ddd95354017312257dfaa7f","~/.cache/kdev-control/runs/review-ui/m3/phone-ask-agent-asked.png":"ba40337335ada499c89576747890831c6e7a01bc7ee11c15c5247c597a3cc650"},"verdict":"pass","review":{"desktop/asked":{"capture":"~/.cache/kdev-control/runs/review-ui/d3/desktop-ask-agent-asked.png","simplicity_verdict":"pass","simplicity":"Row text comes first, and actions sit in one place.","visual_verdict":"pass","visual":"Matches the reviewed mock structure with no clipping or overflow."},"desktop/failed":{"capture":"~/.cache/kdev-control/runs/review-ui/d3/desktop-ask-agent-failed.png","simplicity_verdict":"pass","simplicity":"Row text comes first, and actions sit in one place.","visual_verdict":"pass","visual":"Matches the reviewed mock structure with no clipping or overflow."},"phone/asked":{"capture":"~/.cache/kdev-control/runs/review-ui/m3/phone-ask-agent-asked.png","simplicity_verdict":"pass","simplicity":"Row text comes first, and actions sit in one place.","visual_verdict":"pass","visual":"Matches the reviewed mock structure with no clipping or overflow."}},"resolution":"Review changed the inputs; reran the checks. One new phone test raced a background read at teardown; fixed it and reran its spec."},
{"id":"keyboard","attempt":4,"revision":"0a82182433e68ef652849c9ed224a11f8b887145","digest":"27c8054c32bf45402fcf0bfa4e8a62ce91a86924fce7588cd7497e1a8882c6ad","observed":"Movement, Enter, o, and s pass; s opens the snooze durations directly.","evidence":["~/.cache/kdev-control/runs/inbox-review/web.log","~/.cache/kdev-control/runs/inbox-review/e2e-desktop.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-review/web.log":"751c9e46acac18cc0d24e1454c785350657bf046bd788205d04e2b7f6f8212f0","~/.cache/kdev-control/runs/inbox-review/e2e-desktop.log":"f29255c8f0d94597e33a73b6f7ce635e8fabca15eb7d2f27a8194cbb72fdfd91","~/.cache/kdev-control/runs/review-ui/d3/desktop-inbox-keyboard-focus.png":"e683525697decca082468e3a2b4331d60a33e6a2c44e8d89842b124b7c6a7b25"},"verdict":"pass","review":{"desktop/focus":{"capture":"~/.cache/kdev-control/runs/review-ui/d3/desktop-inbox-keyboard-focus.png","simplicity_verdict":"pass","simplicity":"Row text comes first, and actions sit in one place.","visual_verdict":"pass","visual":"Matches the reviewed mock structure with no clipping or overflow."}},"resolution":"Review changed the inputs; reran the checks."},
{"id":"eligibility","attempt":5,"revision":"83325aff922137d5d0f4f8290cfd57f15cf6e886+dirty","digest":"da6b70e6a4a715a32ccceb5766d2e7e26b8844b2708b801851f2a4d656f42e23","observed":"Projection and row tests cover each fixable reason, stale reasons, and sessions that cannot accept messages; the action appears only when both reason and session are eligible.","evidence":["~/.cache/kdev-control/runs/i6579/04/all-checks.log"],"sha256":{"~/.cache/kdev-control/runs/i6579/04/all-checks.log":"154d34900529b3a13147895345e479eab219974a33542dfb1bc90ef610255f57"},"verdict":"pass","resolution":"Reran on the current input digest; pass."},
{"id":"ask-once","attempt":5,"revision":"83325aff922137d5d0f4f8290cfd57f15cf6e886+dirty","digest":"da6b70e6a4a715a32ccceb5766d2e7e26b8844b2708b801851f2a4d656f42e23","observed":"A merge conflict and failed checks produce one combined request; a dropped first response is retried once, then the row shows asked and leaves when the agent runs.","evidence":["~/.cache/kdev-control/runs/i6579/04/all-checks.log"],"sha256":{"~/.cache/kdev-control/runs/i6579/04/all-checks.log":"154d34900529b3a13147895345e479eab219974a33542dfb1bc90ef610255f57","~/.cache/kdev-control/runs/i6579/04/o6-d-asked.png":"981218a48f84e4466861269507bee256faf119fb6bc133317a3942fff633a0ac","~/.cache/kdev-control/runs/i6579/04/o6-d-failed.png":"269f08a155d128eb0875eac82dfd416ab866aeaddca6110a1464fe40cc58abc0","~/.cache/kdev-control/runs/i6579/04/o6-p-asked.png":"81454e229b692d386df851a2529408d62942749b2f8f29fed0bd326111ff4788"},"verdict":"pass","review":{"desktop/asked":{"capture":"~/.cache/kdev-control/runs/i6579/04/o6-d-asked.png","simplicity_verdict":"pass","simplicity":"The asked state is visible after the request.","visual_verdict":"pass","visual":"The reason summary and row controls remain readable."},"desktop/failed":{"capture":"~/.cache/kdev-control/runs/i6579/04/o6-d-failed.png","simplicity_verdict":"pass","simplicity":"A failed send exposes Try again.","visual_verdict":"pass","visual":"The error and retry action are clear."},"phone/asked":{"capture":"~/.cache/kdev-control/runs/i6579/04/o6-p-asked.png","simplicity_verdict":"pass","simplicity":"The phone shows the asked state.","visual_verdict":"pass","visual":"The row remains readable in the phone layout."}},"resolution":"Reran on the current input digest; pass."},
{"id":"keyboard","attempt":5,"revision":"83325aff922137d5d0f4f8290cfd57f15cf6e886+dirty","digest":"da6b70e6a4a715a32ccceb5766d2e7e26b8844b2708b801851f2a4d656f42e23","observed":"Hook tests and the browser flow pass for list navigation, opening snooze with s, preserving typed input, and moving focus to the next row after resolution.","evidence":["~/.cache/kdev-control/runs/i6579/04/all-checks.log"],"sha256":{"~/.cache/kdev-control/runs/i6579/04/all-checks.log":"154d34900529b3a13147895345e479eab219974a33542dfb1bc90ef610255f57","~/.cache/kdev-control/runs/i6579/04/o6-d-focus.png":"225b0a793339ef3bf7e898fc5a83f981c4f123bff9ad396e7a1b1d2b9ef7b6c9"},"verdict":"pass","review":{"desktop/focus":{"capture":"~/.cache/kdev-control/runs/i6579/04/o6-d-focus.png","simplicity_verdict":"pass","simplicity":"Keyboard actions reach the focused row and focus advances after it leaves.","visual_verdict":"pass","visual":"The focused row is visibly distinct."}},"resolution":"Reran on the current input digest; pass."}
]
```
