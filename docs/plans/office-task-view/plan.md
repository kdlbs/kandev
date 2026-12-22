---
created: 2026-12-06
status: implemented
requirements:
  - REQ-OFFICE-TASK-VIEW-001
system_design:
  - ../../specs/office/system-design/task-view.md
---

# Organize Office Tasks and remember the view

[One work order](task-01-task-view.md) owns the toolbar, grouped list and
refresh regression. Follow the [requirements](../../specs/office/requirements/task-view.md)
and [design](../../specs/office/system-design/task-view.md). Validate the complete path with three projects, cross-group
children and a second workspace. The main risks are stale settings crossing
workspace boundaries and a project filter that silently misses later pages.

## ASCII UI preview

UI-01, Office > Tasks after refresh. Project names and task titles are illustrative.

```text
[Filter]  [Sort: Title, ascending]  [Group by: Project]
What Remains
  Combat lab
WildStar
  Outpost patrol
```

Opening Filter exposes Project with All and one entry per workspace project.
Selecting WildStar leaves only its section. Phones use the same section order
and open the filters in a drawer with one scroll area. Group headings are
accessible headings.

```text
UI-01, phone
[New Task]  [Show system tasks]
[Search]
[List] [Board] [Nesting] [Filter] [Sort] [Group by]
WildStar
  Outpost patrol

Filter drawer
  Project [WildStar]
  Status and priority
  [Clear filters]
```
