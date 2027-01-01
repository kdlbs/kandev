---
status: draft
system: ui
created: 2026-09-14
owners:
  - nova28
---

# Inbox Failed Bucket Requirements

## Overview

A failed task stops being useful and nothing else in the workspace says so. The
Inbox lists failed tasks. This file owns which tasks are listed, their order, the
failure reason, and the failure time. [Inbox triage](inbox-triage.md) owns where
they appear, their count, and their row actions; it replaces the earlier Failed
tab. Task failure, its state machine, and its retry behaviour stay owned by the
tasks and workflow systems.

This file states the contract. The
[system design](../system-design/inbox-failed-bucket-01.md) argues it, and carries
the input inventory, the prior art and its receipts, and the reasoning behind the
Out of scope entries that turn on a judgement rather than a scope boundary.

## Terminology

- **Failed task:** A task whose own state is the terminal `FAILED` state and which
  is not archived. Defined at the task, not the session: AC-UI-INBOX-FAILED-001.6.
- **Failure instant:** The completion instant of the session
  AC-UI-INBOX-FAILED-001.30 selects. Not the task's last-updated time.

## Requirements

### REQ-UI-INBOX-FAILED-001: Inbox failed bucket

**Intent:** Make eligible failed tasks in the active workspace reachable in
Needs you, ordered newest first within the failed-task source.

**User story:** As an operator, I want the Inbox to show me what failed, so that
a dead agent run is discoverable without opening the board and included in the
shared Needs you count.

#### Acceptance criteria

**Tab strip and destination**

- **AC-UI-INBOX-FAILED-001.1:** Failed tasks that qualify under
  AC-UI-INBOX-FAILED-001.5 shall appear in Needs you as waiting items, in the
  order AC-UI-INBOX-TRIAGE-001.2 defines. There shall be no Failed tab.
- **AC-UI-INBOX-FAILED-001.2:** Opening `?tab=failed` shall render Needs you.
- **AC-UI-INBOX-FAILED-001.3:** Where the Inbox feature flag is disabled, no tab
  strip and no failed bucket shall render, by the same gating that already governs
  the Inbox destination.
- **AC-UI-INBOX-FAILED-001.4:** Failed tasks shall not change the question rows,
  their order, or their answer affordances.

**Row set**

- **AC-UI-INBOX-FAILED-001.5:** Failed rows in Needs you shall be exactly the
  active workspace's failed tasks that are not hidden by the operator's current
  sidecar state and have no blocking item visible in the same Inbox read, subject
  to the bound in AC-UI-INBOX-FAILED-001.12. An unavailable blocking source shall
  not suppress a failed row; the shared Inbox count shall be marked incomplete.
  Switching the active workspace shall replace the failed rows with those for
  that workspace.
- **AC-UI-INBOX-FAILED-001.6:** A row shall be derived from the task's own terminal
  failed state, never from a session state alone. Given a fixture of tasks whose
  primary session is failed but whose task state is not terminal failed, Needs you
  tab shall list zero rows for them.
- **AC-UI-INBOX-FAILED-001.7:** An archived task shall never be listed, whatever
  its state.
- **AC-UI-INBOX-FAILED-001.8:** When a listed task stops being a failed task for any
  reason, including retry, re-state or archive, the Inbox shall remove its row
  without the operator reloading or re-navigating. The row set shall converge by
  re-reading the same path, so no exit can strand a row by emitting no event. While
  the Inbox is open, a workspace is active and the browser tab is visible, that
  convergence shall complete within 60 seconds of the change when that window's
  re-read succeeds, and a tab returning to visible shall re-read at once rather than
  waiting out that interval. A failing read falls to AC-UI-INBOX-FAILED-001.22.
  Neither bound depends on which tab is selected.
- **AC-UI-INBOX-FAILED-001.9:** A failed task shall be listed regardless of origin.
  Given a fixture in which most failed tasks are automation runs, the Inbox
  shall list all of them rather than suppressing them.
- **AC-UI-INBOX-FAILED-001.9a:** `manual` shall be the only origin treated as a
  person; every other value shall be treated as not a person. A `manual` row shall
  render no origin marker. Each of the five non-person origins shall render its own
  distinct marker, not one shared word: `agent_created`, `routine`, `onboarding`,
  `automation_run`, `automation_task`. A non-empty origin this capability does not
  enumerate shall render a stated generic non-person marker, never nothing, never
  the raw value, never a failed row. An absent or empty origin shall render no
  marker, taking the `manual` path.

**Ordering and boundaries**

- **AC-UI-INBOX-FAILED-001.10:** Rows shall be ordered by three keys in this
  order: first, whether the failure instant is unresolvable, unresolvable before
  resolved; second, failure instant descending; third, `tasks.id` ascending,
  compared as a byte-ordered string as in AC-UI-INBOX-FAILED-001.30a, never by a
  collation the storage engine chooses. The order shall be total: the same set of
  failed tasks shall always produce the same row order, so the unresolvable group is
  itself ordered by `tasks.id`.
