---
id: "02-summaries"
specification_version: 1
title: "Task and session summaries"
status: done
wave: 2
depends_on: ["01-status"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-001
acceptance_criteria:
  - AC-PLUGINS-CHAT-001.2
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 02 · Task and session summaries

## Summary

Extend the same SDK resource with read-only pages and openTask. Prove it independently with existing authorized plugins.

## In scope

Page, change order, reconnect and attempt mismatched session opens and unsupported host calls.

## Out of scope

Step moves and board rendering.

## Acceptance

Pages restart without duplicates, invalidate on events and open only matching details with current authority.

## Scenarios

```json
{"version":1,"inputs":["apps/packages/plugin-sdk/src/index.ts","apps/web/lib/plugins/host-data.ts","apps/web/lib/plugins/host-summaries.test.ts","apps/backend/internal/plugins/summaries.go","apps/backend/internal/plugins/summaries_test.go"],"scenarios":[{"id":"summaries","ac":["AC-PLUGINS-CHAT-001.2"],"owner":"02-summaries","setup":"Seed two workspaces and 51 tasks with multiple sessions","action":"Page, change order, reconnect and attempt mismatched session opens and unsupported host calls","expected":"Pages restart without duplicates, invalidate on events and open only matching details with current authority","check":"Assert TestSummaryScope responses and host-summaries.test.ts \u201cnavigation\u201d counts","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

AC-PLUGINS-CHAT-001.2 · Seed two workspaces and 51 tasks with multiple sessions. Assert TestSummaryScope responses and host-summaries.test.ts “navigation” counts. Keep the focused test output as nonvisual evidence.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'TestSummaryScope')
pnpm --dir apps/web test lib/plugins/host-summaries.test.ts
```

## Files likely touched

- `apps/packages/plugin-sdk/src/index.ts`
- `apps/web/lib/plugins/host-data.ts`
- `apps/web/lib/plugins/host-summaries.test.ts`
- `apps/backend/internal/plugins/summaries.go`
- `apps/backend/internal/plugins/summaries_test.go`

## Dependencies

01-status.

## Risks

A cursor reused across workspaces could reveal titles.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-001. See scenario inputs for the verification boundary.

## Results

Done. `host.dataV1` adds paged `tasks`, `sessions` and `openTask` with shared resources keyed by workspace, arguments and cursor. Kanban, task-session and reconnect hints refresh reads; invalid cursors surface as `invalidCursor`. `openTask` checks `open-target` before navigating and drops replies after a workspace switch. Covered by `host-summaries.test.ts` and `TestSummaryScope*`.
