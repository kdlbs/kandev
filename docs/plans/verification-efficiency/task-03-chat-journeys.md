---
id: "03-chat-journeys"
specification_version: 1
title: "Share chat setup and release busy turns on observed state"
status: done
wave: 2
depends_on: ["01-sidebar-reset"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.3
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 03 — Share chat setup and release busy turns on observed state

## Summary

Only repeated seeding is removed. Preserve every original intermediate assertion and real answer resolution.

## In scope

Combine the single-question header check with select option (happy path). Arm before submit, hold until status checks, and continue the original request once. In mobile full queue stays usable, check scrolling before editing row ten and then remove row five and clear. Replace predecessor sleeps at message-queue.spec.ts lines 95, 336, 469 and 786 with mockTurnGate. Release after two queued rows, visible Remove, unchecked Auto-run or plan indicator respectively. Use completion markers and guaranteed cleanup on failure.

## Out of scope

Changing elapsed-time stimuli, concurrent edits, losing-client, phone clarification, plan-mode semantics, LSP reaper checks or distinct backend proofs.

## Acceptance

- Only repeated seeding is removed. Preserve every original intermediate assertion and real answer resolution.
- Failure paths release routes and mock turns. No extra retries or worker changes are introduced.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/chat/clarification.spec.ts",
    "apps/web/e2e/tests/chat/message-queue.spec.ts",
    "apps/web/e2e/tests/chat/mobile-message-queue-management.spec.ts",
    "apps/web/e2e/tests/chat/message-queue-scroll-helpers.ts",
    "apps/web/e2e/helpers/clarification.ts",
    "apps/web/e2e/helpers/mock-turn-gate.ts",
    "apps/web/e2e/helpers/mock-turn-gate.test.ts",
    "apps/web/e2e/helpers/message-queue-settings.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/components/task/chat/clarification-panel-section.test.tsx",
    "apps/web/e2e/helpers/sidebar-layout.ts",
    "apps/web/e2e/tests/settings/sidebar-customization.spec.ts",
    "apps/web/e2e/tests/settings/sidebar-direct-customization.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sidebar-customization.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sidebar-direct-customization.spec.ts",
    "apps/backend/internal/user/service/sidebar_layouts.go",
    "apps/backend/internal/user/service/sidebar_layout_test.go",
    "apps/web/e2e/helpers/api-client.test.ts"
  ],
  "scenarios": [
    {
      "id": "clarification-response",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.3"
      ],
      "owner": "03-chat-journeys",
      "setup": "Use the single-question scenario with a held real respond request.",
      "action": "Check option label geometry, empty context, choose PostgreSQL and submit. Inspect the header before releasing.",
      "expected": "No initial status, then one visible translated status before disabled Skip. One real answer resolves the overlay, returns idle and renders in chat.",
      "check": "Run the desktop clarification spec and component suite. Check request count and cleanup on a deliberately failed intermediate expectation.",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "mobile-queue",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.3"
      ],
      "owner": "03-chat-journeys",
      "setup": "Seed ten multiline entries with merging off and start WebSocket observation before navigation.",
      "action": "Tap the chip, scroll, edit the last row, save, remove the fifth entry and clear.",
      "expected": "Composer fits, Save and Cancel meet touch bounds, changed text persists, no overflow, positions compact to five and nine, the acknowledgement removes nine and the API returns zero. Chip and panel disappear.",
      "check": "Run the mobile management spec. Keep separate cases if editing masks the original scrolling or removal regression.",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "busy-turn",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.3"
      ],
      "owner": "03-chat-journeys",
      "setup": "Hold an active predecessor in quick chat, ordinary send, Auto-run and plan mode.",
      "action": "Queue while busy and release only after each intermediate observation. Reload the paused queue before resuming.",
      "expected": "Markers arrive in the original order, held messages survive reload, plan input returns and no mock turn remains blocked.",
      "check": "Run desktop queue and mock-turn-gate tests. Force a failed intermediate assertion once to check teardown.",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
(cd apps && pnpm --filter @kandev/web exec vitest run e2e/helpers/mock-turn-gate.test.ts components/task/chat/clarification-panel-section.test.tsx)
(cd apps && pnpm --filter @kandev/web e2e:run --host --shards 1 --project chromium tests/chat/clarification.spec.ts tests/chat/message-queue.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-message-queue-management.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/tests/chat/clarification.spec.ts`
- `apps/web/e2e/tests/chat/message-queue.spec.ts`
- `apps/web/e2e/tests/chat/mobile-message-queue-management.spec.ts`
- `apps/web/e2e/tests/chat/message-queue-scroll-helpers.ts`
- `apps/web/e2e/helpers/clarification.ts`
- `apps/web/e2e/helpers/mock-turn-gate.ts`
- `apps/web/e2e/helpers/mock-turn-gate.test.ts`
- `apps/web/e2e/helpers/message-queue-settings.ts`
- `apps/web/e2e/pages/session-page.ts`
- `apps/web/components/task/chat/clarification-panel-section.test.tsx`

## Dependencies

01-sidebar-reset

## Risks

Synthetic success can hide a broken response path. Preserve the actual backend response and the initial ten-row geometry.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Combined clarification option/header feedback with a held real backend respond request; combined mobile full-queue edit/remove/clear; replaced four queue predecessor sleeps with mockTurnGate and finally cleanup.

```json
[
  {
    "id": "clarification-response",
    "attempt": 1,
    "revision": "review correction for mobile tap on 2026-12-19 audit implementation",
    "digest": "352795048f099543b121f08d5183e868be5992748aa60ddaff07610289babf05",
    "observed": "Desktop clarification combined case verifies no initial status, visible translated submitting status before disabled Skip, one held real respond request, and rendered real answer. Full Chromium run passed 44/44; 29 unit tests passed; forced intermediate failure exited cleanly and restored source bytes.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-03/clarification-response.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-03/clarification-response.txt": "052b4c2df386abba47780e007ff6db50b2178b60fd53b320c5561fa0d15ffbfc"
    }
  },
  {
    "id": "mobile-queue",
    "attempt": 1,
    "revision": "review correction restoring mobile tap on 2026-12-19 audit implementation",
    "digest": "352795048f099543b121f08d5183e868be5992748aa60ddaff07610289babf05",
    "observed": "Combined phone full-queue case taps the queue chip, scrolls ten rows, edits row ten with Save/Cancel touch targets, persists text, removes the fifth entry, compacts positions #5/#9, clears nine, confirms API count 0 and panel/chip dismissal; mobile spec 9/9 passed (1.8m). Chromium desktop message-queue suite 15/15 passed (3.3m) with default click retained.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-03/mobile-queue.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-03/mobile-queue.txt": "8b8fa6a0f90f9ff189e909ae6e9e68044b717f5bec5e57af6cfc28d2f90c7052"
    }
  },
  {
    "id": "busy-turn",
    "attempt": 1,
    "revision": "review correction retaining desktop click path on 2026-12-19 audit implementation",
    "digest": "352795048f099543b121f08d5183e868be5992748aa60ddaff07610289babf05",
    "observed": "All four busy-turn cases use per-test mockTurnGate markers released after observed queued rows/Remove/unchecked Auto-run/plan indicator and held in finally; 44 Chromium tests and 29 unit tests passed; forced failure teardown exited in 10s with no blocked turn. Message-queue Chromium suite reran 15/15 after scroll helper change.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-03/busy-turn.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-03/busy-turn.txt": "c40c82224dc099a4031f0aeeb12a7a429be4ed2aea7a3a86ffb34edf61bda0c5"
    }
  }
]
```
