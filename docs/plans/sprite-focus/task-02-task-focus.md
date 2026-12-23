---
id: "02-task-focus"
specification_version: 1
title: "Show status and reconnect the focused task"
status: in_progress
wave: 2
depends_on: []
finishes_after: [01-recovery]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SPRITE-FOCUS-001
system_design:
  - ../../specs/platform/system-design/sprite-focus.md
acceptance_criteria:
  - AC-PLATFORM-SPRITE-FOCUS-001.1
  - AC-PLATFORM-SPRITE-FOCUS-001.2
  - AC-PLATFORM-SPRITE-FOCUS-001.3
  - AC-PLATFORM-SPRITE-FOCUS-001.4
  - AC-PLATFORM-SPRITE-FOCUS-001.5
  - AC-PLATFORM-SPRITE-FOCUS-001.6
---

# Task 02: Show status and reconnect the focused task

## Summary

Wire visible focus to recovery and present localized status on both surfaces. Update public executor guidance and test the full journey.

## In scope

Show pending recovery per session and suppress failure toasts for recoverable attempts.

Wire visible focus to recovery and present localized status on both surfaces. Update public executor guidance and test the full journey.

## Out of scope

New provider transports and agent restart policy.

## Acceptance

- Standby or Sleeping, progress then verified Connected, intact transcript, one wake, no stale update or background wake
- Unknown and stopped remain distinct, retry restores connection once, unsafe owner requires Resume or stays blocked

## ASCII UI preview

UI-01 Desktop task cloud details and active chat, AC-PLATFORM-SPRITE-FOCUS-001.1 and AC-PLATFORM-SPRITE-FOCUS-001.4

```text
Board   [Task] [Cloud] -> Sprites.dev   Sleeping
Task    [Cloud] Waking up... > Reconnecting... > Connected
Chat    Recovery pending    [Resume]
Chat    Connection failed    [Retry]
```

UI-02 Phone task header and tapped details, same criteria

```text
[Back] Task          [Cloud]
       Sprites.dev
       Standby
       Waking up...
----------------------------
Chat   Recovery pending
       [Resume]
       Connection failed [Retry]
```

