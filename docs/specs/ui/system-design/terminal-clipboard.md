---
status: draft
system: ui
requirements:
  - REQ-UI-TERMINAL-CLIPBOARD-001
---

# Terminal Clipboard System Design

## Purpose and boundaries

The browser handles clipboard requests. The backend only removes them from replayed
output, because the browser cannot tell replay from live output.

## Requirement mapping

| Requirement                     | Design section                                                                                    |
| ------------------------------- | ------------------------------------------------------------------------------------------------- |
| `REQ-UI-TERMINAL-CLIPBOARD-001` | [Browser provider](#browser-provider), [Replayed output](#replayed-output), [Security](#security) |

## Browser provider

`apps/web/lib/terminal/terminal-clipboard.ts` supplies a provider to
`@xterm/addon-clipboard` 0.2. The interactive terminals load it: `PassthroughTerminal` and
`PtyTerminalView`. `ShellTerminal` does not.

- `readText` always returns an empty string. The addon then answers a query with an empty
  payload, as for an empty clipboard.
- `writeText` accepts the clipboard selection `c` and the empty selection that tmux sends.
  It ignores other selections and empty text.
- It writes only when the terminal's own textarea is the active element.
- It starts `copyToClipboard` and returns at once. Returning its promise would stop the
  xterm parser until the browser settles the request.

## Replayed output

`apps/backend/internal/common/ptyoutput` owns `StripReplay`. It removes complete OSC 52
sequences in every form that xterm executes: 7-bit and 8-bit controls, and a sequence that
another escape sequence ends. That following sequence stays. It also removes the terminal query responses that
`terminal_messages.go` removes today. Each place that sends retained output to a terminal
calls it:

- `replayBufferedOutput` in the WebSocket gateway, for local terminals.
- The remote agent stream, at connection and after a PTY replacement.
- The remote shell stream.
- The Quick Terminal and login stream.

Retained buffers keep the original bytes. An OSC 52 sequence that is still incomplete at the
end of a replay stays, because its remainder arrives as live output.
A request completed by live output after the replay boundary counts as live.

## Failure and recovery

Safari and Firefox can refuse a write without a recent user gesture. `copyToClipboard`
tries its DOM fallback and returns focus. A final refusal is ignored: the program already
told the user that it copied, and the terminal has no reliable place for an error.

A remote runtime that still runs an older agentctl does not strip its replay. Focus
remains the only guard there until the runtime is replaced.

## Security

Any program whose output reaches the terminal can send a clipboard request, also through a
printed file. Most desktop terminals accept that risk for writes. Reads would disclose
secrets to that program and are never answered with content. Clipboard text is not logged.
