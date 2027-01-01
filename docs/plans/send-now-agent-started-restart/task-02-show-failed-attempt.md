---
id: "02-show-failed-attempt"
specification_version: 1
title: "Show failed Send Now attempts"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-SEND-NOW-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.12
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.15
system_design:
  - ../../specs/ui/system-design/message-queue-send-now.md
---

# Task 02: Show failed Send Now attempts

## Summary

When an accepted Send Now fails and its message stays in the queue, the chat shows
one persisted warning. Successful and FIFO-delivered messages add no warning.

## In scope

- The notice helper and its conditions in the Send Now worker.
- The `send_now_failed` warning in the chat and its copy in every shipped locale.
- Desktop and phone browser evidence.

## Out of scope

- A retry button, raw error text, toasts, and ordinary FIFO failures.

## Acceptance

- A restored message that stays queued adds one warning per attempt, without an
  active turn and without the raw error.
- Delivery, FIFO takeover, user Stop, a replaced session, and shutdown add none.
- Desktop and phone show the localized warning, and it remains after reload.

## UI mocks

[mocks.html](mocks.html), views `UI-01` (desktop) and `UI-02` (phone), both for
AC-UI-MESSAGE-QUEUE-SEND-NOW-001.15. The warning is a chat row above the queue
panel: icon, title, then explanation. Text wraps without horizontal scrolling. The
queue row keeps its controls.

English copy:

- `task:sendNowFailedWarning`: "Your queued message was not sent."
- `task:sendNowFailedReturned`: "Something went wrong while starting the agent. The message is back in the queue, so you can try again."

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/send-now-agent-started-restart/mocks.html",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/queue_send_now_claim.go",
    "apps/backend/internal/orchestrator/queue_send_now_failure_notice_test.go",
    "apps/backend/internal/orchestrator/queue_send_now_restore_drain_test.go",
    "apps/web/components/task/chat/messages/send-now-failed-warning.tsx",
    "apps/web/components/task/chat/messages/status-message.tsx",
    "apps/web/components/task/chat/messages/status-message.test.tsx",
    "apps/web/e2e/helpers/send-now-failed-notice.ts",
    "apps/web/e2e/tests/chat/send-now-failed-notice.spec.ts",
    "apps/web/e2e/tests/chat/mobile-send-now-failed-notice.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "notice-conditions",
      "ac": ["AC-UI-MESSAGE-QUEUE-SEND-NOW-001.12", "AC-UI-MESSAGE-QUEUE-SEND-NOW-001.15"],
      "owner": "02-show-failed-attempt",
      "setup": "Send Now claims whose prompts fail before transport, with FIFO available or held.",
      "action": "Run the worker for a held queue, FIFO takeover, user Stop, a replaced session, and shutdown.",
      "expected": "Only the held queue records one warning. It has no raw error and starts no turn.",
      "check": "Orchestrator Go tests",
      "surfaces": []
    },
    {
      "id": "notice-visible",
      "ac": ["AC-UI-MESSAGE-QUEUE-SEND-NOW-001.15"],
      "owner": "02-show-failed-attempt",
      "setup": "A seeded session with a send_now_failed status message and one queued message.",
      "action": "Open the chat, then reload.",
      "expected": "The localized warning is visible both times, with no horizontal overflow. The queue row still offers Send Now.",
      "check": "Managed Playwright, chromium and mobile-chrome",
      "surfaces": ["desktop/warning", "phone/warning"]
    }
  ]
}
```

## Verification

The highest-risk failure is a warning for a message that FIFO delivers. The FIFO
takeover case must assert that no warning exists after the worker finishes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run 'SendNow' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/queue_send_now.go apps/backend/internal/orchestrator/queue_send_now_claim.go apps/backend/internal/orchestrator/queue_send_now_failure_notice_test.go apps/backend/internal/orchestrator/queue_send_now_restore_drain_test.go
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/status-message.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check && pnpm run i18n:ratchet)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium e2e/tests/chat/send-now-failed-notice.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome e2e/tests/chat/mobile-send-now-failed-notice.spec.ts)
```

## Files likely touched

- The files in the scenario inputs. `apps/web/e2e/helpers/send-now-failed-notice.ts`
  shares the desktop and phone notice journey.

## Dependencies

None. Run it after Task 01, which restores delivery.

## Risks

- FIFO takes an entry synchronously but delivers it asynchronously. Check for an
  in-flight dispatch as well as the queue contents.

## Parallelism

`sequential`

## Inputs

