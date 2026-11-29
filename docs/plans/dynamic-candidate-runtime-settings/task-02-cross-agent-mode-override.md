---
id: "02-cross-agent-mode-override"
title: "Drop a mode override chosen for another agent on a switch"
status: done
wave: 2
depends_on:
  - "01-candidate-runtime-reset"
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.18
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
---

# Task 02: Drop a mode override chosen for another agent on a switch

## Summary

An explicit `runtime_config_overrides` mode outranks `session_mode` when a
launch resolves its permission mode, and Task 01 keeps it across a candidate
switch. A mode chosen while one agent ran (for example OpenCode `build`) is
then requested from a candidate that runs a different agent (for example
Codex), which does not advertise it, and the launch fails before its first
prompt. Drop only the override's mode when the switch changes the agent.

## In scope

- `orchestrator/dynamic_runtime_config.go`: the candidate reset compares the
  previous and next candidates' agents and drops the override mode when they
  differ or an agent cannot be read.
- `PersistDynamicCandidateSwitch` and the manual route action persister receive
  the previous candidate profile.
- `ProfileExecutionResolver.ProfileAgentID` reads a concrete profile's agent.

## Out of scope

Mapping modes between agents, model and config option overrides, same-agent
switches, and repair of sessions that already failed.

## Acceptance

1. A switch to a candidate that runs a different agent removes the override
   mode, keeps the override model and config options, and leaves no persisted
   mode, so the candidate profile's mode applies.
2. The current workflow step's declared mode is restored after such a switch.
3. A switch between candidates of the same agent keeps the override mode.
4. A candidate whose agent cannot be read is treated as a different agent.
5. An override left empty after its mode is dropped is removed.

## Verification

- `apps/backend/internal/orchestrator/dynamic_candidate_mode_override_test.go`
  covers acceptance 1-5. Acceptance 1, 2, 4, and 5 fail without the change.
- `TestProfileAgentIDReturnsConcreteProfileAgent` covers the resolver lookup.

## Files likely touched

- `apps/backend/internal/orchestrator/dynamic_runtime_config.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/dynamic_candidate_mode_override_test.go` (new)
- `apps/backend/internal/orchestrator/dynamic_candidate_runtime_settings_test.go`
- `apps/backend/internal/agent/runtime/dynamic_resolver.go`
- `apps/backend/internal/agent/runtime/dynamic_resolver_test.go`
- `apps/backend/internal/backendapp/dynamic_routing.go`
- `apps/backend/internal/backendapp/dynamic_routing_conflict_test.go`
- `docs/specs/agents/requirements/dynamic-agent-routing.md`
- `docs/specs/agents/system-design/dynamic-agent-routing-01.md`

## Dependencies

Task 01.

## Inputs

- [Owning requirement](../../specs/agents/requirements/dynamic-agent-routing.md)
- [Owning design](../../specs/agents/system-design/dynamic-agent-routing-01.md)
- [Plan](plan.md)

## Risks

A user who chose a mode for one agent loses that choice when the route moves to
a different agent; the candidate profile's mode applies instead.

## Parallelism

`sequential`
