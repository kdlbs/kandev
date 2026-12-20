---
id: "03-opening-message-transcript"
specification_version: 1
title: "Opening message in the transcript"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-001
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-001.1
  - AC-TASKS-QUICK-CHAT-SETUP-001.2
  - AC-TASKS-QUICK-CHAT-SETUP-001.3
  - AC-TASKS-QUICK-CHAT-SETUP-001.4
  - AC-TASKS-QUICK-CHAT-SETUP-001.5
  - AC-TASKS-QUICK-CHAT-SETUP-001.6
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 03: Opening message in the transcript

## Summary

Stop copying the accepted opening payload into the session composer. Admit it through the startup queue and render it as a pending user message in the transcript.

## In scope

- Per-session `OpeningMessageHandoff` in sessionStorage; `restoreAcceptedDraft` creates an attempted handoff instead of a composer draft.
- Admission waits in CREATED, queues in STARTING (`client_queue_id`), direct when ready; reconcile by `client_message_id` or `metadata.queue_admission_ids`.
- `PendingOpeningMessage` in `message-list.tsx` (suppresses empty state), QueuedGhostList exclusion, Edit, Send gating in `isQuickChatComposerBlocked`; passthrough unchanged.

## Out of scope

- Backend queue semantics.
- Terminal-profile receipt changes beyond rendering.

## Acceptance

- During startup the transcript shows the message and the composer is empty and editable; Send is disabled with a reason until acceptance.
- Exactly one user message after acceptance, including after reload and a dropped creation response.
- Edit on failure restores text and attachments to the composer once.

## ASCII UI preview

