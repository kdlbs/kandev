---
id: "05-copilot-auth-recovery"
title: "Resume Copilot after frozen credential rejection"
status: in_progress
wave: 4
depends_on:
  - "04-copilot-access-delivery"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2
  - AC-AGENTS-SESSION-AUTHENTICATION-001.1
  - AC-AGENTS-SESSION-AUTHENTICATION-001.3
  - AC-AGENTS-SESSION-AUTHENTICATION-001.4
  - AC-AGENTS-SESSION-AUTHENTICATION-001.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Task 05. Resume Copilot after frozen credential rejection

## Summary

When Copilot rejects a managed App credential held in its process
environment, settle that prompt through the existing auth recovery path.
An explicit Resume starts a replacement process with current credentials
and restores the same native conversation.

## In scope

- Exercise Copilot ACP authentication rejection at `session/prompt` and
  session restore with a mock ACP subprocess. Use an owned remote ACP response
  with the established auth code or an explicit provider auth status. Cover
  the fallback for a generic response with authoritative binding-expiry or
  revision evidence at prompt admission. Keep unrelated generic errors,
  cancellation, timeouts, disconnects, and tool and MCP errors on their
  existing paths.
- Use the typed provider error path in `adapter_prompt.go` and
  `adapter_prompt_failure.go` for this exact Copilot delivery. An existing
  live-process disposition cannot recover a frozen rejected token.
  Reuse attempt-scoped terminal prompt settlement, durable delivery
  admission and receipts, `routingerr.CodeAuthRequired`, and
  `persistRecoverableFailureOutcome`. Store a fixed safe cause and the
  existing Resume eligibility evidence. Preserve both native ID fields,
  the workspace, and the state layout. Sanitize diagnostics before journal,
  boot message, trace, or log capture.
- Retire only the affected subprocess generation. Keep the recovered
  worktree and agentctl instance where reusable. Explicit Resume uses
  the existing resume lock and persists `STARTING` before issuance.
  After rejecting the old process revision, use the already-rotated
  access value if present or allow one serial refresh. Drive the recorded
  native load or resume path. Clear the active recovery state after
  authoritative readiness. Leave prompt replay to the existing explicit
  controls.
- Record the evidence and provider boundary in
  `session-authentication-recovery.md` during implementation and update
  the applicable operator guidance. Use existing recovery copy and controls.

## Out of scope

- Frontend controls, automatic provider login, token hot-swap, replaying an
  interrupted prompt, and changes to other providers' recovery policy.
- Live external Copilot CLI qualification and qualification of a new durable
  state layout.

## Acceptance

1. A running Copilot fixture accepts an initial turn with an expiring access
   token, then rejects that token after expiry or rotation. The owned
   failure produces one `auth_required` recovery with safe durable
   evidence and Resume available. After backend reopen, Resume starts a
   different process with the current token, loads the original native ID,
   and accepts a follow-up turn in the same workspace.
2. Duplicate, late, cancelled, foreign, or old-generation failures can
   neither settle a second prompt nor stop a successor. Revoking the grant
   preserves the native ID and exposes safe recovery. Unrelated errors
   retain their classification. Missing native state retains its existing
   recovery evidence and disposition.
3. The exercise inspects persisted records and subprocess artifacts with
   access and refresh sentinels. Both secrets stay out of durable state,
   transcripts and diagnostics. Record the ACP response shapes the fixture
   exercises. Assert `CopilotACP`'s `StateSpec.Qualified` remains false.

## Verification

Add `TestCopilotAppAuthExpiryResumesNativeConversation` through the real
backend entry points in `internal/backendapp` with a local fake issuer and a
mock Copilot ACP subprocess. Extend `recovery_authentication_test.go` with the
terminal prompt ownership case and `session_authentication_test.go` with the
typed error shape where distinct from existing cases. Record fixture
results for the start and prompt path, cancellation before settlement,
failure replay after a successor starts, rejection after broker restart,
and explicit Resume through the API. Each maps to the acceptance criteria
above. Verify existing terminal/archived state and owner checks.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/api ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/orchestrator/executor ./internal/backendapp -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/agents -run '^TestAdditionalAgentStateSpecsQualifyOnlyDirectEnvDelivery$' -count=1)
```

The required PR evidence is the local fixture recovery and redaction run
here, plus grant rotation and the two-sandbox `-race` case in Tasks 03–04.
This environment has no dedicated Copilot GitHub App account. Live external
CLI qualification belongs to the separate real-CLI effort.
`CopilotACP`'s `StateSpec.Qualified` stays false until that effort verifies
the actual provider behavior and credential writes.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt*.go`
- `apps/backend/internal/agent/runtime/lifecycle/{manager_events,manager_startup}.go`
- `apps/backend/internal/orchestrator/{event_handlers_agent,auth_error}.go` and focused recovery tests
- `apps/backend/internal/backendapp/copilot_app_recovery_test.go` (new)
- `docs/specs/agents/system-design/session-authentication-recovery.md` and the
  dedicated **Copilot App Grant** subsection of `docs/public/executors.md`
  during implementation

## Dependencies

[Task 04](task-04-copilot-access-delivery.md).

## Risks

Some CLI versions may flatten an upstream 401 into a generic ACP failure.
Use protocol evidence from the owned operation or authoritative grant state.
Record the fixture coverage and leave vendor-specific behavior to the
real-CLI effort. Preserve the existing profile and native Resume paths.

## Parallelism

`sequential`

## Inputs

- [Session authentication evidence and ownership](../../specs/agents/system-design/session-authentication-recovery.md#protocol-evidence)
- [Remote credential resume](../../specs/executors/system-design/resume-remote-auth.md)
- [Cursor authentication recovery implementation](../cursor-startup-authentication-recovery/plan.md)
- `orchestrator/recovery_authentication_test.go` and `lifecycle/bootstrap_authentication_test.go`.

## Pending evidence

`TestCopilotAppAuthExpiryResumesNativeConversation` through backendapp with a
mock ACP subprocess has not been added yet, so this work order remains in
progress.

## Results

Authoritative authentication failures, including retained-turn failures, record the rejected Copilot grant revision through the lifecycle executor and retire the rejected process; no global ACP retention change remains. The next launch or explicit Resume forces a refresh, stages and verifies a new revision, and preserves the native conversation through the existing Resume path. Added orchestrator rejection and lifecycle revision tests. The full backendapp mock-ACP resume fixture remains a follow-up verification item; live vendor qualification stays separate.
