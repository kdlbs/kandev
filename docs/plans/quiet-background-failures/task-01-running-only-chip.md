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

## UI mocks

`UI-01: Composer chip` shows no chip when only failures remain
(AC-AGENTS-SUBAGENT-NAVIGATION-001.6). A wait result uses the standard activity
icon (AC-AGENTS-SUBAGENT-NAVIGATION-001.7).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/background-work/activity-summary.ts",
    "apps/web/components/task/chat/background-work/activity-summary.test.ts",
    "apps/web/components/task/chat/background-work/command-wait-summary.ts",
    "apps/web/components/task/chat/background-work/command-wait-summary.test.ts",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work-combined.test.tsx",
    "apps/web/e2e/helpers/command-wait.ts",
    "apps/web/e2e/helpers/copilot-background-shell.ts",
    "apps/web/e2e/tests/chat/subagent-navigation.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subagent-navigation.spec.ts",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "docs/plans/subagent-navigation/task-03-combined-chip.md",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "failed-work-leaves-chip",
      "ac": [
        "AC-AGENTS-SUBAGENT-NAVIGATION-001.1",
        "AC-AGENTS-SUBAGENT-NAVIGATION-001.6"
      ],
      "owner": "01-running-only-chip",
      "setup": "a session with one running Copilot background shell",
      "action": "let the shell exit with code 3 and wait for the turn to settle",
      "expected": "the chip leaves, the chat card still shows Exit code 3, and focus is not lost",
      "check": "Vitest and managed Playwright, Copilot background shell specs",
      "surfaces": ["desktop/chip", "phone/chip"]
    },
    {
      "id": "wait-result-stays",
      "ac": ["AC-AGENTS-SUBAGENT-NAVIGATION-001.7"],
      "owner": "01-running-only-chip",
      "setup": "an OpenCode session that waits for two commands",
      "action": "fail one command, lose and finish the other, consume both results, then reload",
      "expected": "the chip shows 1 unconfirmed, then 1 failed with the job listed, then leaves",
      "check": "Vitest and managed Playwright, OpenCode command-wait journey",
      "surfaces": ["desktop/wait-result", "phone/wait-result"]
    }
  ]
}
```

## Verification

The likely consequential failure is losing the wait result together with the
count. `wait-result-stays` exposes it. The commands run from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/task/chat/background-work/activity-summary.test.ts components/task/chat/background-work/command-wait-summary.test.ts components/task/chat/background-work/background-work-combined.test.tsx)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/session/copilot-background-shell.spec.ts tests/chat/subagent-navigation.spec.ts tests/task/opencode-background-work.spec.ts --project=chromium)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm run e2e:run tests/session/mobile-copilot-background-shell.spec.ts tests/chat/mobile-subagent-navigation.spec.ts tests/task/mobile-opencode-background-work.spec.ts --project=mobile-chrome)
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
- `apps/web/e2e/tests/chat/subagent-navigation.spec.ts`
- `apps/web/e2e/tests/chat/mobile-subagent-navigation.spec.ts`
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
- The subagent navigation specs expect "2 agents · 1 background · 1 failed", and
  "1 failed" after the work ends. Remove the failed count, then open the Agents
  list from the add-panel or Views menu instead of the chip.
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
  },
  {
    "id": "failed-work-leaves-chip",
    "attempt": 3,
    "revision": "f6e8a47bfa2248c74756ca6ea1416cf0bcaf04f3",
    "digest": "689782aae6098496e722efc2d2463d1bfa00613fb2636490aab0130ee6eca4fb",
    "observed": "On desktop and phone the chip left when the shell exited with code 3. With the desktop popover open, it closed and focus moved to the composer. A failed agent stayed in chat and the Agents list without a chip.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png": "ba95532a018d3da73f1bd5de96ebe398800a1c9b27f2f536d65da4f4359ff2e0",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png": "ceff5a645da10781908221e85f66ab99d04c917daeaa666f7fbeea4e673eda60"
    },
    "verdict": "pass",
    "resolution": "QA fixed a type error in the unit test and the two subagent navigation specs that still expected the failed count, and added the open-popover case.",
    "review": {
      "desktop/chip": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "Nothing asks for attention after the agent reports the result.",
        "visual_verdict": "pass",
        "visual": "The composer row has no gap where the chip was, and the chat keeps Exit code 3. It matches UI-01."
      },
      "phone/chip": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer shows only its normal controls.",
        "visual_verdict": "pass",
        "visual": "The layout is stable and nothing is clipped. It matches UI-01."
      }
    }
  },
  {
    "id": "wait-result-stays",
    "attempt": 3,
    "revision": "f6e8a47bfa2248c74756ca6ea1416cf0bcaf04f3",
    "digest": "689782aae6098496e722efc2d2463d1bfa00613fb2636490aab0130ee6eca4fb",
    "observed": "The chip showed 1 unconfirmed, then 1 failed with the job listed, then left after the wait cleared and the page reloaded, on desktop and phone. The desktop journey also passed in the dark theme.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log": "d99c86d0d89b2a9f9480d4a736c340f7c9d5b88d3fb049ed4a0c512bfa091375",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-opencode-command-wait-and-recovery--command-wait-failed-result.png": "adcca9f09d64526fb91e8a988c8cbf990add439c0eae023bc9a7504909758894",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "ee85e5377bdbf13c3420084421247458a8844f5c8a1c54ff8cd2e465a3fc76c6"
    },
    "verdict": "pass",
    "resolution": "QA fixed a live wait that covers only subagents, which could show 0 background or an early result.",
    "review": {
      "desktop/wait-result": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-opencode-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "One chip and one next step: send a message.",
        "visual_verdict": "pass",
        "visual": "The standard activity icon and the listed job match UI-01."
      },
      "phone/wait-result": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer lists the failed job and the next step.",
        "visual_verdict": "pass",
        "visual": "Rows and the Close control are readable and not clipped."
      }
    }
  },
  {
    "id": "wait-result-stays",
    "attempt": 4,
    "revision": "83f0b9e012af876e39d1a579c7c14873cf63285f-dirty",
    "digest": "a39b970ac85afde42c35318dfe3c17ea9d4c8d931738b9e09b2c315bb7170145",
    "observed": "The only scenario-input change removes the mock source and its links. Existing unit and browser evidence still matches the preserved UI-01 description; production code and UI expectations did not change.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark.log": "d99c86d0d89b2a9f9480d4a736c340f7c9d5b88d3fb049ed4a0c512bfa091375",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-opencode-command-wait-and-recovery--command-wait-failed-result.png": "adcca9f09d64526fb91e8a988c8cbf990add439c0eae023bc9a7504909758894",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "ee85e5377bdbf13c3420084421247458a8844f5c8a1c54ff8cd2e465a3fc76c6"
    },
    "verdict": "pass",
    "resolution": "Removed the mock source from the PR and scenario inputs. Reused the passing code and viewport evidence because production behavior and UI expectations are unchanged.",
    "review": {
      "desktop/wait-result": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/dark/tmpdark-opencode-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "One chip and one next step: send a message.",
        "visual_verdict": "pass",
        "visual": "The standard activity icon and the listed job match UI-01."
      },
      "phone/wait-result": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer lists the failed job and the next step.",
        "visual_verdict": "pass",
        "visual": "Rows and the Close control are readable and not clipped."
      }
    }
  },
  {
    "id": "failed-work-leaves-chip",
    "attempt": 4,
    "revision": "83f0b9e012af876e39d1a579c7c14873cf63285f-dirty",
    "digest": "a39b970ac85afde42c35318dfe3c17ea9d4c8d931738b9e09b2c315bb7170145",
    "observed": "The only scenario-input change removes the mock source and its links. Existing unit and browser evidence still matches the preserved UI-01 description; production code and UI expectations did not change.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/quiet-qa/unit.log": "e7b929e147ae794717f3da21e42bc5bc93404807635ea9bdfaf856e88fd31cda",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/typecheck.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop.log": "2abcf7f887a53aef9109f17b2f3cc867afd9a58d2989d27fe0ca419083700ac6",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone.log": "a93ec9557e803f0ced36a371f723e6feab9757733f014c76a3063a18b0aaf1b2",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png": "ba95532a018d3da73f1bd5de96ebe398800a1c9b27f2f536d65da4f4359ff2e0",
      "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png": "ceff5a645da10781908221e85f66ab99d04c917daeaa666f7fbeea4e673eda60"
    },
    "verdict": "pass",
    "resolution": "Removed the mock source from the PR and scenario inputs. Reused the passing code and viewport evidence because production behavior and UI expectations are unchanged.",
    "review": {
      "desktop/chip": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/desktop/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "Nothing asks for attention after the agent reports the result.",
        "visual_verdict": "pass",
        "visual": "The composer row has no gap where the chip was, and the chat keeps Exit code 3. It matches UI-01."
      },
      "phone/chip": {
        "capture": "/home/worker/.cache/kdev-control/runs/quiet-qa/phone/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer shows only its normal controls.",
        "visual_verdict": "pass",
        "visual": "The layout is stable and nothing is clipped. It matches UI-01."
      }
    }
  },
  {
    "id": "failed-work-leaves-chip",
    "attempt": 5,
    "revision": "7a42c3ad8353a2c9136f65de44a8faffa423886d",
    "digest": "a39b970ac85afde42c35318dfe3c17ea9d4c8d931738b9e09b2c315bb7170145",
    "observed": "Focused background-work unit suites and web typecheck pass; 9 desktop and 6 phone journeys pass, including the failed-shell no-chip state.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png": "bd268db262d084ef09fd5e2e256856b6a225ddce0f3689ed4dd7b24e6d4f57f1",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png": "a194e8fecc423f46dc8f6b84b82562a688507c31da0448ad0d624373169021ee"
    },
    "verdict": "pass",
    "resolution": "Attempts 1-4 are preserved. Attempt 4 proof was deleted by an unrelated disk cleanup; reran these checks on the current head.",
    "review": {
      "desktop/chip": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The running count is gone after the only job fails.",
        "visual_verdict": "pass",
        "visual": "The card retains Exit code 3 and the composer has no chip."
      },
      "phone/chip": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The running count is gone after the only job fails.",
        "visual_verdict": "pass",
        "visual": "The card retains Exit code 3 and the composer has no chip."
      }
    }
  },
  {
    "id": "wait-result-stays",
    "attempt": 5,
    "revision": "7a42c3ad8353a2c9136f65de44a8faffa423886d",
    "digest": "a39b970ac85afde42c35318dfe3c17ea9d4c8d931738b9e09b2c315bb7170145",
    "observed": "Focused background-work unit suites and web typecheck pass; 9 desktop and 6 phone journeys pass, including the retained failed command-wait result.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "e94a0fce7e568f465132d3fb307ff73f84edfc14867b24ceb8a4483432a95de0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "ee85e5377bdbf13c3420084421247458a8844f5c8a1c54ff8cd2e465a3fc76c6"
    },
    "verdict": "pass",
    "resolution": "Attempts 1-4 are preserved. Attempt 4 proof was deleted by an unrelated disk cleanup; reran these checks on the current head.",
    "review": {
      "desktop/wait-result": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command wait result remains available with the popover open.",
        "visual_verdict": "pass",
        "visual": "The chip reads 1 failed with the activity icon, and the failed job remains listed."
      },
      "phone/wait-result": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command wait result remains available with the phone drawer open.",
        "visual_verdict": "pass",
        "visual": "The drawer lists failed and completed jobs while the chip reads 1 failed."
      }
    }
  },
  {
    "id": "failed-work-leaves-chip",
    "attempt": 6,
    "revision": "dae6a1d0e541faea57a26b2c9584be8d9d27cc04-dirty",
    "digest": "13c75e68f7b25c68c1cb12af9b34ca3085974b87d2209cad907963145cadfed3",
    "observed": "Reused the passing focused unit, typecheck, and desktop/phone journey evidence from attempt 5 at 7a42c3ad. The product code and scenario-specific inputs are unchanged; the current package adds a separate mobile shrink-drawer test order.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png": "bd268db262d084ef09fd5e2e256856b6a225ddce0f3689ed4dd7b24e6d4f57f1",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png": "a194e8fecc423f46dc8f6b84b82562a688507c31da0448ad0d624373169021ee"
    },
    "verdict": "pass",
    "resolution": "The shared plan metadata changed to document the approved CI-only test fix. Reused attempt 5 evidence because none of this scenario’s source inputs or expected UI behavior changed.",
    "review": {
      "desktop/chip": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--desktop-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The running count is gone after the only job fails.",
        "visual_verdict": "pass",
        "visual": "The card retains Exit code 3 and the composer has no chip."
      },
      "phone/chip": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/copilot-background-shell-a-background-shell-explains-the-open-copilot-turn--phone-failed-job-no-chip.png",
        "simplicity_verdict": "pass",
        "simplicity": "The running count is gone after the only job fails.",
        "visual_verdict": "pass",
        "visual": "The card retains Exit code 3 and the composer has no chip."
      }
    }
  },
  {
    "id": "wait-result-stays",
    "attempt": 6,
    "revision": "dae6a1d0e541faea57a26b2c9584be8d9d27cc04-dirty",
    "digest": "13c75e68f7b25c68c1cb12af9b34ca3085974b87d2209cad907963145cadfed3",
    "observed": "Reused the passing focused unit, typecheck, and desktop/phone journey evidence from attempt 5 at 7a42c3ad. The product code and scenario-specific inputs are unchanged; the current package adds a separate mobile shrink-drawer test order.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.unit.WJNXJmhf.log": "36970106d675519a045ecebc10448456289a78b41148e945e575c28cb092d7d0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.typecheck.PEtxgcct.log": "80db1fdba0b55395edbe5243b5af699ccd53c75f270fe05b4881fd37d17667c2",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.x7cAzqWu.log": "9536590c3d0c691cd416ce5d4a496769c2d5ecf2f17260534eb748f08c8b2f0a",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/kandev-run.e2e.AF3gmN8C.log": "50306887cd6e1b9f1228d62efaaccf4ce72921b6e7f7cd413c3dd20b8f4e6964",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "e94a0fce7e568f465132d3fb307ff73f84edfc14867b24ceb8a4483432a95de0",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png": "ee85e5377bdbf13c3420084421247458a8844f5c8a1c54ff8cd2e465a3fc76c6"
    },
    "verdict": "pass",
    "resolution": "The shared plan metadata changed to document the approved CI-only test fix. Reused attempt 5 evidence because none of this scenario’s source inputs or expected UI behavior changed.",
    "review": {
      "desktop/wait-result": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/desktop-captures/opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command wait result remains available with the popover open.",
        "visual_verdict": "pass",
        "visual": "The chip reads 1 failed with the activity icon, and the failed job remains listed."
      },
      "phone/wait-result": {
        "capture": "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20261231-7a42c3ad/phone-captures/mobile-opencode-background-work-command-wait-and-recovery--command-wait-failed-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command wait result remains available with the phone drawer open.",
        "visual_verdict": "pass",
        "visual": "The drawer lists failed and completed jobs while the chip reads 1 failed."
      }
    }
  }
]
```