- [Failed attempt notice](../../specs/ui/system-design/message-queue-send-now.md#failed-attempt-notice)
- `queue_send_now.go`: `executeSendNowClaimWithContext`, its `restore` closure and deferred drain.
- `queued_dispatch.go`: `unsettledQueuedDispatch` and `drainQueuedDispatchIfPending`.
- `early_stop.go`: an existing `CreateLifecycleSessionMessage` call to follow.
- `queue_send_now_restore_drain_test.go`: `newSendNowRestoreDrainFixture`.
- `status-message.tsx`: `BranchRecreatedWarning` and `renderBaseSpecialStatusMessage`.
- `apps/web/e2e/helpers/api-client.ts`: `seedSessionMessage`.

## Results

```json
[
  {
    "id": "notice-conditions",
    "attempt": 1,
    "revision": "63a98f4ff5c2b2917b05db6d9b419f57bfc1775b+dirty",
    "digest": "4827854a9b1db3b3ad4d7da2b9f4bc60ef767e1a770d06e8a9e797cfbd239fe6",
    "observed": "A held restored queue recorded one lifecycle-only warning with variant warning, kind send_now_failed, no raw error, and no active turn; a second failed attempt added its own warning. FIFO takeover, a FIFO failure that consumed the entry, a delivered prompt, user Stop, a replaced session, an identity change during the failed prompt, backend shutdown, and a notice write failure added no warning; the failed write left the restored entry queued. All SendNow orchestrator tests passed.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-orchestrator-sendnow.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-orchestrator-notice-named.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-lint-go-changed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-orchestrator-sendnow.log": "3c1cdafec4b4bef37867087ba3e1a89b68058b68a133fb1e3867744e020d8c2e",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-orchestrator-notice-named.log": "79fd5c7a27f9b8983be8b0b9756751b6f0f9b6fd905c87ae938c50a1da1571d1",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-lint-go-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "notice-visible",
    "attempt": 1,
    "revision": "63a98f4ff5c2b2917b05db6d9b419f57bfc1775b+dirty",
    "digest": "4827854a9b1db3b3ad4d7da2b9f4bc60ef767e1a770d06e8a9e797cfbd239fe6",
    "observed": "Desktop chromium and mobile-chrome Playwright journeys passed: the localized Send Now failure warning appeared above the queue panel before and after reload, raw backend text stayed hidden, the queued row kept its enabled Send Now control with a 44px phone touch target, and the phone document had no horizontal overflow. The component unit test and web typecheck, lint, and i18n checks passed.",
    "review": {
      "desktop/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/desktop-send-now-failed-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One amber warning row above the queue panel explains the failed Send Now and the retained message without adding a retry button or replacing the queue controls.",
        "visual_verdict": "pass",
        "visual": "Matches UI-01: warning icon, title, then explanation with clear hierarchy; the queued row and its Send Now control remain visible below.",
        "proof_environment": "managed Playwright host chromium, local E2E mock-agent",
        "simulated_provider": "mock-agent"
      },
      "phone/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/phone-send-now-failed-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone keeps the same single warning row and queue controls without extra steps or horizontal scrolling.",
        "visual_verdict": "pass",
        "visual": "Matches UI-02 at 390px: the warning wraps cleanly above the queue panel, text is readable and unclipped, and the Send Now touch target stays large enough to tap.",
        "proof_environment": "managed Playwright mobile-chrome, local E2E mock-agent",
        "simulated_provider": "mock-agent"
      }
    },
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-vitest-status-message.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-typecheck.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-lint.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-i18n-check.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-i18n-ratchet.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/desktop-send-now-failed-warning.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/phone-send-now-failed-warning.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-vitest-status-message.log": "007bcd95dd1716812730c45593cfb7bea10608d450e544c850573e4420c1b924",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-e2e-desktop.log": "f69ead1dfc38426fd3fc3a477b851ac5e4838a1b498751e9b56320efedd3a80a",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-e2e-mobile.log": "718d185509b297e75aba2a903e584a0c56538513de1cf17c4ad88bc0626b4ed4",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-typecheck.log": "c8db0b7d71b761dab0c2d12f3ed3be6381144598ba7bbeda6859c98c74a49bac",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-lint.log": "8ddaa8641de79b2274e0698a04f360b0aa7249ca28c3769935e7dfa88006a2a3",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-i18n-check.log": "1253a90ff31ce0f605fd13bb57efed00f25b2c83b9fe7d07461b70f4d9436363",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task02-web-i18n-ratchet.log": "7f58d75b7f75ca49faec918c591acfa8c7152ebfb6251e59899b958d51cb4b1f",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log": "9319a9c0ffed8a0b8450719934229764c4cff4c3358e2d41c69cf1adb07548cd",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/desktop-send-now-failed-warning.png": "894780b34ce3e0d403bcdda31819e0a665637bc4f94f57b0b8e78e8c2c53aa43",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/phone-send-now-failed-warning.png": "45b7e21fb49ada36d00e40c91c768e52683778170d0d7663e7357a381d37347e"
    }
  }
]
```
