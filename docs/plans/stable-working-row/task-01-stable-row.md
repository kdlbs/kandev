---
id: "01-stable-row"
specification_version: 1
title: "Show one stable live row"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-003
  - REQ-UI-COMPACT-ACTIVITY-004
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-003.3
  - AC-UI-COMPACT-ACTIVITY-004.1
  - AC-UI-COMPACT-ACTIVITY-004.5
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
---

# Task 01: Show one stable live row

## Summary

Show the live status and elapsed time once. The latest running foreground group owns them even when later prose follows; otherwise the tail foreground group owns them between calls, and the separate Working row owns them when no group does.

## In scope

- One ownership decision shared by the latest running foreground group, the tail group and `AgentStatus`.
- Live header text and timer for local and projected groups.
- Removal of `hasVisibleCurrentActivity` and its tests.
- Component regressions and updated browser assertions.

## Out of scope

- The server projection, background jobs, subagents and other session statuses.

## Acceptance

- Exactly one live cue renders during a foreground turn. The latest running foreground group owns it even when later prose follows; otherwise the tail group owns it between calls, and the footer owns it when neither group applies.
- The owning group header survives `running` going true, false and true while that group remains the owner.
- Elapsed time continues through calls and handovers.
- Status changes are announced outside the stable-name disclosure control; streamed Thinking does not repeatedly announce changing summary text, and elapsed time is exposed as a non-live timer.
- The live row disappears when the turn settles or is interrupted.

## ASCII UI preview

