---
id: "02-reading-anchor"
specification_version: 1
title: "Hold the reading position through turn completion"
status: done
wave: 2
depends_on: ["01-nested-follow"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
acceptance_criteria:
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23
---

# Hold the reading position through turn completion

## Summary

Preserve the visible row across preparation status transitions. Use the existing native list and verify the resulting position on every frame in a real browser.

## In scope

Start with failing regressions for the scenarios below. Extend existing suites and apply the [system design](../../specs/ui/system-design/transcript-auto-scroll.md).

## Out of scope

Pagination policy, preparation eligibility, permanent polling, animation changes and persistence.

## Acceptance

- Sample the same row each animation frame through removal and settlement. Maximum displacement is 1 CSS px. Verify the stream grew.
- Prepend and unread placement retain ownership. Jump resumes follow only when enabled. No stale correction crosses a session switch.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview) for AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23.

UI-02. Task chat on desktop and phone, reading history while a later turn finishes.

```text
Before completion     After completion
[Check           ]    [Check           ]
[Step 27         ]    [Step 27         ]
[Step 28         ]    [Step 28         ]
[Jump to latest  ]    [Jump to latest  ]
[Composer    Send]    [Composer    Send]
```

The old behavior shifts Step 27 upward when the offscreen status disappears.
Keep the same text at the same height. Both layouts retain their fixed composer
and existing Jump to latest control. Labels and spacing are illustrative.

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
      "id": "hold-row",
      "ac": ["AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23"],
      "owner": "02-reading-anchor",
      "setup": "Long conversation with preparation status above Step 27, tools and a delayed stream. Exercise collapsed and expanded status.",
      "action": "Scroll up to an older row. Stream prose, fenced code and tools. Finish the turn and verify the preparation row actually disappears.",
      "expected": "Sample the same row each animation frame through removal and settlement. Maximum displacement is 1 CSS px. Verify the stream grew.",
      "check": "Run the listed Playwright projects. Inspect the active transcript bounds and the recorded row coordinates for hold-row. Review the matching UI preview on both surfaces.",
      "surfaces": ["desktop", "phone"]
    },
    {
      "id": "resume",
      "ac": ["AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20"],
      "owner": "02-reading-anchor",
      "setup": "Reader paused during growth on desktop and phone",
      "action": "Prepend older history, navigate to the unread marker on reentry, then jump to latest and stream again. Repeat with auto-scroll disabled.",
      "expected": "Prepend and unread placement retain ownership. Jump resumes follow only when enabled. No stale correction crosses a session switch.",
      "check": "Run the listed Playwright projects. Inspect the active transcript bounds and the recorded row coordinates for resume. Review the matching UI preview on both surfaces.",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

Run from the repository root after installing dependencies. Record each scenario separately.

```bash
cd apps/web
pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts
pnpm e2e:run --host --shards 1 --project chromium tests/chat/auto-scroll-toggle.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/jump-to-latest.spec.ts
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-jump-to-latest.spec.ts
```

## Files likely touched

- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/components/task/chat/message-list-native.test.tsx`
- `apps/web/components/task/chat/message-list-native-scroll.test.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts`
- `apps/web/e2e/tests/chat/message-pagination.spec.ts`
- `apps/web/e2e/tests/chat/unread-divider.spec.ts`
- `apps/web/e2e/tests/chat/jump-to-latest.spec.ts`
- `apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts`
- `apps/web/e2e/tests/chat/mobile-message-pagination.spec.ts`
- `apps/web/e2e/tests/chat/mobile-unread-divider.spec.ts`
- `apps/web/e2e/tests/chat/mobile-jump-to-latest.spec.ts`

## Dependencies

01-nested-follow establishes the shared reader intent used by the correction.

## Risks

Concurrent pagination could apply two corrections. Check the existing placement guards before adjusting position.

## Parallelism

Sequential.

## Inputs

[Transcript requirements](../../specs/ui/requirements/transcript-auto-scroll.md) and [design](../../specs/ui/system-design/transcript-auto-scroll.md).

## Results

Verification attempts are recorded in order: initial verification, two PR review follow-ups, and the CI failure follow-up. The JSON records preserve revisions, input fingerprints, commands, observed results, rendered captures, review verdicts, evidence logs, and artifact SHA-256 values.

```json
[
  {
    "id": "hold-row",
    "attempt": 1,
    "revision": "3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9-dirty",
    "digest": "e064e05d168887c9f1276ee4ad59ab620f461a684c9138138ef1d572e71faf5f",
    "observed": "Desktop and mobile hold-row tests wait for the actual held agent start and reply message bodies before and after probing, expand preparation status, remove the preparation row at completion, verify stream height growth, and sample the surviving row across painted frames with maximum displacement <= 1 CSS px. Probes no longer synchronize on script text in the user prompt.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/last-prompt-scroll.spec.ts tests/chat/auto-scroll-toggle.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/jump-to-latest.spec.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-last-prompt-scroll.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-jump-to-latest.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md": "227a22d8b5b7e2f0a10ffd069e60609959c3bb443ecbd357b68ee135ceb08cc0",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task02.log": "3dbaf31359c336de6ac438ebafd93805723ae5bc0b77355300b0b07bf4809687",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log": "afe77feaf6a9624da4a644585add04fc0c75b7773980c92c2f7becc96c4ed70d",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log": "8faf522930ca2ed59c9e31d0da15fce9029e760442441f9455db999049ed5298",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log": "b57efed0b068c5f6dd491cadada8bc2ca51dfcc2ac48bdaa567d05ebfc08985a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png": "bd4e38936d6e7f460fff961dd8bb4f1f86a1ef6ebb1ebbbf5922a480efdfdeb1",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png": "1fd82c6bb059031309b198235194dc529b49c54742328e2957302ce67a944368"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading history keeps the same row in place while later turn status disappears, without introducing navigation steps or new controls.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows older transcript rows and the running status above the fixed composer without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers keep the same history row while a later turn completes, with existing Jump to latest and composer controls unchanged.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows mid-history rows, the fixed status controls, and the composer contained without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "resume",
    "attempt": 1,
    "revision": "3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9-dirty",
    "digest": "e064e05d168887c9f1276ee4ad59ab620f461a684c9138138ef1d572e71faf5f",
    "observed": "Desktop and mobile pagination (prepend anchor), unread-divider placement, jump-to-latest resume, and auto-scroll suites passed (36 desktop and 26 mobile tests), with exact assistant reply observation, idle settlement, and gap checks in the related scrolling tests. Prepend anchors held, unread placement retained ownership, jump resumed follow when enabled, disabled follow retained its position, and correction state stayed scoped across session switches.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/last-prompt-scroll.spec.ts tests/chat/auto-scroll-toggle.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/jump-to-latest.spec.ts",
      "cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-last-prompt-scroll.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-jump-to-latest.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/verification-notes.md": "227a22d8b5b7e2f0a10ffd069e60609959c3bb443ecbd357b68ee135ceb08cc0",
      "~/.cache/kdev-control/runs/chat-reading-stability/unit-task02.log": "3dbaf31359c336de6ac438ebafd93805723ae5bc0b77355300b0b07bf4809687",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-e2e.log": "afe77feaf6a9624da4a644585add04fc0c75b7773980c92c2f7becc96c4ed70d",
      "~/.cache/kdev-control/runs/chat-reading-stability/mobile-e2e.log": "8faf522930ca2ed59c9e31d0da15fce9029e760442441f9455db999049ed5298",
      "~/.cache/kdev-control/runs/chat-reading-stability/quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/docs-checks.log": "b57efed0b068c5f6dd491cadada8bc2ca51dfcc2ac48bdaa567d05ebfc08985a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png": "b856fc97858c1988137b307e77b08be6d35134300646b7dac33a6945588375eb",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png": "2cc2dfb456e781d59df4941769089f24a7e608d16f795a80b64cea02df416ee3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Returning to latest and resuming follow reuses the existing jump control and composer flow without extra choices.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows history, the prompt, running status, and fixed composer contained without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers retain pause/resume ownership through existing Jump to latest controls without added UI.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the prompt, running status, fixed composer, and bottom navigation contained without clipping."
      }
    }
  },
  {
    "id": "hold-row",
    "attempt": 2,
    "revision": "feab328539269bac34c8c509f1755a6a160df771-dirty",
    "digest": "2b36ca3160613664d57df477e713a286fb484a48c80d7d6b802477f24b02d734",
    "observed": "Post-review tree passed 167 focused task-02 unit tests, including the new single-pass reading-anchor indexing test across 40 rendered rows and the resize-follow pause/loading tests. Hold-row E2E re-ran on desktop and mobile-chrome after rebuilding the web bundle and passed max displacement <= 1 CSS px through preparation-row removal.",
    "resolution": "PR review follow-up addressed Greptile's reading-anchor lookup finding and Claude's stale pending-resize finding; focused unit, E2E, typecheck, lint, and formatting checks passed on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md": "bae0abf82a6c526f490f0fa8a7a1fb909ab07bd7a6f1218d0abfc53175e8c909",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task02.log": "6d4cd3ac11e038a884f3e23688c7dbaec9229fa05b68792ec026b9025f3ab0bf",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log": "1c4e8c3cf775fa2184d5296774023fbb8612697fba899550c797820e17ddaa7c",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log": "c025c150492010eff8c538ab6887590b0ccc5c4758b885cc60e6369b0366659a",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png": "bd4e38936d6e7f460fff961dd8bb4f1f86a1ef6ebb1ebbbf5922a480efdfdeb1",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png": "1fd82c6bb059031309b198235194dc529b49c54742328e2957302ce67a944368"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading history keeps the same row in place while later turn status disappears, without introducing navigation steps or new controls.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows older transcript rows and the running status above the fixed composer without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers keep the same history row while a later turn completes, with existing Jump to latest and composer controls unchanged.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows mid-history rows, the fixed status controls, and the composer contained without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "resume",
    "attempt": 2,
    "revision": "feab328539269bac34c8c509f1755a6a160df771-dirty",
    "digest": "2b36ca3160613664d57df477e713a286fb484a48c80d7d6b802477f24b02d734",
    "observed": "Post-review tree passed 167 focused task-02 unit tests covering prepend anchor restoration, unread placement ownership, jump-to-latest resume behavior, session-scoped corrections, and paused-reader resize retention. The focused reading-anchor/performance change keeps the same lookup behavior with one row index per capture, verified by the updated unit suite and hold-row E2E re-run.",
    "resolution": "PR review follow-up addressed Greptile's reading-anchor lookup finding and Claude's stale pending-resize finding; focused unit, E2E, typecheck, lint, and formatting checks passed on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-verification-notes.md": "bae0abf82a6c526f490f0fa8a7a1fb909ab07bd7a6f1218d0abfc53175e8c909",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-unit-task02.log": "6d4cd3ac11e038a884f3e23688c7dbaec9229fa05b68792ec026b9025f3ab0bf",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-desktop-e2e.log": "1c4e8c3cf775fa2184d5296774023fbb8612697fba899550c797820e17ddaa7c",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-focused-mobile-e2e.log": "c025c150492010eff8c538ab6887590b0ccc5c4758b885cc60e6369b0366659a",
      "~/.cache/kdev-control/runs/chat-reading-stability/fixup-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png": "b856fc97858c1988137b307e77b08be6d35134300646b7dac33a6945588375eb",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png": "2cc2dfb456e781d59df4941769089f24a7e608d16f795a80b64cea02df416ee3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Returning to latest and resuming follow reuses the existing jump control and composer flow without extra choices.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows history, the prompt, running status, and fixed composer contained without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers retain pause/resume ownership through existing Jump to latest controls without added UI.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the prompt, running status, fixed composer, and bottom navigation contained without clipping."
      }
    }
  },
  {
    "id": "hold-row",
    "attempt": 3,
    "revision": "c15d445178d71f7f9255e6bc7bcb2d184c78e11e-dirty",
    "digest": "cd18666c84d7209eec7ae3cf0ac345877f760ac7d16a5fd75cc98545409fa0f7",
    "observed": "CodeRabbit follow-up passed 169 task-02 unit tests including synchronous probe baseline, viewer resize eligibility, and single-pass row indexing. Hold-row focused E2E passed on desktop and mobile with causal start/reply waits and max displacement <= 1 CSS px.",
    "resolution": "CodeRabbit review follow-up addressed the valid gate, resize, test-baseline, selector, annotation, and causal-wait findings; focused checks pass on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"inner-input|send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md": "f9dc794b5b50ffe36f4d4c497fa170ae8c58fcc8dbdf54236cf9314632f36679",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task02.log": "6abf684c6bdf73fff9c96f26746ca6039aa4bc3b21bd708af4ef284e95c1b1f1",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log": "039600c37fb2ca9977c8e078bb29e9f48c4a0ecb5c7e2378fa4c743f1095bf41",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log": "a3e4f72056d9c9b4e353dd9794364c7687c77e19934b524f068df250c09d7419",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log": "1d43e122b36d47045e42bcd357a2831f5978647fc7bc3e2d9e71ee70f7c9259a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png": "bd4e38936d6e7f460fff961dd8bb4f1f86a1ef6ebb1ebbbf5922a480efdfdeb1",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png": "1fd82c6bb059031309b198235194dc529b49c54742328e2957302ce67a944368"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading history keeps the same row in place while later turn status disappears, without introducing navigation steps or new controls.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows older transcript rows and the running status above the fixed composer without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers keep the same history row while a later turn completes, with existing Jump to latest and composer controls unchanged.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows mid-history rows, the fixed status controls, and the composer contained without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "resume",
    "attempt": 3,
    "revision": "c15d445178d71f7f9255e6bc7bcb2d184c78e11e-dirty",
    "digest": "cd18666c84d7209eec7ae3cf0ac345877f760ac7d16a5fd75cc98545409fa0f7",
    "observed": "CodeRabbit follow-up passed 169 task-02 unit tests covering paused readers, prepend/unread ownership, jump resume, and viewport resize eligibility; pagination AC annotation and unit-suite mapping were corrected, and focused desktop/mobile E2E reruns passed.",
    "resolution": "CodeRabbit review follow-up addressed the valid gate, resize, test-baseline, selector, annotation, and causal-wait findings; focused checks pass on the updated tree.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=16 pnpm e2e:raw --project=chromium --grep \"inner-input|send-lines|hold-row\" tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:raw --project=mobile-chrome --grep \"inner-input|send-lines|hold-row\" tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-verification-notes.md": "f9dc794b5b50ffe36f4d4c497fa170ae8c58fcc8dbdf54236cf9314632f36679",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-unit-task02.log": "6abf684c6bdf73fff9c96f26746ca6039aa4bc3b21bd708af4ef284e95c1b1f1",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-desktop-e2e.log": "039600c37fb2ca9977c8e078bb29e9f48c4a0ecb5c7e2378fa4c743f1095bf41",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-focused-mobile-e2e.log": "a3e4f72056d9c9b4e353dd9794364c7687c77e19934b524f068df250c09d7419",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/review2-ci-failure-repro.log": "1d43e122b36d47045e42bcd357a2831f5978647fc7bc3e2d9e71ee70f7c9259a",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png": "b856fc97858c1988137b307e77b08be6d35134300646b7dac33a6945588375eb",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png": "2cc2dfb456e781d59df4941769089f24a7e608d16f795a80b64cea02df416ee3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Returning to latest and resuming follow reuses the existing jump control and composer flow without extra choices.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows history, the prompt, running status, and fixed composer contained without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers retain pause/resume ownership through existing Jump to latest controls without added UI.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the prompt, running status, fixed composer, and bottom navigation contained without clipping."
      }
    }
  },
  {
    "id": "hold-row",
    "attempt": 4,
    "revision": "511ee7a1ecb1d6e7225f361ebc42783c89fa836d-dirty",
    "digest": "029c87b4b96d6db128ae409c5c8442924f4adf2a37d800676c5005031a6a8e91",
    "observed": "CI follow-up passed 169 task-02 unit tests; full desktop and mobile auto-scroll suites passed (10 desktop, 13 mobile including last-prompt) with synchronous probe baselines, unique row selectors, and causal start/reply waits.",
    "resolution": "CI follow-up fixed unique assistant-reply matching for grouped mock-agent bodies and added message-list-native.test.tsx to task-01 verification; full affected suites pass.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=21 pnpm e2e:raw --project=chromium tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=20 pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md": "07439a070004304b62c7aaf0cfc97a60dd89d3e42e8cc3a3ffb5d38b95af74ce",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task02.log": "b95a806683ba04eaacce26b89269c33d6a859a0b89d1c6714e3d1196148adea0",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log": "8c8b942de97f2a4ae9f25f8b276fc5d04cf51bf9478e51f025fcaa637b6e2b44",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log": "45a8430486fe504b435019cbc370c12e4c82a4bf6714dc231d1053f8f1676d23",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png": "bd4e38936d6e7f460fff961dd8bb4f1f86a1ef6ebb1ebbbf5922a480efdfdeb1",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png": "1fd82c6bb059031309b198235194dc529b49c54742328e2957302ce67a944368"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading history keeps the same row in place while later turn status disappears, without introducing navigation steps or new controls.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows older transcript rows and the running status above the fixed composer without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-hold-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers keep the same history row while a later turn completes, with existing Jump to latest and composer controls unchanged.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows mid-history rows, the fixed status controls, and the composer contained without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "resume",
    "attempt": 4,
    "revision": "511ee7a1ecb1d6e7225f361ebc42783c89fa836d-dirty",
    "digest": "029c87b4b96d6db128ae409c5c8442924f4adf2a37d800676c5005031a6a8e91",
    "observed": "CI follow-up passed 169 task-02 unit tests; full desktop/mobile auto-scroll and mobile last-prompt E2E suites passed, including paused-reader resize eligibility and unique assistant reply assertions.",
    "resolution": "CI follow-up fixed unique assistant-reply matching for grouped mock-agent bodies and added message-list-native.test.tsx to task-01 verification; full affected suites pass.",
    "commands": [
      "cd apps/web && pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts",
      "cd apps/web && E2E_PORT_OFFSET=21 pnpm e2e:raw --project=chromium tests/chat/auto-scroll-toggle.spec.ts",
      "cd apps/web && E2E_PORT_OFFSET=20 pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-last-prompt-scroll.spec.ts",
      "cd apps/web && pnpm run typecheck",
      "cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings <scoped files>",
      "cd apps/web && pnpm exec prettier --check <scoped files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task02.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-verification-notes.md": "07439a070004304b62c7aaf0cfc97a60dd89d3e42e8cc3a3ffb5d38b95af74ce",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-unit-task02.log": "b95a806683ba04eaacce26b89269c33d6a859a0b89d1c6714e3d1196148adea0",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-desktop-e2e.log": "8c8b942de97f2a4ae9f25f8b276fc5d04cf51bf9478e51f025fcaa637b6e2b44",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-full-mobile-e2e.log": "45a8430486fe504b435019cbc370c12e4c82a4bf6714dc231d1053f8f1676d23",
      "~/.cache/kdev-control/runs/chat-reading-stability/review3-quality-checks.log": "3afa12541092fe298afb42865154ee8e1136d2270753cd270c9d05c7a16b19e4",
      "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png": "b856fc97858c1988137b307e77b08be6d35134300646b7dac33a6945588375eb",
      "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png": "2cc2dfb456e781d59df4941769089f24a7e608d16f795a80b64cea02df416ee3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/desktop-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Returning to latest and resuming follow reuses the existing jump control and composer flow without extra choices.",
        "visual_verdict": "pass",
        "visual": "The desktop capture shows history, the prompt, running status, and fixed composer contained without overlap or clipping."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/chat-reading-stability/phone-resume.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone readers retain pause/resume ownership through existing Jump to latest controls without added UI.",
        "visual_verdict": "pass",
        "visual": "The phone capture shows the prompt, running status, fixed composer, and bottom navigation contained without clipping."
      }
    }
  }
]
```
