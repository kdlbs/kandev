---
id: "07-utility-profile-integration"
title: "Utility profile integration"
status: in_progress
wave: 7
depends_on: ["06-logical-session-integration"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.6
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.7
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.10
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 07: Utility profile integration

- **Acceptance:** Make dynamic profiles eligible for all utility bindings, route
  calls through the shared resolver, persist logical and concrete attribution,
  and allow only pre-result classified fallback.
- **Files likely touched:** `apps/backend/internal/utility/{profilebinding,service,handlers,store}/**`,
  `apps/backend/internal/agent/hostutility/**`,
  `apps/backend/internal/plugins/host_utility*.go`.
- **Dependencies:** Task 06.
- **Parallelism:** parallel-safe with Task 09. Owned backend utility and plugin
  files do not overlap Task 09 frontend session and chat files.
- **Inputs:** Spec Use by utility agents and utility scenarios, Task 06 shared
  resolver, the existing utility profile binding and call-record contracts.
- **Output contract:** Report utility fallback boundaries and attribution,
  files changed, exact commands and results, blockers, risks, and synchronized
  task and plan status.
- **Verification:** `cd apps/backend && go test -tags fts5 ./internal/utility/... ./internal/agent/hostutility/... ./internal/plugins/...`
- **Risks:** Ambiguous partial/effectful utility attempts must fail closed rather than combine provider output.

## Results

In progress. Utility bindings retain the logical profile, persist concrete
execution attribution, route through the shared resolver, allow only
classified pre-result fallback, and fail closed on partial or ambiguous
output. Plugin Host.InvokeUtilityAgent routes through the same utility
resolver with isolated transient route identity and concrete attribution.

The order returns to in_progress because its declared dependency order 06 is
open again (and transitively depends on order 05). The required utility
fallback E2E proving one result with no task tab is still not demonstrated;
the existing utility journey only covers a successful first candidate.

Verification:

- `go test -tags fts5 ./internal/utility/... ./internal/agent/hostutility/... ./internal/plugins/... ./internal/backendapp -count=1`
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing tests/settings/dynamic-utility-profile.spec.ts` (first-candidate success only)