These are successive or alternative states. Keep cloud in the fixed header, details anchored on desktop and stacked on phone. Chat scrolls separately. Unknown offers Check again, stopped has no automatic action. Hide Retry during progress. Grouping and reachable actions are required. Wording and spacing are illustrative. Verify both views with the managed browser checks below.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/domains/session/remote-executor-status-resource.ts",
    "apps/web/hooks/domains/session/remote-executor-status-resource.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption.ts",
    "apps/web/hooks/domains/session/use-session-resumption.test.ts",
    "apps/web/components/task/remote-cloud-tooltip.tsx",
    "apps/web/components/task/remote-executor-task-status-summary.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/e2e/tests/task/sprite-focus.spec.ts",
    "apps/web/e2e/tests/task/remote-03-metrics-helpers.ts",
    "apps/web/e2e/helpers/session-entry-recovery.ts",
    "apps/web/e2e/tests/task/mobile-sprite-focus.spec.ts",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task/executor-environment-disclosure.tsx",
    "apps/web/components/task/executor-environment-info.tsx",
    "apps/web/components/task/executor-settings-button.tsx",
    "apps/web/components/task/remote-cloud-tooltip.test.tsx",
    "apps/web/components/task/task-page-feedback.tsx",
    "docs/public/executors.md",
    "apps/web/e2e/tests/task/sprite-focus-flow.ts",
    "apps/web/hooks/domains/session/sprite-status.ts",
    "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption-operations.ts",
    "apps/web/components/task/task-page-content-helpers.ts",
    "apps/web/components/task/task-page-inner.tsx",
    "apps/web/components/task/task-page-mobile-feedback.test.ts",
    "apps/web/hooks/domains/session/use-session-recovery-feedback.test.ts",
    "apps/web/hooks/domains/session/use-session-recovery-feedback.ts"
  ],
  "scenarios": [
    {
      "id": "chromium-return",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.1",
        "AC-PLATFORM-SPRITE-FOCUS-001.2",
        "AC-PLATFORM-SPRITE-FOCUS-001.3"
      ],
      "owner": "02-task-focus",
      "setup": "Both Sprite fixtures with disconnected warm and cold tasks and waiting sessions",
      "action": "Inspect board, open task, refocus twice, then switch away during delayed recovery",
      "expected": "Standby or Sleeping, progress then verified Connected, intact transcript, one wake, no stale update or background wake",
      "check": "chromium sprite-focus journey",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "chromium-retry",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.1",
        "AC-PLATFORM-SPRITE-FOCUS-001.4"
      ],
      "owner": "02-task-focus",
      "setup": "Both versions with failed lookup, stopped session, transport timeout and lost controller",
      "action": "Open details, recheck status, retry failed connection and reload",
      "expected": "Unknown and stopped remain distinct, retry restores connection once, unsafe owner requires Resume or stays blocked",
      "check": "chromium sprite-focus failures",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "mobile-chrome-return",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.1",
        "AC-PLATFORM-SPRITE-FOCUS-001.2",
        "AC-PLATFORM-SPRITE-FOCUS-001.3"
      ],
      "owner": "02-task-focus",
      "setup": "Both Sprite fixtures with disconnected warm and cold tasks and waiting sessions",
      "action": "Inspect board, open task, refocus twice, then switch away during delayed recovery",
      "expected": "Standby or Sleeping, progress then verified Connected, intact transcript, one wake, no stale update or background wake",
      "check": "mobile-chrome sprite-focus journey",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "mobile-chrome-retry",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.1",
        "AC-PLATFORM-SPRITE-FOCUS-001.4"
      ],
      "owner": "02-task-focus",
      "setup": "Both versions with failed lookup, stopped session, transport timeout and lost controller",
      "action": "Open details, recheck status, retry failed connection and reload",
      "expected": "Unknown and stopped remain distinct, retry restores connection once, unsafe owner requires Resume or stays blocked",
      "check": "mobile-chrome sprite-focus failures",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "chromium-managed",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.5",
        "AC-PLATFORM-SPRITE-FOCUS-001.6"
      ],
      "owner": "02-task-focus",
      "setup": "Both generations with two sessions, absent controller and incomplete sibling checkpoint",
      "action": "Focus with workspace side panels loading, switch siblings and reload",
      "expected": "Original conversation returns once, sibling shows pending reason, no task failure toast or duplicate resume",
      "check": "chromium managed recovery",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "mobile-chrome-managed",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.5",
        "AC-PLATFORM-SPRITE-FOCUS-001.6"
      ],
      "owner": "02-task-focus",
      "setup": "Both generations with two sessions, absent controller and incomplete sibling checkpoint",
      "action": "Focus with workspace side panels loading, switch siblings and reload",
      "expected": "Original conversation returns once, sibling shows pending reason, no task failure toast or duplicate resume",
      "check": "mobile-chrome managed recovery",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

Record each scenario with backend generation, sanitized wake and attachment counts and session identity. Capture screenshots of progress, success and failure plus traces of foreground and background requests.

```bash
(cd apps/web && pnpm exec vitest run hooks/domains/session/{use-session-recovery-feedback.test.ts,use-session-resumption.test.ts,use-session-resumption-guard-refusal.test.ts,remote-executor-status-resource.test.ts} components/task/{remote-cloud-tooltip.test.tsx,task-page-mobile-feedback.test.ts,task-page-recovery-feedback.test.tsx,executor-settings-button.test.tsx})
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/sprite-focus.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-sprite-focus.spec.ts
```

## Files likely touched