UI-01, covering AC-UI-COMPACT-ACTIVITY-003.3, 004.1 and 004.5. [Full preview](plan.md#ascii-ui-preview). Phone uses the same order, and long text shrinks before the time.

```text
Tool running     > 8 [*] Running command . 3m 44s
Between tools    > 8 [*] Working... . 3m 45s
After a message  > 8 tool calls . 46s
                 I resolved the conflict.
                 Working... [*] 3m 50s
Running group    > 1 [*] Running command . 3m 50s
                 I resolved the conflict.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-footer.tsx",
    "apps/web/components/task/chat/message-list-footer.test.tsx",
    "apps/web/components/task/chat/message-list-live-row.test.tsx",
    "apps/web/components/task/chat/live-status-owner.ts",
    "apps/web/components/task/chat/messages/turn-elapsed-time.tsx",
    "apps/web/components/task/chat/messages/turn-group-header.tsx",
    "apps/web/components/task/chat/messages/agent-status.tsx",
    "apps/web/components/task/chat/messages/agent-status.test.ts",
    "apps/web/components/task/chat/messages/turn-group-message.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.test.tsx",
    "apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx",
    "apps/web/hooks/chat-activity.ts",
    "apps/web/hooks/chat-activity.test.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/chat/compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/completed-turn-helpers.ts",
    "apps/web/e2e/tests/chat/compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-compact-activity-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "row-ownership",
      "ac": ["AC-UI-COMPACT-ACTIVITY-003.3", "AC-UI-COMPACT-ACTIVITY-004.1", "AC-UI-COMPACT-ACTIVITY-004.5"],
      "owner": "01-stable-row",
      "setup": "Render the native list for a RUNNING session whose last item is a projected group, then repeat with a local group",
      "action": "Change running from true to false to true, append a message, append a new group, then settle the session",
      "expected": "The same header stays mounted through calls, one live row exists at each running step, elapsed time never restarts and none remains after settlement",
      "check": "Vitest message-list-live-row.test.tsx and turn-group-live-activity.test.tsx",
      "surfaces": []
    },
    {
      "id": "live-transitions",
      "ac": ["AC-UI-COMPACT-ACTIVITY-003.3", "AC-UI-COMPACT-ACTIVITY-004.1", "AC-UI-COMPACT-ACTIVITY-004.5"],
      "owner": "01-stable-row",
      "setup": "Start a mock turn that holds a shell call open, then runs more tools, Thinking and a message",
      "action": "Release each step, reload during a gap, then finish or interrupt the turn",
      "expected": "One live row stays on the last line with visible elapsed time and disappears when the turn ends",
      "check": "Managed Playwright compact activity specs on chromium and mobile-chrome",
      "surfaces": ["desktop/running", "desktop/between-tools", "desktop/after-message", "phone/running", "phone/between-tools", "phone/after-message"]
    },
    {
      "id": "running-group-before-prose",
      "ac": ["AC-UI-COMPACT-ACTIVITY-003.3", "AC-UI-COMPACT-ACTIVITY-004.1", "AC-UI-COMPACT-ACTIVITY-004.5"],
      "owner": "01-stable-row",
      "setup": "Hold a foreground command open, then append newer prose before completing it",
      "action": "Complete the command while the turn remains active",
      "expected": "The running group keeps the only live cue and timer; after it settles, the footer resumes ownership without a duplicate",
      "check": "Vitest message-list-live-row.test.tsx and managed compact activity specs on chromium and mobile-chrome",
      "surfaces": ["desktop/running-before-prose", "phone/running-before-prose"]
    }
  ]
}
```

## Verification

The likeliest failure is both rows, or neither, rendering during a handover. Count live rows at every step and compare header element identity across calls. In the browser test, compare the header while the first shell call is held open with the header in the following gap.

Write the component regression first and confirm that it fails because the live row changes between calls. Before editing production code, also run the desktop browser spec once to record its baseline.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/message-list-live-row.test.tsx components/task/chat/message-list-native.test.tsx components/task/chat/message-list-footer.test.tsx components/task/chat/messages/agent-status.test.ts components/task/chat/messages/turn-group-message.test.tsx components/task/chat/messages/turn-group-live-activity.test.tsx hooks/chat-activity.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat hooks/chat-activity.ts hooks/chat-activity.test.ts e2e/tests/chat/compact-activity-helpers.ts e2e/tests/chat/completed-turn-helpers.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/compact-activity.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-compact-activity.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-list-shared.tsx`
- `apps/web/components/task/chat/message-list-footer.tsx`
- `apps/web/components/task/chat/messages/agent-status.tsx`
- `apps/web/components/task/chat/messages/turn-group-message.tsx`
- New `live-status-owner.ts`, `messages/turn-elapsed-time.tsx` and `messages/turn-group-header.tsx` in `apps/web/components/task/chat/`
- `apps/web/hooks/chat-activity.ts`
- The test files named in Scenarios.

## Dependencies

None.

## Risks

- Other browser specs find a live or settled group by its summary text. CI covers the wider set, so check its failures for that assumption.
- The live header browser test may already fail on `main` at its Thinking steps.

## Parallelism

`sequential`

## Inputs

- [Live header design](../../specs/ui/system-design/compact-chat-activity.md#live-header).
- `isTranscriptTailGroup` in `message-list-native.tsx` and `useRunningTimer` in `agent-status.tsx`.

## Results

### PR fixup verification (2026-12-25)

The review follow-up keeps the latest running foreground group as the sole live owner before newer prose, announces status separately from the stable-name disclosure button, exposes the elapsed time as a non-live timer, and avoids repeated announcements for streamed Thinking.

- `cd apps/web && pnpm exec vitest run components/task/chat/message-list-live-row.test.tsx components/task/chat/message-list-footer.test.tsx components/task/chat/messages/agent-status.test.ts components/task/chat/messages/turn-group-live-activity.test.tsx`: 4 files and 26 tests passed.
- `cd apps/web && pnpm run typecheck`: passed.
- `cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat e2e/tests/chat/compact-activity-helpers.ts`: passed.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all`: passed; 522 decisions and 2443 specifications validated.
- `scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project chromium tests/chat/compact-activity.spec.ts`: 8 tests passed.
- `scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project mobile-chrome tests/chat/mobile-compact-activity.spec.ts`: 8 tests passed.
- The hover-position regression reproduced without retries. Its baseline was taken before the alignment helper's screenshot scrolled the row into view; capturing the baseline afterward made the exact test pass, then both full viewport specs passed.
- Six fresh desktop and phone screenshots were selected, compressed, and validated for PR publication.

Before the fix, all four cases in `message-list-live-row.test.tsx` failed. The separate Working row returned as soon as a call completed, and the header had no elapsed time.

- Baseline from a clean worktree at `HEAD`: 7 of 7 desktop browser tests passed, so the failure reported in PR #6176 did not reproduce.
- Component tests: 277 passed in 8 files. Typecheck and lint passed.
- Browser tests: 7 of 7 on `chromium` and 7 of 7 on `mobile-chrome`.
- Related desktop specs that find tool groups by summary text: 7 of 7.
- The first browser run with the fix failed in `completed-turn-helpers.ts`, which still expected the finished command in the header between calls. It now expects Working.

```json
[
  {
    "id": "row-ownership",
    "attempt": 1,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "f6f6bddacadb8b49645bcac85e0876fbe6cf47b005abe82378c3aee9c02898b8",
    "observed": "The same header stayed mounted through calls with one live row at each running step, continuous time and none after settlement, for local and projected groups",
    "evidence": [
      "~/.cache/kdev-control/runs/stable-working-row/vitest-results.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/stable-working-row/vitest-results.txt": "09f1af36863ef67e31feb8e57af76a794b48a40127d09ef43f27bb9aea2f6e82"
    },
    "verdict": "pass"
  },
  {
    "id": "live-transitions",
    "attempt": 1,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "f6f6bddacadb8b49645bcac85e0876fbe6cf47b005abe82378c3aee9c02898b8",
    "observed": "One live row stayed on the last line through calls, Thinking, reload and a message, then cleared on finish and interrupt, on desktop and phone",
    "evidence": [
      "~/.cache/kdev-control/runs/stable-working-row/final/desktop-results.txt",
      "~/.cache/kdev-control/runs/stable-working-row/final/phone-results.txt",
      "~/.cache/kdev-control/runs/stable-working-row/final/related-results.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/stable-working-row/final/desktop-results.txt": "b97bdb778a197458628ec607642f04ab881de89d812d2635a2da5776e8314ad3",
      "~/.cache/kdev-control/runs/stable-working-row/final/phone-results.txt": "518b959a3ab9cfd6a79a8836ff068fe283992edd55bd7c1036486f45c55fed03",
      "~/.cache/kdev-control/runs/stable-working-row/final/related-results.txt": "bc109d9e2712ad57489f69450893c2a4f9283f9744f1c186d39e3b02555eb035",
      "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-command-running.png": "2c5850d37e943237ff861634f5d580e60bc6aba9c002fdc5f783ee4f7727411a",
      "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-between-calls.png": "47debf2438ec8f53ee495ac69b8769371f0f2c93a7a1ef040be8016ffd304a56",
      "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-after-message.png": "1755ae9fb38566ae1ca0c4b3eff09bdedf8cee75d7998e9f0743faa0bec3d65f",
      "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-command-running.png": "0df0fe82da8d0edeec3d8ddf1aa964dd97f637693f35a98a5a725a20982dc5b2",
      "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-between-calls.png": "2858392fe1e839295e6bdfb34d7daca3cac8c6f9480c8e96eb15a5616e1907f6",
      "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-after-message.png": "96eb554b8999e381a966f995da0b62db58fa0168a0957391933e42d3cec7a397"
    },
    "verdict": "pass",
    "review": {
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-command-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The tool row alone names the running command",
        "visual_verdict": "pass",
        "visual": "Count, grid, action and time stay on one readable line"
      },
      "desktop/between-tools": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-between-calls.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working replaces the action in the same row, with no extra row",
        "visual_verdict": "pass",
        "visual": "The row keeps its position, and the time stays visible beside Working"
      },
      "desktop/after-message": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/desktop/compact-activity-helpers--desktop-after-message.png",
        "simplicity_verdict": "pass",
        "simplicity": "The finished group settles and one Working row sits below the message",
        "visual_verdict": "pass",
        "visual": "Working, grid and time are fully visible above the composer"
      },
      "phone/running": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-command-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The tool row alone names the running command",
        "visual_verdict": "pass",
        "visual": "Count, grid, action and time stay on one readable line"
      },
      "phone/between-tools": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-between-calls.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working replaces the action in the same row, with no extra row",
        "visual_verdict": "pass",
        "visual": "The row keeps its position, and the time stays visible beside Working"
      },
      "phone/after-message": {
        "capture": "~/.cache/kdev-control/runs/stable-working-row/final/phone/compact-activity-helpers--phone-after-message.png",
        "simplicity_verdict": "pass",
        "simplicity": "The finished group settles and one Working row sits below the message",
        "visual_verdict": "pass",
        "visual": "Working, grid and time are fully visible above the composer"
      }
    }
  }
]
```
