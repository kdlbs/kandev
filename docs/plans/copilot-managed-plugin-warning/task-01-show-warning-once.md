---
id: "01-show-warning-once"
title: "Show the Copilot warning once"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-008.1
  - AC-AGENTS-ACP-SESSION-EVENTS-008.2
  - AC-AGENTS-ACP-SESSION-EVENTS-008.3
  - AC-AGENTS-ACP-SESSION-EVENTS-008.4
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Task 01. Show the Copilot warning once

## Summary

Project the verified Copilot marketplace warning as a session status. Display
the first occurrence once and leave prompt activity to the usual paths.

## In scope

1. Add an idle replay case in the ACP adapter suite. Use a sanitized single
   Copilot chunk with the continuation warning. Keep the routine `Info` and
   interrupted-tool recovery tests as regression guards.
2. Emit a session-scoped warning event. Route it before prompt observers and
   assistant activity in the adapter and lifecycle manager.
3. Add the nullable timestamp to the session schema and detail projection.
   Use the same conditional write in canonical and legacy delivery. Commit
   canonical delivery with its inbox cursor and verify retention of the
   session marker before pruning.
4. Send the first committed timestamp through the session-detail subscription.
   Render a localized status row at that time. Keep the row outside unread
   divider selection and out of the persisted message list.
5. In the **Manage session state** section of `docs/public/sessions-and-review.md`,
   explain that Copilot uses its current plugin setup and the warning appears
   once in the session.

## Out of scope

- Rewriting past transcript rows or turns.
- General ACP notice support and arbitrary plugin warnings.

## Acceptance

1. Only a live, bound Copilot frame with the verified marketplace continuation
   format and no message ID enters the warning path. Regular text, input
   requests, blocking failures, and other agents follow their usual paths.
2. On SQLite and PostgreSQL, the first accepted event commits one timestamp
   with its cursor. Repeats, restart, and concurrent delivery keep that value.
   An idle or active-turn warning emits zero turn, attention, or input events.
3. A single readable row appears on desktop and phone across reconnect and
   reload. It creates zero **New** dividers or unread badges. A later reply
   follows normal chat, turn, and unread handling.

## ASCII UI preview

**UI-01. Copilot session transcript after two idle marketplace retries**

```text
Agent    Here is the current progress.
 (i)     Copilot could not refresh your organization's plugins.
         It will continue with the current setup.
```

