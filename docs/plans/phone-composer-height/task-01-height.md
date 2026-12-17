---
id: "01-height"
specification_version: 1
title: "Size the phone composer to its controls"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PHONE-COMPOSER-001
acceptance_criteria:
  - AC-UI-PHONE-COMPOSER-001.1
  - AC-UI-PHONE-COMPOSER-001.4
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
---

# Task 01. Size the phone composer to its controls

## Summary

Let the standard phone input grow above its saved height when extra actions
appear. Keep the editor scrollable within the remaining space.

## In scope

Extend the existing usage-ring test first. Reproduce the clipped primary row
in WebKit, then apply the two sizing changes in the [plan](plan.md#technical-approach).
Use the existing phone condition and toolbar. Keep the same editor mounted.

## Out of scope

Toolbar redesign, keyboard offsets, storage changes, desktop or reduced
composer changes, plugin behavior and message transport.

## Acceptance

- With usage visible, every primary target fits the shell before interaction.
  Keep the typing line and all actions visible as text wraps.
- Long drafts expand to the existing limit and scroll inside the editor.
  Shortening restores the compact layout. One tap sends one message.
- Without usage, keep the normal single row. Preserve desktop sizing.

## ASCII UI preview

[Full views](plan.md#ascii-ui-preview). UI-01 shows the inline phone
composer under the scrolling transcript for .1 and .4. UI-02 checks the
unchanged desktop panel. Labels illustrate the required grouping.

```text
UI-01 phone, before       UI-01 phone, proposed
[Draft             ]      [Draft                  ]
[             Usage]      [        Optional usage ]
[  clipped controls]      [Attach Model ...   Send]

UI-02 desktop
[Draft                                     ]
[Existing desktop controls]    [Usage] [Send]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/globals.css",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/phone-composer-context.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/token-usage-display.tsx",
    "apps/web/hooks/use-resizable-input.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/chat/context-window-source-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-composer-webkit.spec.ts",
    "apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/mobile-model-selector.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-entry.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/e2e/tests/chat/chat-input-font-size.spec.ts",
    "apps/web/e2e/tests/chat/chat-input-font-size-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "usage-row",
      "ac": ["AC-UI-PHONE-COMPOSER-001.4"],
      "owner": "01-height",
      "setup": "Open idle task Chat at 390 x 844 using seedContextWindowTask with a fresh session.",
      "action": "Show usage, change its percentage, enlarge the text at 320px, then edit a long draft at 390 x 530, shorten it and tap Send.",
      "expected": "The toolbar fits inside the shell, the editor scrolls independently at its limit and one message persists.",
      "check": "Run the context ring case in WebKit and mobile-chrome. Compare bounds and hit targets before tapping, then inspect the transcript and session messages.",
      "surfaces": ["webkit/usage", "webkit/large-text", "webkit/long-draft", "webkit/shortened", "phone/usage", "phone/large-text", "phone/long-draft", "phone/shortened"]
    },
    {
      "id": "ordinary-row",
      "ac": ["AC-UI-PHONE-COMPOSER-001.1"],
      "owner": "01-height",
      "setup": "Use the existing task model, running Quick Chat and desktop font-size fixtures.",
      "action": "Resize task Chat across 320, 360, 390, 767 and 768px, open model settings, send in Quick Chat and resize desktop Chat.",
      "expected": "Ordinary phone controls share one line without excess space or side scrolling. Desktop keeps the docked composer.",
      "check": "Inspect the mobile model and Quick Chat containment cases and the desktop font-size case against UI-01 and UI-02.",
      "surfaces": ["phone/ordinary", "phone/quick-chat", "tablet/boundary", "desktop/docked"]
    }
  ]
}
```

## Verification

The highest risk is a visible usage ring hiding an unreachable Send button.
Extend `context ring keeps touch layout while its arc crosses a color threshold`
in the file below. Wait for the settled usage signal before measurement.
Use the real WebKit engine for the first failure. The untouched shell ends
about 29 CSS pixels above the toolbar bottom. A Chromium run alone passes.

Check the full toolbar and native button rectangles against
`chat-input-editor-shell` and the viewport with 1px rounding tolerance.
Check 44px targets, at least 3rem for typing and no horizontal overflow.
At 320 x 760 use a 20px root, then restore it. At 390 x 530 exceed the
editor limit and check that Tiptap scrolls, the toolbar stays put and the
draft remains editable. Shorten it, hit-test enabled Send before tapping,
then verify one matching bubble and one user message via `listSessionMessages`.
Use the existing ordinary-row cases for the other scenario. Record screenshots
and the [UI review](../../../.agents/skills/qa/references/ui-review.md)
for each surface, with separate simplicity and visual quality judgments.

From the repository root, run the focused context suite and the WebKit
regression. Both use the mobile project for touch fixtures. The WebKit
spec overrides the browser and runs in CI. Local Chromium-only installs
skip it until the WebKit binary is installed.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec playwright install webkit)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project mobile-chrome tests/chat/mobile-context-window-source.spec.ts tests/chat/mobile-composer-webkit.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-model-selector.spec.ts tests/chat/mobile-quick-chat-entry.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project chromium tests/chat/chat-input-font-size.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/chat-input-body.tsx`
- `apps/web/app/globals.css`
- `apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts`
- `apps/web/e2e/tests/chat/context-window-source-helpers.ts`
- `apps/web/e2e/tests/chat/mobile-composer-webkit.spec.ts`
- `apps/web/e2e/tests/chat/mobile-model-selector.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-entry.spec.ts`

## Dependencies

None. The local browser check needs Playwright WebKit and a fresh host build.

## Risks

Late session hydration can remove synthetic usage. Verify it remains present
during geometry checks. Do not rely on the screenshot alone to establish
scrolling or touch delivery.

## Parallelism

Sequential.

## Inputs

[Phone actions](../../specs/ui/requirements/phone-composer-actions.md),
[row composition](../../specs/ui/system-design/phone-composer-actions.md#row-composition)
and the existing usage fixture and model-selector checks.

## Results

Ran the focused commands above. On this checkout the desktop file was
excluded by the parent directory name. For the passing desktop run, a
temporary copy of the Playwright configuration limited the mobile ignore
pattern to filenames (`mobile-[^/]*` in place of `mobile-.*`) and was passed
with `-- --config`. No project filters changed in the repository. Disposable
copies of the ordinary mobile cases added screenshots for review.
The captures use Playwright emulation with mock sessions.

Review follow-up added a permanent WebKit case. Restoring the previous
inline sizing and flex basis in a disposable copy reproduced 28.71875px
of clipping. The shared geometry check passed three consecutive times on
the fix. It accounts for pixel rounding at the border, where a strict
intersection ratio of 1 failed even with the controls fully visible.
All four context and WebKit checks passed together without retries.
The model selector case also passed with computed sizing checks at
320, 360, 390, 767 and 768px. The remaining evidence covers unchanged
production code, including the earlier full WebKit exercise.

With capture disabled, replacing the long Tiptap draft with `fill`
occasionally appended the short text. This recurred once in five runs.
Select the entire draft before inserting the replacement and verify the
editor text before checking height. Ten runs passed with retries disabled.
The production code and visual expectations are unchanged.

```json
[
  {
    "id": "usage-row",
    "attempt": 1,
    "revision": "ebeb80d072 + working tree",
    "digest": "5829c25861e7dbeec1b8d979039cddbeb583f358f6dc319a79ac437a28d757a0",
    "observed": "WebKit at 390 x 844 reported 28.71875px of toolbar overflow before interaction. The same case passed on Chromium.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-height-84f64503/red.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/red.png",
      "~/.cache/kdev-control/runs/phone-height-84f64503/baseline-mobile2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-height-84f64503/red.log": "112a3b0216076c9de4adcbab720d2cb04eee5fbf7fe46370c4b35703fca04f41",
      "~/.cache/kdev-control/runs/phone-height-84f64503/red.png": "6119d233b30637ad85264bfd97887519d5c59965d4358944adc9bab56e37ea1b",
      "~/.cache/kdev-control/runs/phone-height-84f64503/baseline-mobile2.log": "aeea7a6a44a609c9488eaadab192127d372594e5bd5097cc84067eaeaeb50f40"
    },
    "verdict": "fail"
  },
  {
    "id": "usage-row",
    "attempt": 2,
    "revision": "3cedde800b + draft replacement check",
    "digest": "62a940b590435e5d5854b61994fc096bd72e9ad1e1921554cf264cb8292a9041",
    "observed": "All three context cases passed on mobile Chromium. The same ring case passed in WebKit. Each engine grew to 318px for the long draft, shrank and accepted a single tap.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-height-84f64503/mobile.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/webkit.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/old-geometry.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/permanent-geometry.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/combined-fail.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/repeat-fail.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/keyboard.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-height-84f64503/mobile.log": "845013b6bd3d083b8d645ab4ccd1e432456290f923bd0a7bbbe05a2dac25a871",
      "~/.cache/kdev-control/runs/phone-height-84f64503/webkit.log": "d88c17fca156373c606ec96cec00bf441417cd0906d79abe38c358276a8d16f7",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both.log": "3dafef538653c05535b20eba77b07aef52c3f79d860d122749c7be801343b5f3",
      "~/.cache/kdev-control/runs/phone-height-84f64503/old-geometry.log": "678dad1eefc9cf06563bbd4a487be57fbe4e426575946a9f534ad38c0cf653df",
      "~/.cache/kdev-control/runs/phone-height-84f64503/permanent-geometry.log": "5e34200b4e70cc46e4b4f475c56766aa7d2585ce5e9631a6be5e3a5b37aaba94",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-composer-webkit--usage.png": "9af11106716f19c878a3f36c8359b997aa0a04468ff1edc2e01a5da521c6275a",
      "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--large-text.png": "05b63f19855a85c80bc771aea535bfdf0e4abf75f992446fcf13767f2ecdf4ca",
      "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--long-draft.png": "cf1205192d95232ada76ab5f3a9c139a8b783fe518ef85e0d100875914415687",
      "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--shortened.png": "afa25d6553697eaddb8ffd783814fe9391d588cacdf60a5b9e81178dd2736817",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--usage.png": "3a81db31cf31c1aeb55d76f60b0fa0f170d12bb9d0eee11aa033cbf64902835b",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--large-text.png": "5645944fae5105e6370d8329a7586570ad6bf686424bbf469350da5705a2a036",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--long-draft.png": "360ea146b1fe324c64b8bce81974277fc61628b4fa489a87522200c295adf822",
      "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--shortened.png": "26c0d2b83a48d7b71e3268c6fe2eb8141d98f3556ee2b271243c98aff4843574",
      "~/.cache/kdev-control/runs/phone-height-84f64503/combined-fail.log": "ba4175e42ad90d6dd41e3b19b85a858859b60f181be9a0085b0bb3bf38212b19",
      "~/.cache/kdev-control/runs/phone-height-84f64503/repeat-fail.log": "12dc260d71546e3b8c3b3dd72d624331bfa0b88600132f90553e394532f3672d",
      "~/.cache/kdev-control/runs/phone-height-84f64503/keyboard.log": "d4f691c2840b4d1baabd45ddd033648b636624e14f0bfacf420f4a8d17c4c7fa"
    },
    "verdict": "pass",
    "resolution": "Use the resize height as a phone minimum and give the field a definite flex basis. Check control count and page width in every state.",
    "review": {
      "webkit/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-composer-webkit--usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "Send stays directly available below usage.",
        "visual_verdict": "pass",
        "visual": "The full action row clears the bottom border at 390px."
      },
      "webkit/large-text": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--large-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The wrapped actions need no sideways gesture.",
        "visual_verdict": "pass",
        "visual": "The enlarged model and Send occupy separate lines with intact targets at 320px."
      },
      "webkit/long-draft": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--long-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft scrolls while Send stays in place.",
        "visual_verdict": "pass",
        "visual": "The last line clears the usage divider and the full toolbar fits."
      },
      "webkit/shortened": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/usage/mobile-webkit-height-xhhytf--shortened.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap saved one matching message.",
        "visual_verdict": "pass",
        "visual": "The single line and controls fit at 390 x 530 after shrinkage."
      },
      "phone/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "Send stays directly available below usage.",
        "visual_verdict": "pass",
        "visual": "The full action row clears the bottom border at 390px."
      },
      "phone/large-text": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--large-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The wrapped actions need no sideways gesture.",
        "visual_verdict": "pass",
        "visual": "The enlarged model and Send occupy separate lines with intact targets at 320px."
      },
      "phone/long-draft": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--long-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft scrolls while Send stays in place.",
        "visual_verdict": "pass",
        "visual": "The last line clears the usage divider and the full toolbar fits."
      },
      "phone/shortened": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/both/mobile-context-window-source--shortened.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap saved one matching message.",
        "visual_verdict": "pass",
        "visual": "The single line and controls fit at 390 x 530 after shrinkage."
      }
    }
  },
  {
    "id": "ordinary-row",
    "attempt": 1,
    "revision": "ebeb80d072 + working tree",
    "digest": "f9ba44a4dbcf8fe58d0b1fd7b42c567dcc5fdb9b09c7a2a8f0da7437886d4dec",
    "observed": "Ten mobile cases passed. The separate Quick Chat setup dialog measured y=1.03125 during the initial viewport check before a session opened.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-height-84f64503/first-adjacent.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/quick-setup.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-height-84f64503/first-adjacent.log": "041a23b43d21eeeff274826d8b50847d7a2e460b62dbbf9ce6ca310c172ac934",
      "~/.cache/kdev-control/runs/phone-height-84f64503/quick-setup.png": "39683d63dc97deab6aed6576f57b9fa5afd7356e62064c189655e70582d5dc62"
    },
    "verdict": "fail"
  },
  {
    "id": "ordinary-row",
    "attempt": 2,
    "revision": "ebeb80d072 + working tree",
    "digest": "f9ba44a4dbcf8fe58d0b1fd7b42c567dcc5fdb9b09c7a2a8f0da7437886d4dec",
    "observed": "An unchanged rerun measured y=1.015625. The desktop project also excluded the entire checkout by matching mobile- in the parent directory.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-height-84f64503/second-adjacent.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/no-desktop.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-height-84f64503/second-adjacent.log": "c8a4762f4f301db025112d859265d583a7655bb2644d6ea87776868a700fd6ae",
      "~/.cache/kdev-control/runs/phone-height-84f64503/no-desktop.log": "3ea6cfea7195d28977e18abb9d25666895eba8c75b97f66a3745f251861e0e9e"
    },
    "verdict": "fail",
    "resolution": "Reran the same mobile suites to isolate the timing issue and checked Playwright discovery."
  },
  {
    "id": "ordinary-row",
    "attempt": 3,
    "revision": "3cedde800b + draft replacement check",
    "digest": "62a940b590435e5d5854b61994fc096bd72e9ad1e1921554cf264cb8292a9041",
    "observed": "The opening dialog reached y=0 after animations. All 11 mobile model and Quick Chat checks passed. Desktop resizing passed at both widths.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-height-84f64503/setup-probe.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/adjacent.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/desktop-proof.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary.log",
      "~/.cache/kdev-control/runs/phone-height-84f64503/boundary.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-height-84f64503/setup-probe.log": "1f29f373e012d1194c57c16395ca66c67182c98c69d3f8500ce15ceba1d1c6ad",
      "~/.cache/kdev-control/runs/phone-height-84f64503/adjacent.log": "ce8da3f9f6d6e1598c8f7851699d418a86e576be4baa7e83e465142efc0175cc",
      "~/.cache/kdev-control/runs/phone-height-84f64503/desktop-proof.log": "941a29a2e3e770a1a3c5645502641dd1b03f11eea0cec9f0b807f1d763fa57f2",
      "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary.log": "147ee05b2d09b4a1ae9f6a5732437fc43e413bc29d6b928c243056dc3c761f40",
      "~/.cache/kdev-control/runs/phone-height-84f64503/boundary.log": "7881a0680cd4abd2a57fbd891daaf49dd5b2520ba070beb50b0cef5474b50e44",
      "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-model-proof-s63wpi--ordinary.png": "d339bd0ef8630df2a10d49ccf9c016646f3704b1b3427cef682e7424d913987f",
      "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-quick-proof-jt7zyx--quick-chat.png": "95a72276399d5d4b161d72910202411bf9a115edebd44f11423a79722b8a768b",
      "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-model-proof-s63wpi--boundary.png": "989b4e5ab95b3d7a86b1ff55d3f3a960e6178738e6ba348d404da358467659ea",
      "~/.cache/kdev-control/runs/phone-height-84f64503/docked/chat-input-font-size--composer-1440px.png": "d7a927f6f89829f194eddf0eacd459cf580d2ed0d50017bf32d5fd36ab76ed69"
    },
    "verdict": "pass",
    "resolution": "Wait for finite dialog animations before measuring. Use a temporary filename-scoped mobile exclusion for local desktop discovery.",
    "review": {
      "phone/ordinary": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-model-proof-s63wpi--ordinary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Model and Send are directly accessible.",
        "visual_verdict": "pass",
        "visual": "Actions fit in a single row below the draft."
      },
      "phone/quick-chat": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-quick-proof-jt7zyx--quick-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Quick Chat keeps typing and sending inline.",
        "visual_verdict": "pass",
        "visual": "The complete toolbar clears the lower dialog edge."
      },
      "tablet/boundary": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/ordinary/mobile-model-proof-s63wpi--boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wider controls remain adjacent to the draft.",
        "visual_verdict": "pass",
        "visual": "The layout switches at 768px without clipping."
      },
      "desktop/docked": {
        "capture": "~/.cache/kdev-control/runs/phone-height-84f64503/docked/chat-input-font-size--composer-1440px.png",
        "simplicity_verdict": "pass",
        "simplicity": "Model and Send remain in the dock.",
        "visual_verdict": "pass",
        "visual": "The resize grip, input and actions stay aligned inside the chat panel."
      }
    }
  }
]
```
