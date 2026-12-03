---
id: "02-unanswered-inbox-web"
title: "Unanswered clarification inbox: web"
status: done
wave: 2
depends_on:
  - "01-unanswered-inbox"
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-UNANSWERED-001
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.1
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.3
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.4
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.5
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.7
  - AC-TASKS-CLARIFICATION-UNANSWERED-001.9
system_design:
  - ../../specs/tasks/system-design/clarification-active-lifecycle.md
---

# Task 02: Unanswered clarification inbox: web

## Summary

Show the task 01 endpoints in the Needs-you inbox when the installation enables
`features.needsYouInbox`. Close a question after admission of its late answer. The server applies the
fixed 14-day window to reads and actions.

## In scope

- `listUnansweredClarificationInbox`, `closeUnansweredClarificationInboxBundle`, and
  `markClarificationInboxLateAnswer` with wire types that mirror
  `inbox_unanswered_handlers.go`.
- The Needs-you "Unanswered (agent not waiting)" section and row: expand to answer through the
  existing late-answer overlay, close, open task, and the explicit send-to-task choice when the
  asking session ended. The existing Inbox toggle gates the section.
- `useLateClarificationMessage`: an optional target session, a `late:<pending_id>:<uuid>` client
  message id, and a best-effort late-answer close after admission while Inbox is enabled.

## Acceptance

1. With the Inbox toggle off, the inbox makes no unanswered request and shows no section, and a late
   answer makes no close request.
2. With it on, unanswered rows list, close, and answer; a 409 on close refreshes the list instead of
   failing.
3. The list and actions use the server's fixed 14-day window.

## Verification

```bash
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec vitest run components/needs-you-inbox/needs-you-inbox-unanswered-section.test.tsx app/needs-you-inbox/needs-you-inbox-page-client.test.tsx hooks/use-late-clarification-message.test.tsx hooks/use-late-clarification-message.unanswered.test.tsx)
```

## Completion report

- The section, row actions, and late-answer admission use the existing Inbox toggle.
  The focused tests cover the enabled and disabled paths.
- No E2E spec is added here; the browser flow needs a seeded superseded question and remains a
  possible follow-up.

## Files likely touched

- `apps/web/components/needs-you-inbox/needs-you-inbox-unanswered-section.tsx`
- `apps/web/components/needs-you-inbox/needs-you-inbox-unanswered-row.tsx`
- `apps/web/hooks/use-late-clarification-message.ts`
