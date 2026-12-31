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

**Stack.** `buildTerminalFontFamily` already turns the saved value into the stack for
xterm. It now puts the delivered faces behind the installed names.

**Late fonts.** `useTerminalFontLoad` makes xterm measure again, clears the shared glyphs
and fits the terminal.

## ASCII UI preview

UI-01. A task terminal on a device without the chosen font, desktop and phone. Covers
AC-UI-TERMINAL-FONT-DELIVERY-001.1 and AC-UI-TERMINAL-FONT-DELIVERY-001.2.

```text
Before (another font)        After (JetBrains Mono)
  [] src  [] main  [] cargo    <folder> src  <branch> main  <rust> cargo
```

UI-02. The help below the choice in Settings > Preferences > Terminal & Editors, desktop
and phone. Covers AC-UI-TERMINAL-FONT-DELIVERY-001.6.

```text
  Font Family
  [ JetBrains Mono Nerd Font                          v ]
  Choose a monospace font for the terminal. Nerd Fonts include icons for CLI
  tools. Fira Code and JetBrains Mono work on every device, other fonts only
  where they are installed.
```

Required: the text and the icons share one line height, and the last terminal row stays
inside the panel after the font arrives.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1, 001.2, 001.3 | `terminal-font.test.ts` for the order of the stack |
| 001.2, 001.3, 001.5 | `globals-font-fallback.test.ts` for the faces, their ranges, the file hash and the license |
| 001.4 | `use-terminal-font-load.test.ts` |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.1, 001.2, 001.3, 001.4 | `terminal-font-delivery.spec.ts` (`chromium`, WebGL) |
| 001.1, 001.2, 001.4, 001.6 | `mobile-terminal-font-delivery.spec.ts` (`mobile-chrome`, plain renderer) |

The existing terminal and terminal settings tests run with other fonts and stay as controls.

## Work orders

- [x] [Task 01: Deliver the two terminal fonts](task-01-deliver-fonts.md)

## Verification results

- 355 terminal and font tests passed, with typecheck, lint and locale checks. The full
  suites are left to CI.
- Two new browser tests passed, one on desktop and one on the emulated phone. The existing
  terminal and terminal settings tests passed as controls: 22 on desktop and 29 on the
  emulated phone.
- By hand in a running copy, with and without the installed font: a colored prompt, light
  and dark, desktop and phone, other fonts, and a blocked download. The hand test found icons
  that were cut off on a colored background on the phone, which is fixed. A real phone,
  Windows and macOS were not tested.

## Risks

- The two files add 227 KB to a release. A browser downloads one of them, once, and only
  when it needs it.
- Until the file arrives, the terminal shows the fallback font for a moment and then
  changes its rows and columns once.
