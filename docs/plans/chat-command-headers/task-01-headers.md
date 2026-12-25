---
id: "01-headers"
specification_version: 1
title: Align and format activity headers
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-004.4
  - AC-UI-COMPACT-ACTIVITY-004.5
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
---

# Task 01: Align and format activity headers

## Summary

Keep the leading glyph centered as the command header changes state.
Use chat's localized elapsed time format for settled groups.

## In scope

Remove the local transform and pass translated units to the existing
formatter. Extend the component and shared browser cases.

## Out of scope

Leave disclosure state, message grouping, timestamp selection, shared
icon styles, spinner and other timers unchanged.

## Acceptance

- Center the visible SVG in every UI-01 state without moving the label.
- Preserve rounding and missing-time behavior while formatting valid spans.

## ASCII UI preview

### UI-01: Task Chat and Quick Chat activity

Before, the leading symbol sits high and the summary shows 1737s.
After, the scrolling transcript keeps each header on one centered line.

```text
[>_]  1  ::  Running command  cd
  >   1  ::  Running command  cd
  v   1  ::  Running command  cd
[>_]  Ran 2 commands . 28m 57s
  >   Ran 2 commands . 1h 1m 1s
```

Rows illustrate alternate states. Desktop swaps the terminal for a right
chevron on hover or focus. Phone shows the right chevron at rest and
keeps the existing 44px minimum tap target. Opening shows the down
chevron and inline history on both. Symbols, spacing and English units
are illustrative. Preserve the middle dot and spinner. Verify centering
and elapsed time in the browser for AC-UI-COMPACT-ACTIVITY-004.4 and
AC-UI-COMPACT-ACTIVITY-004.5.

See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/turn-group-message.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.test.tsx",
    "apps/web/components/task/chat/messages/expandable-row.tsx",
    "apps/web/lib/turn-duration.ts",
    "apps/web/lib/turn-duration.test.ts",
    "apps/web/e2e/tests/chat/compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts"
  ],
  "scenarios": [
    {
      "id": "elapsed",
      "owner": "01-headers",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-004.5"
      ],
      "setup": "Render one and two completed calls with controlled UTC bounds.",
      "action": "Vary the span and replace invalid timing with valid timing.",
      "expected": "59s, 1m 0s, 28m 57s, 1h 0m 0s and 1h 1m 1s. Invalid, zero and reversed spans omit the entire suffix until corrected.",
      "check": "Vitest rendered header assertions and formatter suite",
      "surfaces": []
    },
    {
      "id": "command-header",
      "owner": "01-headers",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-004.4",
        "AC-UI-COMPACT-ACTIVITY-004.5"
      ],
      "cadence": "focused",
      "setup": "Seed a live command followed by a second command in the same foreground group with a 1737 second total span.",
      "action": "Inspect at rest, hover and keyboard focus on desktop, open and close by keyboard or tap, settle and reopen.",
      "expected": "Visible SVG and label centers differ by at most 1 CSS pixel. No suffix while running. Settled label reads Ran 2 commands · 28m 57s. History remains accessible.",
      "check": "Managed Playwright activityCases, compare bounding rectangles and review screenshots.",
      "surfaces": [
        "desktop/rest",
        "desktop/hover",
        "desktop/focus",
        "desktop/open",
        "desktop/settled",
        "phone/running",
        "phone/open",
        "phone/settled"
      ]
    }
  ]
}
```

## Verification

Record the failing regression before changing the header. For elapsed,
save Vitest output with boundary and invalid-to-valid assertions. For
command-header, extend the shared live activity journey. Use fixture
timestamps without waiting for wall time. Check the visible SVG after
opacity settles against activity-description in the same activity-toggle.
The highest risk is a centered parent masking a translated child. Save
center differences and private captures for each state. Verify unchanged
label position during hover, no horizontal overflow, phone target height
and restored history after reopening. Inspect Quick Chat's shared row in
the existing failure inspection. Review simplicity and visual alignment
separately against UI-01. Run from repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/chat/messages/turn-group-message.test.tsx lib/turn-duration.test.ts)
(cd apps/web && pnpm exec oxlint components/task/chat/messages/turn-group-message{,.test}.tsx e2e/tests/chat/compact-activity-helpers.ts)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/compact-activity.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-compact-activity.spec.ts'
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/messages/turn-group-message.tsx`
- `apps/web/components/task/chat/messages/turn-group-message.test.tsx`
- `apps/web/e2e/tests/chat/compact-activity-helpers.ts`

