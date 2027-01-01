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

UI-01 (pull request rows) and UI-03 (Ask agent to fix, row menu) in the [mock source](mocks.html), described in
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
    "apps/web/components/needs-you-inbox/inbox-item-rows.tsx",
    "apps/web/components/needs-you-inbox/inbox-pr-row-details.tsx",
    "apps/web/components/needs-you-inbox/inbox-row.test.tsx",
    "apps/web/components/needs-you-inbox/inbox-row.tsx",
    "apps/web/components/needs-you-inbox/pr-attention-row.test.tsx",
    "apps/web/components/needs-you-inbox/pr-attention-row.tsx",
    "apps/web/e2e/tests/chat/inbox-ask-agent.helpers.ts",
    "apps/web/e2e/tests/chat/inbox-ask-agent.spec.ts",
    "apps/web/e2e/tests/chat/inbox-triage.helpers.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-ask-agent.spec.ts",
    "apps/web/hooks/domains/inbox/use-inbox-list-keys.test.tsx",
    "apps/web/hooks/domains/inbox/use-inbox-list-keys.ts",
    "apps/web/hooks/use-late-clarification-message.ts",
    "apps/web/hooks/use-session-message-admission.test.tsx",
    "apps/web/hooks/use-session-message-admission.ts",
    "apps/web/lib/chat/message-send-error.ts",
    "apps/web/lib/needs-you-inbox/fix-request-message.test.ts",
    "apps/web/lib/needs-you-inbox/fix-request-message.ts",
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
    "docs/plans/inbox-triage/mocks.html",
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
```json
[
  {
    "id": "eligibility",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4",
    "observed": "Projection and row tests cover current conflict, failed-check, thread, and review reasons; stale reasons, missing sessions, and ended sessions do not offer Ask agent to fix.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log": "3a9014e92655c0f0e784cda56545e64165eaac0325d805af36dfb0a366ff8031",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24"
    },
    "verdict": "pass"
  },
  {
    "id": "ask-once",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4",
    "observed": "PR #21 is a current merge conflict and PR #22 has current failed checks. A dropped first acknowledgement and a rejected first request both retry to one stored user message naming both PRs and reasons.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log": "2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log": "14aaef53252b7f0df07b559debe2173c7ec5b9292323e758cf2215324b5be27f",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png": "27856d9e90e29f208676450a0c21e1d628c4f931e8e7e26fa7b5a77663b39fb9",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png": "d7047d827a42765ee57b8d9de27dfe7a938fd2129a5d054951af2f86dd23f63f",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png": "c1351fe898807f13dcb3799601b0cb491a008d571f7942a49fb34643e2a5a985"
    },
    "verdict": "pass",
    "review": {
      "desktop/asked": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row confirms the repair request was sent and retains its task and PR context.",
        "visual_verdict": "pass",
        "visual": "The status, retry affordance, task link, and reason labels stay aligned."
      },
      "desktop/failed": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the row and offers Try again with a short explanation.",
        "visual_verdict": "pass",
        "visual": "The error is readable without obscuring the task or PR reasons."
      },
      "phone/asked": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone row confirms the repair request and keeps Open task available.",
        "visual_verdict": "pass",
        "visual": "The row wraps long repository names while preserving reachable controls and the page has no horizontal overflow."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "24361ca5cd875d9ead2599f24a90ae518d9ad2209a128f2980a83201da7aa8d4",
    "observed": "Browser keyboard tests move between rows, leave typed j/k/s/o untouched, use Enter to open the focused action without submitting an answer, and restore focus to the next row after removal.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log": "2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png": "7380f3f932a6bfc03859a3a9e7bc3038ee0b6774dd2f03a20ed5333d290e6d03"
    },
    "verdict": "pass",
    "review": {
      "desktop/focus": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard focus lands on the row itself before row actions are chosen.",
        "visual_verdict": "pass",
        "visual": "The focus outline is visible across the full row and is distinct from the pointer state."
      }
    }
  },
  {
    "id": "eligibility",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c",
    "observed": "Projection and row tests cover current conflict, failed-check, thread, and review reasons; stale reasons, missing sessions, and ended sessions do not offer Ask agent to fix.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/06-pr-inbox-projection.log": "3a9014e92655c0f0e784cda56545e64165eaac0325d805af36dfb0a366ff8031",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."
  },
  {
    "id": "ask-once",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c",
    "observed": "PR #21 is a current merge conflict and PR #22 has current failed checks. A dropped first acknowledgement and a rejected first request both retry to one stored user message naming both PRs and reasons.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log": "2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-phone-e2e.log": "14aaef53252b7f0df07b559debe2173c7ec5b9292323e758cf2215324b5be27f",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png": "27856d9e90e29f208676450a0c21e1d628c4f931e8e7e26fa7b5a77663b39fb9",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png": "d7047d827a42765ee57b8d9de27dfe7a938fd2129a5d054951af2f86dd23f63f",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png": "c1351fe898807f13dcb3799601b0cb491a008d571f7942a49fb34643e2a5a985"
    },
    "verdict": "pass",
    "review": {
      "desktop/asked": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-asked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row confirms the repair request was sent and retains its task and PR context.",
        "visual_verdict": "pass",
        "visual": "The status, retry affordance, task link, and reason labels stay aligned."
      },
      "desktop/failed": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the row and offers Try again with a short explanation.",
        "visual_verdict": "pass",
        "visual": "The error is readable without obscuring the task or PR reasons."
      },
      "phone/asked": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-phone-asked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone row confirms the repair request and keeps Open task available.",
        "visual_verdict": "pass",
        "visual": "The row wraps long repository names while preserving reachable controls and the page has no horizontal overflow."
      }
    },
    "resolution": "Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."
  },
  {
    "id": "keyboard",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "4f867a89da26253170bc1a5f5499af8c2ab4cad6991a0abbdd76a26eca303d9c",
    "observed": "Browser keyboard tests move between rows, leave typed j/k/s/o untouched, use Enter to open the focused action without submitting an answer, and restore focus to the next row after removal.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/order06-desktop-e2e.log": "2b94fa951926de1e1679fb27ce7af82930633a0b65160a873bc62e1b029f0aef",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/web-inbox-vitest.log": "d518b219e7ec9cda37add40083873ed03f066aa3fa761f27d52e948a13a1de24",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png": "7380f3f932a6bfc03859a3a9e7bc3038ee0b6774dd2f03a20ed5333d290e6d03"
    },
    "verdict": "pass",
    "review": {
      "desktop/focus": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order06-desktop-keyboard-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard focus lands on the row itself before row actions are chosen.",
        "visual_verdict": "pass",
        "visual": "The focus outline is visible across the full row and is distinct from the pointer state."
      }
    },
    "resolution": "Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."
  }
]
```
