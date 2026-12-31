---
id: "06-logical-session-integration"
title: "Logical session integration"
status: in_progress
wave: 6
depends_on: ["05-acp-conductor"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.11
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.12
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.14
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.15
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.16
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.18
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.23
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.30
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 06: Logical session integration

- **Acceptance:** Route task/workflow launches through the resolver, keep one
  logical task session, persist concrete execution and route generation on each
  turn, emit generation-fenced structured route/capability events, and add the
  `session.route_action` request with expected-generation conflict handling.
- **Files likely touched:** `apps/backend/internal/orchestrator/{session_launch,task_operations,event_handlers_streaming,workflow_session_config}*.go`,
  `apps/backend/internal/task/{models,dto,repository/sqlite,service}/**`,
  `apps/backend/internal/gateway/websocket/*`.
- **Dependencies:** Task 05.
- **Parallelism:** sequential.
- **Inputs:** Spec Transparent profile execution, Route and capability events,
  API surface, and route-action scenarios, Task 05, existing WebSocket session
  request and access-control patterns.
- **Output contract:** Report the request and event contracts, authorization and
  conflict behavior, files changed, exact commands and results, blockers,
  risks, and synchronized task and plan status.
- **Verification:** `cd apps/backend && go test -tags fts5 ./internal/orchestrator/... ./internal/task/... ./internal/gateway/websocket/...`
- **Risks:** Existing concrete sessions and session subscriptions must retain their current behavior.

## Results

In progress. The logical-session integration itself is implemented:
task/workflow launches route through the resolver, turns carry concrete
execution and route generation, named `session.route_changing`,
`route_changed`, `capabilities_replaced`, `route_waiting`, and `route_pending`
events are generation-fenced and broadcast by the gateway, durable route rows
are exposed at `GET /api/v1/task-sessions/:id/route-events`, and the
`session.route_action` WebSocket request returns authoritative conflict state
on stale expected generations.

Completion is blocked by its declared dependency on order 05, which remains
open for conductor-owned stop/resume/subscription/restart lifecycle. Order 04
is also still open. This order returns to in_progress until those upstream
contracts close; no own acceptance gap is claimed closed while the dependency
is unresolved.

Verification:

- `go test -tags fts5 ./internal/orchestrator ./internal/task/handlers ./internal/events ./internal/gateway/websocket -count=1`
- `go test -tags fts5 ./internal/orchestrator -run 'TestPublishSessionRouteEvent|TestPublishCapabilitiesReplaced' -count=1`
- `pnpm --dir apps/web test -- --run lib/ws/handlers/session-routes.test.ts` (4 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing tests/task/dynamic-agent-routing.spec.ts` (2 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile tests/task/mobile-dynamic-agent-routing.spec.ts` (1 passed)
