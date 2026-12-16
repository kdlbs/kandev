---
id: "01-profile-midturn-failover"
title: "Dynamic profile opt-in mid-turn provider failover"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.2
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Task 01: Dynamic profile opt-in mid-turn provider failover

## Summary

Add `midturn_failover_enabled` to the dynamic agent profile document, default
off. When it is on for the profile that drives a task route, a classified provider-capacity failure of a current dynamic task attempt
that already produced output or effects performs one automatic Try next per
failed route generation through the existing route-action transaction.

## In scope

- `DynamicAgentProfile` model, `dynamic_agent_profiles` SQLite column and
  migration, the versioned create/update/read, the profile DTO (an omitted
  update keeps the stored value), and `ProfileExecutionResolver.MidTurnFailoverEnabled`.
- `dynamic_midturn_failover.go`: qualifying codes, current-attempt fence,
  per-generation and per-execution claim, repeated-failure stop, chain reset on
  turn completion, and the detached worker that reuses the route-action lock
  and settled-turn check.
- `RouteActionRequest.Automatic`, the resolver's `auto_try_next` action with
  the `auto_provider_failover` reason, and the automatic launch origin.
- Dynamic profile editor toggle, shown while dynamic agent routing is enabled,
  with `agents` locale copy for every shipped locale.

## Out of scope

New provider classification, candidate order or circuit changes, a new runtime
flag, Office routing, utility invocations, and durable chain persistence.

## Acceptance

1. With the setting off, or the profile deleted, a mid-turn classified rate
   limit keeps manual recovery.
2. With the setting on, the same failure submits exactly one automatic
   `try_next` for the failed generation, and the successor's continuation is the
   bounded durable package.
3. A repeated same-code failure on a candidate already tried in the chain, an
   exhausted candidate list, a stale generation, a superseded execution, another
   prompt generation, unknown evidence, or a duplicate delivery does not advance
   the route.
4. Unclassified, user, runtime, transport, credential, and account-restriction
   failures keep their existing behavior.
5. The setting defaults off, round-trips through storage and the profile API,
   an omitted update keeps the saved value, and a stale version cannot change it.

## Verification

- `go test ./internal/orchestrator/ -run "MidTurn|ApplyAutomaticRouteAction"`
- `go test ./internal/agent/runtime/ -run "AutoTryNext|MidTurnFailoverEnabled"`
- `go test ./internal/backendapp/ -run ResolverRouteAction`
- `go test ./internal/agent/settings/controller/ -run DynamicProfileMidTurnFailover`
- `vitest` for `dynamic-agent-profile-editor-state.test.ts`
- Playwright `e2e/tests/settings/dynamic-profile-midturn-failover.spec.ts`
- `validateCoverage` returns `covered` for the changed paths and this package.

## Files likely touched

- `apps/backend/internal/orchestrator/dynamic_midturn_failover.go` (new)
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/agent/runtime/dynamic_resolver.go`
- `apps/backend/internal/backendapp/dynamic_routing.go`
- `apps/backend/internal/agent/settings/` dynamic profile model, store, DTO, and
  controller
- `apps/web/components/settings/dynamic-agent-profile-editor*.ts(x)`
- `apps/web/lib/api/domains/agent-profile-normalize.ts`
- `apps/web/src/locales/*/agents.json`
- `docs/specs/agents/requirements/dynamic-agent-routing.md`
- `docs/specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md`
- `docs/specs/agents/system-design/dynamic-agent-routing-02.md`

## Dependencies

None. The manual Try next transaction and continuation package already exist.

## Inputs

- [Owning requirement](../../specs/agents/requirements/dynamic-agent-routing.md)
- [Safety contract](../../specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md)
- [Owning design](../../specs/agents/system-design/dynamic-agent-routing-02.md)
- [Plan](plan.md)

## Risks

An automatic handoff after effects can repeat work; the successor must inspect
durable state first, and the setting is off by default. The chain is
process-local and is forgotten on restart.

## Parallelism

`sequential`
