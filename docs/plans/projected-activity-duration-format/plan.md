---
created: 2026-12-28
status: implemented
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Implementation Plan: Readable durations on summarized activity rows

## Overview

Settled activity rows that are rendered from a history summary show raw seconds
("49 tool calls · 342s"). AC-UI-COMPACT-ACTIVITY-004.5 requires hours, minutes
and seconds ("5m 42s"). Rows built from loaded messages already comply.

Root cause: `projectedDescription` in
`apps/web/components/task/chat/messages/turn-group-message.tsx` concatenates the
rounded seconds with the seconds unit instead of calling `formatPromptDuration`,
which `durationSuffix` in the same file uses.

## Scope

### In scope

- Format the summarized row duration like the other settled rows.

### Out of scope

- Showing the last turn's duration in a new place.
- Turn timing, rounding, requirement, or design changes.
- A new browser test: the change is text formatting in a component shared by
  desktop and phone, with no layout change.

## Technical approach

Extract the `formatPromptDuration` call with the three existing
`task:durationUnit*` keys into one helper in `turn-group-message.tsx`, and use it
in both `durationSuffix` and `projectedDescription`. No new copy.

## ASCII UI preview

UI-01: settled summarized activity row (same on desktop and phone).

```text
Before:  [tools] 49 tool calls · 342s
After:   [tools] 49 tool calls · 5m 42s
```

## Tests

AC-UI-COMPACT-ACTIVITY-004.5: a component test in
`turn-group-projected-duration.test.tsx` renders a summarized group at 342000 ms and
expects "5m 42s".

## Work orders

- [x] [Task 01: Format summarized row durations](task-01-format-duration.md)

## Verification results

Task 01: 27 turn-group tests, lint, format and typecheck pass; desktop and phone
rendering checked on a local mock instance.

## Risks

- A summarized row under one second still omits the duration; keep that guard.