- **AC-UI-INBOX-FAILED-001.10a:** The placement of unresolvable failure instants
  shall be an explicit sort key and shall never be left to the storage engine's
  default placement of absent values, on which this product's two engines disagree.
  The row order shall be identical under every engine this product supports, and a
  test shall assert it under each rather than one.
- **AC-UI-INBOX-FAILED-001.11:** The failure instant shall be the completion instant
  recorded on the session AC-UI-INBOX-FAILED-001.30 selects, never the task's
  last-updated time. Given a fixture whose task was written after it failed, the row
  shall report the instant it failed rather than when it was last written. Where that
  session records no completion instant, the failure instant is unresolvable and
  AC-UI-INBOX-FAILED-001.30 governs; no other field shall be substituted.
- **AC-UI-INBOX-FAILED-001.12:** A single read shall return at most a bounded
  page, matching the bound the Needs you bucket already uses: an absent limit
  shall default to 50, a limit above 200 shall be clamped to 200 rather than
  rejected, and a limit of 200 or below shall be honoured exactly. When more
  failed tasks exist than the page returns, the Inbox shall indicate the list
  is truncated rather than presenting a partial list as complete. The response
  shall carry that truncation as its own explicit field, never inferred from the
  presence of a cursor, a next-page link, or any other optional field.
- **AC-UI-INBOX-FAILED-001.13:** A read shall reject a missing or empty workspace
  identifier and a non-numeric or non-positive limit, each as a client error that
  lists no rows and renders the error state, never silently substituting a default.
  A read matching nothing shall return an empty list rather than an absent one. The read shall accept and return no cursor: it serves
  exactly one bounded page per AC-UI-INBOX-FAILED-001.12, whose truncation
  indicator is all it says about rows beyond the bound.

**Count**

- **AC-UI-INBOX-FAILED-001.14:** The shared Inbox count shall include visible
  failed tasks as AC-UI-INBOX-TRIAGE-002.3 defines, also before the Inbox is opened.
- **AC-UI-INBOX-FAILED-001.15:** A workspace whose only items are failed tasks shall
  show their number as the sidebar count.
- **AC-UI-INBOX-FAILED-001.16:** Failed tasks shall have no separate count; the
  shared Inbox count shall count each visible failed row once.
- **AC-UI-INBOX-FAILED-001.17:** When more failed tasks exist than the failed
  source returns, the shared Inbox count shall be marked incomplete as
  AC-UI-INBOX-TRIAGE-002.3 defines.

**Row content**

- **AC-UI-INBOX-FAILED-001.18:** A row shall present the task's title, the reason it
  failed, how long ago it failed, and a control that opens the task, reachable at
  every viewport width including where a fixed-width button would be withheld.
- **AC-UI-INBOX-FAILED-001.18a:** A row's failure marker shall be the shipped
  TASK-state failed pairing from the shared state-icon module, not that module's
  session-state one, which is a different pairing: this bucket is defined by task
  state per AC-UI-INBOX-FAILED-001.6. This capability shall add no new colour; the
  marker shall use the module's existing error style. A test shall assert the row
  renders that module's task-state pairing rather than a local copy of it.
- **AC-UI-INBOX-FAILED-001.19:** The failure reason shall be the error the task's
  session recorded, truncated by the server so one long message cannot inflate a
  full page; a message longer than the bound shall be truncated at the boundary
  rather than omitted or rejected. Where no reason can be resolved, or the value the
  server returns is empty or only whitespace, the row shall render a stated fallback
  rather than a blank line, and shall still render the rest of the row. That
  emptiness test applies to the value the server returns, after
  AC-UI-INBOX-FAILED-001.19a's truncation, so a reason whose first 512 code points
  are all whitespace takes the fallback.
- **AC-UI-INBOX-FAILED-001.19a:** The server shall produce the returned reason in
  this order, and the order is part of the contract because the steps are not
  commutative. FIRST, the stored value shall be made valid UTF-8 by replacing each
  byte that is not part of a well-formed sequence with the Unicode replacement
  character, so what is measured and returned is valid UTF-8 for every input,
  including one that is not. SECOND, the result shall be truncated to at most 512
  Unicode code points, not bytes, never splitting a code point. A reason already
  valid UTF-8 and 512 code points or fewer shall be returned unchanged; that covers
  this case only and is no licence to return invalid UTF-8 that happens to be short.
  Given a 600-code-point reason in a script encoding to more than one byte per
  character, the response shall carry exactly the first 512 and no partial trailing
  character. The response shall carry no truncated flag for the reason and the row
  shall render no marker.
- **AC-UI-INBOX-FAILED-001.30:** The failure instant and the failure reason shall
  be resolved from exactly one of the task's sessions, by a rule total and
  deterministic for any task: the session marked primary; where more than one is,
  the one that started most recently; where none is, the session that started most
  recently; and where the task has no session, neither field is resolvable. A failed task shall be listed in every one of those cases, including
  the last: an unresolvable failure instant shall place the row first per
  AC-UI-INBOX-FAILED-001.10a, with the row stating the failure time is unknown
  rather than a substituted time, and an unresolvable reason shall render
  AC-UI-INBOX-FAILED-001.19's fallback. No resolution failure
  shall remove a failed task that AC-UI-INBOX-FAILED-001.12's bound would otherwise
  have included; the bound is the only thing that may elide a row.
