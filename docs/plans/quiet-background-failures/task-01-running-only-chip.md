---
id: "01-running-only-chip"
specification_version: 1
title: "Show only running work in the chip"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.6
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.7
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 01: Show only running work in the chip

## Summary

The composer chip counts running agents and jobs only. A failure no longer keeps
it visible. A command wait still shows its result.

## In scope

- Remove the failed count, its segment and its icon.
- Keep the wait result, including for a wait that covers only subagents.
- Update the affected unit tests, E2E helpers, OpenCode journeys and public
  documentation.

## Out of scope

- History styling, which order 02 owns.
- Indicators for sessions, permissions and questions.

## Acceptance

- With only failed agents or jobs, no chip renders. With running work, the chip
  shows only the running counts.
- A finished command wait shows "1 failed" with the standard activity icon, and
  its popover lists the failed job. The chip leaves when the wait clears.
- If the popover is open when the chip leaves, focus returns to the composer.

## UI structure

Only failures means no chip (AC-AGENTS-SUBAGENT-NAVIGATION-001.6). A wait result
uses the standard activity icon (AC-AGENTS-SUBAGENT-NAVIGATION-001.7).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/background-work/activity-summary.ts","apps/web/components/task/chat/background-work/activity-summary.test.ts","apps/web/components/task/chat/background-work/command-wait-summary.ts","apps/web/components/task/chat/background-work/command-wait-summary.test.ts","apps/web/components/task/chat/background-work/background-work-chip.tsx","apps/web/components/task/chat/background-work/background-work-combined.test.tsx","apps/web/e2e/helpers/command-wait.ts","apps/web/e2e/helpers/copilot-background-shell.ts","apps/web/e2e/tests/task/opencode-background-work.spec.ts","apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts","docs/plans/subagent-navigation/task-03-combined-chip.md","docs/public/tasks-and-workflows.md"],"scenarios":[{"id":"failed-work-leaves-chip","ac":["AC-AGENTS-SUBAGENT-NAVIGATION-001.1","AC-AGENTS-SUBAGENT-NAVIGATION-001.6"],"owner":"01-running-only-chip","setup":"a session with one running Copilot background shell","action":"let the shell exit with code 3 and wait for the turn to settle","expected":"the chip leaves, the chat card still shows Exit code 3, and focus is not lost","check":"Vitest and managed Playwright, Copilot background shell specs","surfaces":["desktop/chip","phone/chip"]},{"id":"wait-result-stays","ac":["AC-AGENTS-SUBAGENT-NAVIGATION-001.7"],"owner":"01-running-only-chip","setup":"an OpenCode session that waits for two commands","action":"fail one command, lose and finish the other, consume both results, then reload","expected":"the chip shows 1 unconfirmed, then 1 failed with the job listed, then leaves","check":"Vitest and managed Playwright, OpenCode command-wait journey","surfaces":["desktop/wait-result","phone/wait-result"]}]}
```

## Verification

The likely consequential failure is losing the wait result together with the
count. `wait-result-stays` exposes it. The commands run from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/task/chat/background-work/activity-summary.test.ts components/task/chat/background-work/command-wait-summary.test.ts components/task/chat/background-work/background-work-combined.test.tsx)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/session/copilot-background-shell.spec.ts tests/task/opencode-background-work.spec.ts --project=chromium)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/session/mobile-copilot-background-shell.spec.ts tests/task/mobile-opencode-background-work.spec.ts --project=mobile-chrome)
```

## Files likely touched

- `apps/web/components/task/chat/background-work/activity-summary.ts`
- `apps/web/components/task/chat/background-work/activity-summary.test.ts`
- `apps/web/components/task/chat/background-work/command-wait-summary.ts`
- `apps/web/components/task/chat/background-work/command-wait-summary.test.ts`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/background-work/background-work-combined.test.tsx`
- `apps/web/e2e/helpers/command-wait.ts`
- `apps/web/e2e/helpers/copilot-background-shell.ts`
- `apps/web/e2e/tests/task/opencode-background-work.spec.ts`
- `apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

None.

## Risks

- `summarizeBackgroundWork` removes subagents from a wait. Without the changed
  fallback, a wait that covers only a failed subagent would show "0 background".

## Parallelism

`sequential`

## Inputs

