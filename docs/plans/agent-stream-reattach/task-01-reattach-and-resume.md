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

- `go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Reattach|StreamDrop|Leftover|ConfigureAndStart|Disconnect|Stream'`
- `go test -trimpath -race ./internal/agent/runtime/agentctl -run 'ExclusiveUpdatesDial|Builtin'`
- `bash scripts/lint-go-changed` on the changed Go files.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all`.
