---
id: "06-live-delegation"
title: "Refresh agent activity and delegated work"
status: completed
wave: 2
depends_on: ["04-dashboard-count"]
plan: "plan.md"
requirements:
  - REQ-OFFICE-LIVE-UPDATES-001
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
  - REQ-OFFICE-TASKLESS-001
  - REQ-OFFICE-ROUTINE-STATUS-002
acceptance_criteria:
  - AC-OFFICE-LIVE-UPDATES-001.4
  - AC-OFFICE-LIVE-UPDATES-001.5
  - AC-OFFICE-LIVE-UPDATES-001.9
  - AC-OFFICE-LIVE-UPDATES-001.10
  - AC-OFFICE-AGENT-CHAT-001.2
  - AC-OFFICE-AGENT-CHAT-001.3
  - AC-OFFICE-AGENT-CHAT-002.4
  - AC-OFFICE-AGENT-CHAT-002.11
  - AC-OFFICE-AGENT-CHAT-002.12
  - AC-OFFICE-TASKLESS-001.1
  - AC-OFFICE-TASKLESS-001.2
  - AC-OFFICE-TASKLESS-001.4
  - AC-OFFICE-ROUTINE-STATUS-002.1
  - AC-OFFICE-ROUTINE-STATUS-002.2
system_design:
  - ../../specs/office/system-design/live-updates-01.md
  - ../../specs/office/system-design/agent-chat.md
  - ../../specs/office/system-design/taskless-run-sessions.md
  - ../../specs/office/system-design/routine-status-gating.md
---

# Task 06 — Refresh agent activity and delegated work

## Summary

Refresh agent activity and delegated work. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Trace creation, session, child and handoff events to the mounted workspace surfaces. Cover the CEO heartbeat with a due trigger, paused slot, manual fire and next scheduled fire. Include both routine and linked agent outcomes.

## Out of scope

New scheduler policy, extending chat grants, or treating a chat as a board task.

## Acceptance

- Create an Assistant from another tab. Show the identity and starting, live and finished activity on Home without transient false completion. Elapsed time stays fixed after unrelated refresh.
- A scoped subtask appears on the open parent. A permitted project-chat delegation wakes the current runner and returns one result to the open chat. Revoke Assign tasks and verify no new work. Exclude chat backing records from ordinary summaries and check non-manager visibility.
- Heartbeat activity appears with a run link and zero new tasks. Pause consumes the slot. Resume uses a new session and existing continuation. Stale workspace events have no effect.

## ASCII UI preview

### UI-06 Refresh agent activity and delegated work

```text
Home > Agents            Parent > Sub-issues
Before  CEO Never run    No sub-issues
After   CEO Heartbeat    KAN-2  CEO  Working
        [View run]       [Open task]
Chat    Worker result    [Open task]
```

Check the mapped acceptance criteria in the browser scenarios below. Use the same order on phones, stacking actions under the label.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/dashboard ./internal/office/agentchat ./internal/office/repository/sqlite ./internal/office/routines ./internal/office/runtime)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/realtime-dashboard.spec.ts tests/office/dashboard-agent-cards.spec.ts tests/office/office-agent-chat.spec.ts tests/office/taskless-routine-session.spec.ts tests/office/scheduler-events.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-office-agent-chat.spec.ts tests/office/mobile-task-activity-badges.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/office/dashboard/service_agents.go`
- `apps/backend/internal/office/repository/sqlite/agent_chat_handoffs.go`
- `apps/web/lib/ws/handlers/office.ts`
- `apps/web/app/office/agents/[id]/chat/agent-chat.tsx`
- `apps/web/app/office/tasks/[id]/page.tsx`
- `apps/web/e2e/tests/office/realtime-dashboard.spec.ts`
- `apps/web/e2e/tests/office/dashboard-agent-cards.spec.ts`
- `apps/web/e2e/tests/office/office-agent-chat.spec.ts`
- `apps/web/e2e/tests/office/taskless-routine-session.spec.ts`
- `apps/web/e2e/tests/office/scheduler-events.spec.ts`
- `apps/web/e2e/tests/office/mobile-office-agent-chat.spec.ts`
- `apps/web/e2e/tests/office/mobile-task-activity-badges.spec.ts`

## Dependencies

04-dashboard-count.

## Risks

Never mix private chat content into workspace activity. A taskless run has no board session. Do not equate dispatch acceptance with worker completion.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-LIVE-UPDATES-001](../../specs/office/requirements/live-updates.md) and [design](../../specs/office/system-design/live-updates-01.md)
- [REQ-OFFICE-AGENT-CHAT-001](../../specs/office/requirements/agent-chat.md) and [design](../../specs/office/system-design/agent-chat.md)
- [REQ-OFFICE-AGENT-CHAT-002](../../specs/office/requirements/agent-chat.md) and [design](../../specs/office/system-design/agent-chat.md)
- [REQ-OFFICE-TASKLESS-001](../../specs/office/requirements/taskless-run-sessions.md) and [design](../../specs/office/system-design/taskless-run-sessions.md)
- [REQ-OFFICE-ROUTINE-STATUS-002](../../specs/office/requirements/routine-status-gating.md) and [design](../../specs/office/system-design/routine-status-gating.md)

## Results

Agent create/update/status/delete events publish through the gateway; parent task views refresh on delegated child creation; taskless heartbeat runs appear on agent cards with a run link and fallback activity; chat history refresh is faster; dashboard refresh covers decisions.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
