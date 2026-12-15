---
id: "01-nested-follow"
specification_version: 1
title: "Keep follow active through nested scrolling and multiline sends"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
acceptance_criteria:
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22
---

# Keep follow active through nested scrolling and multiline sends

## Summary

Filter wheel and touch input at the transcript boundary. Exercise composer resize, delayed replies and nested scrolling with follow on, paused and disabled.

## In scope

Start with failing regressions for the scenarios below. Extend existing suites and apply the [system design](../../specs/ui/system-design/transcript-auto-scroll.md).

## Out of scope

Preparation row correction, new settings and forced jumps on send.

## Acceptance

- Only transcript movement changes follow. Cover wheel, touch and reduced motion.
- Check both prompt edges when it fits, last line otherwise and a gap below 3 px after reply settles. Disabled follow retains its position.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview) for AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22.

UI-01. Task chat at latest, after reading the expanded desktop preview or a phone tool result.

```text
Desktop                    Phone
[Prompt preview     ^]     [Tool output    ^]
[Sent line 1         ]     [Sent line 1     ]
[Sent last line      ]     [Sent last line  ]
[Running             ]     [Running         ]
[Composer       Send]      [Composer   Send]
```

The composer stays fixed. The nested surface consumes its own movement.
Today a reply can land below view. Keep the final line and then the newest
output visible. A taller prompt may extend above the viewport.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-scroll-motion.ts",
    "apps/web/components/task/chat/chat-scroll-motion.test.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.test.tsx",
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/message-list-native-scroll.test.ts",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-native.test.tsx",
    "apps/web/components/task/chat/transcript-viewport-resize.ts",
    "apps/web/components/task/chat/transcript-viewport-resize.test.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/e2e/tests/chat/last-prompt-scroll.spec.ts",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/message-pagination.spec.ts",
    "apps/web/e2e/tests/chat/unread-divider.spec.ts",
    "apps/web/e2e/tests/chat/jump-to-latest.spec.ts",
    "apps/web/e2e/tests/chat/mobile-last-prompt-scroll.spec.ts",
    "apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/mobile-message-pagination.spec.ts",
    "apps/web/e2e/tests/chat/mobile-unread-divider.spec.ts",
    "apps/web/e2e/tests/chat/mobile-jump-to-latest.spec.ts"
  ],
  "scenarios": [
    {
      "id": "inner-input",
      "ac": ["AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21"],
      "owner": "01-nested-follow",
      "setup": "Long tool output on phone and expanded desktop prompt, transcript at bottom",
      "action": "Scroll down and up inside the child, then append output. Repeat at its chaining edge and from paused reading.",
      "expected": "Only transcript movement changes follow. Cover wheel, touch and reduced motion.",
      "check": "Run the listed Playwright projects. Inspect the active transcript bounds and the recorded row coordinates for inner-input. Review the matching UI preview on both surfaces.",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "send-lines",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22"
      ],
      "owner": "01-nested-follow",
      "setup": "Tool-heavy history at latest with follow enabled, anchored bar and unread marker on and off",
      "action": "Send 4, 9 and 16 lines by keyboard or tap. Hold the reply until layout settles, then release it. Repeat with follow disabled.",
      "expected": "Check both prompt edges when it fits, last line otherwise and a gap below 3 px after reply settles. Disabled follow retains its position.",
      "check": "Run the listed Playwright projects. Inspect the active transcript bounds and the recorded row coordinates for send-lines. Review the matching UI preview on both surfaces.",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

Run from the repository root after installing dependencies. Record each scenario separately.

```bash
cd apps/web
pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts components/task/chat/message-list-native.test.tsx
pnpm e2e:run --host --shards 1 --project chromium tests/chat/last-prompt-scroll.spec.ts tests/chat/auto-scroll-toggle.spec.ts
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-last-prompt-scroll.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts
```

## Files likely touched

- `apps/web/components/task/chat/chat-scroll-motion.ts`
- `apps/web/components/task/chat/use-chat-scroll-motion.ts`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/components/task/chat/transcript-viewport-resize.ts`
- `apps/web/components/task/chat/chat-scroll-motion.test.ts`
- `apps/web/components/task/chat/message-list-native-scroll.test.ts`
- `apps/web/components/task/chat/message-list-native.test.tsx`
- `apps/web/e2e/tests/chat/last-prompt-scroll.spec.ts`
- `apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts`
- `apps/web/e2e/tests/chat/mobile-last-prompt-scroll.spec.ts`
- `apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts`

## Dependencies

None.

## Risks

Ignoring all child events would suppress genuine upward movement at a chaining boundary.

## Parallelism

Sequential.

## Inputs

[Transcript requirements](../../specs/ui/requirements/transcript-auto-scroll.md) and [design](../../specs/ui/system-design/transcript-auto-scroll.md).

## Results

Verification attempts are recorded in order: initial verification, two PR review follow-ups, and the CI failure follow-up. The JSON records preserve revisions, input fingerprints, commands, observed results, rendered captures, review verdicts, evidence logs, and artifact SHA-256 values.

```json
[
  {
    "id": "inner-input",
    "attempt": 1,
    "revision": "3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9-dirty",
    "digest": "2554ffec9b19a26ef544918441bc8ef13b91638a8afe6d70b1f567cc4f8f33d1",
    "observed": "Desktop and mobile nested-input tests passed: child-consuming wheel/touch keeps follow active, a child that consumes its final step to its top (including passive post-scroll geometry) keeps follow and the next message settles within 3 px of bottom, and a subsequent genuine upward wheel or touch that scrolls the transcript pauses follow with Jump to latest. Focused unit tests cover passive final-step preservation, delayed chained scroll events, contained overscroll, touch edge re-evaluation, and reduced motion for both motion modes. The reviewer isolated Chromium probe settled with a 1 px gap for 60/120/240 px final steps.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/last-prompt-scroll.spec.ts tests/chat/auto-scroll-toggle.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/jump-to-latest.spec.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-last-prompt-scroll.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-jump-to-latest.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/reviewer-edge-probe.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md": "227a22d8b5b7e2f0a10ffd069e60609959c3bb443ecbd357b68ee135ceb08cc0",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task01.log": "2072521f86b85d72bf427d7980e32edd190408b9f35cabdedaa422432b06e62e",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log": "afe77feaf6a9624da4a644585add04fc0c75b7773980c92c2f7becc96c4ed70d",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log": "8faf522930ca2ed59c9e31d0da15fce9029e760442441f9455db999049ed5298",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log": "b57efed0b068c5f6dd491cadada8bc2ca51dfcc2ac48bdaa567d05ebfc08985a",
      "~/.cache/kdev-control/runs/chat-reading-stability/reviewer-edge-probe.log": "5dad9bba9196e4f7bfc3be8ab69052ce926ef18bfee5d2672b28398be7a76b16",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png": "13900b80a8c85ac993f589b3d6038c2336b3c2d56a09841889a3d00af44c7a2a",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png": "bb7755e07db8070075ed27274046e820abe27e5f14252c25700add9ffdee7670"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inner scrolling changes only transcript follow state; no extra controls, labels, or steps are added to the chat flow.",
        "visual_verdict": "pass",
        "visual": "The rendered desktop chat keeps transcript content, running status, and the fixed composer contained with no clipping or overlap."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone nested tool output consumes its own gesture without adding controls or changing the fixed composer flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture keeps transcript content and the fixed composer and bottom navigation contained without horizontal overflow."
      }
    }
  },
  {
    "id": "send-lines",
    "attempt": 1,
    "revision": "3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9-dirty",
    "digest": "2554ffec9b19a26ef544918441bc8ef13b91638a8afe6d70b1f567cc4f8f33d1",
    "observed": "Desktop and mobile multiline delayed-reply tests now wait for exact assistant message bodies, then chat idle, then verify the transcript end gap: 4/9/16-line prompts passed with fitting prompt rows fully visible, taller prompt final lines inside the viewport, delayed replies settled within 3 px of bottom, and disabled follow retained its offset within 2 px. Mobile last-prompt delayed reply also observes the exact assistant message before idle settlement and a <3 px gap.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/last-prompt-scroll.spec.ts tests/chat/auto-scroll-toggle.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/jump-to-latest.spec.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-last-prompt-scroll.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-jump-to-latest.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md": "227a22d8b5b7e2f0a10ffd069e60609959c3bb443ecbd357b68ee135ceb08cc0",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task01.log": "2072521f86b85d72bf427d7980e32edd190408b9f35cabdedaa422432b06e62e",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log": "afe77feaf6a9624da4a644585add04fc0c75b7773980c92c2f7becc96c4ed70d",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log": "8faf522930ca2ed59c9e31d0da15fce9029e760442441f9455db999049ed5298",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log": "b57efed0b068c5f6dd491cadada8bc2ca51dfcc2ac48bdaa567d05ebfc08985a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png": "fe69891fae61ade943626e5e434081511e16f6192ea8cda5a94e03fe601b3cec",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png": "ae58c6ea108b9f0f5b58f5c8fc32787f5b6ef91cea87b3bdbd710d1e247c0772"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full multiline prompt and running status stay visible above the fixed composer without requiring an extra scroll step.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows the prompt ending above the running status and fixed composer with no clipped final line or competing chrome."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone users keep the final prompt line and running status reachable above the fixed composer in the same send flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the last multiline line and running status above the fixed composer and bottom navigation without clipping."
      }
    }
  },
  {
    "id": "inner-input",
    "attempt": 2,
    "revision": "feab328539269bac34c8c509f1755a6a160df771-dirty",
    "digest": "28881d7756c891a1f55dc00fed62fdef6fec3b1c1a9ad655c1c2351661c9ec9d",
    "observed": "Post-review tree passed 44 focused task-01 unit tests, 2 desktop focused E2E cases (send-lines, hold-row), and 4 mobile-chrome focused E2E cases including inner-input and phone send-lines. The review follow-up fixed one-pass reading-anchor row indexing and clears stale resize-follow state when reading is paused, hidden, or disabled while preserving the loading-release path.",
    "resolution": "PR review follow-up addressed Greptile's reading-anchor lookup finding and Claude's stale pending-resize finding; focused unit, E2E, typecheck, lint, and formatting checks passed on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/reviewer-edge-probe.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md": "bae0abf82a6c526f490f0fa8a7a1fb909ab07bd7a6f1218d0abfc53175e8c909",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task01.log": "fe7435e35acf1dc957e8609a0253363a60151b4137e481a5d4ffa9078e99ce85",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log": "1c4e8c3cf775fa2184d5296774023fbb8612697fba899550c797820e17ddaa7c",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log": "c025c150492010eff8c538ab6887590b0ccc5c4758b885cc60e6369b0366659a",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/reviewer-edge-probe.log": "5dad9bba9196e4f7bfc3be8ab69052ce926ef18bfee5d2672b28398be7a76b16",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png": "13900b80a8c85ac993f589b3d6038c2336b3c2d56a09841889a3d00af44c7a2a",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png": "bb7755e07db8070075ed27274046e820abe27e5f14252c25700add9ffdee7670"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inner scrolling changes only transcript follow state; no extra controls, labels, or steps are added to the chat flow.",
        "visual_verdict": "pass",
        "visual": "The rendered desktop chat keeps transcript content, running status, and the fixed composer contained with no clipping or overlap."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone nested tool output consumes its own gesture without adding controls or changing the fixed composer flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture keeps transcript content and the fixed composer and bottom navigation contained without horizontal overflow."
      }
    }
  },
  {
    "id": "send-lines",
    "attempt": 2,
    "revision": "feab328539269bac34c8c509f1755a6a160df771-dirty",
    "digest": "28881d7756c891a1f55dc00fed62fdef6fec3b1c1a9ad655c1c2351661c9ec9d",
    "observed": "Post-review tree passed 44 focused task-01 unit tests. Delayed-reply multiline scenarios were re-run in the focused desktop and mobile-chrome E2E suites after rebuilding the web bundle (2 desktop focused cases and 4 mobile focused cases passed), including exact assistant reply observation, idle settlement, and transcript gap checks. The review follow-up performance optimization and pending-resize cleanup were verified by focused unit tests.",
    "resolution": "PR review follow-up addressed Greptile's reading-anchor lookup finding and Claude's stale pending-resize finding; focused unit, E2E, typecheck, lint, and formatting checks passed on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md": "bae0abf82a6c526f490f0fa8a7a1fb909ab07bd7a6f1218d0abfc53175e8c909",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task01.log": "fe7435e35acf1dc957e8609a0253363a60151b4137e481a5d4ffa9078e99ce85",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log": "1c4e8c3cf775fa2184d5296774023fbb8612697fba899550c797820e17ddaa7c",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log": "c025c150492010eff8c538ab6887590b0ccc5c4758b885cc60e6369b0366659a",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png": "fe69891fae61ade943626e5e434081511e16f6192ea8cda5a94e03fe601b3cec",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png": "ae58c6ea108b9f0f5b58f5c8fc32787f5b6ef91cea87b3bdbd710d1e247c0772"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full multiline prompt and running status stay visible above the fixed composer without requiring an extra scroll step.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows the prompt ending above the running status and fixed composer with no clipped final line or competing chrome."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone users keep the final prompt line and running status reachable above the fixed composer in the same send flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the last multiline line and running status above the fixed composer and bottom navigation without clipping."
      }
    }
  },
  {
    "id": "inner-input",
    "attempt": 3,
    "revision": "c15d445178d71f7f9255e6bc7bcb2d184c78e11e-dirty",
    "digest": "7e972d8d34853d03be56d6d548d2c87d984feb19029bab43cda5c1faf3a6a8d1",
    "observed": "CodeRabbit follow-up passed 46 task-01 unit tests including timer-expiry, layout-clamp, and follow-frame-above-baseline nested-edge cases. Focused desktop and mobile E2E after a fresh web build passed inner-input, send-lines, and hold-row cases (3 desktop, 4 mobile), and the two unrelated E2E shard failures passed locally with retries disabled.",
    "resolution": "CodeRabbit review follow-up addressed the valid gate, resize, test-baseline, selector, annotation, and causal-wait findings; focused checks pass on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"inner-input|send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md": "f9dc794b5b50ffe36f4d4c497fa170ae8c58fcc8dbdf54236cf9314632f36679",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task01.log": "9753d39bcdabdda1ad41b36e6db581074d02487e558de615a0620db5d740baf1",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log": "039600c37fb2ca9977c8e078bb29e9f48c4a0ecb5c7e2378fa4c743f1095bf41",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log": "a3e4f72056d9c9b4e353dd9794364c7687c77e19934b524f068df250c09d7419",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log": "1d43e122b36d47045e42bcd357a2831f5978647fc7bc3e2d9e71ee70f7c9259a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png": "13900b80a8c85ac993f589b3d6038c2336b3c2d56a09841889a3d00af44c7a2a",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png": "bb7755e07db8070075ed27274046e820abe27e5f14252c25700add9ffdee7670"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inner scrolling changes only transcript follow state; no extra controls, labels, or steps are added to the chat flow.",
        "visual_verdict": "pass",
        "visual": "The rendered desktop chat keeps transcript content, running status, and the fixed composer contained with no clipping or overlap."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone nested tool output consumes its own gesture without adding controls or changing the fixed composer flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture keeps transcript content and the fixed composer and bottom navigation contained without horizontal overflow."
      }
    }
  },
  {
    "id": "send-lines",
    "attempt": 3,
    "revision": "c15d445178d71f7f9255e6bc7bcb2d184c78e11e-dirty",
    "digest": "7e972d8d34853d03be56d6d548d2c87d984feb19029bab43cda5c1faf3a6a8d1",
    "observed": "CodeRabbit follow-up passed 46 task-01 unit tests. Multiline delayed-reply tests now arm causal WebSocket waits, require a unique exact assistant reply, assert unique selectors, and verify transcript gaps after idle; focused desktop and mobile E2E reruns passed (3 desktop, 4 mobile).",
    "resolution": "CodeRabbit review follow-up addressed the valid gate, resize, test-baseline, selector, annotation, and causal-wait findings; focused checks pass on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"inner-input|send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md": "f9dc794b5b50ffe36f4d4c497fa170ae8c58fcc8dbdf54236cf9314632f36679",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task01.log": "9753d39bcdabdda1ad41b36e6db581074d02487e558de615a0620db5d740baf1",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log": "039600c37fb2ca9977c8e078bb29e9f48c4a0ecb5c7e2378fa4c743f1095bf41",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log": "a3e4f72056d9c9b4e353dd9794364c7687c77e19934b524f068df250c09d7419",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log": "1d43e122b36d47045e42bcd357a2831f5978647fc7bc3e2d9e71ee70f7c9259a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png": "fe69891fae61ade943626e5e434081511e16f6192ea8cda5a94e03fe601b3cec",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png": "ae58c6ea108b9f0f5b58f5c8fc32787f5b6ef91cea87b3bdbd710d1e247c0772"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full multiline prompt and running status stay visible above the fixed composer without requiring an extra scroll step.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows the prompt ending above the running status and fixed composer with no clipped final line or competing chrome."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone users keep the final prompt line and running status reachable above the fixed composer in the same send flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the last multiline line and running status above the fixed composer and bottom navigation without clipping."
      }
    }
  },
  {
    "id": "inner-input",
    "attempt": 4,
    "revision": "511ee7a1ecb1d6e7225f361ebc42783c89fa836d-dirty",
    "digest": "e4a1bd0d6ea37251105ca6c10009e662731a3c7245b4d9358447b95afb1b255e",
    "observed": "CI follow-up passed 203 task-01 unit tests and full desktop Chromium auto-scroll-toggle (10 tests) plus full mobile-chrome auto-scroll-toggle and last-prompt (13 tests), including the formerly failing bottom-disabled streaming case. Unique assistant-reply matching now accepts grouped mock-agent bodies while rejecting duplicates.",
    "resolution": "CI follow-up fixed unique assistant-reply matching for grouped mock-agent bodies and added message-list-native.test.tsx to task-01 verification; full affected suites pass.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts components/task/chat/message-list-native.test.tsx",
      "cd apps/web && E2E_PORT_OFFSET=21 pnpm e2e:raw --project=chromium tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=20 pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md": "07439a070004304b62c7aaf0cfc97a60dd89d3e42e8cc3a3ffb5d38b95af74ce",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task01.log": "03a9195bc1d360aea04f62d4c378402fc17d2199879653c1caa3b417b1b3c40b",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log": "8c8b942de97f2a4ae9f25f8b276fc5d04cf51bf9478e51f025fcaa637b6e2b44",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log": "45a8430486fe504b435019cbc370c12e4c82a4bf6714dc231d1053f8f1676d23",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png": "13900b80a8c85ac993f589b3d6038c2336b3c2d56a09841889a3d00af44c7a2a",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png": "bb7755e07db8070075ed27274046e820abe27e5f14252c25700add9ffdee7670"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inner scrolling changes only transcript follow state; no extra controls, labels, or steps are added to the chat flow.",
        "visual_verdict": "pass",
        "visual": "The rendered desktop chat keeps transcript content, running status, and the fixed composer contained with no clipping or overlap."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-inner-input.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone nested tool output consumes its own gesture without adding controls or changing the fixed composer flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture keeps transcript content and the fixed composer and bottom navigation contained without horizontal overflow."
      }
    }
  },
  {
    "id": "send-lines",
    "attempt": 4,
    "revision": "511ee7a1ecb1d6e7225f361ebc42783c89fa836d-dirty",
    "digest": "e4a1bd0d6ea37251105ca6c10009e662731a3c7245b4d9358447b95afb1b255e",
    "observed": "CI follow-up passed 203 task-01 unit tests including send-lines in message-list-native.test.tsx, and full desktop/mobile auto-scroll and mobile last-prompt E2E suites (10 desktop, 13 mobile) with the corrected unique assistant reply matcher and causal waits.",
    "resolution": "CI follow-up fixed unique assistant-reply matching for grouped mock-agent bodies and added message-list-native.test.tsx to task-01 verification; full affected suites pass.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/chat-scroll-motion.test.ts components/task/chat/message-list-native-scroll.test.ts components/task/chat/message-list-native.test.tsx",
      "cd apps/web && E2E_PORT_OFFSET=21 pnpm e2e:raw --project=chromium tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=20 pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task01.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md": "07439a070004304b62c7aaf0cfc97a60dd89d3e42e8cc3a3ffb5d38b95af74ce",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task01.log": "03a9195bc1d360aea04f62d4c378402fc17d2199879653c1caa3b417b1b3c40b",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log": "8c8b942de97f2a4ae9f25f8b276fc5d04cf51bf9478e51f025fcaa637b6e2b44",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log": "45a8430486fe504b435019cbc370c12e4c82a4bf6714dc231d1053f8f1676d23",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png": "fe69891fae61ade943626e5e434081511e16f6192ea8cda5a94e03fe601b3cec",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png": "ae58c6ea108b9f0f5b58f5c8fc32787f5b6ef91cea87b3bdbd710d1e247c0772"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full multiline prompt and running status stay visible above the fixed composer without requiring an extra scroll step.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows the prompt ending above the running status and fixed composer with no clipped final line or competing chrome."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-send-lines.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone users keep the final prompt line and running status reachable above the fixed composer in the same send flow.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the last multiline line and running status above the fixed composer and bottom navigation without clipping."
      }
    }
  }
]
```
