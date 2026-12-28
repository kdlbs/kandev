---
created: 2026-12-27
status: implemented
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-004
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
legacy_specs: []
---

# Implementation Plan: Wakeups paused chip

## Overview

Make the paused-wakeups control look and behave like the other items above the composer.

## Scope

### In scope

- One status item that opens the explanation and Allow wakeups.
- Shorter explanation in every supported locale, and the public guide.

### Out of scope

- The blocked-wakeup alert and Resume agent.
- When a hold starts or ends.

## Technical approach

Reuse the shared composer status style, the popover and the drawer. The existing action hook, hold state and server behavior do not change. No setting or dependency is added.

## ASCII UI preview

The amber label, content order and touch sizes are required. Spacing is illustrative.

UI-01: Held session (004.1, 004.2, 004.5)

```text
Row, desktop and phone
  (activity) 3 background   (pause) Wakeups paused   (stack) 1 queued

Opened, desktop popover              Opened, phone drawer
+-------------------------------+    +-------------------------------+
| Wakeups paused                |    |             ----              |
| Background jobs keep running  |    | Wakeups paused                |
| but won't restart the agent.  |    | Background jobs keep running  |
| Send a message to continue.   |    | but won't restart the agent.  |
| [Allow wakeups]               |    | Send a message to continue.   |
+-------------------------------+    | [       Allow wakeups       ] |
                                     +-------------------------------+
```

## Tests

| Criterion | Evidence |
| --- | --- |
| 004.1, 004.2, 004.4, 004.5 | `wakeup-hold.test.tsx` |

## E2E tests

| Criterion | File | Project |
| --- | --- | --- |
| 004.1, 004.2, 004.3, 004.4 | `wakeup-hold.spec.ts` | chromium |
| 004.3, 004.5 | `mobile-wakeup-hold.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Show one paused control](task-01-paused-chip.md)

## Verification results

Passed: 24 focused unit tests, typecheck, lint, translation checks, and two desktop and one phone browser test on macOS. Hosted CI and physical phones were not tested.

## Decisions

- 2026-12-27: The user chose one control that opens the details over an inline Allow button, after comparing mockups. Allowing wakeups takes one more click. Sending a message still ends the hold directly.

## Risks

- The control disappears when the hold ends, so desktop focus must move to the composer instead of being lost.
