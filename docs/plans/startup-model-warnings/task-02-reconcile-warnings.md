---
id: "02-reconcile-warnings"
title: "Reconcile model warnings at startup"
status: done
wave: 2
depends_on: ["01-notice-visibility"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.9
  - AC-AGENTS-ACP-SESSION-EVENTS-003.10
  - AC-AGENTS-ACP-SESSION-EVENTS-003.11
  - AC-AGENTS-ACP-SESSION-EVENTS-003.12
---

# Task 02 — Reconcile model warnings at startup

## Summary

Enable the shared decision for recognized startup warnings. Verify actual
chat behavior with a mock resume and the captured Codex warning shape.

## In scope

Use a pure optional dialect hook. Match the complete warning below with
variable IDs, including the repeated recommendation. Retain the original.

```text
This session was recorded with model `gpt-6.2-sol` but is resuming with `gpt-6.1-sol`. Consider switching back to `gpt-6.2-sol` as it may affect Codex performance.
```

Carry evidence through normalization and journal replay. Wire admission
before native binding, transaction completion, immediate and deferred
settlement, error exits and orphan recovery. Verify prompt dispatch and
ready paths. Use a test-only mock fixture with explicit evidence and keep
the production Codex matcher covered separately.

## Out of scope

Changing model defaults, inferring undocumented provider semantics, adjusting
timing, hiding intentional switches or modifying the renderer.

## Acceptance

1. Restored matching IDs hide the occurrence without a live flash. Test
   both confirmation paths, both insert/settle orders and a second dialect.
2. Missing, stale, display-only or contradictory evidence, fallback, skipped
   overrides, explicit switches, failure and cancellation retain the original.
   Unknown, error, unrelated and active-turn events bypass the window.
3. Verify manual and automatic resume, concurrent sessions, replacement and
   restart. Assert no duplicate release, cross-attempt proof, new turn,
   prompt delay or loss of raw diagnostics.

## ASCII UI preview

**UI-01** Task chat at resume, desktop and phone, AC 003.9–003.11.

```text
Restored                       Unresolved
Resumed agent Codex            Resumed agent Codex
                               [!] Original provider warning
[Continue working...]          [Continue working...]
```

While pending, use the restored view with no gap or placeholder. Unlike the
reported screenshot, a restored session never flashes a warning. Keep the
existing scrolling transcript above the composer. On phones the same row
wraps within the viewport. Labels and spacing are illustrative.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'SessionNotice|StartupModelWarning|ConfigSettlement' ./internal/task/repository/sqlite ./internal/agent/runtime/lifecycle ./internal/agentctl/types/streams ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/codexappserver ./cmd/mock-agent)
(cd apps && pnpm install --frozen-lockfile)
(cd apps && CI=true E2E_FAIL_ON_FLAKY=1 NODE_OPTIONS=--dns-result-order=ipv4first pnpm --filter @kandev/web run e2e:run --host --project chromium -- --project mobile-chrome --retries=0 tests/chat/session-notice.spec.ts tests/chat/mobile-session-notice.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/backend/internal/` use `agentctl/types/streams/session_notice.go`,
`agentctl/server/adapter/transport/acp/{adapter_session_notice,dialect_codex}.go`,
and `agent/runtime/lifecycle/{session,session_notice,manager_events,types}.go`.
Extend the tests named in the plan, `apps/backend/cmd/mock-agent/session_notice_fixture.go`
and `apps/web/e2e/tests/chat/session-notice-helpers.ts`.

## Dependencies

[01 Notice visibility](task-01-notice-visibility.md).

## Risks

An optimistic selection can resemble confirmation. Require fresh evidence
and test missing confirmation before readiness.

## Parallelism

Sequential.

## Inputs

Use the [plan test mapping](plan.md#tests), [provider notices](../../specs/agents/requirements/acp-session-events.md)
and [startup model warnings](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).

## Results

Implemented Codex and test-only mock startup model evidence, lifecycle
admission scoped to one execution attempt, immediate and deferred settlement,
the prompt-dispatch/ready close boundary, late-receipt handling and orphan
recovery publication. Added `TestStartupModelWarningDialect`,
`TestStartupModelWarningBindsEvidenceAfterResume`,
`TestStartupModelWarningRequiresNoticeCapability`,
`TestMockStartupModelWarningUsesExplicitEvidence`,
`TestNormalizeSessionNoticeStartupModelEvidence` and
`TestStartupModelWarningSettlement`. Added the mock-agent fixture and desktop
and mobile E2E scenarios.

Verification:

- Focused race suite from the plan passed for `internal/task/repository/sqlite`, `internal/agent/runtime/lifecycle`, `internal/agentctl/types/streams`, `internal/agentctl/server/adapter/transport/acp`, `internal/agentctl/server/adapter/transport/codexappserver` and `cmd/mock-agent`.
- `internal/agent/runtime/lifecycle`, `internal/agentctl/server/adapter/transport/acp`, `internal/agentctl/types/streams` and `cmd/mock-agent` full package race suites passed.
- Web typecheck passed; changed E2E files pass oxlint and Prettier.
- Desktop `chromium` and phone `mobile-chrome` E2E passed live and after reload for both the restored and unresolved scenarios (4 passed).
- `bash scripts/lint-go-changed` reported zero issues.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.

The mock fixture reproduces the reported 209 ms ordering by sending the warning before the model configuration response. The lifecycle also settles on the correlated provider response when the settled stream snapshot lags, so ready-for-input cannot expose a warning that the provider already disproved.

Review hardening added regression coverage for authoritative proof selection (display-only, stale baseline, conflicting later snapshot), positive same-attempt provenance for late suppression, token-scoped close/settle, execution-removal release, resolution retries after final close and failed last projections, and zero-candidate windows that skip the resolver transaction. E2E now verifies the mock emitted the warning and records notice insertions across resume, so a transient flash cannot pass.
