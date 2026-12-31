---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-TERMINAL-FONT-DELIVERY-001
system_design:
  - ../../specs/ui/system-design/terminal-font-delivery.md
legacy_specs: []
---

# Implementation Plan: Deliver the chosen terminal font

## Overview

Add [#6518](https://github.com/kdlbs/kandev/issues/6518). The terminal font setting
follows the user, the font does not. A phone or a second computer falls back to another
font, and prompt icons become empty boxes. Deliver
[Fira Code and JetBrains Mono](../../specs/ui/requirements/terminal-font-delivery.md#req-ui-terminal-font-delivery-001-the-chosen-terminal-font-works-on-every-device)
and load them only where they are missing, in one vertical change.

## Scope

### In scope

- Both fonts as one variable WOFF2 file each, with their license.
- The existing icon subset at full size behind these two choices, also on a colored background.
- Measuring the letters again when a font arrives after the terminal opened.
- One sentence in the setting, in every supported locale, and in the public docs.

### Out of scope

- Ligatures. WebGL terminals draw every character on its own, also with an installed font.
- Other fonts, more icons, uploading fonts and new choices in the list.
- The server, the stored value and the settings contract.

## Technical approach

**Fonts.** Two faces with names of their own in the shared `fonts.css`, so an installed
font always wins, plus a face for the existing icon file without `size-adjust`.

**Stack.** `buildTerminalFontFamily` turns the saved value into the stack for xterm. It adds
the delivered faces only when the primary family is an exact supported Fira Code or
JetBrains Mono name. It leaves custom and other primary families unchanged.

**Late fonts.** `useTerminalFontLoad` makes xterm measure again, clears the shared glyphs
and fits the terminal.

## UI mocks

Open the [self-contained mock source](mocks.html). The before views follow the checked
terminal and setting components. The terminal sample follows the E2E icon output. The source
shows:

- [UI-01: Desktop task terminal](mocks.html?view=ui-01), before and after, for
  AC-UI-TERMINAL-FONT-DELIVERY-001.1 and AC-UI-TERMINAL-FONT-DELIVERY-001.2.
- [UI-02: Phone task terminal](mocks.html?view=ui-02), before and after, for the same criteria.
- [UI-03: Desktop font setting](mocks.html?view=ui-03) and
  [UI-04: Phone font setting](mocks.html?view=ui-04), before and after, for
  AC-UI-TERMINAL-FONT-DELIVERY-001.6.

Rendered captures: [UI-01](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-01.png),
[UI-02](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-02.png),
[UI-03](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-03.png), and
[UI-04](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-04.png).

The terminal keeps its existing bounds and row order. The setting keeps the font control
above its help text. These positions are required. The sample names and terminal output are
illustrative.

## Tests

| Criterion           | Evidence                                                                                   |
| ------------------- | ------------------------------------------------------------------------------------------ |
| 001.1, 001.2, 001.3 | `terminal-font.test.ts` for the order of the stack                                         |
| 001.2, 001.3, 001.5 | `globals-font-fallback.test.ts` for the faces, their ranges, the file hash and the license |
| 001.4               | `use-terminal-font-load.test.ts`                                                           |

## E2E tests

| Criterion                  | Test                                                                      |
| -------------------------- | ------------------------------------------------------------------------- |
| 001.1, 001.2, 001.3, 001.4 | `terminal-font-delivery.spec.ts` (`chromium`, WebGL)                      |
| 001.1, 001.2, 001.4, 001.6 | `mobile-terminal-font-delivery.spec.ts` (`mobile-chrome`, plain renderer) |

The existing terminal and terminal settings tests run with other fonts and stay as controls.
So do the Changes tests, which send a font event of their own.

## Work orders

- [x] [Task 01: Deliver the two terminal fonts](task-01-deliver-fonts.md)

## Verification results

- 355 terminal and font tests passed, with typecheck, lint and locale checks. The full
  suites are left to CI.
- Two new browser tests passed, one on desktop and one on the emulated phone. The existing
  terminal, terminal settings and Changes tests passed as controls: 31 on desktop and 36 on
  the emulated phone. The Changes tests send a font event without fonts.
- By hand in a running copy, with and without the installed font: a colored prompt, light
  and dark, desktop and phone, other fonts, and a blocked download. The hand test found icons
  that were cut off on a colored background on the phone, which is fixed. A real phone,
  Windows and macOS were not tested.
- `python3 scripts/lint-spec-files.py --all`, `python3 scripts/list-docs.py validate`,
  `python3 -B scripts/plan.py validate docs/plans/terminal-font-delivery` and
  `pre-commit run --from-ref upstream/main --to-ref HEAD` passed. `git diff --check` reports
  only one space at a line end in the unchanged license text of Fira Code.

## PR fixup verification

Checked on 2026-12-31:

- 20 focused terminal font unit tests passed.
- Web typecheck and lint passed.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`,
  and `git diff --check` passed.
- The desktop and phone font delivery E2E tests passed. A phone rerun after the final
  stack-prop refactor was stopped during the cold backend fixture build, before Playwright.

## Risks

- The font files add 227 KB to a release. A browser downloads a delivered text face only if
  the chosen supported font is missing. It can also download the icon subset when the
  terminal needs a glyph that installed fonts do not provide.
- Until the file arrives, the terminal shows the fallback font for a moment and then
  changes its rows and columns once.
