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

Show the task 01 endpoints in the Needs-you inbox and in Settings, Workspace, only while the
workspace opts in, and close a question when its late answer was admitted.

## In scope

- `listUnansweredClarificationInbox`, `closeUnansweredClarificationInboxBundle`, and
  `markClarificationInboxLateAnswer` with wire types that mirror
  `inbox_unanswered_handlers.go`.
- The Needs-you "Unanswered (agent not waiting)" section and row: expand to answer through the
  existing late-answer overlay, close, open task, and the explicit send-to-task choice when the
  asking session ended. The section renders nothing while the active workspace's setting is off.
- `useLateClarificationMessage`: an optional target session, a `late:<pending_id>:<uuid>` client
  message id, and a best-effort late-answer close after admission while the setting is on.
- The two workspace fields on the workspace types, the update action, and the `workspace.*` event
  handler (key presence, like the idle policy).
- A Settings, Workspace card saved through the shared settings bar as a partial update, with
  strings in every shipped locale.

## Acceptance

1. With the setting off, the inbox makes no unanswered request and shows no section, and a late
   answer makes no close request.
2. With it on, unanswered rows list, close, and answer; a 409 on close refreshes the list instead of
   failing.
3. The settings card sends only changed fields and blocks saving a retention outside 1 to 90.

## Verification

```bash
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec vitest run components/needs-you-inbox/needs-you-inbox-unanswered-section.test.tsx app/settings/workspace/workspace-unanswered-inbox-settings.test.tsx app/settings/workspace/workspace-unanswered-inbox-draft.test.ts lib/ws/handlers/workspaces-unanswered-inbox.test.ts hooks/use-late-clarification-message.test.tsx hooks/use-late-clarification-message.unanswered.test.tsx)
```

## Completion report

- Section, row, settings draft and card, workspace event handling, and the late-answer close are
  covered by the unit tests above.
- No E2E spec is added here; the browser flow needs a seeded superseded question and remains a
  possible follow-up.

## Files likely touched

- `apps/web/components/needs-you-inbox/needs-you-inbox-unanswered-section.tsx`
- `apps/web/components/needs-you-inbox/needs-you-inbox-unanswered-row.tsx`
- `apps/web/app/settings/workspace/workspace-unanswered-inbox-settings.tsx`
- `apps/web/hooks/use-late-clarification-message.ts`