- [Chip and summary](../../specs/agents/system-design/subagent-navigation.md#chip-and-summary)
- `activity-summary.ts`: `countRecentFailures`, `failedWaitOutcomeIsCovered`,
  `buildChipSegments` and `summarizeActivity`. Keep `latestUserMessageTime`,
  which `selectSummaryAgents` needs.
- `command-wait-summary.ts`: `outcomeLabel`, to export for the fallback.
- `background-work-chip.tsx`: `BackgroundWorkTrigger` has the failure icons.
  `useSummaryLayerState` returns focus when the chip leaves.
- `command-wait.ts`: `exerciseRecovery` expects "1 unconfirmed · 1 failed", and
  "1 failed" after the wait clears. Change these to "1 unconfirmed" and no chip.
- `copilot-background-shell.ts` expects "1 failed" after exit 3. Change to no chip.
- `docs/public/tasks-and-workflows.md`, "Inspect background work": replace the
  failed count text and say where to find finished jobs.

## Results

```json
[
  {
    "id": "failed-work-leaves-chip",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "dc10b101e1db34f037d7cf7316e8021ad79674458e0708fce9aae1bf408dc27e",
    "observed": "The initial focused run found nine expected regressions: failed work still contributed a chip segment and the chip remained visible for failure-only activity.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md": "8161951164e134f63e4d3cf2b5f703168523df0fdb9c0a2157b36a996233fe3d"
    },
    "verdict": "fail"
  },
  {
    "id": "failed-work-leaves-chip",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "dc10b101e1db34f037d7cf7316e8021ad79674458e0708fce9aae1bf408dc27e",
    "observed": "Five focused unit suites passed (86 tests); desktop and phone Copilot shell journeys passed, retained the chat exit result, and left no chip after failure.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log": "5dc53135660402e911c4dc7bbf74a76ea84b54706c2e3a669fcf2aad464bc5d9",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md": "055ed7fa65dfe969506d685d50cac90330efcde2d7549c850cd9c85fd80cb780",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log": "c772035e39f40c1051da5ea6b1edda91b4a93c460c996c5ea194b243eddbac68",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log": "821936c0fbb1c0108e86cb35fcd12f17d635963ff1df0f3878b4fb22a1260227",
      "apps/web/.pr-assets/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-copilot-shell-exit.png": "e22cc95ca9602aebaab7bfdef4838e14c869352e06bb2527b91ef4e70e296fb1",
      "apps/web/.pr-assets/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-copilot-shell-exit.png": "62883332f0aabf9796e32bf0b0a2c9c5a9d13bbb189a40f57a906ae7a67fc5ba"
    },
    "verdict": "pass",
    "resolution": "Removed failure count/segment and failure icon branches; reran the unit suite and both Copilot shell viewport journeys.",
    "review": {
      "desktop/chip": {
        "capture": "apps/web/.pr-assets/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-copilot-shell-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed shell leaves the composer without a failure chip while its chat result remains visible.",
        "visual_verdict": "pass",
        "visual": "The settled chat card keeps its exit explanation readable with no stray chip."
      },
      "phone/chip": {
        "capture": "apps/web/.pr-assets/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-copilot-shell-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed shell stays in chat and does not add a composer indicator.",
        "visual_verdict": "pass",
        "visual": "The phone chat result remains legible and the composer has no extra failure control."
      }
    }
  },
  {
    "id": "wait-result-stays",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "dc10b101e1db34f037d7cf7316e8021ad79674458e0708fce9aae1bf408dc27e",
    "observed": "The initial focused run found nine expected regressions, including a subagent-only wait falling back to 0 background and loss of the intended failed wait result.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/tdd-red-summary.md": "8161951164e134f63e4d3cf2b5f703168523df0fdb9c0a2157b36a996233fe3d"
    },
    "verdict": "fail"
  },
  {
    "id": "wait-result-stays",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d-dirty",
    "digest": "dc10b101e1db34f037d7cf7316e8021ad79674458e0708fce9aae1bf408dc27e",
    "observed": "The focused unit suite passed (86 tests); desktop and phone command-wait journeys showed the failed result with its job, then cleared after consumption.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/unit-focused.log": "5dc53135660402e911c4dc7bbf74a76ea84b54706c2e3a669fcf2aad464bc5d9",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/validation-summary.md": "055ed7fa65dfe969506d685d50cac90330efcde2d7549c850cd9c85fd80cb780",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-desktop.log": "c772035e39f40c1051da5ea6b1edda91b4a93c460c996c5ea194b243eddbac68",
      "/home/worker/.cache/kdev-control/runs/quiet-background-failures-20261231/final-capture-phone.log": "821936c0fbb1c0108e86cb35fcd12f17d635963ff1df0f3878b4fb22a1260227",
      "apps/web/.pr-assets/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "57af76e6df22ac698518c84ac4a88f76634929900572d4f645d8c33a64376571",
      "apps/web/.pr-assets/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "bcb3dde8ae1e9e7e50696abdd9d9f72278625497056bbac2d13f7179d521da11"
    },
    "verdict": "pass",
    "resolution": "Reused the wait outcome label for the empty-segment case and captured the result while the summary was open; reran both viewport journeys.",
    "review": {
      "desktop/wait-result": {
        "capture": "apps/web/.pr-assets/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The standard activity chip reports one failed wait result and the summary lists the job.",
        "visual_verdict": "pass",
        "visual": "The summary sits above the composer and keeps the failed row and chip readable."
      },
      "phone/wait-result": {
        "capture": "apps/web/.pr-assets/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command-wait drawer lists the failed job and the other completed job together.",
        "visual_verdict": "pass",
        "visual": "The full-height drawer keeps its header, rows, and explanatory text inside the phone viewport."
      }
    }
  }
]
```
