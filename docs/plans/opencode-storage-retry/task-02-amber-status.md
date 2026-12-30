---
id: "02-amber-status"
specification_version: 1
title: "Quiet amber status"
status: done
wave: 2
depends_on: ["01-backend-recovery"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-OPENCODE-STORE-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.6
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7
system_design:
  - ../../specs/platform/system-design/opencode-storage-failure-recovery.md
---

# Task 02: Quiet amber status

## Summary

Show storage recovery as one amber row and prove recovery and exhaustion on desktop and phone.

## In scope

- Compact row, localization in all locales, mock envelope, browser tests.

## Out of scope

- Presentation of other errors.

## Acceptance

- Recovering shows only "Reconnecting…" and Cancel, then disappears.
- Stopped shows the paused row; Details holds the diagnostic, Copy, and Dismiss.
- Other failure codes render as before.

## ASCII UI preview

See the [plan preview](plan.md#ascii-ui-preview), criteria `AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.6` and `AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7`.

UI-01: Recovering (chat timeline, after the failed turn)

```text
+-- amber -------------------------------------------------+
| (spinner) Reconnecting...                        Cancel  |
+----------------------------------------------------------+
```

UI-02: Stopped, desktop. Details is collapsed by default.

```text
+-- amber -------------------------------------------------+
| || The agent paused unexpectedly.    Details  [Continue] |
+----------------------------------------------------------+
|   raw diagnostic (only when Details is open)             |
|   Copy   Dismiss                                         |
+----------------------------------------------------------+
```

UI-03: Stopped, phone. Text wraps; controls are at least 44px high.

```text
+-- amber -----------------------+
| || The agent paused            |
|    unexpectedly.               |
|    Details         [Continue]  |
+--------------------------------+
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/messages/store-failure-notice.tsx","apps/web/components/task/chat/messages/store-failure-notice.test.tsx","apps/web/components/task/chat/messages/transient-retry-notice.tsx","apps/web/components/task/chat/messages/action-message.tsx","apps/web/src/locales/en/chat.json","apps/web/e2e/tests/session/opencode-storage-retry.spec.ts","apps/web/e2e/tests/session/mobile-opencode-storage-retry.spec.ts","apps/backend/cmd/mock-agent/prompt_error_continuity.go","apps/backend/cmd/mock-agent/main.go","apps/backend/cmd/mock-agent/prompt_error_continuity_test.go","apps/web/components/task/chat/messages/action-message-details.tsx","apps/web/components/task/chat/messages/interruption-recovery-feedback.ts","apps/web/e2e/helpers/opencode-storage-retry.ts","apps/web/e2e/scripts/fixture-selection.cjs","apps/web/src/locales/fr/chat.json","apps/web/src/locales/ja/chat.json","apps/web/src/locales/ko/chat.json","apps/web/src/locales/pseudo/chat.json","apps/web/src/locales/pt-pt/chat.json","apps/web/src/locales/zh-cn/chat.json","apps/web/src/locales/zh-hk/chat.json","apps/web/src/locales/zh-tw/chat.json"],"scenarios":[{"id":"recovers","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.6"],"owner":"02-amber-status","setup":"mock OpenCode failing once after a tool call","action":"send a prompt","expected":"amber row then agent output, no visible continue","check":"Playwright","surfaces":["desktop","phone"]},{"id":"paused","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7"],"owner":"02-amber-status","setup":"mock failing every attempt","action":"exhaust retries, open Details, press Continue","expected":"paused row, diagnostic, one visible continue","check":"Playwright and component tests","surfaces":["desktop","phone"]}]}
```

## Verification

- `recovers` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.6): mock OpenCode failing once after a tool call; send a prompt; expect amber row then agent output, no visible continue. Check: Playwright.
- `paused` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7): mock failing every attempt; exhaust retries, open Details, press Continue; expect paused row, diagnostic, one visible continue. Check: Playwright and component tests.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/chat/messages)
(cd apps/web && pnpm e2e:run tests/session/opencode-storage-retry.spec.ts tests/session/mobile-opencode-storage-retry.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/messages/store-failure-notice.tsx`
- `apps/web/components/task/chat/messages/store-failure-notice.test.tsx`
- `apps/web/components/task/chat/messages/transient-retry-notice.tsx`
- `apps/web/components/task/chat/messages/action-message.tsx`
- `apps/web/src/locales/en/chat.json`
- `apps/web/e2e/tests/session/opencode-storage-retry.spec.ts`
- `apps/web/e2e/tests/session/mobile-opencode-storage-retry.spec.ts`
- `apps/backend/cmd/mock-agent/prompt_error_continuity.go`

## Dependencies

01-backend-recovery.

## Risks

- Five real delays total 135 seconds; the exhaustion test needs the existing shortened-delay test seam.

## Parallelism

`sequential`

## Inputs

- The linked requirement, design, and decision.
- `adapter_continuation.go`, `provider_interruption_*.go`, and their tests.

## Results

```json
[
  {
    "id": "recovers",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "1caa1477a86a3be524055f4a21312e9e4f8391e49c4a41f66ca290ec3f0d4a66",
    "observed": "Desktop and phone Playwright specs passed (2 passed each), and the component suite passed 85 files / 936 tests. The captures show one compact amber row with spinner, Reconnecting…, and Cancel while pending; the browser runs confirmed the row disappears on recovery with agent output and no visible continue.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-chromium.log",
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-chromium.log": "91774bd306ed1689303892a70a7b143e6d23ff545330a836a51c553d46b32720",
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-mobile-chrome.log": "1d3cdb8e1283b18e82878c8d6b0c85b2b5238f302cdeb4573a1f220263a8544f",
      "~/.cache/kdev-control/runs/opencode-storage-qa/chromium-light-1-reconnecting.png": "b94e1d5896c6448d0880a457ca86c80b88b9f395f0987f4b46785c413fdd6f0b",
      "~/.cache/kdev-control/runs/opencode-storage-qa/mobile-chrome-light-1-reconnecting.png": "3ddf2b04cef6fce91458a93e46e7654976209318eee09c683f8288ad00a3a632"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/opencode-storage-qa/chromium-light-1-reconnecting.png",
        "proof_environment": "local host Chromium desktop (chromium project, simulated OpenCode provider)",
        "simulated_provider": "KANDEV_MOCK_PROVIDERS=opencode-acp",
        "simplicity_verdict": "pass",
        "simplicity": "One quiet in-chat amber row exposes only Cancel while reconnecting, so recovery stays visible without extra choices.",
        "visual_verdict": "pass",
        "visual": "The spinner, Reconnecting… label, and right-aligned Cancel sit cleanly inside the amber row with no clipping or competing emphasis."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/opencode-storage-qa/mobile-chrome-light-1-reconnecting.png",
        "proof_environment": "local Chromium Pixel 5 emulation (mobile-chrome project, simulated OpenCode provider)",
        "simulated_provider": "KANDEV_MOCK_PROVIDERS=opencode-acp",
        "simplicity_verdict": "pass",
        "simplicity": "The same single reconnecting row and Cancel control remain the only needed action on the phone view.",
        "visual_verdict": "pass",
        "visual": "Reconnecting… and Cancel fit the narrow chat width without wrapping or horizontal overflow, and the amber row remains visually clear."
      }
    }
  },
  {
    "id": "paused",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "1caa1477a86a3be524055f4a21312e9e4f8391e49c4a41f66ca290ec3f0d4a66",
    "observed": "Desktop and phone Playwright specs passed after exhausting retries, and the component suite passed 85 files / 936 tests. The captures show one paused amber row; Details reveals the raw Internal error: Failed to execute statement with Copy and Dismiss, and Continue remains available. The browser runs confirmed Continue sends one visible continue and recovery output appears.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-chromium.log",
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-mobile-chrome.log",
      "~/.cache/kdev-control/runs/opencode-storage-qa/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-chromium.log": "91774bd306ed1689303892a70a7b143e6d23ff545330a836a51c553d46b32720",
      "~/.cache/kdev-control/runs/opencode-storage-qa/final-mobile-chrome.log": "1d3cdb8e1283b18e82878c8d6b0c85b2b5238f302cdeb4573a1f220263a8544f",
      "~/.cache/kdev-control/runs/opencode-storage-qa/vitest.log": "352143a63b367b4f866d03545c0379aae61d70c59eac7592f1febe242a5b6ec8",
      "~/.cache/kdev-control/runs/opencode-storage-qa/chromium-dark-3b-details-settled.png": "3dbdf08ef3da50683807f8d5090261733f8e39ccf5854e7e9c76933169660006",
      "~/.cache/kdev-control/runs/opencode-storage-qa/mobile-chrome-light-3b-details-settled.png": "f7c26abebc70984f978fadbe02d01c0beda3431b10c8d1b0d36bba81c623d6ae"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/opencode-storage-qa/chromium-dark-3b-details-settled.png",
        "proof_environment": "local host Chromium desktop dark theme (chromium project, simulated OpenCode provider)",
        "simulated_provider": "KANDEV_MOCK_PROVIDERS=opencode-acp",
        "simplicity_verdict": "pass",
        "simplicity": "The paused row keeps one clear title with Details and Continue, and the open disclosure reveals the raw diagnostic with Copy and Dismiss.",
        "visual_verdict": "pass",
        "visual": "The dark amber card groups the paused message, monospace diagnostic panel, and action buttons with legible contrast, aligned controls, and no clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/opencode-storage-qa/mobile-chrome-light-3b-details-settled.png",
        "proof_environment": "local Chromium Pixel 5 emulation light theme (mobile-chrome project, simulated OpenCode provider)",
        "simulated_provider": "KANDEV_MOCK_PROVIDERS=opencode-acp",
        "simplicity_verdict": "pass",
        "simplicity": "Phone keeps the paused message, Details disclosure, and Continue in one card, revealing the diagnostic with Copy and Dismiss without extra steps.",
        "visual_verdict": "pass",
        "visual": "The paused text wraps cleanly across two lines, the diagnostic and buttons fit the card width, and no controls overlap or overflow."
      }
    }
  }
]
```
