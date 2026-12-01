---
id: "02-primaryless-inheritance"
title: "Resolve primaryless inherited workspaces"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-RUN-SETTLE-002
acceptance_criteria:
  - AC-OFFICE-RUN-SETTLE-002.1
  - AC-OFFICE-RUN-SETTLE-002.2
  - AC-OFFICE-RUN-SETTLE-002.3
  - AC-OFFICE-RUN-SETTLE-002.4
  - AC-OFFICE-RUN-SETTLE-002.5
system_design:
  - ../../specs/office/system-design/run-settlement-integrity.md
---

# Task 02: Resolve primaryless inherited workspaces

## Outcome

An `inherit_parent` child launches into its parent's environment when the
parent has no primary session. Confirmed permanent reuse refusals escalate at
once; inconclusive reads remain retryable.

## In scope

- Session and parent-owned environment fallbacks with owner validation.
- Explicit permanent-refusal classification in `HandleRunFailure`.

## Exclusions

- Primary promotion of Office sessions.

## Acceptance

- Primaryless parents resolve through their session environment or the
  parent-owned environment; existing fail-closed regressions still pass.
- A confirmed archived or dangling workspace fails the run without a retry; a
  transient parent read and a live parent without an environment keep bounded
  retry backoff.

## Verification

```bash
cd apps/backend
go test -count=1 ./internal/orchestrator/ -run 'Inherit|SharedGroup'
go test -count=1 ./internal/office/service/ -run 'TestHandleRunFailure'
```

## Likely files

- `apps/backend/internal/orchestrator/handoff_inheritance.go`
- `apps/backend/internal/office/service/retry.go`
- `apps/backend/internal/task/models/workspace_binding.go`

## Results

The focused checks pass for primaryless inheritance, archived and dangling
parents, and the terminal-parent refusal. The follow-up also proves that a
transient parent environment read stays fail-closed and retryable, while a
confirmed permanent refusal escalates without a scheduled retry.
