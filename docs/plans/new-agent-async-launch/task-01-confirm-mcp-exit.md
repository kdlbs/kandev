---
id: "01-confirm-mcp-exit"
specification_version: 1
title: "Confirm MCP process exit"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-PREP-002
acceptance_criteria:
  - AC-AGENTS-MCP-PREP-002.11
system_design:
  - ../../specs/agents/system-design/agent-mcp-preparation.md
---

# Task 01: Confirm MCP process exit

## Summary

Treat a cleanup signal error as inconclusive on Unix. Decide the outcome from
whether the process group is gone.

## In scope

- The Unix `terminate` function in `attachNativeMCPProcess`.

## Out of scope

- Windows cleanup, command timeouts, retries, and diagnostic presentation.

## Acceptance

- `EPERM` followed by group exit returns no error.
- A group that remains until the context deadline returns the original error.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/mcpconfig/cursor_native_mcp_process_unix.go","apps/backend/internal/agent/mcpconfig/cursor_native_mcp_unix_test.go"],"scenarios":[{"id":"signal-error-exit","ac":["AC-AGENTS-MCP-PREP-002.11"],"owner":"01-confirm-mcp-exit","setup":"injected EPERM signal with a departed group and with a surviving group","action":"terminate the guarded group","expected":"departed group succeeds and surviving group returns EPERM at the deadline","check":"focused Go race test at the process guard boundary","surfaces":[]}]}
```

## Verification

The likely failure is hiding a live process, so the surviving-group case is required.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/mcpconfig -run 'NativeMCP' -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/mcpconfig/cursor_native_mcp_process_unix.go`
- `apps/backend/internal/agent/mcpconfig/cursor_native_mcp_unix_test.go`

## Dependencies

None.

## Risks

- `EPERM` from the probe means the group still exists. Only `ESRCH` proves exit.

## Parallelism

`parallel-safe`

## Inputs

- Agent adapter and native execution section of the system design.
- The same pattern in PR #6171.

## Results

The focused race run passed. A departed group clears the signal error, and a
surviving group still returns it at the deadline.

```json
[
  {
    "id": "signal-error-exit",
    "attempt": 1,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "6aa15ba5f8474163785b90c2f7e9b6748b5d36ec69b3aea95c0e2183b3ce9771",
    "observed": "Departed group returned no error. Surviving group returned EPERM at the deadline.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/mcp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/mcp.log": "4dd626a5eda406a0aa38986d8da862ac417ffbfb32b75439c57cddf7d29ba598"
    }
  }
]
```
