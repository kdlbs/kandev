# ADR-2026-12-30-continue-after-failed-tools-on-store-failure: Continue after failed tools

**Status:** accepted
**Date:** 2026-12-30
**Area:** backend, protocol

## Context

Automatic continuation requires every foreground tool to have succeeded. Long
agent turns usually contain a failed command, so an OpenCode storage failure
late in a turn would still stop the agent. The user decided that agent sessions
should be autonomous and that the agent loop can retry failed tools.

## Decision

For a recognized OpenCode storage failure on a retained runtime, failed tool
results do not block the internal `continue`. Unsettled work still does.
Kandev does not replay the original prompt or redispatch a tool.

## Consequences

The agent can proceed after a failure that a person might have inspected, and it
can choose to repeat an action. This exception applies to no other failure.

## Alternatives considered

- Keep the completed-tools rule: leaves most long turns stopped.
- Replay the prompt: repeats completed work.
- Extend this rule to all providers: not requested and not verified.
