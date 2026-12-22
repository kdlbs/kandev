---
id: "01-release-fence-and-fail-unsent"
title: "Release delegated fence and fail unsent admissions"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-001
  - REQ-PLATFORM-TURN-CONTINUITY-004
  - REQ-PLATFORM-UNDELIVERED-PROMPT-001
acceptance_criteria:
  - AC-PLATFORM-TURN-CONTINUITY-001.3
  - AC-PLATFORM-TURN-CONTINUITY-001.5
  - AC-PLATFORM-TURN-CONTINUITY-004.3
  - AC-PLATFORM-UNDELIVERED-PROMPT-001.1
system_design:
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
  - ../../specs/platform/system-design/undelivered-prompt-recovery.md
---

# Task 01: Release delegated fence and fail unsent admissions

## Outcome

A retained-turn failure handed to `handleAgentFailed` no longer leaves the runtime's
prompt fence closed. A prompt that lifecycle admission rejects before any write fails
as a normal send failure, not as an unknown outcome.

## Scope

1. `apps/backend/internal/orchestrator/event_handlers_turn_failure.go`: after each of the
   delegation calls to `handleAgentFailed` in `handleAgentTurnFailed`, call
   `s.acknowledgeRetainedTurnFailure(data)`.
2. `apps/backend/internal/agent/runtime/lifecycle/session.go`: when `admitPrompt` fails in
   `PromptAgent`, wrap the error as `&agentctl.RequestNotSentError{Err: err}` and pass it
   through `settleUnsentInitialDelivery` before `reportPromptFailure`, like the
   `triggerPrompt` branch.

Exclusions: readiness probes, Resume orchestration, prompt-evidence clearing, frontend.

## Requirements and design

- `AC-PLATFORM-TURN-CONTINUITY-001.3`, `AC-PLATFORM-TURN-CONTINUITY-001.5`,
  `AC-PLATFORM-TURN-CONTINUITY-004.3`, `AC-PLATFORM-UNDELIVERED-PROMPT-001.1`
- `docs/specs/platform/system-design/acp-prompt-error-continuity.md` (Runtime and turn settlement)
- `docs/specs/platform/system-design/undelivered-prompt-recovery.md` (Local non-delivery evidence)

## Acceptance

- Regression (fails before the fix): a saved-history continuation owns the session and a
  retained transient `AgentTurnFailed` arrives. After handling,
  `AcknowledgeRetainedPromptFailure` was called for that execution and generation.
- Regression (fails before the fix): with the settlement fence closed, `PromptAgent` returns
  an error that is both `*agentctl.RequestNotSentError` and `ErrPromptSettlementPending`.

## Likely files

- `apps/backend/internal/orchestrator/event_handlers_turn_failure.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure_delegated_ack_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/undelivered_admission_rejection_test.go` (new)

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'TestRetainedTurnFailure|TestHandleAgentTurnFailed' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'TestUndelivered|TestRetainedPromptFailure' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/agent/runtime/lifecycle -count=1)
```

## Completion report

- **Summary:** Retained-turn failures delegated to the general failure owner now
  acknowledge the exact execution and generation after settlement. Prompt
  admission rejection in lifecycle now returns a typed unsent error that also
  preserves the settlement-fence cause, so the orchestrator records a normal
  send failure instead of an unknown outcome.
- **Changed scope:** `event_handlers_turn_failure.go` releases the fence for
  saved-history continuation, dynamic-route, automation, and Office delegations
  only after their settlement reports success; `session.go` wraps `admitPrompt`
  failures and settles the captured initial durable delivery as unsent before
  the failure callback. The durable delivery repository accepts a repeat
  settlement of the same non-delivery receipt while rejecting conflicting
  owners and terminal outcomes. Added focused regression tests and the matching
  system-design sentences.
- **Focused verification:** `go test -trimpath ./internal/orchestrator
  -count=1`, `go test -trimpath ./internal/task/repository/sqlite -count=1`,
  the lifecycle targeted run, `go test -trimpath -race
  ./internal/orchestrator -count=1`, and the repository idempotence race test
  passed. `go build -trimpath ./...`, `golangci-lint run` on the changed
  packages, `python3 scripts/list-docs.py validate`, and `python3
  scripts/lint-spec-files.py --all` passed. The new regressions fail against
  the pre-fix sources, including the automation delegation and incomplete
  settlement cases.
- **Risks/divergence:** None; readiness probes, Resume, prompt-evidence
  clearing, frontend, and schema stayed out of scope.
