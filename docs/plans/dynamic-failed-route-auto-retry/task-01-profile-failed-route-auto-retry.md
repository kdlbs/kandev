---
id: "01-profile-failed-route-auto-retry"
title: "Dynamic profile opt-in automatic failed-route retry"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.3
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.4
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Task 01: Dynamic profile opt-in automatic failed-route retry

## Summary

Add `failed_route_auto_retry_enabled` (default off) and
`failed_route_auto_retry_max` (1 to 3, default 1) to the dynamic agent profile
document. When the setting is on for the profile that drives a task route, a provider-capacity failure that leaves a dynamic task route
in `action_required` or `waiting` without an eligible candidate schedules one
automatic Retry through the existing route-action transaction.

## In scope

- `DynamicAgentProfile` model, `dynamic_agent_profiles` SQLite columns and
  migrations, validation, the versioned create/update/read and profile DTO (an
  omitted update keeps the stored values), and
  `ProfileExecutionResolver.FailedRouteAutoRetryLimit`.
- `dynamic/failed_route_retry.go`: the durable chain in the route policy state,
  due-time rule, per-generation schedule, consumption, carry to new
  generations, and reset.
- `dynamic_failed_route_retry.go`: the failure and mid-turn hooks, the shared
  recovery timer, restart re-arm, admission, and the chain reset on a completed
  turn.
- The resolver's `auto_retry` action with the `auto_failed_route_retry` reason,
  and Retry reselection for a candidate-less waiting or stopped route. A manual
  claim clears that generation's pending automatic retry and keeps prior
  attempt history.
- The backend profile API exposes the settings. PR #5994 delivered the
  dynamic profile editor toggle and limit with copy for every shipped locale.
  The controls appear while dynamic agent routing is enabled.

## Out of scope

FAILED sessions, automatic retry after launch failures, account-block holds,
non-capacity and unclassified codes, Office routing, utility invocations, a
new runtime flag, and a pending-retry indicator on the recovery banner.

## Acceptance

1. With the setting off, or the profile deleted, an exhausted route keeps
   manual recovery.
2. With the setting on, the failure schedules one retry due at the later of one
   minute and the earliest usable circuit expiry, and exactly one automatic
   `retry` runs at that time.
3. The limit, a repeated same-candidate same-code failure, a stale generation,
   a superseded execution, an ineligible code, a duplicate failure, and the
   setting turned off before the retry do not submit another retry.
4. A pending retry is re-armed after restart; a consumed one is not.
5. With mid-turn failover also on, its Try next runs first and the retry
   applies only after the route is waiting.
6. The settings default to off and 1, round-trip through storage and the
   profile API, keep omitted values, reject a stale version, and reject a limit
   outside 1 to 3.
7. Manual Retry clears a pending automatic schedule in the same generation
   claim, keeps the earlier attempt history, and cannot be followed by the old
   timer. Manual Retry can also reselect a candidate after Stop on a route with
   no selected candidate.

## Verification for PR #5993

Run from the repository root:

```bash
cd apps/backend
go build ./...
go test -trimpath ./internal/orchestrator/ -run 'TestFailedRouteAutoRetry|TestMidTurnFailover' -count=1
go test -trimpath ./internal/agent/runtime/dynamic/ -run 'FailedRoute|CancelPending' -count=1
go test -trimpath ./internal/agent/runtime/ -run 'AutoRetry|ScheduleFailedRouteRetry|AutoTryNext|FailedRouteAutoRetryLimit' -count=1
go test -trimpath ./internal/backendapp/ -run ResolverRouteAction -count=1
go test -trimpath ./internal/agent/settings/controller/ -run 'DynamicProfile(FailedRouteAutoRetry|MidTurnFailover)' -count=1
go test -trimpath ./internal/task/repository/sqlite/ -run ListRecoveryRouteStates -count=1
```

Results recorded 2026-12-18 on the split branches: the backend Go commands and
web unit checks passed. Scenario mapping: acceptance items 1–5 and 7 are
covered by orchestrator, dynamic, resolver, and handler tests under
`AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.3`; item 6 is covered by controller
tests under `AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.4`. PR #5994 owns the
normalization and editor tests for the UI controls.

An earlier race run on 2026-12-19 passed before the final active-turn and
generation fence. After that fence, the focused manual-retry,
stale-generation, resolver, handler, and orchestrator completion checks passed.
The specification and public documentation validators also passed.
The changed-package Go lint hook exceeded its five-minute package-loading
limit while other workspaces held the shared compiler lock, so it produced no
lint result.

PR #5993 validates the profile API and backend retry behavior. PR #5994 owns
the editor controls, locale copy, and these UI checks:

```bash
cd apps/web
node scripts/check-i18n-keys.mjs
pnpm exec vitest run components/settings/dynamic-agent-profile-editor-state.test.ts components/settings/dynamic-agent-profile-editor-save-concurrency.test.tsx lib/api/domains/agent-profile-normalize.test.ts
pnpm exec tsrs --noEmit --fast
pnpm exec playwright test e2e/tests/settings/dynamic-profile-failed-route-auto-retry.spec.ts
```

`validateCoverage` returns `covered` for the changed paths and this package on
both branches.

## Files likely touched

- `apps/backend/internal/agent/runtime/dynamic/failed_route_retry.go` (new)
- `apps/backend/internal/agent/runtime/dynamic/engine.go`, `circuit.go`, `types.go`
- `apps/backend/internal/agent/runtime/dynamic_resolver.go`
- `apps/backend/internal/agent/runtime/dynamic_resolver_failed_route_retry.go` (new)
- `apps/backend/internal/orchestrator/dynamic_failed_route_retry.go` (new)
- `apps/backend/internal/orchestrator/dynamic_policy_recovery.go`,
  `dynamic_midturn_failover.go`, `dynamic_launch.go`, `event_handlers_agent.go`
- `apps/backend/internal/backendapp/dynamic_routing.go`
- `apps/backend/internal/task/repository/sqlite/dynamic_route.go`
- `apps/backend/internal/agent/settings/` dynamic profile model, store, DTO, and
  controller
- `apps/web/components/settings/dynamic-agent-profile-editor*.ts(x)`
- `apps/web/lib/api/domains/agent-profile-normalize.ts`
- `apps/web/src/locales/*/agents.json`
- `docs/public/agents-and-profiles.md`
- `docs/specs/agents/requirements/dynamic-agent-routing.md`
- `docs/specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md`
- `docs/specs/agents/system-design/dynamic-agent-routing-02.md`
- `docs/specs/agents/requirements/dynamic-profile-route-recovery.md`
- `docs/specs/agents/system-design/dynamic-profile-route-recovery.md`

## Dependencies

The mid-turn provider failover work (automatic route actions and the dynamic
profile setting) and the existing manual Retry transaction.

## Inputs

- [Owning requirement](../../specs/agents/requirements/dynamic-agent-routing.md)
- [Safety contract](../../specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md)
- [Owning design](../../specs/agents/system-design/dynamic-agent-routing-02.md)
- [Plan](plan.md)

## Risks

An automatic retry repeats provider work; the setting is off by default and
capped. The retry is at most once across a crash.

## Parallelism

`sequential`
