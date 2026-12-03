---
created: 2026-12-03
status: implemented
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MCP-001
  - REQ-INTEGRATIONS-EXTERNAL-MCP-003
  - REQ-INTEGRATIONS-EXTERNAL-MCP-004
system_design:
  - ../../specs/integrations/system-design/external-mcp-task-conversation.md
legacy_specs: []
---

# External MCP follow-up and session control fix plan

## Overview

An external client can start a task and read its history. It needs a way to
continue that conversation and stop or interrupt an active turn. Deliver
follow-up and acceptance readback first. Then add turn control to the same
authorized session path. [Issue #4526](https://github.com/kdlbs/kandev/issues/4526)

## Root cause and evidence

- `internal/mcp/server/builtin_registration.go` assembles an external Core
  catalog. `internal/mcp/server/core_registration.go` limits the Core task
  execution group to `SurfaceKanbanTask`. There is no external user write for
  session messages or turn cancellation.
- `handleMessageTask` requires a sender task and uses peer message semantics.
  `handleStopTask` checks parent authority and stops a child task's sessions.
  Publishing either peer action to the external catalog would mismatch the
  user's identity and the requested target.
- On `11810c2cc340`, a temporary Go overlay exercised the real `/mcp`
  `tools/list` handler. It found transcript and session discovery and confirmed
  the missing send, status, and stop features. Extend
  `TestExternalMCP_ToolsListOverHTTP` with assertions for the new tool names.
- The contributor's patch demonstrates an idle Send/Resume approach. The
  contributor reports runtime use on v0.104.0 and source-level validation for
  v0.106.0. The draft uses the current queue admission receipt to cover both
  ready and busy sessions. [Contributor patch](https://github.com/kdlbs/kandev/issues/4526#issuecomment-7375006599)

## Scope

- Plain-text user follow-up, admission readback, and cursor polling on an
  existing session. The session can belong to a task created through MCP or UI.
- Stop one observed active turn or send a follow-up that interrupts that turn.
- Existing authenticated MCP transports and the auth-disabled single-user mode.
- Public setup, example, error, and retry guidance in `docs/public/automation-and-mcp.md`.

Out of scope are attachments, push transcript streaming, task-wide stop,
external client labels, package selection changes, and rendered controls.

## Technical approach

Add external-only tools in `internal/mcp/server`. Route their dedicated
`mcp.*` actions through `internal/mcp/handlers`. Reuse task prompt and control
authorization. Use the existing exact queue identity and durable admission
receipt. The same receipt covers idle and busy sends and survives a lost HTTP
response. Queue dispatch records the message in the normal user transcript.

Use the existing same-session queue dispatch and Send Now claim. Default send
may offer an idle session's new entry for ordinary bounded dispatch. Interrupt
checks the observed turn, then attempts replacement with its exact accepted entry.
Stop uses `CancelAuthorizedTurn`. The external conversation read exposes the
turn observation needed by these two operations.

| Transport or caller | Expected behavior | Evidence |
| --- | --- | --- |
| Streamable HTTP and SSE with a valid user identity | Current prompt or control scope and exact session identity apply per call | Public-route continuation and turn-control integration tests |
| Authentication disabled | The existing synthetic operator uses the same session and retry checks | Public-route single-user case |
| Viewer, unrelated workspace, or mismatched session | Reject before queue admission, transcript lookup for status, or turn cancellation | Authorization cases in both integration journeys |
| Agentctl package, automation, coordinator, or raw WebSocket | External actions require the external transport grant | Catalog and backend dispatch tests |
| Runtime without an active turn or with a pending barrier | Return a conflict for a stale stop. Retain admitted follow-ups for normal queue processing. | Orchestrator stale-turn and deferred dispatch tests |

## Tests

| Criteria | Test evidence |
| --- | --- |
| `AC-INTEGRATIONS-EXTERNAL-MCP-001.5`, `AC-INTEGRATIONS-EXTERNAL-MCP-003.1`, `AC-INTEGRATIONS-EXTERNAL-MCP-003.7`, `AC-INTEGRATIONS-EXTERNAL-MCP-004.5` | `external_integration_test.go` `TestExternalMCP_ToolsListOverHTTP` and `server_test.go` `TestServerModeExternal_RegistersCorrectTools` |
| `AC-INTEGRATIONS-EXTERNAL-MCP-003.2`, `AC-INTEGRATIONS-EXTERNAL-MCP-003.3` | `external_mcp_task_messages_test.go` `TestExternalMCPTaskMessages_Continuation` and `external_user_follow_up_test.go` `TestExternalUserFollowUp_AdmissionAndDispatch` |
| `AC-INTEGRATIONS-EXTERNAL-MCP-003.4`, `AC-INTEGRATIONS-EXTERNAL-MCP-003.5` | `external_user_follow_up_test.go` `TestExternalUserFollowUp_ConcurrentReplay` and `external_queue_receipt_test.go` `TestExternalQueueReceipt_SurvivesRestart` |
| `AC-INTEGRATIONS-EXTERNAL-MCP-003.6` | `external_mcp_task_messages_test.go` `TestExternalMCPTaskMessages_Authorization` and `external_queue_receipt_test.go` `TestExternalQueueReceipt_ScopesOwnerAndIncarnation` |
| `AC-INTEGRATIONS-EXTERNAL-MCP-004.1` through `AC-INTEGRATIONS-EXTERNAL-MCP-004.5` | `external_mcp_task_messages_test.go` `TestExternalMCPTaskControl_ObservedTurn` and `TestExternalMCPTaskControl_Authorization`, plus `external_user_follow_up_test.go` `TestExternalUserTurnControl_ExactReplacement` |

The external route tests use the real MCP transport, dispatcher, and task
service while replacing only the orchestrator session-control boundary. The
orchestrator tests use the real queue, transcript creator, and a deterministic
agent fixture to cover admission, dispatch, interrupt, and cancellation. The
work orders give exact test commands. There is no rendered UI change.

## Work orders

- [x] [Task 01 — Send and confirm a follow-up](task-01-send-follow-up.md)
- [x] [Task 02 — Stop or interrupt an observed turn](task-02-control-active-turn.md)

## Verification results

- `TestExternalMCP_ToolsListOverHTTP` passed with a temporary overlay that
  checked the current discovery and transcript tools and confirmed the gap.
- The same test failed as expected with positive assertions for
  `send_task_message_kandev`, `get_task_message_status_kandev`, and
  `stop_task_session_kandev`. Both probes used `go test -trimpath -tags fts5`
  against `./internal/mcp/server`.
- Six existing queue and cancellation tests passed. They cover idle and paused
  queue behavior, receipt persistence and concurrent replay, and cancellation
  of an observed turn while protecting its successor.
- Specification catalog, specification lint, and local PR documentation
  coverage checks passed.
- Review remediation passed:
  - Interrupt dispatch carries the accepted entry snapshot through the guarded
    cancellation claim and uses the prompt-activity-fenced turn cancellation;
    queue edits and runtime turnover defer without cancelling.
  - Live clarification and provider-permission ownership defer the interrupt.
  - Idle dispatch reuses the initial-brief, reserved FIFO, WIP, dynamic-route,
    fixed-profile, and recovery readiness gates before claiming.
  - Fresh sends enforce the session-state predicate after replay resolution
    inside the admission transaction and again at the dispatch boundary.
  - Conversation reads use one turn-window snapshot; `include_active_turn` and
    `session_incarnation_id` are external-surface projections.
  - Browser Send Now keeps its explicit capacity override; only external
    dispatch claims use bounded message-turn capacity.
  - Receipt polling is a read-only projection with no session lock write or
    prompt decode.
  - The combined send tool advertises its destructive interrupt capability.
- Implementation checks passed:
  - `go test -trimpath -tags fts5 ./internal/mcp/server`
  - `go test -trimpath -tags fts5 ./internal/orchestrator/messagequeue`
  - `go test -trimpath -tags fts5 ./internal/orchestrator/handlers`
  - `go test -trimpath -tags fts5 ./internal/orchestrator`
  - `go test -trimpath -race -tags fts5 ./internal/orchestrator -run '^TestExternal(UserFollowUp|UserTurnControl)'`
  - `go test -trimpath -tags fts5 ./internal/backendapp -run '^$'`
  - `bash scripts/lint-go-changed` on every changed Go file
  - `node scripts/validate-public-docs.mjs`
  - `python3 scripts/list-docs.py validate` and
    `python3 scripts/lint-spec-files.py --all`

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/orchestrator/messagequeue -run '^(TestExternalUserFollowUp_(AdmissionAndDispatch|ConcurrentReplay)|TestExternalQueueReceipt_(SurvivesRestart|ConcurrentReplay|ScopesOwnerAndIncarnation)|TestExternalUserTurnControl_(ExactReplacement|StaleTurnDoesNotCancelSuccessor))$' -count=1)
```

## Risks

- A transport acknowledgement can arrive before provider delivery. The status
  tool reports admission. The transcript reports subsequent messages.
- Idle dispatch needs a no-active-turn guard and the original queue entry.
  Otherwise a competing client can start a turn or edit the pending entry first.
- Stop and interrupt depend on a current turn observation. A stale observation
  must leave the successor alone, even when the previous response was lost.
