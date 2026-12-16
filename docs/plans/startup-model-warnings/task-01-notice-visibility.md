---
id: "01-notice-visibility"
title: "Store pending notice decisions"
status: done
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
  - AC-AGENTS-ACP-SESSION-EVENTS-003.12
---

# Task 01 — Store pending notice decisions

## Summary

Support deferred visibility without blocking delivery. Keep all existing
callers on visible-by-default behavior until task 02.

## In scope

Extend the existing migration and projection with internal pending ownership
and visibility. Keep proof keys intact and gate both list queries and callback
eligibility. Implement conditional resolution and abandoned-owner recovery.
Use the same SQL contracts for SQLite and PostgreSQL.

## Out of scope

Provider parsing, enabling admission and browser changes.

## Acceptance

1. Upgrades and ordinary inserts stay visible. Pending and suppressed rows
   are absent from both reads while journal release remains safe.
2. Only the matching attempt can resolve once. Release preserves the key,
   timestamp and text. Distinct equal-text receipts remain independent.
3. Restart exposes orphaned pending rows once, respects deletion and keeps
   committed decisions across replay and transaction rollback.

## Verification

Run from the repository root. Repeat storage checks with a disposable PostgreSQL database via `KANDEV_TEST_POSTGRES_DSN`.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'SessionNotice|StartupModelWarning|ConfigSettlement' ./internal/task/repository/sqlite ./internal/agent/runtime/lifecycle ./internal/agentctl/types/streams ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/codexappserver ./cmd/mock-agent)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/backend/internal/task/repository/sqlite/` use `session_notice.go`,
`agent_delivery.go`, `session_notice_visibility_test.go` and
`agent_delivery_retention_copilot_skill_budget_test.go`. Check
`apps/backend/internal/task/models` for projection result changes.

## Dependencies

None.

## Risks

A missed batch read or premature journal release can expose or lose a warning.

## Parallelism

Sequential.

## Inputs

Use the [plan test mapping](plan.md#tests), [provider notices](../../specs/agents/requirements/acp-session-events.md)
and [startup model warnings](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).

## Results

Implemented internal visibility and pending attempt ownership in
`task_session_notices`, filtered both notice reads and changed callbacks,
added idempotent attempt resolution and startup recovery of abandoned pending
rows. Added `TestSessionNoticeVisibility` (both reads, both SQL engines when
configured, resolution, retention and deletion),
`TestSessionNoticeVisibilityUpgradeKeepsLegacyRows` and
`TestSessionNoticeVisibilityRollbackKeepsPendingWithheld`.

Verification:

- `go test -trimpath -tags fts5 -race -count=1 -run 'SessionNotice|StartupModelWarning|ConfigSettlement' ./internal/task/repository/sqlite ./internal/agent/runtime/lifecycle ./internal/agentctl/types/streams ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/codexappserver ./cmd/mock-agent` passed.
- `go run -trimpath ./cmd/sqlguard ./internal` passed.
- `go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance` passed.
- `bash scripts/lint-go-changed` reported zero issues for the changed Go files.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.

Coverage note: the complete `internal/task/repository/sqlite` race package
passed with `-parallel 2 -timeout 20m` (750s). PostgreSQL execution remains
gated by `KANDEV_TEST_POSTGRES_DSN`.
