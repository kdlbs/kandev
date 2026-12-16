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
prompt. Drop only the override's mode when the switch changes the agent. A
delayed settings request from the old route must also fail its persistence
check, so it cannot restore the mode after the switch.

## In scope

- `orchestrator/dynamic_runtime_config.go`: the candidate reset compares the
  previous and next candidates' agents and drops the override mode when they
  differ or an agent cannot be read.
- `PersistDynamicCandidateSwitch` and the manual route action persister receive
  the previous candidate profile.
- `ProfileExecutionResolver.ProfileAgentID` reads a concrete profile's agent.
- `ProcessHandlers` captures the concrete profile and route generation before
  applying live mode, model, and ACP option changes.
- The task service merges each setting into the latest metadata and persists it
  only while that route owner and session revision still match.
- Mode metadata and the explicit mode override are saved atomically.

## Out of scope

Mapping modes, models, or config option values between agents, same-agent
switch behavior, and repair of sessions that already failed.

## Acceptance

1. A switch to a different agent drops the override and previous session mode,
   keeps model/options, removes an empty override, and restores the workflow
   mode.
2. A same-agent switch keeps the override mode. An unreadable candidate agent
   counts as different.
3. A delayed mode, model, or ACP option request from a previous route cannot
   write after the successor route is claimed. Its HTTP response reports an
   unconfirmed conflict.

## Verification

- Working directory for Go commands: `apps/backend`.
- `go test -trimpath -race -v -run '^(TestSessionConfigurationPersistenceFailureDoesNotReportSaved|TestLiveSessionConfigurationPersistenceFailurePreservesAppliedValue|TestSessionConfigurationTransportTimeoutIsUnconfirmed|TestSessionConfigurationStreamDisconnectIsUnconfirmed|TestSessionConfigurationExplicitRejectionKeepsReadableReason|TestSessionConfigurationConfigOptionRejectionIsRejected|TestSessionConfigurationRetryRequiresExpectedBaseModel|TestSessionConfigurationRetryRejectsWhenExpectedModelCannotBeVerified|TestSessionConfigurationFeedbackPickerHTTP|TestSessionConfigurationFeedbackStatuses|TestSetModeDoesNotPersistAfterRouteSwitch)$' -count=1 ./internal/task/handlers` — PASS. Existing success, rejection, timeout, and persistence-feedback paths pass; the delayed provider response returns HTTP 409 and does not restore the old mode.
- `go test -trimpath -race -v -run '^(TestRuntimeConfigWritesRejectPreviousRouteAfterSwitch|TestPersistSessionRuntimeModeStoresOverrideAndMetadata|TestPersistSessionRuntimeConfigOptionWritesExplicitOverride|TestPersistSessionRuntimeOverridesMergeConcurrentSelections|TestPersistSessionRuntimeModelMissingSessionDoesNotPanic|TestStartTurnPersistsImmutableEffectiveRuntimeConfigSnapshot)$' -count=1 ./internal/task/service` — PASS. Stale setters reject the old route; current writes preserve unrelated overrides; a missing session returns an error.
- `go test -trimpath -race -v -run '^TestDynamicRouteActionCandidateSwitchConflictRequiresRecovery$' -count=1 ./internal/backendapp` — PASS. The persister receives the prior concrete profile, and the successor launch sees the workflow mode and surviving model/options.
- `go test -trimpath -race -v -run '^(TestPersistDynamicLaunchDecisionDropsPreviousCandidateRuntimeSettings|TestPersistDynamicLaunchDecisionKeepsRuntimeSettingsForSameCandidate|TestPersistDynamicCandidateSwitchRejectsChangedSessionRevision|TestCandidateSwitchToDifferentAgentDropsModeOverride|TestCandidateSwitchWithinSameAgentKeepsModeOverride|TestCandidateSwitchToUnknownAgentDropsModeOverride)$' -count=1 ./internal/orchestrator` — PASS. Existing candidate reset, same-candidate retry, revision guard, and mode override cases pass.
- `go test -trimpath -race -v -run '^TestProfileAgentIDReturnsConcreteProfileAgent$' -count=1 ./internal/agent/runtime` — PASS.
- Working directory for document checks: repository root. `python3 scripts/list-docs.py validate` — PASS (470 decisions and 2,143 specifications); `python3 scripts/lint-spec-files.py --all` — PASS (all specification files passed).
- `git diff --check` — PASS. `gofmt -l` on every changed Go file — PASS (no files reported).
- Working directory for Go lint: repository root. `bash scripts/lint-go-changed` — PASS (0 issues):

  ```sh
  bash scripts/lint-go-changed \
    apps/backend/internal/backendapp/dynamic_routing_conflict_test.go \
    apps/backend/internal/backendapp/office_run_session_launcher_dynamic_test.go \
    apps/backend/internal/task/handlers/process_handlers.go \
    apps/backend/internal/task/handlers/process_handlers_configuration_feedback_test.go \
    apps/backend/internal/task/handlers/process_handlers_test.go \
    apps/backend/internal/task/handlers/process_handlers_stale_runtime_config_test.go \
    apps/backend/internal/task/models/models.go \
    apps/backend/internal/task/repository/sqlite/session.go \
    apps/backend/internal/task/service/service_turns.go \
    apps/backend/internal/task/service/service_turns_coverage_test.go \
    apps/backend/internal/task/service/service_turns_test.go \
    apps/backend/internal/task/service/service_runtime_config_route_test.go
  ```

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
- `apps/backend/internal/backendapp/office_run_session_launcher_dynamic_test.go`
- `apps/backend/internal/task/handlers/process_handlers.go`
- `apps/backend/internal/task/handlers/process_handlers_configuration_feedback_test.go`
- `apps/backend/internal/task/handlers/process_handlers_test.go`
- `apps/backend/internal/task/handlers/process_handlers_stale_runtime_config_test.go` (new)
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/service/service_runtime_config_route_test.go` (new)
- `apps/backend/internal/task/service/service_turns_test.go`
- `apps/backend/internal/task/service/service_turns_coverage_test.go`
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