UI-03 (AC-TASKS-QUICK-CHAT-SETUP-001.1–.3). See [plan](plan.md#ascii-ui-preview).

```text
+-----------------------------+
|                 [ hello   ] |
|        Waiting for Copilot… |
| Starting Copilot ::: 2s     |
| [                         ] |
+-----------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/task_http_quick_chat_opening_test.go",
    "apps/web/components/quick-chat/opening-message-handoff.test.ts",
    "apps/web/components/quick-chat/opening-message-handoff.ts",
    "apps/web/components/quick-chat/pending-opening-message.test.tsx",
    "apps/web/components/quick-chat/pending-opening-message.tsx",
    "apps/web/components/quick-chat/quick-chat-content.test.tsx",
    "apps/web/components/quick-chat/quick-chat-content.tsx",
    "apps/web/components/quick-chat/quick-chat-session-view.tsx",
    "apps/web/components/quick-chat/quick-chat-startup-state.ts",
    "apps/web/components/quick-chat/use-quick-chat-creation.test.tsx",
    "apps/web/components/quick-chat/use-quick-chat-creation.ts",
    "apps/web/components/quick-chat/use-quick-chat-initial-prompt-recovery.ts",
    "apps/web/components/quick-chat/use-quick-chat-initial-prompt.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-initial-prompt.ts",
    "apps/web/components/quick-chat/use-quick-chat-opening-message.test.tsx",
    "apps/web/components/quick-chat/use-quick-chat-opening-message.ts",
    "apps/web/components/task/chat/chat-input-area-preview-feedback.ts",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-container.test.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-queue-policy.ts",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list.tsx",
    "apps/web/components/task/chat/queued-ghost-list.tsx",
    "apps/web/components/task/chat/tiptap-input.tsx",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-startup-acceptance.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-opening-composer-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-startup-acceptance.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat.spec.ts",
    "apps/web/hooks/domains/session/use-queue.ts",
    "apps/web/lib/state/slices/ui/types.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "docs/specs/tasks/requirements/quick-chat-opening-composer.md"
  ],
  "scenarios": [
    {
      "id": "storage-failure-tolerant",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.1"
      ],
      "setup": "sessionStorage rejects writes with quota and security errors",
      "action": "write the opening-message handoff",
      "expected": "storage errors are swallowed so the in-memory pending opening message can still be delivered",
      "check": "Vitest opening-message-handoff.test.ts",
      "surfaces": [],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "startup-bubble",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.1",
        "AC-TASKS-QUICK-CHAT-SETUP-001.2"
      ],
      "setup": "mock agent with delayed boot",
      "action": "Send from setup",
      "expected": "bubble with waiting state, empty composer; then one ordinary message",
      "check": "managed Playwright quick-chat-opening-composer.spec.ts and mobile-quick-chat-opening-composer.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "lost-response",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.4"
      ],
      "setup": "drop POST response after allocation",
      "action": "reload",
      "expected": "one message, not in composer",
      "check": "managed Playwright quick-chat-startup-acceptance.spec.ts and mobile-quick-chat-startup-acceptance.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "failed-edit",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.3"
      ],
      "setup": "persisted failed opening handoff after session startup failure",
      "action": "click Edit",
      "expected": "payload in composer, bubble removed, no new chat",
      "check": "managed Playwright quick-chat-opening-composer.spec.ts and mobile-quick-chat-opening-composer.spec.ts; vitest pending-opening-message.test.tsx",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "typed-during-startup",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.5"
      ],
      "setup": "startup pending, queue auto-merge on",
      "action": "type and press Send",
      "expected": "Send disabled with reason until opening accepted; follow-up then delivered second, not merged",
      "check": "vitest use-quick-chat-opening-message.test.tsx and backend ordered-message test",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "reload-during-startup",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.4"
      ],
      "setup": "queued opening entry",
      "action": "reload tab",
      "expected": "pending bubble restored; ghost list excludes it; no second admission",
      "check": "managed Playwright quick-chat-startup-acceptance.spec.ts and mobile-quick-chat-startup-acceptance.spec.ts",
      "surfaces": [
        "desktop"
      ],
      "owner": "03-opening-message-transcript"
    },
    {
      "id": "passthrough-unchanged",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-001.6"
      ],
      "setup": "cli_passthrough profile",
      "action": "Send from setup",
      "expected": "terminal view, no pending bubble, one delivery",
      "check": "vitest quick-chat-session-view + existing passthrough e2e",
      "surfaces": [],
      "owner": "03-opening-message-transcript"
    }
  ]
}
```

## Verification

Highest risk: a duplicate opening message after a lost response. Count user messages server-side, not only in the DOM. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps && pnpm --filter @kandev/web test -- --run components/quick-chat components/task/chat/queued-ghost)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-opening-composer.spec.ts tests/chat/quick-chat-startup-acceptance.spec.ts tests/chat/quick-chat-auth-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-opening-composer.spec.ts tests/chat/mobile-quick-chat-startup-acceptance.spec.ts tests/chat/mobile-quick-chat-auth-recovery.spec.ts)
```

## Files likely touched

- `apps/web/components/quick-chat/use-quick-chat-initial-prompt.ts`
- `apps/web/components/quick-chat/use-quick-chat-initial-prompt.test.ts`
- `apps/web/components/quick-chat/use-quick-chat-initial-prompt-recovery.ts`
- `apps/web/components/quick-chat/quick-chat-session-view.tsx`
- `apps/web/components/quick-chat/quick-chat-content.tsx`
- `apps/web/components/quick-chat/quick-chat-startup-state.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`
- `apps/web/components/quick-chat/opening-message-handoff.ts`
- `apps/web/components/task/chat/message-list.tsx`
- `apps/web/components/quick-chat/pending-opening-message.tsx`
- `apps/web/components/quick-chat/pending-opening-message.test.tsx`
- `apps/web/components/task/chat/queued-ghost-list.tsx`
- `apps/web/hooks/domains/session/use-queue.ts`
- `apps/web/lib/state/slices/ui/types.ts`
- `apps/web/e2e/tests/chat/quick-chat.spec.ts`
- `apps/web/e2e/tests/chat/quick-chat-opening-composer.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-opening-composer.spec.ts`
- `apps/web/e2e/tests/chat/quick-chat-startup-acceptance.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-startup-acceptance.spec.ts`
- `apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-auth-recovery.spec.ts`
- `apps/web/src/locales/*`

## Dependencies

None

## Risks

- Changes the creation-recovery ownership code; keep every existing initial-prompt and startup-acceptance test green.

## Parallelism

`parallel-safe` within wave 1 except shared locale catalogs; merge catalogs sequentially.

## Inputs

- [System design](../../specs/tasks/system-design/quick-chat-setup-environment.md)
- [Plan](plan.md)

## Results

CI fixup for PR #6016: the desktop and phone Edit scenarios now assert the Start fresh session action for a session that failed before launch. The failed CI snapshots showed the draft restored and that action visible. The tests still require a disabled Send control, no pending bubble, and no new session or user message.

```json
[
  {
    "id": "startup-bubble",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "Desktop and phone composer flows passed: the opening prompt appears once in the transcript, the composer is empty after admission, and startup state remains distinct. Short-viewport phone capture was also reviewed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.JbvjDvJ7.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.Y8EmUbHp.log",
      "docs/plans/quick-chat-setup-environment/evidence/opening-message-transcript-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/short-viewport-composer-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--short-viewport-composer-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.JbvjDvJ7.log": "6ffe6d78d32b90ee2839a96f558b909d4b6822a6222ce67f7498f89b49c7b121",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.Y8EmUbHp.log": "49b0e2d57842efd0d6553b8eaa2edc7cffc654ac62f20e9b1f45d0ea867c6de4",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-transcript-desktop.png": "8373f6462f9cc92bdc9746647e37d2411fc55cdba85fe25a985fd6ed2c39748a",
      "docs/plans/quick-chat-setup-environment/evidence/opening-message-transcript-phone.png": "d32686a73d55fb4e8a80c621cdeeaf5e9b01b184d995b6eb487a6278a1bcb18a",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--opening-message-transcript-phone.png": "2c91278f563d19274d039995aa4946dbcd779044686bcc9e3ad337e17165a0c8",
      "docs/plans/quick-chat-setup-environment/evidence/short-viewport-composer-phone.png": "155d79873c5dc8098bc191f16674aa21ca656017aa76105e8a32223ed8a0d55c",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--short-viewport-composer-phone.png": "7dc5ab4c8b570f4e313a389fd7a361df25df378b8874ad81fdf9cbff5c895ee3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-transcript-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The opening bubble is distinct from the composer and startup status; the composer remains the next clear input.",
        "visual_verdict": "pass",
        "visual": "The message and toolbar fit in the desktop transcript without clipping."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--opening-message-transcript-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The admitted opening prompt is visible once, with the composer and send control still available.",
        "visual_verdict": "pass",
        "visual": "The phone transcript and toolbar remain usable; the short-viewport capture is included as supplemental evidence."
      }
    }
  },
  {
    "id": "lost-response",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "Desktop and phone tests dropped the creation response, reloaded, retried with the same creation identity, and confirmed one persisted opening message rather than a composer duplicate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-startup-acceptance-lost-response-final.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-lost-response-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-lost-response-pending-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-creation-pending-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-startup-acceptance-lost-response-final.log": "60ae9279da6908e335468d6df656a1314d9b061883162334d189605b1686dcea",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-transcript-desktop.png": "8373f6462f9cc92bdc9746647e37d2411fc55cdba85fe25a985fd6ed2c39748a",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-lost-response-desktop.png": "fdb50ca7efef95193c1c9321469dbc7abd577b9756e20fff4f47724434214766",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-lost-response-pending-phone.png": "1ae65dbb279302248e1291d7866a00ad85698acc41d6968c3b0eedef84026f63",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-lost-response-phone.png": "5e2d5ab09dbb49d72e206d9b8e56c490c4ee65b8c79b54c81197bdf65a793e50",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-creation-pending-phone.png": "c234f867e6599e1ae9b4637ab0840390bd22f2394d869a4c370712a0e11b627e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-transcript-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "After retry, the one admitted message is visible in the transcript and the composer is clear.",
        "visual_verdict": "pass",
        "visual": "The final transcript state is readable; the saved-draft retry state is also retained in evidence."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-lost-response-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone retry recovers to one visible message and returns the composer to its ready state.",
        "visual_verdict": "pass",
        "visual": "The final message, composer, and bottom controls fit the phone view."
      }
    }
  },
  {
    "id": "failed-edit",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "Desktop and phone Edit recovery tests passed: the failed opening prompt is restored to the editable composer, Send stays disabled until recovery, and Resume/Start fresh remain available.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.JbvjDvJ7.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "docs/plans/quick-chat-setup-environment/evidence/failed-edit-restored-composer-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/failed-edit-restored-composer-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/failed-opening-message-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/failed-opening-message-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-failed-edit-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--opening-message-failed-edit-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.JbvjDvJ7.log": "6ffe6d78d32b90ee2839a96f558b909d4b6822a6222ce67f7498f89b49c7b121",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--failed-edit-restored-composer-desktop.png": "61ce9a542e981eabb43a36b82916455d5a2eee976f44295e27d5aa16ec756dda",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--opening-message-failed-edit-desktop.png": "d6cd2203492b92dfc262a83a8de732fa2bd9e4adcb760d49c15ca95bb5970349",
      "docs/plans/quick-chat-setup-environment/evidence/failed-edit-restored-composer-desktop.png": "61ce9a542e981eabb43a36b82916455d5a2eee976f44295e27d5aa16ec756dda",
      "docs/plans/quick-chat-setup-environment/evidence/failed-edit-restored-composer-phone.png": "88941762d60a06a19ebe15d3e2eb945a02c3a46f68029c1e4becca9e7cfdc820",
      "docs/plans/quick-chat-setup-environment/evidence/failed-opening-message-desktop.png": "77f6fc92d7598c959d043e5c8b2c6ceb9329e44630aa5b08cc57b48d00ef0534",
      "docs/plans/quick-chat-setup-environment/evidence/failed-opening-message-phone.png": "d513c94f3668edd92066195429c33d24ffc46697f9ed12ff4c6d020c9feaebbb",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--failed-edit-restored-composer-phone.png": "88941762d60a06a19ebe15d3e2eb945a02c3a46f68029c1e4becca9e7cfdc820",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--opening-message-failed-edit-phone.png": "d513c94f3668edd92066195429c33d24ffc46697f9ed12ff4c6d020c9feaebbb"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--failed-edit-restored-composer-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The prompt is editable beside the recovery actions; Send remains blocked until the opening request is accepted.",
        "visual_verdict": "pass",
        "visual": "The recovery controls and restored prompt remain visible in the desktop layout."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--failed-edit-restored-composer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original prompt is restored and both recovery actions remain easy to reach.",
        "visual_verdict": "pass",
        "visual": "The phone recovery controls have clear touch areas and no horizontal overflow."
      }
    }
  },
  {
    "id": "typed-during-startup",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "Desktop and phone startup acceptance checks passed with the newer draft editable while Send remains disabled; the opening message and follow-up are delivered as separate turns.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-startup-acceptance-final.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo03-ordered-queue.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/mobile-quick-chat-startup-acceptance-final.log": "1a1c87d7fbc1847304853708395b02d37383bef9339022b05594f2653546f1f4",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo03-ordered-queue.log": "ad0671072de8432513575d006707feb643ca133e312678f894d9a36c1a8d3597",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-typed-during-startup-desktop.png": "680a389427a7d07b8ec4c4f82269306b8be3d0a76acde2774030ff77b5fe7db7",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-typed-during-startup-phone.png": "299f7959eda2ce5a88bce452519fcb47a5183d6878b9271c95e23f31b00189d4"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-typed-during-startup-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft stays editable while startup is pending, and Send has a clear disabled state.",
        "visual_verdict": "pass",
        "visual": "The draft and pending state remain distinct and visible."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-startup-acceptance--quick-chat-typed-during-startup-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone user can continue typing while Send explains it must wait for startup.",
        "visual_verdict": "pass",
        "visual": "The draft and composer controls fit the phone layout without clipping."
      }
    }
  },
  {
    "id": "reload-during-startup",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "The desktop reload test restored the pending opening entry, kept it out of the ordinary ghost list, and retried without a second admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-creation-pending-after-reload.png": "d91a174398ac2dedf516faa5faddd142655d9857abb6d77a5b58f5b0a058361c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-startup-acceptance--quick-chat-creation-pending-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved opening request and status-check/retry actions are the obvious next step after reload.",
        "visual_verdict": "pass",
        "visual": "The restored request and retry controls fit the desktop setup view."
      }
    }
  },
  {
    "id": "passthrough-unchanged",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b",
    "observed": "The passthrough Quick Chat scenario and ordered-queue tests passed; the terminal view retains its existing interaction instead of showing the managed pending-message bubble.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo03-ordered-queue.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo03-ordered-queue.log": "ad0671072de8432513575d006707feb643ca133e312678f894d9a36c1a8d3597"
    },
    "verdict": "pass"
  },
  {
    "id": "storage-failure-tolerant",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; focused Vitest on 2026-12-19)",
    "observed": "Focused Vitest passed for QuotaExceededError and SecurityError from sessionStorage.setItem; the pending opening message remains available in memory.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log": "35f16e5203dd79a7c411798d30cd58f256da2e30ea2043e7dc15cc4bbb8f5817"
    },
    "verdict": "pass",
    "digest": "a80598e16162e0a8f7163468f147c39ad05a62d43c7107609f866baa376dda9b"
  }
]
```
