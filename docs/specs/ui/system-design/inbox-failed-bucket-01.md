---
status: current
system: ui
requirements:
  - REQ-UI-INBOX-FAILED-001
---

# Failed task source for Inbox triage

## Purpose and ownership

This design defines the failed-task read model used by Inbox triage. The triage
system owns the page, tabs, row actions, hidden-state presentation, and shared
Needs you count. This document owns the failed-task predicate, session selection,
row fields, ordering, bounds, and source error behavior.

The failed source is one input to `GET /api/v1/inbox?view=needs-you`. It does not
produce a separate Inbox count. The existing `GET /api/v1/failed-inbox` route
remains for compatibility with its current callers; the Inbox page does not use
it.

## Requirement mapping

| Acceptance criteria | Design section |
| --- | --- |
| .1-.9 | [Failed-task predicate](#failed-task-predicate), [Inbox source composition](#inbox-source-composition) |
| .9a, .18, .19, .19a | [Projection](#projection) |
| .10-.13 | [Ordering and bounds](#ordering-and-bounds) |
| .14-.17 | [Inbox source composition](#inbox-source-composition) |
| .20, .20a, .30, .30a | [Session selection](#session-selection) |
| .21-.23, .27 | [Errors and consistency](#errors-and-consistency) |
| .24 | [Authorization](#authorization) |

## Input inventory

A read-only sample of the local database on 2026-09-14 found 15 unarchived tasks
in terminal `FAILED` state, 18 tasks with a primary failed session, and 22 tasks
with any failed session. The broader session predicates include tasks that have
already recovered or moved on, so task state is the row predicate.

Across the sample's failed sessions, `error_message` was present, `completed_at`
was non-null, and `tasks.updated_at` differed from the session completion instant
for one task by 6.2 days. The source therefore uses the selected session's
completion instant and reason rather than the task's update time. The sample also
contained archived failed tasks, so archive exclusion is part of the predicate.

## Failed-task predicate

A source candidate has `tasks.state = 'FAILED'`, `tasks.archived_at IS NULL`, and
the requested workspace ID. A failed session alone is insufficient: retries and
other state transitions can leave earlier sessions failed after the task has
moved on.

Inbox composition applies the operator's current hidden state and suppresses a
failed row when the same read contains a visible blocking item for that task. If
a blocking source is unavailable, the failed row remains visible and the overall
Needs you result is marked incomplete. A failed row is not suppressed by an
unknown blocking item.

## Projection

The repository projection contains `task_id`, `title`, `workspace_id`, `origin`,
`session_id`, `failure_instant`, and `reason`. `failure_instant` is unresolved
when the selected session is absent or has no `completed_at`; no task timestamp
is substituted. The service uses the selected session ID and failure instant as
the row revision, so a later failure can invalidate a stale hide action.

The reason is made valid UTF-8 and then truncated to 512 Unicode code points by
`failedinbox.SanitizeAndTruncateReason`. An empty or unresolved reason remains an
empty string for the client fallback. The `manual` origin is a person; known
non-person origins keep their own markers, and unknown non-empty values use the
generic non-person marker.

The compatibility endpoint returns `rows`, `count`, and `truncated`. Its limit
defaults to 50, rejects non-positive or non-numeric values, and clamps values
above 200. The unified Inbox source returns its rows and `has_more` status for
composition with the other item kinds; only the unified response drives the
shared Needs you count.

## Session selection

For each failed task, select one session in this order:

1. Prefer sessions marked primary.
2. Within the primary sessions, prefer the latest `started_at`.
3. If no session is primary, prefer the latest session by `started_at`.
4. Break equal start times by the lowest session ID using byte-ordered ascending
   comparison.

If the task has no session, `session_id`, `failure_instant`, and `reason` are
unresolved. If the selected session has no completion time, the failure instant
is unresolved. Neither case removes the failed task from the source result.

## Ordering and bounds

The source orders rows by unresolvable failure instant first, resolved failure
instant descending, then `tasks.id` ascending by byte-ordered string. The first
key is explicit so SQLite and PostgreSQL use the same null placement. The final
key makes equal instants deterministic.

Each source read is bounded and asks for one extra row to determine `has_more`.
The default limit is 50 and the maximum is 200. Hidden task filters can contain
more IDs than one database parameter batch supports; the repository chunks those
IDs, merges the results using the same global order, and applies the page limit
after the merge.

## Inbox source composition

The Inbox reads its item sources independently. A failed-task query error marks
the `failed` source unavailable while preserving rows from sources that did
load. The shared count is incomplete whenever a source is unavailable or has
more rows beyond its bound.

After source reads, the Inbox applies hidden state and removes a failed task
that also has a visible blocking item in that response. This keeps the list and
count aligned. An unavailable blocking source cannot establish that a failed
task is duplicated, so the failed row is retained.

The Updates view excludes tasks with any Needs you item. It requires a complete
Needs you read to prove that exclusion; when that read is unavailable or
truncated, the Updates read fails closed instead of showing an update that may
still need an operator decision.

## Errors and consistency

A failed-source read failure is reported as an unavailable source, not an empty
result. Other loaded sources remain usable. A task archived or changed while a
read is in flight may be present or absent in that response; a later read
converges the list without requiring a task event. The query is read-only and
repeating it against unchanged data returns the same rows in the same order.

The same rules apply when sidecar filtering splits a large task-ID set into
multiple bounded database reads: any failed chunk makes the failed source
unavailable rather than returning a partial source as complete.

## Authorization

The server authorizes the requested workspace from the caller's identity before
returning rows. A workspace outside the caller's visible set receives the
existing non-disclosing not-found outcome. The client-supplied workspace ID
alone grants no access. With authentication disabled, the single-user identity
reaches workspaces through the existing workspace authorization path.
