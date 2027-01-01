---
id: "03-plugin-terminal-routing"
title: "Simplify plugin terminal routing"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-002
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-002.1
  - AC-TASKS-TERMINAL-TARGET-002.2
---

# Task 03: Simplify plugin terminal routing

## Summary

Remove the redundant plugin executor type branch from
`ShouldUseContainerShell`. Extend the stored runtime-name-only fixture to
assert both `IsRemoteSession` and `ShouldUseContainerShell`.

## In scope

- Keep `IsContainerizedExecutorType` as the single executor-type predicate.
- Retain the runtime-name fallback for older stored records.
- Keep the in-memory `RuntimeName == NamePluginRemote` branch. It uses
  live runtime metadata and is separate from the stored executor-type check.
- Add the missing `IsRemoteSession` assertion to the existing fixture.

## Out of scope

- Changes to executor classification or plugin contracts.
- Moving tests into `manager_interaction_test.go`; the current PR already keeps
  plugin routing tests in `manager_interaction_plugin_remote_test.go`.

## Acceptance

- Plugin remote executors still select the remote shell path through the
  existing runtime helper.
- A stored record with only the plugin remote runtime name is recognized by
  both routing predicates.

## Verification

```bash
cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_plugin_remote_test.go`

## Dependencies

None. This change can land before the start and lifecycle work.

## Risks

None.

## Results

The plugin runtime tests passed with the race detector. The stored fixture
checks both predicates without an executor type. The test now checks the
result of adding its live execution to the store.
