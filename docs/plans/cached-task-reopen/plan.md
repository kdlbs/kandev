---
status: done
created: 2026-11-30
requirements:
  - REQ-UI-TASK-NAVIGATION-RESPONSIVENESS-001
system_design:
  - ../../specs/ui/system-design/cached-task-reopen.md
---

# Reopen a changed task

An isolated Chromium probe opened A, selected B, added 150 tool rows and a final marker to A, then reopened A from the sidebar. With short cached history the latest marker appeared at 537 ms. With 150 older cached messages it appeared at 777 ms. Timing starts before the automated click. Each number represents one run.

Holding only the latest history response for 4.5 seconds kept the long transcript stale from the first sample at 383 ms until the new marker at 5,309 ms. The conversation loading row appeared above the message rows, outside the viewport. The short transcript showed the row. This isolates the feedback defect. The natural runs did not establish the cause of the reported multi-second delay. Direct fixture writes exercise history catch-up and do not reproduce a large live event replay.

1. [Measure and reduce time to current history](task-01-history-latency.md).
2. [Keep entry refresh feedback visible](task-02-visible-refresh.md).

Preserve durable replay ordering, scroll position and single-request ownership. The timing work uses repeated unthrottled comparisons. The feedback work uses a held response to prove the visible transition.

## Implementation results

The shared Markdown cache now retains static agent reply trees under their
renderer configuration. In the ten-switch Chromium benchmark, median
click-to-current-message time fell from 1,201 ms to 601 ms.

The cached refresh status appears after 250 ms in the conversation pane.
It stays above the scroll area and clears when the read settles or the
reader switches tasks. A failed history read places the existing Retry action
in view.

## ASCII UI preview

Desktop chat pane and phone conversation header during entry refresh:

```text
Conversation     Updating conversation...
-----------------------------------------
[cached messages at current scroll position]
```

The status stays in view while the transcript scrolls. The wording is illustrative.
