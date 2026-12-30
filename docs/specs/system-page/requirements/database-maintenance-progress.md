---
status: draft
system: system-page
created: 2026-12-30
owners:
  - kandev
---

# Database Maintenance Progress Requirements

## Overview

Kandev sometimes does long work on its own database. Users see the load and
cannot tell expected work from a fault. One shared progress display covers this
work, now and for later operations.

The first operation is delivery cleanup. After an upgrade, it can remove a large
backlog of old delivery records and use about one CPU core for minutes or hours.

System-page owns this operator-facing feedback. Platform keeps the rules for
[what delivery cleanup removes](../../platform/requirements/automatic-delivery-reclamation.md).
UI keeps the [application notice contract](../../ui/requirements/application-recovery-notices.md).

## Terminology

- **Operation:** One kind of database maintenance that reports its progress, such
  as delivery cleanup.
- **Long run:** Work of one operation that has continued without an idle pause for
  at least 30 seconds.
- **Processed item:** A unit of work that the operation has finished. For delivery
  cleanup, it is an expired record that cleanup removed or decided to keep.

## Requirements

### REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001: Visible maintenance progress

**Intent:** Users know why Kandev is busy and when it will finish.

**User story:** As a user who just upgraded, I want to see that maintenance is
running and how far it is, so that I do not restart Kandev or report a fault.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1:** During a long run, every
  signed-in user shall see an application notice within 65 seconds of its start
  while a Kandev page is visible. It shall name the operation and state that
  Kandev can use more CPU until it finishes. Shorter work shall not show a notice.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2:** The notice shall show a
  progress bar, the percentage of processed items, and the estimated time left,
  and shall refresh them at least every 10 seconds. The percentage shall not
  decrease during one long run and shall not reach 100 before the work finishes.
  When the remaining work cannot be measured, the notice shall omit all three and
  shall not show zero.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.3:** The notice shall link to
  the database section of Data & Logs. That section shall show, for each
  operation, the state, percentage, estimated time left, start time, and the
  numbers of processed and remaining items. It shall show a finished or
  up-to-date state when no long run is active, and an unavailable state when the
  status cannot be read.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4:** A labelled close control
  shall hide the notice of that operation for that user in that browser. It shall
  stay hidden after a page reload and a Kandev restart until the operation
  finishes. A later long run shall show a new notice. Closing shall not change or
  stop the work, and the database section shall still show progress.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5:** When the operation
  finishes, the notice shall disappear without a page reload. When a long run is
  interrupted by an error or other database maintenance, the notice and the
  section shall state that it is paused and will retry automatically.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6:** Progress reporting shall
  not delay delivery cleanup by more than one bounded read per cleanup pass. Page
  requests shall not read application tables. The status shall contain no session,
  task, or stream identifiers.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.7:** Desktop and phone users
  shall have the same information and actions. Changing progress values shall not
  be announced repeatedly to assistive technology. All copy shall be localized.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8:** Each operation shall
  have its own progress, notice, and close state. When several have a long run,
  each shall be reachable from the notice area. An operation that the page has no
  specific text for shall show general database maintenance text and its progress.

### REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002: Shrink suggestion

**Intent:** Maintenance can leave unused space inside the database file.
Administrators learn how much disk space they can get back and choose when to do it.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1:** When a long run of any
  operation finishes on SQLite and at least 1 GiB and at least 25 percent of the
  file is unused, administrators shall see a notice with the unused size and a
  link to the database section. Members, PostgreSQL installations, and smaller
  amounts shall get no suggestion.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2:** Kandev shall not shrink
  the file automatically. The database section shall offer administrators a shrink
  action while the same limits are met, also after a restart. Before it starts,
  a confirmation shall state that Kandev cannot save changes until it finishes,
  that it cannot be cancelled, and that it is best run when no agents are working.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3:** When free disk space is
  below the existing shrink requirement or cannot be measured, the action shall be
  disabled and shall state the reason. A failed shrink shall show an error,
  keep all data, and allow a retry.
- **AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4:** The notice shall have its
  own close control. Closing a progress notice shall not hide it. It shall
  disappear after a successful shrink without a page reload. The copy shall state
  that shrinking is optional, because Kandev reuses the space.

## Out of scope

- Progress reporting from operations other than delivery cleanup. Each one can
  join later without a new notice, section, or endpoint.
- Pausing, stopping, slowing, or scheduling maintenance from the progress display.
- Which records are removed, and how fast.
- Automatic or scheduled shrinking, and changes to user-started database cleanup.
- Repeating the shrink notice after a restart. The database section keeps the
  suggestion.
- Progress that continues from the previous percentage after a restart. A new
  process measures the remaining work again.
