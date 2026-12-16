---
id: "02-visible-refresh"
title: "Expose refresh status in the visible conversation"
status: done
wave: 2
depends_on: ["01-history-latency"]
plan: plan.md
requirements:
  - REQ-UI-TASK-NAVIGATION-RESPONSIVENESS-001
acceptance_criteria:
  - AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.19
system_design:
  - ../../specs/ui/system-design/cached-task-reopen.md
---

# Expose refresh status in the visible conversation

Extend desktop and mobile task-switch efficiency tests with the existing correlated message-list response hold. With a long cached transcript at its newest row, assert that the selected chat contains an in-viewport refresh status. Release the response and assert the new marker replaces the stale view and the status clears. Repeat a switch before settlement. Verify ordinary fast returns do not flash and that an error exposes the existing recovery action.

Use the session-entry lifecycle in `apps/web/hooks/domains/session/use-session-messages.ts`. Distinguish entry from background work if needed. Render the localized status in shared chat chrome outside the scroll owner in `apps/web/components/task/chat/message-list-native.tsx` or its panel owner. Use the existing spinner primitive with a text alternative and reduced-motion support. Preserve the cold-load row in `message-list-shared.tsx` and avoid duplicate announcements. Check phone navigation through its task picker and update all locales.

## Verification

From `apps/web` run `pnpm e2e:run --host --shards 1 --project chromium tests/task/task-switch-efficiency.spec.ts`.
Also run `pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-switch-efficiency.spec.ts`.

## ASCII UI preview

Desktop chat pane and phone conversation header during entry refresh:

```text
Conversation     Updating conversation...
-----------------------------------------
[cached messages at current scroll position]
```

The status stays in view while the transcript scrolls. The wording is illustrative.

## Results

Desktop Chromium and the mobile Chrome project passed the held-response
regression, including switching away and retrying a failed refresh. The
existing alignment checks cover the cached status and the manual recovery
spinner. A fake-clock test covers feedback suppression for a refresh that
settles before the display delay.

Physical-device validation was unavailable. The phone coverage used Playwright mobile Chrome emulation.
