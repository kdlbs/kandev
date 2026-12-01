---
created: 2026-12-01
status: done
requirements:
  - REQ-OFFICE-TASKS-001
system_design:
  - ../../specs/office/system-design/tasks-01.md
legacy_specs: []
---

# Accurate Office task badges

Use one PR for the related workflow wording and runtime indicator changes.
The status color and the task's workflow remain usable when the activity badge
is absent. The change applies to the Office task list and advanced task header.

[Work order 01](task-01-show-task-activity.md) covers the existing activity
projection, the shared badge, and the regression tests. First verify the
initial list response, then verify the start and stop transitions in place.
The risk is displaying stale or missing activity after a cold load or
reconnect. Use the existing revision-aware task read and event path and
exercise a task that was already running before navigation.

## ASCII UI preview

UI-01: Office Tasks list and advanced task header

Before, the list could report activity from workflow status alone:

```text
KAN-9   Project Lead - WildStar           Live
KAN-29  Package and playtest both jobs    Ready
```

Proposed examples with no active sessions:

```text
KAN-9   Project Lead - WildStar
KAN-29  Package and playtest both jobs    In review
```

When a session starts on KAN-29:

```text
KAN-9   Project Lead - WildStar
KAN-29  Package and playtest both jobs    Live
```

The phone uses the same inline status treatment with a shorter visible title.
The same badge appears in the advanced header. This view covers
AC-OFFICE-TASKS-001.10 through AC-OFFICE-TASKS-001.12.
