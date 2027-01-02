---
status: current
system: ui
requirements:
  - REQ-UI-TERMINAL-RENDERING-001
  - REQ-UI-TERMINAL-RENDERING-002
---

# Terminal Rendering System Design

## Purpose and boundaries

This design defines one theme contract for every xterm constructor in the web application. The contract changes terminal presentation only. Backend shell sessions, WebSocket transport, PTY state, and stored user settings keep their current owners.

## Requirement mapping

| Requirement                     | Design section                                                                                                                                                                                              |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `REQ-UI-TERMINAL-RENDERING-001` | [Shared theme contract](#shared-theme-contract), [Live theme flow](#live-theme-flow), [Responsive behavior](#responsive-behavior), [Color values](#color-values), [Shared constructor](#shared-constructor) |
| `REQ-UI-TERMINAL-RENDERING-002` | [Development-server output](#development-server-output)                                                                                                                                                     |

## Confirmed fault

`getTerminalTheme` reads the current application background and foreground. It then adds one ANSI palette that was made for a dark background. Light mode therefore combines a white background with low-contrast white, yellow, cyan, blue, and magenta ANSI colors.

The consumers read the theme only when they construct xterm. An open terminal therefore keeps stale colors after the resolved theme changes.

## Components and responsibilities

- `apps/web/lib/theme/terminal-theme.ts` owns the light and dark ANSI palettes. It also owns the minimum contrast setting and the xterm theme builder.
- `apps/web/components/task/use-terminal-theme.ts` synchronizes an existing xterm instance with the resolved application theme.
- `apps/web/components/task/shell-terminal.tsx` supplies the resolved theme to development-server and shell-output terminals.
- `apps/web/components/task/use-passthrough-terminal.ts` supplies the initial theme to task and agent terminals.
- `apps/web/components/task/passthrough-terminal.tsx` keeps task, agent, desktop, tablet, and phone instances synchronized.
- `apps/web/components/settings/pty-terminal-view.tsx` uses the shared fixed-dark theme for Quick Terminal and agent-login PTYs.
- `apps/web/components/task/terminal-buffer-reader.ts` exposes bounded xterm theme data for browser tests. It removes that data during terminal cleanup.

## Shared theme contract

The theme builder receives an explicit `ResolvedTheme`. It selects a matching ANSI palette and combines it with the terminal surface colors.

Every xterm constructor sets `minimumContrastRatio` to `4.5`. Xterm can then adjust ANSI cells that do not meet the contrast requirement. The configured palette still keeps distinct ANSI hues before this final renderer adjustment.

Adaptive terminals use the application background, foreground, cursor, and selection colors. Fixed-dark terminals use the dark base and ANSI palette in both application themes.

## Color values

Theme tokens use `oklch(...)`. Xterm 6.0.0 accepts that value for plain text, but its
WebGL glyph renderer parses the original foreground string itself when it draws a
pattern glyph (`▓▒░`). It accepts only hex and `rgb()/rgba()` there and throws otherwise,
which leaves the whole terminal blank.

`terminal-theme.ts` therefore converts every CSS variable to hex before it builds the
theme. It draws the color on a one-pixel canvas and reads the result back. Hex values
pass through unchanged. Partial alpha becomes eight-digit hex, so the selection overlay
stays translucent. If no canvas context is available, the original string is used.

## Shared constructor

`apps/web/lib/terminal/create-terminal.ts` creates every xterm instance. It owns the
options and addons that must not differ between surfaces: minimum contrast ratio,
scrollback, Unicode 11 widths, `macOptionIsMeta`, fit, and web links. Callers pass
what differs: theme, font, cursor, `disableStdin`, `convertEol`, and the link handler.
WebGL stays an opt-in of `use-passthrough-terminal.ts`. The factory opens no socket and
installs no key handler.

Search uses `@xterm/addon-search` 0.16, the version published for xterm 6.

## Development-server output

`ShellTerminal` shows read-only process output only. Its former interactive shell
branch has no caller. Interactive shells use `PassthroughTerminal`.

The session-runtime store retains the newest 2 MiB of output per process. The retained
string alone cannot tell the panel how much was trimmed: once full, its length stops
growing. The store therefore also keeps `outputStartByProcessId`, the number of
characters trimmed from the front, and updates it in the same store write as the text.
Purging a process removes both values.

The panel keeps the absolute position it has written, `start + length`:

- If its position lies inside the retained range, it writes only the newer text.
- If its position lies before the retained range, it resets the terminal and writes the
  retained text.
- If the process changes, it resets the terminal and its position.

Clearing retained output moves the start past everything the panel can have written. The
panel then sees a gap and resets. Positions never move backward for a process.

A snapshot loads while live output continues. The process buffer stamps each chunk with a
strictly increasing capture time, and live events carry the same time. The store keeps live
chunks that arrive during the request. It then replaces the output with the snapshot and the
kept chunks that are newer than its last chunk. Later live chunks that the snapshot already
contains are ignored. If the request fails, the live output stays as it is.

## Live theme flow

1. `useTheme` supplies the current `resolvedTheme` to each adaptive terminal.
2. `AppThemeProvider` applies the initial root theme class in a layout effect,
   before descendant terminal construction effects run.
3. The constructor applies the matching theme before `terminal.open` shows output.
4. A synchronization hook observes later `resolvedTheme` changes.
5. The hook waits for the root theme class and CSS variables to update.
6. The hook assigns the new value to `terminal.options.theme`.
7. Xterm redraws the existing buffer without a new terminal or connection.

The synchronization hook cancels pending work during unmount. It does nothing when the terminal is not ready or is already disposed.

## Responsive behavior

This repair does not change terminal composition. Desktop Dockview, tablet panels, and `MobileTerminalPane` continue to share `PassthroughTerminal` and its state.

The nearest mobile implementation is `apps/web/components/task/mobile/mobile-terminal-pane.tsx`. The Pixel 5 test opens that existing surface and checks the same light-theme contract. The repair adds no drawer, touch target, safe-area rule, or scroll owner.

## Failure and recovery

The initial root-theme layout effect and constructor path prevent a light-theme
flash during terminal creation. The synchronization path handles later theme
changes.

If a theme update races terminal disposal, the cancellation guard prevents writes to the disposed instance. A theme update never reconnects the socket, clears the buffer, or changes terminal dimensions.

## Test contract

Unit tests cover palette selection, distinct light bright variants, the minimum
contrast value, initial root-theme ordering, and deferred hook cleanup. Browser
tests cover the theme that reaches a live xterm instance.

The desktop browser test changes the theme while one terminal remains open. It
checks that the buffer, focus, scroll position, and running command survive,
and that later shell output uses the same connection.

The mobile browser test opens the existing phone terminal in light mode. It checks the same palette and contrast contract without changing the phone composition.

## Related decisions

No architecture decision record applies. This repair keeps the existing UI theme and xterm ownership boundaries.
