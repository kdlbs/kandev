---
id: "01-accept-cursor-todos"
specification_version: 1
title: "Accept Cursor todo reports"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CURSOR-TODOS-001
acceptance_criteria:
  - AC-AGENTS-CURSOR-TODOS-001.1
  - AC-AGENTS-CURSOR-TODOS-001.2
  - AC-AGENTS-CURSOR-TODOS-001.3
  - AC-AGENTS-CURSOR-TODOS-001.4
  - AC-AGENTS-CURSOR-TODOS-001.5
  - AC-AGENTS-CURSOR-TODOS-001.6
  - AC-AGENTS-CURSOR-TODOS-001.7
system_design:
  - ../../specs/agents/system-design/cursor-todos.md
---

# Task 01: Accept Cursor todo reports

## Summary

Accept `cursor/update_todos`, keep the merged list for each session, and emit it as
the existing plan event so the chip, transcript card and Todos panel receive it.

## In scope

- Client allowlist, param parsing, full and partial updates, and status preservation.
- Seeding the list from replayed `updateTodos` tool calls without emitting an event.
- Clearing the list when the session is reset or changed, but not at prompt end.

## Out of scope

- Web changes, other vendor methods, and transcript tool rows.

## Acceptance

- The captured three-request sequence ends with Alpha completed, Beta in progress and Gamma cancelled.
- No todo request returns an error, and unknown methods still do.
- The event is sent after the adapter lock is released.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_todos_test.go", "apps/backend/internal/agentctl/server/acp/client.go", "apps/backend/internal/agentctl/server/acp/client_test.go", "apps/backend/internal/agentctl/types/streams/agent.go", "docs/specs/agents/README.md", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go"], "scenarios": [{"id": "full-and-merge", "ac": ["AC-AGENTS-CURSOR-TODOS-001.1", "AC-AGENTS-CURSOR-TODOS-001.2", "AC-AGENTS-CURSOR-TODOS-001.4"], "owner": "01-accept-cursor-todos", "setup": "adapter with an active session", "action": "send the captured full update, then two merge updates through HandleExtensionMethod", "expected": "each request succeeds; plan events hold the full ordered list including the cancelled item", "check": "go test TestCursorTodos", "surfaces": []}, {"id": "malformed", "ac": ["AC-AGENTS-CURSOR-TODOS-001.3", "AC-AGENTS-CURSOR-TODOS-001.7"], "owner": "01-accept-cursor-todos", "setup": "session with a known list", "action": "send malformed params, items without IDs, and an unknown vendor method", "expected": "known method succeeds with no event and no list change; unknown method returns -32601", "check": "go test TestCursorTodos and TestHandleExtensionMethod", "surfaces": []}, {"id": "resume", "ac": ["AC-AGENTS-CURSOR-TODOS-001.5", "AC-AGENTS-CURSOR-TODOS-001.6"], "owner": "01-accept-cursor-todos", "setup": "session load with replayed updateTodos calls, and a session without replay", "action": "finish loading, then send a merge update", "expected": "replay emits no plan event; the merge applies to replayed items, or yields only its own items without replay", "check": "go test TestCursorTodos", "surfaces": []}]}
```

## Verification

Write the regression first and confirm that it fails for the expected reason.
The most consequential failure is a partial update that replaces the whole list. The
merge case exposes it.

```bash
cd apps/backend && go test -trimpath -run 'TestCursorTodos|TestHandleExtensionMethod|Cursor' ./internal/agentctl/server/acp ./internal/agentctl/server/adapter/transport/acp
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_todos_test.go`
- `apps/backend/internal/agentctl/server/acp/client.go`
- `apps/backend/internal/agentctl/server/acp/client_test.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`

## Dependencies

None.

## Risks

- Sending the event while holding the adapter lock would deadlock.

## Parallelism

`parallel-safe`

## Inputs

- [Cursor todos design](../../specs/agents/system-design/cursor-todos.md).
- `handleCursorTask` and `emitReplayPlan` as existing patterns.

## Results

PR review follow-up: reports during a session load are ignored, a failed load keeps the earlier list, and publication follows merge order. Regressions failed first. `TestEnqueueACPUpdateReleasedOnClose` also hung once under load and was skipped with `ReleasedOnClose`; it passed alone three times.

Review follow-up: an empty full report now clears the list, and a report with a non-boolean merge, a missing array, or an invalid item changes nothing. Both regressions failed first.

The transport package tests that expect a send to be released on adapter close or shutdown hang on the base commit and were skipped with `-skip "Shutdown|AdapterClose"`.

Red: `TestHandleExtensionMethod` returned `-32601` and the four `TestCursorTodos` cases
emitted no event before the change. Green: all pass with `-race`, including
`TestCursorTodosRequestOverConnection`, which was added after the change to cover the
connection wiring. A throwaway run of the installed `cursor-agent acp` through the adapter
on 2026-12-27 emitted three plan events for the create, advance and cancel sequence, with
Gamma cancelled in the last one. Changed-file Go lint reported 0 issues.

```json
[
 {
  "id": "full-and-merge",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4ce3595284bac9ec91a1e159c53e97a846d694b0b5e29335d2855995a68b4bf8",
  "observed": "Full list replaced; partial reports merged by ID; cancelled kept; list survived prompt end.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "88326f2d299f88357a885dd1a4b97b8c5fe5d1d6080fc0f40e787c0fffe3c816"
  }
 },
 {
  "id": "malformed",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4ce3595284bac9ec91a1e159c53e97a846d694b0b5e29335d2855995a68b4bf8",
  "observed": "Unusable params changed nothing; cursor/update_todos succeeded; foo/bar returned -32601.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "88326f2d299f88357a885dd1a4b97b8c5fe5d1d6080fc0f40e787c0fffe3c816"
  }
 },
 {
  "id": "resume",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4ce3595284bac9ec91a1e159c53e97a846d694b0b5e29335d2855995a68b4bf8",
  "observed": "Replay emitted nothing and served as the baseline; after a reset only reported items were shown.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "88326f2d299f88357a885dd1a4b97b8c5fe5d1d6080fc0f40e787c0fffe3c816"
  }
 },
 {
  "id": "full-and-merge",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "a952a584eafd5363f9c0eef5179985b472e3c53a5cdc8faa4f4d543aca6ecab4",
  "observed": "Full list replaced; partial reports merged by ID; cancelled kept; list survived prompt end. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "aaa8f616093998f43c544b876cf8c0f03dc276218cf2fef1e54c100b8b109c9b"
  },
  "resolution": "Review follow-up: an empty full report now clears the list, and a report with a non-boolean merge, a missing array, or an invalid item changes nothing. Both regressions failed first."
 },
 {
  "id": "malformed",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "a952a584eafd5363f9c0eef5179985b472e3c53a5cdc8faa4f4d543aca6ecab4",
  "observed": "Unusable params changed nothing; cursor/update_todos succeeded; foo/bar returned -32601. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "aaa8f616093998f43c544b876cf8c0f03dc276218cf2fef1e54c100b8b109c9b"
  },
  "resolution": "Review follow-up: an empty full report now clears the list, and a report with a non-boolean merge, a missing array, or an invalid item changes nothing. Both regressions failed first."
 },
 {
  "id": "resume",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "a952a584eafd5363f9c0eef5179985b472e3c53a5cdc8faa4f4d543aca6ecab4",
  "observed": "Replay emitted nothing and served as the baseline; after a reset only reported items were shown. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "aaa8f616093998f43c544b876cf8c0f03dc276218cf2fef1e54c100b8b109c9b"
  },
  "resolution": "Review follow-up: an empty full report now clears the list, and a report with a non-boolean merge, a missing array, or an invalid item changes nothing. Both regressions failed first."
 },
 {
  "id": "full-and-merge",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "6a049230a4210288f8d0d1c0609e250609d928fb80bf656dde77a07837675942",
  "observed": "Full list replaced; partial reports merged by ID; cancelled kept; list survived prompt end. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "bdc247ae199c090ec946a48a180b2e5fc011de5a062d41bacc442f09ba320b59"
  },
  "resolution": "PR review follow-up: reports during a session load are ignored, a failed load keeps the earlier list, and publication follows merge order. Regressions failed first. `TestEnqueueACPUpdateReleasedOnClose` also hung once under load and was skipped with `ReleasedOnClose`; it passed alone three times."
 },
 {
  "id": "malformed",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "6a049230a4210288f8d0d1c0609e250609d928fb80bf656dde77a07837675942",
  "observed": "Unusable params changed nothing; cursor/update_todos succeeded; foo/bar returned -32601. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "bdc247ae199c090ec946a48a180b2e5fc011de5a062d41bacc442f09ba320b59"
  },
  "resolution": "PR review follow-up: reports during a session load are ignored, a failed load keeps the earlier list, and publication follows merge order. Regressions failed first. `TestEnqueueACPUpdateReleasedOnClose` also hung once under load and was skipped with `ReleasedOnClose`; it passed alone three times."
 },
 {
  "id": "resume",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "6a049230a4210288f8d0d1c0609e250609d928fb80bf656dde77a07837675942",
  "observed": "Replay emitted nothing and served as the baseline; after a reset only reported items were shown. Re-verified after the review follow-up with the transport and client tests under -race.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/go.log": "bdc247ae199c090ec946a48a180b2e5fc011de5a062d41bacc442f09ba320b59"
  },
  "resolution": "PR review follow-up: reports during a session load are ignored, a failed load keeps the earlier list, and publication follows merge order. Regressions failed first. `TestEnqueueACPUpdateReleasedOnClose` also hung once under load and was skipped with `ReleasedOnClose`; it passed alone three times."
 }
]
```
