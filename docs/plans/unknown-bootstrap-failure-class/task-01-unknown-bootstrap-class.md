---
id: "01-unknown-bootstrap-class"
title: "Record a bounded class for unknown bootstrap failures"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
  - REQ-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.25
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.26
  - AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.1
  - AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.2
  - AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3
  - AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.4
system_design:
  - ../../specs/agents/system-design/session-startup-failure-explanations.md
---

# Task 01: Record a bounded class for unknown bootstrap failures

## Summary

Preserve a bounded bootstrap class through agentctl transport, fresh-start and
resume projection, persistence, and active or historical technical details.

## In scope

- `StartRejectedError` and `AgentctlTransportError` at the agentctl HTTP
  boundary. Readiness timeouts retain request transport errors; HTTP responses
  and caller deadlines keep their distinct behavior (AC-001.4).
- `ClassifyUnknownBootstrapError` and `BootstrapFailure.Class` classify unknown
  start and resume errors, including unwrapped fresh-start admission failures
  (AC-001.1).
- Project the class in the existing unknown cause's `reason`, then use the
  shared technical details formatter for active and historical entries and
  copied text (AC-001.3). Keep only HTTP status and recognized fixed request
  reasons for rejected starts (AC-001.2).

## UI Preview

See [UI-01 in the plan](plan.md#ui-preview-ui-01-bootstrap-class-in-technical-details).
The same technical detail fields appear on desktop and phone. The existing
disclosure and copy controls retain their responsive behavior.

## Verification

- `go test -trimpath ./internal/agent/runtime/agentctl -run 'TestWaitForReady|TestStart' -count=1`
- `go test -trimpath ./internal/agent/runtime/lifecycle -run TestBootstrapAuthenticationCause -count=1`
- `go test -trimpath ./internal/orchestrator/executor -run 'TestBuildBootstrapLastAgentError(ClassifiesUnwrappedFreshStart|KeepsTypedClassReason)|TestBootstrapFailureCause' -count=1`
- `go test -trimpath ./internal/task/models -run 'TestNormalizeAgentErrorCausePreservesOnlyBootstrapClassReasons|TestNormalizeAgentErrorCauseProcessExited' -count=1`
- From `apps/web`: `pnpm exec vitest run lib/session-last-agent-error.test.ts components/task/chat/session-bootstrap-recovery-model.test.ts components/task/chat/messages/action-message-recovery.test.tsx`

## Results

- The four focused Go test commands above passed.
- The focused web command passed: 70 tests passed across three files.
- `python3 scripts/list-docs.py validate` passed: 463 decisions and 2,107
  specifications validated.
- `python3 scripts/lint-spec-files.py --all` passed.