- apps/web/hooks/domains/session/remote-executor-status-resource.ts
- apps/web/hooks/domains/session/remote-executor-status-resource.test.ts
- apps/web/hooks/domains/session/use-session-resumption.ts
- apps/web/hooks/domains/session/use-session-resumption.test.ts
- apps/web/components/task/remote-cloud-tooltip.tsx
- apps/web/components/task/remote-executor-task-status-summary.tsx
- apps/web/components/task/mobile/session-mobile-top-bar.tsx
- apps/web/e2e/tests/task/sprite-focus.spec.ts
- apps/web/e2e/tests/task/remote-03-metrics-helpers.ts
- apps/web/e2e/helpers/session-entry-recovery.ts
- apps/web/e2e/tests/task/mobile-sprite-focus.spec.ts
- apps/web/src/locales/zh-hk/task.json
- apps/web/src/locales/zh-cn/task.json
- apps/web/src/locales/fr/task.json
- apps/web/src/locales/pseudo/task.json
- apps/web/src/locales/ko/task.json
- apps/web/src/locales/ja/task.json
- apps/web/src/locales/en/task.json
- apps/web/src/locales/pt-pt/task.json
- apps/web/src/locales/zh-tw/task.json
- apps/web/components/task/executor-environment-disclosure.tsx
- apps/web/components/task/executor-environment-info.tsx
- apps/web/components/task/executor-settings-button.tsx
- apps/web/components/task/remote-cloud-tooltip.test.tsx
- apps/web/components/task/task-page-feedback.tsx
- docs/public/executors.md
- apps/web/e2e/tests/task/sprite-focus-flow.ts
- apps/web/hooks/domains/session/sprite-status.ts
- apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts
- apps/web/hooks/domains/session/use-session-resumption-operations.ts
- apps/web/components/task/task-page-content-helpers.ts
- apps/web/components/task/task-page-inner.tsx
- apps/web/components/task/task-page-mobile-feedback.test.ts

## Dependencies

UI fixtures can start independently. Finish after 01-recovery verifies status and wake behavior.

## Risks

Repeated visibility events can duplicate wake. Change tabs during pending recovery.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/sprite-focus.md) and [design](../../specs/platform/system-design/sprite-focus.md). Extend existing recovery and session status tests.

## Results

