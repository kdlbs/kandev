---
status: draft
system: tasks
requirements:
  - REQ-TASKS-TERMINAL-OUTPUT-001
---

# Terminal Output Delivery System Design

## Purpose and boundaries

This design replaces chunk-counted channels between a PTY reader and its viewers with one
byte-bounded queue per viewer. Connection setup, authorization, input, and resize stay as
they are.

## Requirement mapping

| Requirement                     | Design section                                                                                        |
| ------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `REQ-TASKS-TERMINAL-OUTPUT-001` | [Viewer queue](#viewer-queue), [Producers](#producers), [Agent terminal relay](#agent-terminal-relay) |

## Confirmed fault

- `InteractiveRunner.SubscribeOutput` uses a channel of 64 chunks and closes it when it is
  full. A Go test with 30.6 MB of output closed viewers that received about 100, 10, and
  1 MB/s after 827, 57, and 372 KB. Only a viewer without delay received everything. The
  rates are approximate. The end-to-end remote route was not measured.
- `shell.Session.broadcast` and `loginpty.Session.broadcast` skip a full channel, so bytes
  disappear without a sign.

## Viewer queue

`apps/backend/internal/common/ptyoutput` provides `Queue`:

- `Push(data)` copies data and never blocks.
- `Next(ctx)` waits for data and returns at most 64 KiB, joining small chunks.
- `Close()` ends the queue after its remaining data is read.

The limit is 4 MiB. When `Push` exceeds it, the queue keeps the newest 2 MiB and starts
after the first line break in its first 64 KiB. Without a line break there it starts at the
next ESC byte, or at a UTF-8 boundary. It puts CAN and an SGR reset in front, which end a partly delivered
control sequence and its colors. It does not reset the terminal: that would lose the
alternate screen and input modes that a running program set earlier.

Two MiB normally exceeds the browser's 5,000-line scrollback, so line output shows no
visible gap. A full-screen program can look wrong until it redraws.

## Producers

`InteractiveRunner`, `shell.Session`, and `loginpty.Session` hold queues instead of
channels. Subscribing takes the retained output and registers the queue under the lock that
also guards appending, so replay and live output meet exactly. Replay goes through
`StripReplay` from the [terminal clipboard design](../../ui/system-design/terminal-clipboard.md#replayed-output).
Process end closes the queue.

The workspace stream uses the same shell subscription and ignores the replay, as today.

## Agent terminal relay

`PassthroughOwner.followTerminal` keeps one viewer across PTY replacements. It hands data
to the stream through an unbuffered channel and waits, without holding the owner lock. A
slow viewer therefore fills only the process queue, and one place applies the limit.
Cancelling the viewer ends the wait.

`TerminalNotice` must not wait or disconnect. Each viewer has a small separate notice
channel. The relay prefers it over output. A notice that does not fit is dropped.

## Failure and recovery

The existing ten-second write deadline still ends a viewer that receives nothing. Frames of
at most 64 KiB keep slow links below it. Reconnection follows
[reconnect scheduling](terminal-target-lifecycle.md#reconnect-scheduling).

## Persistence

Queues exist in memory for the length of a connection. Eight agent viewers can hold at most
32 MiB in total. Shell viewers add 4 MiB each.

## Observability

The queue logs dropped bytes once per overflow at debug level with the terminal or process
ID. It never logs output.
