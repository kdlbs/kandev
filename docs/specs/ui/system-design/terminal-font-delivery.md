---
status: current
system: ui
requirements:
  - REQ-UI-TERMINAL-FONT-DELIVERY-001
  - REQ-UI-TERMINAL-FONT-DELIVERY-002
---

# Terminal Font Delivery System Design

## Purpose and boundaries

This design adds a delivered copy behind two font choices. The stored setting
`terminal_font_family`, the list of choices and the server stay as they are.

## Requirement mapping

| Requirement                         | Design section                                                                  |
| ----------------------------------- | ------------------------------------------------------------------------------- |
| `REQ-UI-TERMINAL-FONT-DELIVERY-001` | [Font faces](#font-faces), [Font stack](#font-stack), [Late fonts](#late-fonts) |
| `REQ-UI-TERMINAL-FONT-DELIVERY-002` | [Changed settings](#changed-settings)                                           |

## Components and responsibilities

- `apps/packages/theme/src/fonts.css` declares the delivered faces.
- `apps/web/public/fonts/fira-code/` and `apps/web/public/fonts/jetbrains-mono/` hold one
  variable WOFF2 file each, with its license.
- `apps/web/lib/terminal/terminal-font.ts` puts the delivered faces into the font stack.
- `apps/web/components/task/use-terminal-font-load.ts` measures again when one arrives.
- `shell-terminal.tsx` and `passthrough-terminal.tsx` use both.

## Font faces

`FiraCodeBundled` and `JetBrainsMonoBundled` have their own family names. An installed
font therefore keeps its name, all its weights and its place before the delivered copy,
and no `local()` list is needed. One variable file covers regular and bold. The character
ranges match the character map of each file. Without them, a character that the installed
font lacks too, such as `ℹ`, would download a file that cannot draw it.

`NerdFontTerminalGlyphs` serves the existing icon subset a second time without the
`size-adjust` that fits it to proportional text. In a terminal the icons need their full
size. Both faces share one file, so the browser downloads it once.

An icon is wider than a terminal cell and reaches into the blank next to it. WebGL draws it
there. The plain renderer gives the icon its own span with a `letter-spacing`, and the
background of the next span would cover the rest. A rule in `apps/web/app/globals.css`
lifts such spans.

| File                            | Source                                                         | Size   |
| ------------------------------- | -------------------------------------------------------------- | ------ |
| `fira-code-408e876a.woff2`      | `FiraCode-VF.woff2` of release 6.2, unchanged                  | 113 KB |
| `jetbrains-mono-fe7b565a.woff2` | `JetBrainsMono[wght].ttf` of release 2.304, converted to WOFF2 | 114 KB |

Both fonts use the SIL Open Font License 1.1 without a reserved font name. To rebuild the
second file:

```bash
python -c "from fontTools.ttLib import woff2; woff2.compress('JetBrainsMono[wght].ttf', 'out.woff2')"
```

Static files have a one-year immutable cache, so the first eight characters of the
SHA-256 hash are part of the file name.

## Font stack

`buildTerminalFontFamily` checks the first family in the saved stack for an exact supported
Fira Code or JetBrains Mono name. It inserts the matching delivered text face and the icon
face after consecutive installed aliases for that font. A custom or other primary family
stays unchanged. The result exists only in the browser and is never saved, so the settings
page still recognizes the choice.

The browser downloads a face only when no family before it has the character. A device with
the selected text font installed does not need the delivered text face. The icon subset is a
separate face and can still load when an installed font does not provide a terminal icon.

## Late fonts

Xterm measures the letters when it opens and when the font option changes. A face that
arrives later changes the letters, but not the measured cell. `useTerminalFontLoad` listens
for finished downloads and acts only on fonts in the terminal's own stack:

1. It changes the font option and restores it, which makes xterm measure again.
2. It clears the drawn glyphs. Open terminals share them, so a glyph drawn in the fallback
   font can otherwise survive.
3. It fits the terminal, which sends the new size to the shell.

The listener starts with the terminal component, before the first letter is drawn. The
buffer, the connection and the terminal instance stay the same.

## Changed settings

The font is an option of a living terminal, not a reason to create one. The constructor
effects of `PassthroughTerminal` and `ShellTerminal` do not depend on font values. A shared
hook, `use-terminal-font-options.ts`, assigns `terminal.options.fontFamily` and
`terminal.options.fontSize` when the settings change, clears the glyph atlas, and calls the
terminal's existing fit function. Fit reports a changed size over the existing connection.
A hidden terminal cannot be measured, so its existing fit on show applies the new geometry.

## Failure behavior

If a download fails, the terminal keeps the next font of the stack, as before.

## Responsive behavior

Phone, tablet and desktop use the same stack and hook. Phones draw with the plain renderer
and desktops with WebGL, so both have a browser test.

## Related decisions

No architecture decision record applies.
