---
id: "01-secret-value-cause"
title: "Secret marks follow value changes"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.8
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 01: Secret marks follow value changes

## Summary

Report why a key changed, and mark a stored secret row only when its value
changed. Design: [Launch record](../../specs/workspaces/system-design/task-environment-manager.md#launch-record),
[Reset-needed check](../../specs/workspaces/system-design/task-environment-manager.md#reset-needed-check),
[Apply notice](../../specs/workspaces/system-design/task-environment-manager.md#apply-notice).

## In scope

- `LaunchRecord` version 2 with a `definitions` digest per key that leaves
  value revisions out; version 1 reads as absent.
- `KeyChange.Cause` (`definition` or `secret_value`) on `changed` keys, and
  `cause` in the `task.environment.pending` response and web types.
- `pendingSecretIds` counts only `secret_value` keys.

## Out of scope

The no-environment state (Task 02).

## Acceptance

1. A binding added to, or retargeted at, an unchanged secret reports the key
   with no `secret_value` cause; only the binding row is marked.
2. A value write to a bound secret reports `changed` with `cause:
   "secret_value"`; the binding row and the secret row are marked.
3. A rename still reports nothing.

## Verification

```bash
cd apps/backend && go test ./internal/agent/runtime/environment/ -run 'LaunchRecord|Fingerprint' -count=1
cd apps/backend && go test ./internal/agent/runtime/lifecycle/ -run 'TaskEnvironmentPending|LaunchEnvironmentRecord' -count=1
cd apps/backend && go test ./internal/agent/handlers/ -run 'TaskEnvironment' -count=1
cd apps/web && pnpm exec vitest run components/task/environment/environment-pending.test.ts
bash scripts/lint-go-changed <changed-go-files>
```

## Likely files

- `apps/backend/internal/agent/runtime/environment/fingerprint.go` (+ test)
- `apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go`, `launch_environment_record.go` (+ tests)
- `apps/backend/internal/agent/handlers/task_environment_handlers.go` (+ test)
- `apps/web/lib/types/task-environment.ts`
- `apps/web/components/task/environment/environment-pending.ts` (+ test)

## Risks

A key whose definition and secret value both changed reports `definition`;
its secret row stays unmarked. That is acceptable: the key row is marked.
