---
id: "05-workspace-refusal-retry"
title: "Retry inconclusive workspace refusals"
status: done
wave: 2
depends_on: ["04-lifecycle-run-ownership"]
plan: "plan.md"
requirements:
  - REQ-OFFICE-RUN-SETTLE-002
acceptance_criteria:
  - AC-OFFICE-RUN-SETTLE-002.4
  - AC-OFFICE-RUN-SETTLE-002.5
  - AC-OFFICE-RUN-SETTLE-002.6
system_design:
  - ../../specs/office/system-design/run-settlement-integrity.md
---

# Task 05: Retry inconclusive workspace refusals

## Summary

Escalate only confirmed permanent workspace reuse refusals. Keep failed reads
and inconclusive ownership races fail-closed while the run uses its existing
bounded retry policy.

## In scope

- Add an explicit marker for confirmed permanent workspace reuse refusals.
- Preserve transient errors from parent, environment, session, and owner reads.
- Keep archived, dangling, foreign-owner, and conflicting-environment refusals
  permanent.
- Preserve the distinct retry treatment for a live parent with no environment.

## Out of scope

- Changing workspace candidate precedence or admission safety.
- Changing retry limits or backoff timing.

## Acceptance

- A confirmed archived or dangling inheritance source fails and escalates
  without scheduling a retry.
- A transient parent environment read failure returns an error without a
  permanent refusal marker and schedules the normal bounded retry.
- A live parent with no named environment keeps its existing visible pending
  retry behavior.

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 -race ./internal/orchestrator -run 'TestInheritFromParentEnvironment_(TransientParentEnvironmentReadRemainsRetryable|RetainedEnvironmentFromArchivedParentFailsClosed|DanglingEnvironmentFailsClosed|TerminalParentWithoutEnvironmentIsPermanent)')
(cd apps/backend && go test -trimpath -count=1 ./internal/office/service -run 'TestHandleRunFailure_(PermanentWorkspaceReuseRefusalDoesNotRetry|InconclusiveWorkspaceReadRetries|PendingInheritedWorkspaceRetriesVisibly)')
```

## Files likely touched

- `apps/backend/internal/task/models/workspace_binding.go`
- `apps/backend/internal/orchestrator/handoff_inheritance.go`
- `apps/backend/internal/orchestrator/handoff_inheritance_test.go`
- `apps/backend/internal/office/service/retry.go`
- `apps/backend/internal/office/service/retry_workspace_reuse_failure_test.go`

## Dependencies

Task 04 is completed first so the lifecycle regression suite has one stable
baseline.

## Risks

- An unmarked `ErrWorkspaceReuseUnsafe` now retries. Only definite, typed
  permanent refusals must carry the new marker.

## Parallelism

`sequential`

## Inputs

- AC-OFFICE-RUN-SETTLE-002.4 through .6.
- The current inherited-environment resolution and retry classification.

## Results

The focused tests passed in `internal/orchestrator` and
`internal/office/service`. A transient parent-environment read remains
retryable, while an archived parent is an immediate permanent refusal.