The row wraps at phone width and scrolls with the transcript. Use
full-opacity `text-muted-foreground` and the inline Copilot interruption style.
[Full preview](plan.md#ascii-ui-preview)

## Verification

Run the focused regression tests before implementation. The expected adapter
failure is two ordinary assistant chunks after two idle warnings. The expected
repository failure is a message row that starts a turn and qualifies as unread.

```bash
go -C apps/backend test -trimpath -race -count=1 \
  -run 'TestCopilot(ManagedPluginsWarning|OrgPluginNotices|InterruptedToolRecovery|InterruptedToolStatusProjection|InterruptionWithoutOwnedTurnProjectsAsOrdinaryText)' \
  ./internal/agentctl/server/adapter/transport/acp \
  ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite ./internal/orchestrator
go -C apps/backend run ./cmd/sqlguard ./internal
go -C apps/backend test -trimpath -race -count=1 ./internal/persistence/storeconformance
pnpm --dir apps/web exec vitest run \
  lib/session-unread-divider.test.ts \
  lib/ws/handlers/copilot-managed-plugins-warning.test.ts
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium \
  tests/chat/copilot-managed-plugins-warning.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome \
  tests/chat/mobile-copilot-managed-plugins-warning.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
{
  git diff --name-only --diff-filter=ACMR -z HEAD -- 'apps/backend/**/*.go'
  git ls-files --others --exclude-standard -z -- 'apps/backend/**/*.go'
} | xargs -0 bash scripts/lint-go-changed
git diff --check
```

Set `KANDEV_TEST_POSTGRES_DSN` to a disposable database for the repository and
schema cases. In a fresh worktree, run `pnpm --dir apps install --frozen-lockfile`
before frontend verification.

| Criterion | Focused proof |
| --- | --- |
| `008.1`, `008.4` | `TestCopilotManagedPluginsWarning` checks the fixture, ID-bearing text, the same frame from another dialect, replay during load, and other warnings. |
| `008.2` | `TestCopilotManagedPluginsWarningProjection` checks rollback, two distinct sequences, repeat after reconnect, and stale execution ownership. Cover schema replay and expired journal payloads in the repository suite. |
| `008.3` | `TestCopilotManagedPluginsWarningDoesNotRecordActivity` exercises idle and active turns. `TestCopilotManagedPluginsWarningIsQuiet` records the notification-triggering bus events. |
| `008.1`–`008.3` | Playwright emits two out-of-prompt warnings from the E2E mock Copilot profile. Wait for delivery evidence before checking the single row, turn count, unread indicators, and reload. |
| `008.1`, `008.4` | The phone test checks 4.5:1 text contrast and wrapping. Use the composer to send a mock prompt and check the ordinary reply. |

Start the desktop test with a known read cursor. Deliver the two warnings while
another task is open. Check the target's unread state before opening it. For the
positive control, deliver a mock reply while the target is inactive. Reopen the
session and check that the divider starts at that reply.

## Files likely touched

- ACP conversion and tests in
  `apps/backend/internal/agentctl/server/adapter/transport/acp/`.
  Start with `dialect_copilot.go`, `adapter_updates.go`, and
  `adapter_copilot_interruption_test.go`.
- Event definition in `apps/backend/internal/agentctl/types/streams/agent.go`
  and attribution guard in `apps/backend/internal/agentctl/server/process/manager.go`.
- Canonical delivery and activity routing in
  `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go`,
  `streams_events.go`, and `manager_events.go` in the same package.
- Persistence in
  `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`,
  `agent_delivery_retention_proof.go`, `session.go`, `base_schema.go`, and
  `base_migrations.go` in that package. Follow the existing task store
  descriptor and upgrade coverage.
- Session model and DTO in `apps/backend/internal/task/models/models.go` and
  `apps/backend/internal/task/dto/dto.go`. Use the session subscription in
  `apps/backend/internal/gateway/websocket/session_notifications.go` and
  stream handling in `apps/backend/internal/orchestrator/event_handlers_streaming.go`.
- Web session state in `apps/web/lib/types/http.ts`,
  `apps/web/lib/state/slices/session/session-merge.ts`, and `apps/web/lib/ws/handlers/`.
- Status placement in `apps/web/components/task/chat/use-chat-panel-state.ts`,
  `apps/web/hooks/transcript-status-placement.ts`, and
  `apps/web/lib/session-unread-divider.ts`. Reuse the pattern in
  `apps/web/components/task/chat/messages/status-message.tsx`. Add the localized
  copy to `apps/web/src/locales/*/task.json`.
- Mock fixture in `apps/backend/cmd/mock-agent/` and specs in
  `apps/web/e2e/tests/chat/`. Reuse the Copilot fixture environment from the
  interrupted-tool status tests.
- `docs/public/sessions-and-review.md`.

## Dependencies

The existing canonical inbox projection and session-detail subscriptions
provide the persistence and publication boundaries.

## Risks

- Copilot releases can change the warning text. Keep the matcher narrow and
  show unknown formats as ordinary output.
- The warning needs an empty turn and submission ID even during a prompt.
- Use a fresh session view to verify restart persistence and the original
  timestamp.

## Parallelism

Sequential.

## Inputs

- [Issue #5596](https://github.com/kdlbs/kandev/issues/5596)
- [ACP session events requirements](../../specs/agents/requirements/acp-session-events.md)
- [ACP session events system design](../../specs/agents/system-design/acp-session-events.md#copilot-managed-plugin-refresh-warnings)
- [Lifecycle evidence checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md)
- [Related Copilot recovery tests](../copilot-interrupted-tool-notice/plan.md#tests)

## Results

- `TestCopilotManagedPluginsWarning` and the existing routine-notice and
  interruption cases passed in the ACP adapter package.
- `TestCopilotManagedPluginsWarningProjection` passed on SQLite, including
  repeat delivery, replay, and a late legacy write.
- `TestCopilotManagedPluginsWarningDoesNotRecordActivity` passed for idle and
  active-turn delivery.
- `TestCopilotManagedPluginsWarningIsQuiet` and the durable-first projection
  case passed with one committed timestamp and no repeated publication. The
  first-write result comes from the projection transaction; ordinary events
  keep callback-before-projection ordering.
- `TestCopilotManagedPluginsWarningRetentionRequiresSessionMarker` passed for
  SQLite and Postgres. An eligible warning retires behind ordinary events; a
  missing session marker keeps its receipt.
- Matcher negatives reject a recognized header followed by assistant or
  blocking text.
- The subscription-ready snapshot reconciliation and same-turn chronological
  placement have focused web coverage. Review follow-up added bounded
  readiness retries, stale-snapshot warning retention, the shared Nano-aware
  timestamp parser, and preparation-progress anchor coverage.
- The previous-stable upgrade suite proves the new session column is added
  with a NULL value on SQLite and PostgreSQL.
- Web unit tests for the handler, unread divider, and status row passed.
- `go build ./...`, `go test ./internal/persistence/storeconformance`,
  `go run ./cmd/sqlguard ./internal`, the changed-package lint, and
  `git diff --check` passed.
- `pnpm run typecheck`, `pnpm run i18n:check`, the targeted Oxlint pass, the
  specification catalog and linter, and public-doc validation passed.
- Playwright passed on desktop and phone with `--no-build`:
  `tests/chat/copilot-managed-plugins-warning.spec.ts` and
  `tests/chat/mobile-copilot-managed-plugins-warning.spec.ts`.
- The desktop check used a known read cursor and confirmed two idle warnings
  add no turn or unread marker. The phone check confirmed one row, wrapping,
  contrast, reload persistence, and a normal reply.
- The CI follow-up brought in the recovery fixture update from `main` and
  held workspace root-file reads until the explicit recovery response. The
  fixture unit tests and all four desktop and phone recovery cases passed.
- The mobile task MCP test waits for the Advanced button to reach its 44 px
  touch target. That test and the mobile Copilot test each passed three runs
  with Playwright retries disabled.
- The mobile onboarding test uses the same agent catalog for HTTP responses
  and WebSocket updates. The phone-to-tablet case passed three runs with
  Playwright retries disabled.
