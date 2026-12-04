# ADR-2026-12-03-external-mcp-user-session-control: External MCP user session control

**Status:** proposed
**Date:** 2026-12-03
**Area:** protocol

## Context

External MCP clients can create a task, read its transcript, and answer questions.
They need to send further user messages and stop a selected turn. The external
backend endpoint resolves a user identity. The session-bound MCP endpoint
resolves a peer-agent identity. The issue and prior task inbox proposal describe
this boundary. [Issue #4526](https://github.com/kdlbs/kandev/issues/4526) · [PR #2974](https://github.com/kdlbs/kandev/pull/2974)

## Decision

External conversation tools act with the requesting user's prompt and control
permissions. They use distinct names and backend actions. Every write identifies
one existing task session and its incarnation. Cancellation also identifies the
active turn that the client observed. Session-bound peer operations keep their
existing authority and vocabulary.

Use the task system's existing user queue admission and cancellation mechanisms.
The durable queue receipt is the source for send acceptance. Transcript reads
remain the source for visible conversation progress.

## Consequences

A client discovers the session identity before it sends and the active turn
before it attempts cancellation. Replays use the same session and message IDs.
An accepted message can still await readiness or capacity. An external stop
affects one turn, so the session can continue under its existing lifecycle.

## Alternatives considered

- Expose the peer tool package externally. Its sender, wrapping, and parent-child
  authority describe agent coordination. A user-mode variant would give one
  tool name two different security contracts.
- Forward only the ordinary direct message action. This covers idle sessions.
  A busy session needs queue admission, so this would also need a shared retry
  identity across two separate write paths.
- Stop by task ID or select the latest active turn at execution time. Both
  approaches can stop work outside the caller's observed session and turn.
