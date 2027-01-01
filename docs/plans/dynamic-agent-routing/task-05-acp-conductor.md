---
id: "05-acp-conductor"
title: "ACP conductor"
status: completed
wave: 5
depends_on: ["04-core-route-engine"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.10
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.12
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.13
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.14
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.15
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.16
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.18
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.29
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.30
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 05: ACP conductor

- **Acceptance:** Add the transparent execution resolver and dynamic conductor,
  reuse ACP resume only for the owning concrete profile, create fresh sessions
  across candidates, build bounded continuation, and fence late generations.
- **Files likely touched:** `apps/backend/internal/agent/runtime/{runtime,facade}.go`,
  `apps/backend/internal/agent/runtime/dynamic/**`,
  `apps/backend/internal/agent/runtime/lifecycle/{session,event_types,events}*.go`.
- **Dependencies:** Task 04.
- **Parallelism:** sequential.
- **Inputs:** Spec One logical chat, Threshold enforcement, Failure modes, and
  Persistence guarantees, Task 04 route state and current runtime lifecycle
  launch/resume contracts.
- **Output contract:** Report downstream-session ownership, continuation bounds,
  fencing behavior, files changed, exact commands and results, blockers, risks,
  and synchronized task and plan status.
- **Verification:** `cd apps/backend && go test -tags fts5 ./internal/agent/runtime/...`
- **Risks:** A successor must never overlap an unfenced effectful predecessor or receive another provider's resume token.

## Results

Completed. The dynamic conductor now owns the production lifecycle for dynamic
sessions while concrete fixed sessions keep their existing path.

- `dynamic.Conductor` owns launch, generation-fenced stop, resume with caller
  launch options, downstream active-execution ownership, process lifecycle
  subscriptions, and startup/restart reconciliation. Stop checks durable route
  generation, active/restored execution and profile identity, releases active
  ownership on success, closes the matching subscription, and treats an
  already-absent exact execution as stopped. Resume forwards launch options
  only after generation and execution fencing.
- Orchestrator stop paths delegate dynamic session stop, predecessor teardown,
  route-action stop, and failure cleanup through the conductor. Failure cleanup
  releases conductor ownership for the exact failed execution so a later route
  action or workspace execution is not fenced by a predecessor already removed.
- `dynamicTaskDownstream` implements durable execution loading, exact
  execution-scoped stop, and lifecycle notification subscription. The
  orchestrator wires process lifecycle events to conductor-owned route
  transitions and startup reconciliation restores pending/retry/starting routes.
- Regression coverage includes conductor stop/resume/lifecycle/restart tests,
  orchestrator stop ownership/cleanup tests, and desktop/phone route recovery
  E2E including the stale successor-stop case.

Verification:

- `go test -tags fts5 ./internal/agent/runtime/dynamic -run 'TestConductor' -count=1` (passed)
- `go test -tags fts5 ./internal/office/... ./internal/agent/runtime/... ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/watcher -count=1` (passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing` (11 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile` (2 passed)
