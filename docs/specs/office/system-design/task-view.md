---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-VIEW-001
---

# Office task view preferences

For AC-OFFICE-TASK-VIEW-001.1, partition tasks by stable property ID before building each
filtered, sorted tree. Preserve same-group nesting. A child in a different
group is a root of its own section. Resolve names using Office metadata,
workspace project and agent selectors, and loaded parent titles. Distinguish
a missing reference from a genuinely empty value. Hide empty groups and
show the existing empty state once. Keep board workflow columns and drag
semantics; expose the grouping control in list mode and restore it on return.

For AC-OFFICE-TASK-VIEW-001.2, bind a single project choice to the existing projectIds
field. Send the ID through the existing paginated project query. Reuse
the workspace project selector. Search results still pass through the active
project predicate.

For AC-OFFICE-TASK-VIEW-001.3, read a versioned workspace-scoped browser record before
the task query mounts. Validate fields individually against the existing
defaults. Fall back to the existing filter key for older installs. Persist
user changes without overwriting another workspace during navigation. Keep
search text, query results, and pagination transient. Unavailable storage
must leave the current session usable.
