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
- Delivery, FIFO takeover, user Stop, a replaced session, a session capacity wait,
  and shutdown add none.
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
    "apps/web/e2e/scripts/fixture-selection.cjs",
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
      "action": "Run the worker for a held queue, an unrelated in-flight FIFO dispatch, FIFO takeover, user Stop, a replaced session, a capacity wait, and shutdown.",
      "expected": "Only a restored source that remains queued with no owning dispatch records one warning. It has no raw error and starts no turn.",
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
  in-flight dispatch that owns a claimed source as well as the queue contents,
  and hold the session dispatch guard across the check and notice write.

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
  },
  {
    "id": "notice-conditions",
    "attempt": 2,
    "revision": "920d669ef79df3afafaaeae41189ac2faa337b6b+dirty",
    "digest": "45597c64d9d9fa4d2a3afe4b1a7e6c016875630a8ccbbc901bfc71ac0b1b6945",
    "resolution": "QA changed the worker so that a session capacity refusal adds no warning, and updated the system design. The affected checks ran again on the changed code.",
    "observed": "A full session ceiling with a paused queue first added a false warning. After the fix it adds none and the message stays queued. All tests matching SendNow|ExternalUser|MessageTurnCapacity passed, and changed-file Go lint reported 0 issues.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/orchestrator.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/lint-go.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/orchestrator.log": "78885c5c3e3b6ed1e7fc73eba30477e5ee9bdb59548feb4c57604249618dcbc5",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/lint-go.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "notice-visible",
    "attempt": 2,
    "revision": "920d669ef79df3afafaaeae41189ac2faa337b6b+dirty",
    "digest": "45597c64d9d9fa4d2a3afe4b1a7e6c016875630a8ccbbc901bfc71ac0b1b6945",
    "resolution": "QA changed the worker so that a session capacity refusal adds no warning, and updated the system design. The affected checks ran again on the changed code.",
    "observed": "Both notice specs passed. A temporary journey also made a real Send Now fail on desktop and phone: one warning appeared, it remained after a reload, there was no horizontal overflow, and a second Send Now delivered the message and emptied the queue.",
    "review": {
      "desktop/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-fail.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning row explains the failed attempt and adds no extra control.",
        "visual_verdict": "pass",
        "visual": "Matches UI-01: icon, title, explanation, border and wrapping. The live row sits above the collapsed queue chip, which the mock shows open.",
        "proof_environment": "managed Playwright host run, local E2E backend with the agent binary temporarily unavailable",
        "simulated_provider": "mock-agent"
      },
      "phone/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-fail.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning row explains the failed attempt and adds no extra control.",
        "visual_verdict": "pass",
        "visual": "Matches UI-02: icon, title, explanation, border and wrapping. The live row sits above the collapsed queue chip, which the mock shows open.",
        "proof_environment": "managed Playwright host run, local E2E backend with the agent binary temporarily unavailable",
        "simulated_provider": "mock-agent"
      }
    },
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-failure.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-failure.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-fail.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-reload-dark.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-retry.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-fail.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-reload-dark.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-retry.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-desktop.log": "610ab395b42b513123a3aa7d12e04c5bf25b5125ba1c464ea79736d2fb47858a",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-mobile.log": "d85e0cdccd76363e1f80da18c70506eae4dbc69b4d9c3b2d103abbe73e24d39a",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-failure.log": "1ef31a468714f3b3d20d95ee4c25be19bff4623fb0ea96add6768d1f9a7bd05b",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-failure.log": "8983befc1d22a9e783deba6fab58c1dd8e172d4f79fe29b124f74b006e1ecc67",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-fail.png": "42665fb3d0bd5811f8baec29776f62230a6d18f01a1f13a8ad7dc6b461435958",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-reload-dark.png": "d833f002101418332b868e5e39f42712b64b2cb886548bfc4ec0045ae9df7b1a",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/d-real-retry.png": "346bd7df362acab965892f6491f4db07f943ce4658218a56f997d857549aa0c3",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-fail.png": "c5f0e64f600417b9dd78b0c192b98952d90d786d6d650ac1c1f0ea7a565da4f7",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-reload-dark.png": "7e95b540fbd41208af5d5b5d37c3a9c8f934b4eecff6f2d2d9bce39e255374fc",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/m-real-retry.png": "ebf8a5ea3ab62c80d3be3a4262ed1115d58275d47c4ce994b97cffd50ef33da3"
    }
  },
  {
    "id": "notice-conditions",
    "attempt": 3,
    "revision": "adde74068807b7768922e1aef751e2f01b53929a+dirty",
    "digest": "9905c7519da1597f5f2f6b5a7d4f91dea2be076798c1e5c2373a41d264d6c827",
    "resolution": "Delivery fixes addressed review findings: atomic startup snapshot, FIFO ownership/guard coordination, alert semantics, and audited E2E fixture selection. Affected checks ran again on the changed code.",
    "observed": "The notice check now ignores an in-flight FIFO dispatch that owns none of the claim sources, and holds the session dispatch guard across the ownership check and notice write. A new regression with an older FIFO entry in flight while the restored claimed entry remains queued records one warning for the claimed entry; FIFO takeover, delivery, Stop, replaced session, identity change, capacity wait, shutdown and write-failure suppression still pass. All SendNow|ExternalUser|MessageTurnCapacity tests passed; changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator-notice-named.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lint-go.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator.log": "e1ca7a4a3d9db1afcad40f7537d2b43f1e44d4b91f29df2fefbf9f66cf07ca3c",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator-notice-named.log": "972e7dd1638792ebfa66dee375b3a1bdcacc88187f51ad57c49b4f24cf86880b",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lint-go.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "notice-visible",
    "attempt": 3,
    "revision": "adde74068807b7768922e1aef751e2f01b53929a+dirty",
    "digest": "9905c7519da1597f5f2f6b5a7d4f91dea2be076798c1e5c2373a41d264d6c827",
    "resolution": "Delivery fixes addressed review findings: atomic startup snapshot, FIFO ownership/guard coordination, alert semantics, and audited E2E fixture selection. Affected checks ran again on the changed code.",
    "observed": "The warning container now exposes role=\"alert\", asserted by the component test. Both new notice specs are in the audited E2E fixture map, and the runner fixture-selection tests passed. Desktop chromium and mobile-chrome journeys passed again, screenshots match UI-01/UI-02 with no horizontal overflow, and web typecheck, lint, i18n, and ratchet checks passed.",
    "review": {
      "desktop/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/desktop-send-now-failed-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One amber warning row above the queue panel explains the failed Send Now and the retained message without adding a retry button or replacing the queue controls.",
        "visual_verdict": "pass",
        "visual": "Matches UI-01: warning icon, title, then explanation with clear hierarchy; the queued row and its Send Now control remain visible below. role=\"alert\" announces the warning without changing the rendered layout.",
        "proof_environment": "managed Playwright host chromium, local E2E mock-agent",
        "simulated_provider": "mock-agent"
      },
      "phone/warning": {
        "capture": "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/phone-send-now-failed-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone keeps the same single warning row and queue controls without extra steps or horizontal scrolling.",
        "visual_verdict": "pass",
        "visual": "Matches UI-02 at 390px: the warning wraps cleanly above the queue panel, text is readable and unclipped, and the Send Now touch target stays large enough to tap. role=\"alert\" adds no visual change.",
        "proof_environment": "managed Playwright mobile-chrome, local E2E mock-agent",
        "simulated_provider": "mock-agent"
      }
    },
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/vitest-status-message.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/vitest-fixture-selection.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-typecheck.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-lint.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-i18n-check.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-i18n-ratchet.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/desktop-send-now-failed-warning.png",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/phone-send-now-failed-warning.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/vitest-status-message.log": "3b53c05fa2390a3f9846081583bf7a286399fba08a0e7d31a626c04ce198e97c",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/vitest-fixture-selection.log": "efefba6b963a7921b358517ff2a47595b44d3c0aabf16ab8abe3453242234180",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-desktop.log": "ed4bdfcc6dbf9596bc4387691fd19692d6768b8bba18fb00bce27b106fa67472",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-mobile.log": "0895024857c24c39ce9df10c652dbfa745044c985b2e02645ba5e9a16224208f",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-typecheck.log": "c8db0b7d71b761dab0c2d12f3ed3be6381144598ba7bbeda6859c98c74a49bac",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-lint.log": "8ddaa8641de79b2274e0698a04f360b0aa7249ca28c3769935e7dfa88006a2a3",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-i18n-check.log": "1253a90ff31ce0f605fd13bb57efed00f25b2c83b9fe7d07461b70f4d9436363",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/web-i18n-ratchet.log": "08b2394325bdf486296b2da690b5bf5827337547a4b7cd94ed7fb409640b7727",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/desktop-send-now-failed-warning.png": "eb45f61767c0ae9bc3898b5e803a1c656a083b57dcf5452c0d37cc54e2503136",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/phone-send-now-failed-warning.png": "45b7e21fb49ada36d00e40c91c768e52683778170d0d7663e7357a381d37347e"
    }
  }
]
```