## Dependencies

None.

## Risks

Long localized units may truncate. Check the complete accessible label
and preserve count and cancellation indicators at phone width.

## Parallelism

Sequential.

## Inputs

Use the linked scannable activity rows requirement and activity presentation
design. Follow the duration units in completed-turn-details.tsx and the
existing mobile compact activity disclosure.

## Results

Fresh local proof was collected on the uncommitted revision below. Format, changed-file lint, web typecheck, spec lint and the complete implementation handoff also passed.

```json
[
  {
    "id": "elapsed",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "8ba6a5c46c6e7f01dbf80e11e6185a9ca5cb0f414f8307f5ec9a9c33c485bae8",
    "observed": "Reproduced 1737s and 60s in the original renderer. All 38 tests passed after using localized duration formatting, including invalid timing recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/tests.log",
      "/root/.cache/kdev-control/runs/command-headers/red",
      "/root/.cache/kdev-control/runs/command-headers/types"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/tests.log": "2905b43af52b188a9589ef2c21173e961c54a975d72d69d9a93d8274b06423fc",
      "/root/.cache/kdev-control/runs/command-headers/red": "2f003b02d92e8e4b07b98e0fc4767a572b93c0f86cc10f55c30ab4e9801c7b19",
      "/root/.cache/kdev-control/runs/command-headers/types": "433639f15d109c0bacbda475c14c169570e24db164fcb91400c961acd714e001"
    },
    "verdict": "pass"
  },
  {
    "id": "command-header",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "8ba6a5c46c6e7f01dbf80e11e6185a9ca5cb0f414f8307f5ec9a9c33c485bae8",
    "observed": "Measured 2px before removing the transform. Both browser projects passed all seven tests with zero center offset, readable 28m 57s and two commands on reopen.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/desktop.log",
      "/root/.cache/kdev-control/runs/command-headers/mobile.log",
      "/root/.cache/kdev-control/runs/command-headers/red-ui",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/desktop.log": "e741aea9e5eb77cb19f97d6f6d0685aed66ca57b3beb8be48f59576eb3ee77dc",
      "/root/.cache/kdev-control/runs/command-headers/mobile.log": "368fb77bd827be0d5df255ca4872608debe53b1d7573da89e16bc5e64540e3d9",
      "/root/.cache/kdev-control/runs/command-headers/red-ui": "664c80e1965ce2734a3624ebbba2e9d39c4ffc598cda6f22a25e41b8c47317d2",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png": "ee799fc55dc8860dbeb376d829b4f953dd85d6567314c1b6d7693e82632b9e3e",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png": "0f632901d903d9d89aca2273f19ee747db56e0c5e56fd42d9b69e86c95829213",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png": "962ec1393b51c0371f4870a5ecea0d7941b4b11f5adc0b783348028a1c3c3b21",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png": "8472a4a17d7e7c172d02eb50bb8db5772cf071d8b6104408f413a6202fb6d36d",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png": "bd6c4fac1629124cbe89cce8d7911f35be191183daf185048a027ad7af38781e",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png": "b73bae2e6ca6c4f31a84bd18239ce027262da01b16c6a569b80e939c52d21d2f",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png": "1dc9ae774b0f5dabe06b9cb03aaef8197505ed4f0867021e51b12b3e85905023",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png": "d38b26c299f3c9a5fbab75ce5c0d52370729611c343b4dcab3c0da4843cd942a"
    },
    "verdict": "pass",
    "review": {
      "desktop/rest": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "desktop/hover": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "desktop/focus": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "desktop/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "desktop/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "phone/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      },
      "phone/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing row shows the action or its readable duration without an extra step.",
        "visual_verdict": "pass",
        "visual": "The visible glyph is centered on the label with no clipping."
      }
    }
  },
  {
    "id": "elapsed",
    "attempt": 2,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "ee855756c45833104807e9564f503d2ab43771e733188c840ad0033483a70150",
    "resolution": "Reran the focused duration assertions with the updated shared browser capture helper.",
    "observed": "All 38 focused unit tests passed, including 59s, the rounded minute boundary, hour boundaries, nonpositive spans and invalid-time recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/unit-attempt-1.log",
      "/root/.cache/kdev-control/runs/command-headers/typecheck-attempt-1.log",
      "/root/.cache/kdev-control/runs/command-headers/lint-final.log",
      "/root/.cache/kdev-control/runs/command-headers/desktop-full.log",
      "/root/.cache/kdev-control/runs/command-headers/mobile-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/unit-attempt-1.log": "2905b43af52b188a9589ef2c21173e961c54a975d72d69d9a93d8274b06423fc",
      "/root/.cache/kdev-control/runs/command-headers/typecheck-attempt-1.log": "433639f15d109c0bacbda475c14c169570e24db164fcb91400c961acd714e001",
      "/root/.cache/kdev-control/runs/command-headers/lint-final.log": "aa6e8f846df11c0d9a679be2c0932a9be0df09c5e6550249d3dabb5a26b94828",
      "/root/.cache/kdev-control/runs/command-headers/desktop-full.log": "2247dd5fecfe891050893736e25eb06ba3be5a711cfde4079e13915c61ffd6b7",
      "/root/.cache/kdev-control/runs/command-headers/mobile-full.log": "fedb0b97256408bcd1b2112b728f853cf1a751a7c3f29b24d19fb1456b4a1e17"
    },
    "verdict": "pass"
  },
  {
    "id": "command-header",
    "attempt": 2,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "ee855756c45833104807e9564f503d2ab43771e733188c840ad0033483a70150",
    "resolution": "Added PR screenshot captures for both viewports and reran the full browser suites on the updated test input.",
    "observed": "All seven activity tests passed on desktop and emulated phone. The checked screenshots show zero vertical offset in five desktop states and three phone states, and a readable 28m 57s summary with history retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/desktop-full.log",
      "/root/.cache/kdev-control/runs/command-headers/mobile-full.log",
      "/root/.cache/kdev-control/runs/command-headers/lint-final.log",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/desktop-full.log": "2247dd5fecfe891050893736e25eb06ba3be5a711cfde4079e13915c61ffd6b7",
      "/root/.cache/kdev-control/runs/command-headers/mobile-full.log": "fedb0b97256408bcd1b2112b728f853cf1a751a7c3f29b24d19fb1456b4a1e17",
      "/root/.cache/kdev-control/runs/command-headers/lint-final.log": "aa6e8f846df11c0d9a679be2c0932a9be0df09c5e6550249d3dabb5a26b94828",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png": "ee799fc55dc8860dbeb376d829b4f953dd85d6567314c1b6d7693e82632b9e3e",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png": "0f632901d903d9d89aca2273f19ee747db56e0c5e56fd42d9b69e86c95829213",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png": "962ec1393b51c0371f4870a5ecea0d7941b4b11f5adc0b783348028a1c3c3b21",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png": "8472a4a17d7e7c172d02eb50bb8db5772cf071d8b6104408f413a6202fb6d36d",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png": "bd6c4fac1629124cbe89cce8d7911f35be191183daf185048a027ad7af38781e",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png": "b73bae2e6ca6c4f31a84bd18239ce027262da01b16c6a569b80e939c52d21d2f",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png": "1dc9ae774b0f5dabe06b9cb03aaef8197505ed4f0867021e51b12b3e85905023",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png": "d38b26c299f3c9a5fbab75ce5c0d52370729611c343b4dcab3c0da4843cd942a"
    },
    "verdict": "pass",
    "review": {
      "desktop/rest": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "desktop/hover": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "desktop/focus": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "desktop/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "desktop/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "phone/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      },
      "phone/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current action and completed duration are easy to scan in the existing row.",
        "visual_verdict": "pass",
        "visual": "The leading glyph remains centered without moving the label."
      }
    }
  },
  {
    "id": "elapsed",
    "attempt": 3,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "32ca45544edc3fd5d30109f52256d06d296778209cf1ac6b9112bd1b1e1cbec6",
    "resolution": "The commit hook flagged complexity in the browser test. Extracted the viewport checks and reran unit, lint and full browser suites.",
    "observed": "All 38 focused unit tests passed. Typecheck and changed-file lint passed. Both full browser projects passed all seven tests. Duration boundary and invalid-time behavior remain covered.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/unit-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/typecheck-attempt-1.log",
      "/root/.cache/kdev-control/runs/command-headers/web-lint-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/desktop-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/mobile-attempt-3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/unit-attempt-3.log": "8be178b359daaa9046189d6645eac5fc8096ee59f12f4032d964a770aeb228a0",
      "/root/.cache/kdev-control/runs/command-headers/typecheck-attempt-1.log": "433639f15d109c0bacbda475c14c169570e24db164fcb91400c961acd714e001",
      "/root/.cache/kdev-control/runs/command-headers/web-lint-attempt-3.log": "6bcb08ff4c4b6d135ad69944a3eef023d0a34a6d26d40f464ea472553ad5f5f8",
      "/root/.cache/kdev-control/runs/command-headers/desktop-attempt-3.log": "c804b04c2eca8292edcc45ae72e63b37d7109008eb99f80e401b9554a73da0d2",
      "/root/.cache/kdev-control/runs/command-headers/mobile-attempt-3.log": "1bddb35145f1185a260d0cd12a873d5ae5f13b30140848504ee76373e6720ae2"
    },
    "verdict": "pass"
  },
  {
    "id": "command-header",
    "attempt": 3,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "32ca45544edc3fd5d30109f52256d06d296778209cf1ac6b9112bd1b1e1cbec6",
    "resolution": "The commit hook flagged complexity in the browser test. Extracted the viewport checks and captured both viewports again after rerunning the full browser suites.",
    "observed": "Both full browser suites passed all seven tests. Measured zero vertical center offset for five desktop states and three phone states. The 28m 57s summary and expanded history passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/command-headers/desktop-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/mobile-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/web-lint-attempt-3.log",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/command-headers/desktop-attempt-3.log": "c804b04c2eca8292edcc45ae72e63b37d7109008eb99f80e401b9554a73da0d2",
      "/root/.cache/kdev-control/runs/command-headers/mobile-attempt-3.log": "1bddb35145f1185a260d0cd12a873d5ae5f13b30140848504ee76373e6720ae2",
      "/root/.cache/kdev-control/runs/command-headers/web-lint-attempt-3.log": "6bcb08ff4c4b6d135ad69944a3eef023d0a34a6d26d40f464ea472553ad5f5f8",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png": "ee799fc55dc8860dbeb376d829b4f953dd85d6567314c1b6d7693e82632b9e3e",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png": "c683c922798527f74dd04b8e80927f73706391ef226739d4539e64cf83e3d0ee",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png": "5d9d06419a8b0c52ade4430ae33778f7358a38cc46c94c6ca66aa436ae229470",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-open.png": "3aa914b10ba751fa5c472b58d7341bd237a6124fa8508176caaf92141b2caa2c",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png": "bd6c4fac1629124cbe89cce8d7911f35be191183daf185048a027ad7af38781e",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-running.png": "b73bae2e6ca6c4f31a84bd18239ce027262da01b16c6a569b80e939c52d21d2f",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-open.png": "4960b7658277fbdb8a4fc8bb15c19483667630c584920387a399b1fd2f8444e3",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.json": "f622adec83985156806fc5d8d5445d898c0c1e6a3873db7fd9b07e71bfdc39c5",
      "/root/.cache/kdev-control/runs/command-headers/phone-settled.png": "d38b26c299f3c9a5fbab75ce5c0d52370729611c343b4dcab3c0da4843cd942a"
    },
    "verdict": "pass",
    "review": {
      "desktop/rest": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "desktop/hover": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "desktop/focus": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "desktop/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "desktop/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "phone/open": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      },
      "phone/settled": {
        "capture": "/root/.cache/kdev-control/runs/command-headers/phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The command action or elapsed duration is readable in the same row.",
        "visual_verdict": "pass",
        "visual": "The visible icon is centered with no shift to the label."
      }
    }
  }
]
```
