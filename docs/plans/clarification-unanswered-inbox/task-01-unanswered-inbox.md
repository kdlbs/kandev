---
id: "01-unanswered-inbox"
title: "Unanswered clarification inbox: backend"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-UNANSWERED-001
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.1
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.2
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.3
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.4
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.5
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.6
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.7
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.8
system_design:
  - ../../specs/tasks/system-design/clarification-active-lifecycle.md
---

# Task 01: Unanswered clarification inbox: backend

## Summary

Keep questions from superseded turns answerable as ordinary messages when the Inbox toggle is on.
Close the question when Kandev accepts a late answer. Let agents see their earlier questions before
they ask again.

## In scope

- Gate HTTP, MCP, and duplicate merging with `features.needsYouInbox`.
- `ListUnansweredClarificationBundles`, `CloseUnansweredClarificationBundle`, and
  `MergeUnansweredClarificationDuplicates` share a fixed 14-day cutoff.
- `GET /api/v1/clarification-inbox/unanswered`, `POST .../unanswered/:pendingId/close`, and
  `POST .../unanswered/:pendingId/late-answer`.
- `include_unanswered` and per-bundle `state` on `list_pending_questions_kandev`.

## Acceptance

1. With the Inbox toggle off, the unanswered routes are unavailable and the merge hook is disabled.
   MCP returns the original active list even if a caller requests unanswered questions.
2. With the Inbox toggle on, the repository lists eligible questions through the 14-day cutoff.
   The same cutoff applies to close, late-answer close, and duplicate merge.
   Listing a question leaves its stored metadata intact.
3. A late answer closes only its own question and defaults to the asking session; another session of
   the same task is accepted only after the asking session ended.

## Verification

Set `KANDEV_TEST_POSTGRES_DSN` to include PostgreSQL in the repository tests.

```bash
(cd apps/backend && go test -tags fts5 -trimpath ./internal/task/repository/sqlite -run 'Unanswered|LateAnswer' -count=1)
(cd apps/backend && go test -tags fts5 -trimpath ./internal/clarification -count=1)
(cd apps/backend && go test -tags fts5 -trimpath ./internal/mcp/handlers -count=1)
(cd apps/backend && go test -tags fts5 -trimpath ./internal/backendapp -run 'TestInboxToggleControlsUnansweredMCPAndDuplicateMerge' -count=1)
```

## Completion report

- The SQLite and PostgreSQL repository tests passed.
  Coverage includes the age cutoff, late-answer admission, and duplicate merging.
- Handler tests cover listing, closing, and late-answer targets.
  They also cover bundle access, task-write access, prompt access, and unconfirmed admission.
- The backend wiring test covers the MCP response and the duplicate write with the Inbox toggle off and on.
- Late-answer receipt validation establishes a user-message admission for the task and session. It
  does not establish that the caller and sender are the same person.
- The web section is task 02.

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/clarification_unanswered_query.go`
- `apps/backend/internal/clarification/inbox_unanswered_handlers.go`
- `apps/backend/internal/mcp/handlers/question_unanswered.go`
