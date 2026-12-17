---
id: "03-environment-conflict-check"
title: "Environment conflict check"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.4
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 03: Environment conflict check

## Summary

Report every environment key conflict between the session's executor profile
and its repositories' bindings, optionally with one repository's draft
bindings, using launch's resolution rules.

## In scope

- `environment.Conflicts` returning all conflicts; `Validate` unchanged.
- `Manager.TaskEnvironmentConflicts` reusing
  `executorProfileEnvironmentDefinitions` and `repositoryEnvironmentDefinitions`.
- WS action `task.environment.conflicts` (session scoped, read-only).
- Web client function and type.

## Out of scope

Secret reveal, agent-profile definitions, UI.

## Acceptance

1. Same secret ID across repositories is not a conflict; different IDs,
   literal-versus-secret, and different literals are, each listing all origins.
2. A draft replaces only the named repository's bindings.
3. The response contains keys and origin labels only.

## Verification

```bash
cd apps/backend
go test -trimpath ./internal/agent/runtime/environment -run 'Conflicts' -count=1
go test -trimpath ./internal/agent/runtime/lifecycle -run 'TaskEnvironmentConflicts' -count=1
go test -trimpath ./internal/agent/handlers -run 'EnvironmentConflicts' -count=1
```

## Likely files

- `apps/backend/internal/agent/runtime/environment/environment.go` (+ test)
- `apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go` (+ test)
- `apps/backend/internal/agent/handlers/` (new handler + test)
- `apps/backend/pkg/websocket/actions.go`
- `apps/web/lib/ws/task-environment-conflicts.ts`

## Risks

`selectDefinitions` short-circuits on the first error; extract a per-key
evaluation so `Conflicts` and `Validate` share one rule implementation.

## Results

- `selectDefinitions` now delegates to `evaluateDefinitions`, which
  `Conflicts` also uses, so launch and the panel share one rule set.
- Repository binding collection was split into helpers to stay within the
  cyclomatic limit; launch behavior is unchanged (full lifecycle suite passes).
- The web client lives in `apps/web/lib/ws/task-environment.ts` together with
  the env file actions from Task 02.
- RED: compile failures for `Conflicts`, `TaskEnvironmentConflicts`, and the
  handler. GREEN: all verification commands and `lib/ws/task-environment.test.ts`
  pass; lint reports 0 issues.
