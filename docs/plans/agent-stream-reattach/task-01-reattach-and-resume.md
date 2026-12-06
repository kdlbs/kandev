---
id: "01-reattach-and-resume"
title: "Re-attach the stream and resume a still-running agent"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RETAINED-AGENT-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.1
  - AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.2
  - AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.3
  - AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.4
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Re-attach the stream and resume a still-running agent

## Summary

Keep a durable turn alive across an updates stream drop, and let Resume
proceed when the earlier agent or its MCP binding is still present.

## Scope

Schedule a bounded re-attach after an abnormal close of a durable stream
while agentctl reports the agent running. Bind the dial to the startup
generation and make it exclusive in the agentctl client. Report an exhausted
re-attach with the prompt generation captured at the drop.

Stop a leftover agent process without stopping retained workspace tools when
configuration is refused because it is running. Wait a bounded time for exit,
retry once, and return the context error on cancellation.

Adopt a held built-in MCP binding after a 409 only when verification
confirms the exact profile.

## Exclusions

- Re-attach for legacy delivery.

## Validation

- Focused lifecycle, client, process-manager, and API regression tests passed.
- The same focused tests passed with `-trimpath -race`.
- `bash scripts/lint-go-changed` passed.
- `python3 scripts/list-docs.py validate` passed: 485 decisions and 2,238 specifications.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

### Regression coverage

- An exclusive re-attach refusal keeps the monitor for the accepted socket.
- A pending WebSocket dial does not count as an attached stream. A connected socket does.
- Resume closes the previous updates socket before agentctl stops the old process. The replacement reader receives a completion event.
- The agent-only stop preserves a running workspace process.
- Configure refusal returns a typed error for `errors.Is` checks.

The maintainer fix is prepared on top of the contributor branch and the current
`main` base. Record the pushed commit and refreshed PR checks after delivery.
