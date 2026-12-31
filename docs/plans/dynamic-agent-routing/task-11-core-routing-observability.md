---
id: "11-core-routing-observability"
title: "Core routing observability"
status: in_progress
wave: 9
depends_on: ["04-core-route-engine", "06-logical-session-integration", "10-office-routing-handoff"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.19
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.20
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.21
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 11: Core routing observability

- **Acceptance:** Publish structured logs and expvars for decisions, retries,
  fallback, waiting, circuits, probes, continuation, restart, stale events, and
  utility outcomes. Preserve `routing_route_attempts_total` and
  `routing_fallback_total`. Replace provider degraded/recovered and parked-run
  metrics with resource-circuit opened/closed and waiting-session metrics.
- **Files likely touched:** `apps/backend/internal/agent/runtime/dynamic/*metrics*.go`,
  `apps/backend/internal/office/scheduler/{routing_metrics,metrics_vars}.go`,
  `AGENTS.md`, `apps/backend/AGENTS.md`.
- **Dependencies:** Tasks 04, 06, and 10.
- **Parallelism:** sequential.
- **Inputs:** Spec Observability, plan Observability migration, Tasks 04, 06,
  and 10, current Office metric variables, structured logs, and root
  observability guidance.
- **Output contract:** Report every preserved, retired, and replacement metric
  and log event, safe labels, files changed, exact commands and results,
  blockers, risks, and synchronized task and plan status.
- **Verification:** `cd apps/backend && go test -tags fts5 ./internal/agent/runtime/dynamic/... ./internal/office/scheduler/...`
- **Risks:** Labels must exclude prompts, credentials, raw account IDs, and unbounded profile names.

## Results

In progress. Shared expvar and structured `routing.metric.*` counters now live
in `internal/agent/runtime/dynamic/metrics.go`. Route attempts/fallback keep
their names, resource circuits use opened/closed, waiting sessions replace
parked-run counts, and probes, decisions, retries, continuation, stale events,
and utility outcomes have bounded labels. Office scheduler helpers forward to
the shared package and retired provider-degraded/recovered and parked-run
expvars are no longer published.

Restart reconciliation now has production callers in orchestrator startup
paths (`pending_wait_restored`, `orphaned_starting`,
`stranded_starting_activated`, `failed_route_retry_restored`, and
`failed_route_retry_expired`) with a focused metrics test. The order remains
in_progress only because its declared dependencies orders 06 and 10 are open.

Verification:

- `go test -tags fts5 ./internal/agent/runtime/dynamic ./internal/office/scheduler ./internal/utility/... -count=1`
- `go test -tags fts5 ./internal/agent/runtime/... ./internal/utility/... ./internal/plugins/... -count=1`
- `go test -timeout 30m ./...` (passed on the final tree)
- `golangci-lint run --build-tags fts5 --new-from-rev=HEAD ./...` (0 issues on the final tree)
