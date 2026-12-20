---
created: 2026-12-12
status: implemented
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Implementation plan for startup model warnings

## Overview

Keep chat accurate when a provider restores a conversation before Kandev
reapplies its settings. In the reported Codex trace the warning preceded
confirmation by 209 ms. That interval is evidence of ordering, never a timeout.
First prove the notice store can withhold an occurrence safely. Then connect
provider evidence and startup settlement in one working path.

## Scope

Cover [provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
during task start and resume. Preserve model selection, prompt timing,
fallback policy, provider configuration, existing history and UI components.
No new text, client filters or changes to quick chat.

## Technical approach

Follow the [startup model warning design](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).
Extend the existing receipt row and both notice reads. An in-memory queue
alone loses accepted notices on restart, and holding the delivery cursor
can block the model update needed to release it. Keep classification in the
adapter and the decision in lifecycle. Use the same transaction and ownership
checks as ordinary notices. No new service or public protocol.

| Provider and transport | Evidence and behavior | Verification and fallback |
| --- | --- | --- |
| Codex ACP | Exact bound warning from the reported trace | Fixture with varied IDs and malformed near matches. Show changed wording. |
| Claude ACP including Opus | Standard fallback advisory alone is insufficient | Pass through fallback and identical Codex text under Claude identity. |
| OpenCode ACP v1/v2 | No verified mismatch shape assumed | Preserve current notice support and replay rules. Exercise unknown dialect and absent capability. |
| Codex app-server and other native adapters | Existing thread ownership remains required | Run native binding regressions. Unclassified warnings retain current delivery. |
| Any adapter with verified evidence | Same normalized pair and confirmed selection | Exercise a synthetic second adapter without a provider branch. Missing evidence passes through. |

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

## Tests

All test names below are planned under `apps/backend/internal`.

| AC suffix | File and test | Evidence |
| --- | --- | --- |
| 003.9, .10, .12 | `task/repository/sqlite/session_notice_visibility_test.go` · `TestSessionNoticeVisibility` | Both reads, upgrade, resolution, retention, replay and crash recovery |
| 003.9, .11 | `agentctl/server/adapter/transport/acp/adapter_session_notice_test.go` · `TestStartupModelWarningDialect` | Bound identity, exact title, unknowns, raw capture, no history replay |
| 003.9–.12 | `agent/runtime/lifecycle/session_notice_test.go` · `TestStartupModelWarningSettlement` | Immediate and deferred evidence, competing attempts, cancellation and terminal paths |

## E2E tests

Extend `apps/web/e2e/tests/chat/session-notice-helpers.ts` through
`session-notice.spec.ts` (chromium) and `mobile-session-notice.spec.ts`
(mobile-chrome). Check UI-01 live and after reload for restored and unresolved
resume, plus unrelated and active-turn advisories (003.9–.12). Use a
deterministic mock and observe insertions from before resume through ready.

## Work orders

- [x] [01 Store pending notice decisions](task-01-notice-visibility.md)
- [x] [02 Reconcile model warnings at startup](task-02-reconcile-warnings.md)

## Verification results

Design checks passed on 2026-12-12. The specification catalog, specification
lint and diff checks passed. The local PR documentation validator accepted
both work orders with a representative lifecycle change. Implementation is
complete: notice visibility and pending ownership are stored, Codex and mock
dialects emit startup model evidence, and lifecycle admission, immediate and
deferred settlement, close boundaries and orphan recovery are wired. Recorded
evidence:

- Focused race suite: `go test -trimpath -tags fts5 -race -count=1 -run 'SessionNotice|StartupModelWarning|ConfigSettlement'` passed for `internal/task/repository/sqlite`, `internal/agent/runtime/lifecycle`, `internal/agentctl/types/streams`, `internal/agentctl/server/adapter/transport/acp`, `internal/agentctl/server/adapter/transport/codexappserver` and `cmd/mock-agent`.
- Touched package race suites passed for `internal/agent/runtime/lifecycle`, `internal/agentctl/server/adapter/transport/acp`, `internal/agentctl/types/streams` and `cmd/mock-agent`. The full `internal/agent/runtime/lifecycle` race suite passed after review hardening. The full `internal/task/repository/sqlite` race suite passed with `-parallel 2` after the default-parallel run hit the 10-minute package timeout under shared-machine load.
- `go run -trimpath ./cmd/sqlguard ./internal` passed.
- `go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance` passed.
- `bash scripts/lint-go-changed` over the changed Go files reported zero issues.
- Web typecheck passed, and the changed E2E files pass oxlint and Prettier.
- Desktop and phone E2E passed for the restored and unresolved startup model warning scenarios: `pnpm --filter @kandev/web run e2e:run --host --project chromium -- --project mobile-chrome --retries=0 --grep "startup model warning" tests/chat/session-notice.spec.ts tests/chat/mobile-session-notice.spec.ts` reported 4 passed (chromium and mobile-chrome, live and after reload).
- The existing `keeps independent session notices` desktop and phone scenarios also passed, confirming unrelated and active-turn advisories keep normal delivery.
- Review hardening: proof validation now rejects display-only/unverified sources and conflicting later snapshots, late suppression requires positive same-attempt replay provenance, close/settle callbacks are token-scoped to their originating window, accepted rows release on execution removal, failed resolutions retry during the running process, and windows with no committed pending rows skip the resolver transaction. The E2E scenarios also assert the mock emitted `startup_model_warning` and watch notice insertions across resume, so a transient flash cannot pass.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.

## Risks

Provider wording can drift. Preserve unknown notices. Test the race between
projection and settlement in both orders. A provider with no timely evidence
can still show a transient warning. This protects genuine mismatches.
