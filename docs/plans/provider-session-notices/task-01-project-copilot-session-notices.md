---
id: "01-project-copilot-session-notices"
title: "Project and show Copilot notices through the shared path"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
  - REQ-AGENTS-ACP-SESSION-EVENTS-009
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.1
  - AC-AGENTS-ACP-SESSION-EVENTS-003.2
  - AC-AGENTS-ACP-SESSION-EVENTS-003.3
  - AC-AGENTS-ACP-SESSION-EVENTS-003.5
  - AC-AGENTS-ACP-SESSION-EVENTS-003.6
  - AC-AGENTS-ACP-SESSION-EVENTS-003.7
  - AC-AGENTS-ACP-SESSION-EVENTS-003.8
  - AC-AGENTS-ACP-SESSION-EVENTS-008.1
  - AC-AGENTS-ACP-SESSION-EVENTS-008.2
  - AC-AGENTS-ACP-SESSION-EVENTS-008.3
  - AC-AGENTS-ACP-SESSION-EVENTS-009.1
  - AC-AGENTS-ACP-SESSION-EVENTS-009.2
  - AC-AGENTS-ACP-SESSION-EVENTS-009.3
  - AC-AGENTS-ACP-SESSION-EVENTS-009.4
  - AC-AGENTS-ACP-SESSION-EVENTS-009.5
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Project and show Copilot notices through the shared path

## Summary

Deliver the shared session notice path from structured Copilot input to
transcript. Use the existing two conditions and a separate advisory category
to verify it.

## In scope

- Normalize `skill_budget` and `managed_plugins` in the Copilot dialect. Reuse
  exact echo pairing, startup FIFO ownership, and the verified plugin fallback.
- Normalize other eligible Copilot display warnings to receipt-keyed occurrences.
  Exercise a documented category such as `mcp`, and cover rejection of a
  request-linked or action-bearing event from the advisory path.
- Commit session notice rows and receipts together. Backfill and replay the
  released managed-plugin warning. Prove retention and rollback with both
  database engines.
- Publish committed rows through session detail and its subscription. Load
  the rows in task boot state and quick-chat snapshots. Render
  both conditions using one row type and merge higher revisions by row key.

## Out of scope

- Standard ACP notice advertisement and native Codex intake, which Task 02 owns.
- Other text signatures and rewrites of turn-backed message history.

## Acceptance

1. Both Copilot conditions and other structured advisories use one normalized
   event, projector, and renderer. Plugin native and fallback frames share a
   key. A qualified skill-budget warning can consume its exact pair.
2. A failed projection leaves the receipt eligible for retry. A duplicate,
   backfill, or stale owner produces the correct single row or skipped receipt.
   Read and subscription access follows the owning task.
3. Existing and new sessions show the committed warnings at the first
   positions on desktop and phone. Changed skill-budget text updates in place.
   Turn and unread counters reflect ordinary conversation activity.

## ASCII UI preview

UI-01 is the warning portion of the [transcript preview](plan.md#ascii-ui-preview).

```text
! Skill prompt budget     3 of 4 skills exceeded the budget.
! Managed plugin refresh  Copilot continued with its current setup.
```

Both notices use the same inline layout. On phones the description wraps
inside the transcript. Each row has its own stable position.

## Verification

Run the repository and upgrade cases against SQLite and the disposable
PostgreSQL database identified by `KANDEV_TEST_POSTGRES_DSN`.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 \
  -run 'SessionNotice|Copilot(SkillBudget|ManagedPlugins)|ClientCapabilities|HTTPListQuickChatSessions|ListQuickChatSessions|BootRouteDataTaskDetailIncludesTaskPageData' \
  ./internal/task/repository/sqlite ./internal/agent/runtime/lifecycle \
  ./internal/agentctl/server/adapter/transport/acp \
  ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agentctl/server/process \
  ./internal/task/handlers ./internal/task/service ./internal/gateway/websocket \
  ./internal/backendapp ./cmd/mock-agent)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance)
(cd apps/web && pnpm exec vitest run lib/ws/handlers/session-notice.test.ts \
  hooks/domains/session/session-state-reconciler.test.ts hooks/use-processed-messages.test.ts \
  hooks/use-processed-messages-skill-budget.test.ts \
  lib/session-unread-divider.test.ts components/task/chat/messages/status-message.test.tsx \
  lib/ws/handlers/git-status-commits.test.ts)
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run i18n:parity
```

Run the [managed browser check](plan.md#browser-verification) for both Copilot
conditions on desktop and phone.

## Files likely touched

- `apps/backend/internal/agentctl/types/streams/agent.go`, ACP Copilot dialect
  and startup binding files, and executor launch configuration.
- `apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go`,
  `durable_delivery_stream.go`, agentctl journal attribution, and the Copilot
  warning event handlers.
- `apps/backend/internal/task/repository/sqlite/` warning and delivery
  projection, schema migration, and retention files. Update the
  `storeconformance` upgrade fixtures and required task schema.
- Session DTO, task detail handlers, event subjects, and WebSocket subscription
  files. Reuse the existing authorization path.
- Web session hydration and merge code, the WebSocket router, chat message
  processing, `status-message.tsx`, unread divider, locales, and Copilot e2e specs.

## Dependencies and risks

The current Copilot implementation in PR #5802 supplies the baseline. Verify
older helper and backend combinations before enabling the new launch capability.
Exercise startup and idle paths and check the same row after reload.

## Results

- The new repository test first failed on the missing projection table.
  The structured Copilot `mcp` test first failed because the adapter dropped it.
- The review tests reproduced a notice trapped after a mismatched ACP resume,
  a warning icon for unknown severity, and inconsistent order on hydration.
- The focused Go race command passed ten packages with
  `KANDEV_TEST_POSTGRES_DSN` set. SQL guard and the full SQLite and PostgreSQL
  `storeconformance` suite passed.
- The Vitest command passed 135 tests in seven files. Type checking, i18n
  checks and parity, changed-file Oxlint, and Prettier checks passed.
- The four Copilot cases in the [managed browser check](plan.md#browser-verification)
  passed. The cases cover skill budget and managed plugins on desktop and phone.
- `bash scripts/lint-go-changed` on the changed Go files and `git diff --check`
  passed. The plan links, requirement IDs, and design references were verified.
