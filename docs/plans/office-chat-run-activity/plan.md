---
created: 2026-12-02
status: draft
requirements:
  - REQ-OFFICE-CHAT-ACTIVITY-001
system_design:
  - ../../specs/office/system-design/chat-run-activity.md
legacy_specs: []
---

# Show activity for a sent Office chat message

[Work order 01](task-01-show-comment-run-activity.md) connects the existing
per-comment run data to one inline disclosure and verifies it end to end.
Keep this a single vertical slice. The primary risk is crediting an event from
a reused session to the wrong message. Unproven events fall back to the
comment's own run projection.

## ASCII UI preview

UI-01: Office Chat under the latest owner comment with an active run

```text
You
Which jobs are ready to playtest?
  Running   Last activity 8s ago   [v]

Expanded
  Running   Last activity 8s ago   [^]
    10:42:18  Turn step recorded
    10:42:06  Agent action recorded
    10:42:01  Run claimed
```

The phone view uses the same order, wraps the activity age as needed, and
provides a touch-size disclosure. Status labels vary with evidence per
AC-OFFICE-CHAT-ACTIVITY-001.1–.3. The displayed timestamps are examples.
