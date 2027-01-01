---
id: "01-preserve-origin"
title: "Preserve warning origin across resume"
status: complete
wave: 1
depends_on: []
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

# Preserve warning origin across resume

## Summary

Reproduce the [observed ordering](plan.md#overview) and preserve startup
identity from ACP receipt to durable projection.

## In scope

1. Extend TestStartupModelWarningSettlement with `staged resume warning delivered after ready`.
   Hold a recognized occurrence, settle with matching provider proof, close
   for readiness, then deliver live. Assert the current visible projection
   fails the suppression assertion. Use explicit ordering without sleeps.
2. Extend TestStartupModelWarningBindsEvidenceAfterResume through the real
   binding path. Stamp recognized staged notices under the adapter lock using
   the operation context. Clear on failed and successful binding. Verify the
   ID survives normalization and journal serialization. Check an identical
   active-session warning carries no origin.
3. Associate result.AttachmentAttemptID with the correct window token before
   settlement. Keep ordinary pending admission during configuration. For a
   closed live window require a nonempty matching native origin and the
   existing owner and model proof before suppressing. Retain replay guards.
4. Run verification and record results in both documents.

## Out of scope

No new grace period, backfill, provider text changes or frontend filtering.

## Acceptance

- 003.9 — Matching delayed live receipt produces no callback or visible history.
- 003.10 — Missing proof, failed setup and different final model stay visible once.
- 003.11 — Identical later advice without startup origin remains visible.
- 003.12 — Retry with the same thread and different operation cannot borrow
  confirmation. A duplicate receipt preserves its committed result.

## ASCII UI preview

UI-01 covers desktop and phone chat on resume and reload (003.9–003.11).

```text
Confirmed restore           Unresolved or later warning
Resumed agent Codex         Resumed agent Codex
                            [!] Original warning
[Continue working...]       [Continue working...]
```

No flash or empty row while pending. Visible warnings wrap on phones.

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

Under `apps/backend/internal/`:

- `agentctl/server/adapter/transport/acp/{adapter,adapter_session,adapter_session_notice,adapter_startup_model_notice_test}.go`
- `agentctl/types/streams/{session_notice,session_notice_test}.go`
- `agent/runtime/lifecycle/{session,session_notice,session_notice_window,session_notice_settlement_test}.go`

## Dependencies

Existing native binding barrier and accepted attachment attempt. No prerequisite work orders.

## Risks

Check the operation ID is present on the real resume path. Never substitute
the thread ID, a lifecycle attempt ID or an empty match.

## Parallelism

One sequential change.

## Inputs

[Acceptance criteria](../../specs/agents/requirements/acp-session-events.md)
and [design](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).

## Results

Implemented. ACP start, load, and resume now capture the host attachment
attempt from the operation context inside the binding barrier and stamp it on
recognized startup model notices before asynchronous delivery. Staging identity
clears on successful binding, failure, replacement, and discarded startup
state. Lifecycle binds the accepted native operation to the correct notice
window before configuration settlement. A closed live window suppresses a
delayed recognized occurrence only when that nonempty origin, the existing
attempt owner, and the settled model proof all match. Missing, stale, or
replaced origins keep ordinary visible delivery; replay guards are unchanged.

Implementing review follow-up. ACP start, load, and resume capture the host
attachment attempt and binding phase when a notice enters the adapter queue, so
a warning queued before a restore cannot acquire that restore's origin at
worker processing time. If the captured binding closes before processing, the
notice keeps its captured origin and is delivered live instead of being
orphaned in a drained staging buffer. Test cleanup now copies adapter state
before fatal assertions so a detected regression cannot retain the read lock and
deadlock teardown.

Coverage adds the `staged resume warning delivered after ready` settlement case
plus post-ready visible, unresolved/different-model, and replaced-operation
cases. The replaced-operation regression also covers delivery before successor
settlement and after settlement before close, including before the successor
accepts its own origin, with matching-origin and untagged controls. A retired
origin is remembered per execution and can never enter a successor window.
Adapter tests exercise the real resume binding path, live delivery without an
origin, failure cleanup, operation-ID survival through the durable journal
payload, and notices queued before or during binding.

Verification passed: targeted Go suites, full lifecycle/ACP adapter packages
with `-race`, desktop and mobile `session-notice` E2E specs (6 tests),
`scripts/lint-go-changed`, docs validation and spec lint, and `git diff --check`.
