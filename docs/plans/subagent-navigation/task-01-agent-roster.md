---
id: "01-agent-roster"
specification_version: 1
title: "Agent roster read model"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-003
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.4
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 01: Agent roster read model

## Summary

Expose one session-scoped list of agents and a paged read of one agent's messages, built from launches Kandev already stores. Publish a live event when a launch changes. No UI changes.

## In scope

- Both HTTP reads and the `session.subagent.updated` event in the design.
- Result preview, details flag and source message through the existing tool-call index.
- `ChildSessionID` on ACP v2 `projectSubagent` payloads.

## Out of scope

- State derivation, which belongs to the web client in task 02.
- New columns, indexes or migrations.
- ACP v1 standard intake.

## Acceptance

- The list returns an old running launch and its messages even when newer chat history hides them.
- Another workspace's user and a call ID from another session both get the existing not-found or denied response.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/task/service/subagent_context.go",
  "apps/backend/internal/task/service/subagent_runs.go",
  "apps/backend/internal/task/service/subagent_runs_test.go",
  "apps/backend/internal/task/repository/interface.go",
  "apps/backend/internal/task/repository/sqlite/message.go",
  "apps/backend/internal/task/service/subagent_context_test.go",
  "apps/backend/internal/task/repository/sqlite/subagent_messages.go",
  "apps/backend/internal/task/repository/sqlite/subagent_messages_test.go",
  "apps/backend/internal/task/handlers/task_handlers.go",
  "apps/backend/internal/task/handlers/subagent_handlers.go",
  "apps/backend/internal/task/handlers/subagent_handlers_test.go",
  "apps/backend/internal/events/types.go",
  "apps/backend/pkg/websocket/actions.go",
  "apps/backend/internal/gateway/websocket/session_notifications.go",
  "apps/backend/internal/gateway/websocket/session_notifications_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go",
  "apps/backend/internal/task/service/service_events.go"
 ],
 "scenarios": [
  {
   "id": "roster-list",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.4"
   ],
   "setup": "store settled, running, nested and reused-ID launches with 101 settled rows",
   "action": "read the list, then record another update",
   "expected": "each launch appears once, the running launch is present, metadata stays absent when unreported, and one session event carries the changed row",
   "check": "TestSubagentRuns in service, handler and gateway packages",
   "surfaces": [],
   "risk": "high",
   "cadence": "early",
   "owner": "01-agent-roster"
  },
  {
   "id": "roster-messages",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.2"
   ],
   "setup": "one child with three pages of messages among unrelated session messages and one externally stored payload",
   "action": "page to the start; request the call from another session",
   "expected": "only direct children return in order with full payloads; the other session is refused",
   "check": "TestSubagentMessages in repository and handler packages",
   "surfaces": [],
   "owner": "01-agent-roster"
  },
  {
   "id": "roster-v2-identity",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.3"
   ],
   "setup": "ACP v2 child without a launch reference",
   "action": "project running, idle and running again",
   "expected": "payload carries the child session ID that the workload uses",
   "check": "TestProjectSubagentChildSessionID in acpv2",
   "surfaces": [],
   "owner": "01-agent-roster"
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && unset "${!KANDEV_FEATURES_@}" && go test -trimpath -run "SubagentRun|SubagentMessages|SubagentContext|ProjectSubagent|SessionSubagent" ./internal/task/... ./internal/gateway/websocket ./internal/agentctl/server/adapter/transport/acpv2)
```

## Files likely touched

- `apps/backend/internal/task/service/subagent_context.go`
- `apps/backend/internal/task/service/subagent_runs.go`
- `apps/backend/internal/task/service/subagent_runs_test.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/message.go`
- `apps/backend/internal/task/service/subagent_context_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages_test.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/subagent_handlers.go`
- `apps/backend/internal/task/handlers/subagent_handlers_test.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/gateway/websocket/session_notifications.go`
- `apps/backend/internal/gateway/websocket/session_notifications_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go`
- `apps/backend/internal/task/service/service_events.go`

## Dependencies

None

## Risks

- Most likely consequential failure: reading another session's child messages. The cross-session case covers it.
- Reused tool call IDs across executions can duplicate an agent. The list keeps the latest observation.

## Parallelism

`parallel-safe` with 05

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "roster-list",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "c735d73ef0a2b82797d779993e67a1df43a7b29293b07893533224b35a1dbfb9",
    "observed": "TestSubagentRuns passed in the service, handler and gateway packages, including the bounded list, reused IDs, waiting state and one event per changed row.",
    "evidence": [
      ".kandev/proof/subnav-go-service.txt",
      ".kandev/proof/subnav-go-roster.txt",
      ".kandev/proof/subnav-go-lint.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-go-service.txt": "ca80619b1a9794ab18d2df5ad92d7fa668e8a35495e1f3d7f5e45321b9f0bab8",
      ".kandev/proof/subnav-go-roster.txt": "30274d1cd527f2611c03034fa10a09e4ab3a82abf21d493e8a4c153b5ee4ce12",
      ".kandev/proof/subnav-go-lint.txt": "8193d329eeeff42252e93e04e792de7c42179f875ca15cc540f44187a0026027"
    },
    "verdict": "pass"
  },
  {
    "id": "roster-messages",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "c735d73ef0a2b82797d779993e67a1df43a7b29293b07893533224b35a1dbfb9",
    "observed": "TestSubagentMessages passed in repository and handler packages. Paging, payload loading and refusal of another session's call were covered.",
    "evidence": [
      ".kandev/proof/subnav-go-roster.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-go-roster.txt": "30274d1cd527f2611c03034fa10a09e4ab3a82abf21d493e8a4c153b5ee4ce12"
    },
    "verdict": "pass"
  },
  {
    "id": "roster-v2-identity",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "c735d73ef0a2b82797d779993e67a1df43a7b29293b07893533224b35a1dbfb9",
    "observed": "The ACP v2 child session ID test passed for running, idle and running again.",
    "evidence": [
      ".kandev/proof/subnav-go-roster.txt",
      ".kandev/proof/subnav-go-providers.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-go-roster.txt": "30274d1cd527f2611c03034fa10a09e4ab3a82abf21d493e8a4c153b5ee4ce12",
      ".kandev/proof/subnav-go-providers.txt": "a0c3b57616288d7e1b49479d54e1dd6d14e1385db4f8bbc1ba13a4deb86b017e"
    },
    "verdict": "pass"
  }
]
```