```json
[
  {
    "id": "chromium-return",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Warm and cold responses showed Standby and Sleeping on the cloud, then Running after a single promptless session_focus launch. Refocusing during the delay kept one launch. The original conversation remained visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-cold-status-chromium/waking.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-cold-status-chromium/connected.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log": "354775f9348e64e7202a0e27794377606b3a76b1e5a31c9101ed875af72e9f52",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-cold-status-chromium/waking.png": "2a7dde3caee165a9dfe29b660a7deeb5acf2499467abb8bf2cdef15db1399e5b",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-cold-status-chromium/connected.png": "8bde7f3c74e1fae453f7c51ef8dfce30d5f33a3cc72931b3a86dc47fd178da19"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-cold-status-chromium/waking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the task starts recovery without another click.",
        "visual_verdict": "pass",
        "visual": "The progress line fits above the transcript and the amber cloud indicates a waiting connection."
      }
    }
  },
  {
    "id": "chromium-retry",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Unknown status stayed idle until Retry. Retry and another focus during wake sent one launch. Stopped produced zero launches. A failed focus did not automatically issue a workspace restore in the web regression.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-unknown-status-chromium/unknown.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-unknown-status-chromium/connected.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-stopped-status-chromium/stopped.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/chromium.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log": "354775f9348e64e7202a0e27794377606b3a76b1e5a31c9101ed875af72e9f52",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-unknown-status-chromium/unknown.png": "2d47c2b79856bbe5034ed868a8334a0d6b0bfe47605b23130a2ef85f59c6b353",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-unknown-status-chromium/connected.png": "8543b5f7f30e045281da22562f656d0efa401e8bfc92984675149842a8ac28ff",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-stopped-status-chromium/stopped.png": "50a69dd87c67c2ac0b233a4c98d5ca97a33a9a9130234ad7e219dada463b0e68",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/chromium.log": "809a9a513eb30c0a6491d0e7e4fdf2b0729937228d842593c332de43937bf463"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-unknown-status-chromium/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "One Retry action rechecks status and resumes when the provider confirms sleep.",
        "visual_verdict": "pass",
        "visual": "The message and Retry button are readable below the header. The button receives pointer input and the page has no horizontal overflow."
      }
    }
  },
  {
    "id": "chromium-managed",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Two settled sessions on one task used controlled gateway responses. After a successful wake the second session displayed the pending agent check and Disconnected. Both failure banners were absent. Returning to the original session cleared the notice and showed the saved transcript.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-warm-status-chromium/pending.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-warm-status-chromium/connected.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium.log": "354775f9348e64e7202a0e27794377606b3a76b1e5a31c9101ed875af72e9f52",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-warm-status-chromium/pending.png": "d90df7abc7e2deb0e123dd0b6563ceef52df95a2d21760b97f8195b4ba96a1eb",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-warm-status-chromium/connected.png": "f767327ee093a59b54509ffe31207d3a53c10f4282dd99e020fa2f4629015961"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/chromium/task-sprite-focus-Sprite-focus-with-warm-status-chromium/pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single notice explains the outstanding check while the other session stays accessible.",
        "visual_verdict": "pass",
        "visual": "The notice and Retry fit below the header. The transcript stays visible without a second failure card."
      }
    }
  },
  {
    "id": "mobile-chrome-return",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Warm and cold responses showed Standby and Sleeping on the cloud, then Running after a single promptless session_focus launch. Refocusing during the delay kept one launch. The original conversation remained visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-cold-status-mobile-chrome/waking.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-cold-status-mobile-chrome/connected.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log": "db6bd9caf745b83c482300812a5d081a1b1909475f95c028aacb7189a34ccaa2",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-cold-status-mobile-chrome/waking.png": "373522778a75500ffb3e365c968df422655a80c489378bbe685ec2c8ea9afeba",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-cold-status-mobile-chrome/connected.png": "f01d89b095891a2aae45fc9c8ebc13c6c7ec017b7f933db0bb06455c7d65aad5"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-cold-status-mobile-chrome/waking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the task starts recovery without another click.",
        "visual_verdict": "pass",
        "visual": "The progress line fits above the transcript and the amber cloud indicates a waiting connection."
      }
    }
  },
  {
    "id": "mobile-chrome-retry",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Unknown status stayed idle until Retry. Retry and another focus during wake sent one launch. Stopped produced zero launches. A failed focus did not automatically issue a workspace restore in the web regression.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-unknown-status-mobile-chrome/unknown.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-unknown-status-mobile-chrome/connected.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-stopped-status-mobile-chrome/stopped.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/mobile-chrome.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log": "db6bd9caf745b83c482300812a5d081a1b1909475f95c028aacb7189a34ccaa2",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-unknown-status-mobile-chrome/unknown.png": "c5e9391e98c3565985364b9ad756e02c607bbb7f992f3bb65714cf608e3da32e",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-unknown-status-mobile-chrome/connected.png": "0236cffcd596979b8001ef2f7ff65e0457cfb387d2a2a694079e9fefd1b64ba0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-stopped-status-mobile-chrome/stopped.png": "11ae8e68b322c66dfba44b372ff0168b09a57a54ce3abff3abdfc1359d28f39e",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/mobile-chrome.log": "592c68308039eab85b780e71006ef1290c883cffd05ad01f2ed99834d77f7ce2"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-unknown-status-mobile-chrome/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "One Retry action rechecks status and resumes when the provider confirms sleep.",
        "visual_verdict": "pass",
        "visual": "The message and Retry button are readable below the header. The button receives pointer input and the page has no horizontal overflow."
      }
    }
  },
  {
    "id": "mobile-chrome-managed",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "eead3f8868a9f847b9aa7e83aafea54a045050781b530b9d78b16a814c12734d",
    "observed": "Two settled sessions on one task used controlled gateway responses. After a successful wake the second session displayed the pending agent check and Disconnected. Both failure banners were absent. Returning to the original session cleared the notice and showed the saved transcript.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-warm-status-mobile-chrome/pending.png",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-warm-status-mobile-chrome/connected.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome.log": "db6bd9caf745b83c482300812a5d081a1b1909475f95c028aacb7189a34ccaa2",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfvit12.log": "d39bfa84e3b69f34b0f90b540b4357647c433c09fc51b2eb9e19921631a734a0",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-warm-status-mobile-chrome/pending.png": "7dc08c07c2cbdfbf7df71cef2fd09a1b8e2233ee88decaf25a748f8eee00b112",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-warm-status-mobile-chrome/connected.png": "ebfe08c0364fae6b44f7894cd733411ef698db0fd2a1a95b6d51a25308854e81"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/final/mobile-chrome/task-mobile-sprite-focus-Sprite-focus-with-warm-status-mobile-chrome/pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single notice explains the outstanding check while the other session stays accessible.",
        "visual_verdict": "pass",
        "visual": "The notice and Retry fit below the header. The transcript stays visible without a second failure card."
      }
    }
  }
]
```