- **AC-UI-INBOX-FAILED-001.30a:** Where two or more candidate sessions tie at the
  most recent start instant, the session with the lowest session identifier,
  compared as an ascending byte-ordered string, shall be chosen, so repeating a read
  against unchanged data always selects the same session as
  AC-UI-INBOX-FAILED-001.25 requires. The start instant is non-nullable, so this
  covers an equal value, not an absent one.
- **AC-UI-INBOX-FAILED-001.20:** Every failed row shall present the
  shared thread status vocabulary's failed status, the entry the rest of the
  product already uses, which carries no attention flag. It shall be selected by
  the task's own terminal failed state, which every listed row has by
  AC-UI-INBOX-FAILED-001.6, and shall not be resolved per row from any session's
  state. Because that vocabulary's resolvers take a session and this row model
  carries none, the failed entry shall be reached directly, never by synthesising a
  stand-in session to pass to a resolver. Exporting that existing entry from the
  module that already defines it is permitted and is not a new entry. This
  capability shall define no second status vocabulary, add no entry to the existing
  one, and duplicate no entry's value locally.
- **AC-UI-INBOX-FAILED-001.20a:** No failed row shall render a status
  carrying an attention flag, under any resolution outcome of
  AC-UI-INBOX-FAILED-001.30, including a task with no session at all. Given a
  fixture whose resolved session carries a pending permission request or a pending
  clarification, the row shall still present the failed status.

**Empty and error**

- **AC-UI-INBOX-FAILED-001.21:** When no task failed, the Inbox shall show no failed
  rows and no separate empty state.
- **AC-UI-INBOX-FAILED-001.22:** If the failed-task read fails, then the Inbox shall
  name failed tasks as unavailable as AC-UI-INBOX-TRIAGE-002.4 defines, and shall
  not state that nothing failed.
- **AC-UI-INBOX-FAILED-001.23:** The empty Inbox shall follow
  AC-UI-INBOX-TRIAGE-001.7.

**Security**

- **AC-UI-INBOX-FAILED-001.24:** If a failed-bucket read names a workspace
  outside the caller's visible workspace set, then the server shall reject it with
  the same non-disclosing not-found outcome the Inbox already uses rather than an
  empty success, and the Inbox shall render its error state rather than its
  empty state. Scoping shall be enforced server-side from the request identity; a
  client-supplied workspace identifier shall not by itself grant access. Where
  authentication is disabled, the single-user identity reaches every workspace.

**Idempotency, concurrency, and staleness**

- **AC-UI-INBOX-FAILED-001.25:** The failed-bucket read shall be free of side
  effects and idempotent: repeating it with the same parameters against unchanged
  data shall return the same rows in the same order and write nothing. Nothing in
  this capability shall write task state.
- **AC-UI-INBOX-FAILED-001.26:** When two failed-bucket reads are in flight, only
  the response matching the currently active workspace and the most recently
  issued read shall be applied, so a slower earlier response can neither replace
  the active list nor resurrect a row that a newer response dropped. That guard
  shall not depend on the selected tab.
- **AC-UI-INBOX-FAILED-001.27:** While a task changes state concurrently with a
  read, the read shall return either the row or no row and shall not fail. Two
  operators reading one workspace at the same instant shall each receive a
  self-consistent page.

**Copy and coverage**

- **AC-UI-INBOX-FAILED-001.28:** All copy added by this capability shall be
  localized in the five shipped locales, shall contain no Unicode em dash, and the
  repository i18n ratchet shall pass.
- **AC-UI-INBOX-FAILED-001.29:** An end-to-end specification shall cover observing
  the Inbox's count before that tab is ever selected, then selecting it,
  observing a failed task listed with its reason and relative failure time, opening
  the task from the row, and observing that the sidebar count did not change when
  the failed task appeared.

## Out of scope

Each entry is a stated exclusion, not an omission.

- **Pagination past the first bounded page.** The read serves one page of at most
  200 rows and says, through AC-UI-INBOX-FAILED-001.12's truncation indicator,
  that more exist; it takes and returns no cursor.
- **Dismiss, snooze, and restore.** Owned by [Inbox triage](inbox-triage.md).
- **Retrying or restarting a task from the Inbox.** The row's only control opens the
  task.
- **History.** A separate sibling capability.
- **Severity, ranking, or grouping of failures.** Every failed task is one row. No
  dot, no chip, no rollup of repeated identical failures.
- **Notification on failure.** Enabling this emits no notification for a task that
  already failed, and adds none for a task that fails later.
- **Retention, archival, or pruning of failed rows.** Archived tasks are excluded by
  AC-UI-INBOX-FAILED-001.7.
- **Cross-workspace rows.** Workspace-scoped, by the same product decision and
  permission barrier that scopes the Needs you bucket.
- **Any change to what makes a task failed**, to its state machine, or to the
  workflow engine's behaviour on agent error. Consumed unchanged.
