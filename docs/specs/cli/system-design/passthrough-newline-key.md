---
status: draft
system: cli
requirements:
  - REQ-CLI-PASSTHROUGH-NEWLINE-001
---

# Passthrough Newline Key System Design

## Purpose and boundaries

One key event in agent terminals gets another byte sequence. The PTY route, the input
queue, and the key bar do not change.

## Requirement mapping

| Requirement                       | Design section                                                           |
| --------------------------------- | ------------------------------------------------------------------------ |
| `REQ-CLI-PASSTHROUGH-NEWLINE-001` | [Key handling](#key-handling), [Choice of sequence](#choice-of-sequence) |

## Key handling

`PassthroughTerminal` knows its mode. It passes `newlineOnShiftEnter` to
`createKeyEventHandler` in `use-passthrough-terminal.ts` only for `mode="agent"`.

On `keydown` of Enter with Shift as the only modifier and no composition in progress, the
handler calls `preventDefault`, passes `\x1b\r` to `terminal.input`, and returns `false`.
`preventDefault` also stops the following `keypress`, which would otherwise submit a
carriage return. `terminal.input` uses the normal `onData` path, so the existing input
owner sends the bytes once on desktop and phone.

## Choice of sequence

Xterm 6.0.0 has no Kitty keyboard support, so an agent cannot ask for a distinct
Shift+Enter. ESC and carriage return is the legacy encoding of Alt+Enter. Claude Code
writes the same binding when it configures other terminals. Codex, OpenCode, and Cursor
Agent were checked in a PTY: each one added a line.

A shell can bind this sequence to something else, so shell terminals keep a carriage
return. When a stable xterm release supports the Kitty protocol, its negotiated encoding
can replace this rule.

## Failure and recovery

An agent CLI that does not know the sequence can ignore it or submit. Nothing is stored
or retried. A disconnected terminal drops the key like any other input.

## Security

The sequence is constant and travels over the existing authorized connection.
