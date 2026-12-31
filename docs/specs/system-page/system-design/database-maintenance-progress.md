---
status: draft
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002
created: 2026-12-30
owners:
  - kandev
---

# Database Maintenance Progress System Design

## Purpose and boundaries

A small registry holds the progress of each operation in memory. Operations
report to it. System-page serves and renders it without knowing the operation.
Delivery cleanup is the only operation in this design. The design changes no
removal rule, pass budget, schema, or configuration.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001` | [Progress registry](#progress-registry), [Delivery cleanup](#delivery-cleanup), [Endpoint](#endpoint), [Notice](#notice), [Database section](#database-section), [Adding an operation](#adding-an-operation) |
| `REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002` | [Shrink suggestion](#shrink-suggestion) |

## Progress registry

`internal/system/maintenance` already holds the lease that database operations
share. It gets a `Registry`. `Registry.Register(kind)` returns an `*Operation`.
The registry owns the state, the 30-second threshold, the percentage, and the
time left, so every operation behaves the same. It is guarded by a mutex and uses
an injected clock. A nil `*Operation` ignores all calls.

| Call | Meaning |
| --- | --- |
| `Start(at)` | A run began at this time. No effect when a run is active, so a retry keeps its start time and counts |
| `Report(processed, remaining)` | Adds newly processed items and sets the remaining count. A nil remaining count means that it could not be measured |
| `Wait()` | The run met an error or busy database and waits for a retry. The next `Report` resumes it |
| `Finish()` | No work is left. Clears the run |

| State | Condition |
| --- | --- |
| `checking` | `Finish` was never called and no run is active, or the active run is younger than 30 seconds |
| `running` | A run has been active for at least 30 seconds |
| `waiting` | The same, and the last call was `Wait` |
| `idle` | The last run finished |

The percentage is `processed / (processed + remaining)`, rounded down, never lower
than the previous value, and at most 99. The time left is
`remaining * elapsed / processed`. When a report has no remaining count, the
registry subtracts the newly processed items from the previous count. With no
earlier count, or when both counts are zero, the remaining count, percentage, and
time left are null.

`jobs.Tracker` is not the base. It runs one function to its end, has no waiting
state or counts, and publishes every change. A background worker that continues
over many passes does not fit it. User-started jobs keep using it and can also
report to the registry later.

## Delivery cleanup

`deliveryretention.Options.Progress` takes the operation registered as
`delivery_cleanup`. After each pass, the worker makes these calls:

- `Start` at the first pass with `ContinuationPending`, with the start time of that pass.
- `Report` after each pass of a run. Processed is `EventRowsRetired` plus
  `EventRowsRetained.Total()`.
- `Wait` after a failed pass, after a busy pass with no continuation, or after a failed readiness check during a run. A busy pass with continuation stays `running`, because the loop does not sleep before the next pass.
- `Finish` after a pass with no continuation, no failed batch, and no busy batch.

A pass that only scanned, while the backlog is zero, does not start a run. Kept
receipts are scanned again on every interval. Without this rule, a database with
many kept receipts would show a notice after each interval. Inside a run, such a
pass does not finish it either. The sweep can still reach a protected payload that
cleanup prunes later, and the backlog count does not include payload pruning. The
run finishes at the first pass with no continuation.

`Options.Backlog func(context.Context, models.AgentDeliveryRetentionBatchOptions) (int64, error)` is optional, like
`Options.Readiness`. `Repository.CountExpiredAgentDeliveryPositions` implements
it. The worker calls it once after each pass of a run.

The query reads `agent_delivery_cursors` and never scans the inbox. For each
stream with a due next position, it finds the last expired sequence. That is the
higher of `projected_sequence - ReplayEvents` and the newest row inside the last
`ReplayEvents` sequences that is older than `ReplayAge`. The count is the
distance from `retired_sequence`. The due rule matches
`agentDeliveryReceiptFrontierQuery`, so streams that are blocked at their next
position do not count. Use `CASE` instead of scalar `MAX`, which PostgreSQL lacks.

The call uses the reader pool and a 250 ms deadline. It runs only when the shared
maintenance lease is free. On a read-only 6.7 GB database with 279 streams and
1.2 million expired positions, the query took 6 ms.

The checkpoint can stop at a gap inside a counted range. The percentage can then
end below 99. `Finish`, not the count, ends the run.

## Endpoint

`GET /api/v1/system/database/maintenance` returns all registered operations in
registration order. It uses the read group in `Service.RegisterRoutes`, like
`GET /database`, so members can read it. `system.Provide` creates the registry.
`main.go` registers delivery cleanup when it constructs the worker.

```json
{
  "operations": [
    {
      "kind": "delivery_cleanup",
      "state": "running",
      "started_at": "2026-12-30T12:46:20Z",
      "processed": 561612,
      "remaining": 1306949,
      "percent": 30,
      "estimated_seconds_remaining": 480
    }
  ],
  "shrink": null
}
```

`started_at` is null without a run. `shrink` is described in
[Shrink suggestion](#shrink-suggestion). A content-free event
starts and ends client polling, as [Idle live updates](../../platform/system-design/idle-live-updates.md#maintenance-progress)
defines. There is no store slice or boot payload field.

## Notice

`useMaintenanceProgress` is one TanStack Query with the identity key pattern from
`system-info-query.ts`. The key includes the boot ID. It polls every 5 seconds
while any operation is not `idle` or after an error, and not at all when every
operation is `idle`. The start event and a reconnect cause a new read, so a run is
shown by the first read after its 30-second threshold, at most 5 seconds later. A run that
finishes before that read is not shown, and a maintenance event cancels an in-flight read,
which discards its response. It does not poll in a hidden tab. A read error hides the notices, because
the connection notice covers an unreachable backend.

`AppNoticeRegion` adds one `MaintenanceProgressNotice` for each operation in
`running` or `waiting` that is not closed. They come last, after lost connection,
in response order. The existing "+N more" control therefore covers several
operations. The notice uses `AppNoticeBar` with `neutral` tone, which gives
`role="status"`. `AppNoticeBar` gets two optional props. `detail` holds the 140px
bar, percentage, and time left before the actions. `onClose` renders the close
control last on desktop. On phone with `onClose`, the icon, title, and close control
share the first row, and the body, `detail`, and actions stack below in that order. Other notices do not pass these props and do not change.
The changing values are `aria-hidden` inside the live region. The database
section exposes them through an accessible progress bar. The region owns the
query and close state and passes them to the notices, so they always agree.

`maintenance-operation-copy.ts` maps each `kind` to its translation keys: notice
title, section title, and section description. An unknown `kind` uses the general
"Database maintenance" text. The CPU, paused, percentage, time, and count texts
are shared.

`useMaintenanceDismissal` stores the closed kinds in `localStorage`, scoped by
user as in `use-database-size-warning.ts`. It removes a kind only when that
operation is `idle`. `checking` after a restart therefore keeps the notice
hidden. If storage is unavailable, closing lasts until the page reloads.

**View progress** links to
`/settings/system/data-storage?tab=database#setting-system-database-cleanup`. On
phone, the link and the close control use a 44px target.

## Database section

`MaintenanceProgressSection` renders in `DatabaseCleanupView` after the storage
summary, for admins and members. It shares the same query and shows one block for
each operation. It uses the `Progress` primitive from `@kandev/ui`, with text
values beside it. An unknown percentage shows text without a bar. The delivery
cleanup copy names old delivery records, so it is not confused with the
user-started cleanup in the same card. The nearest phone exemplar is that card,
which keeps one document scroll owner.

## Adding an operation

1. Call `Register` with a new stable `kind` and pass the operation to the worker.
2. Make the four calls. An operation without a check at startup calls `Finish`
   once, so that it begins as `idle`.
3. Add its entry and translations to `maintenance-operation-copy.ts`.

The endpoint, notice, section, close state, and shrink suggestion need no change.

## Shrink suggestion

A vacuum rewrites the whole file. It blocks writes, cannot be cancelled, and
needs temporary disk space. Agents can be working when a run ends, and the
existing [cleanup design](database-cleanup.md) never schedules a shrink. Kandev
therefore suggests it and does not start it.

The registry keeps the finish time of the latest run that lasted at least 30
seconds, for any operation. While that time is set, and on SQLite only, the
endpoint reads the page size, page count, and freelist count through the reader
pool with a 250 ms deadline. These pragmas do not scan the file. It returns
`shrink` as `{"finished_at", "reusable_bytes", "database_bytes"}` when both limits
are met, and null otherwise or after an error. A shrink therefore clears the
suggestion on the next read.

`ShrinkSuggestionNotice` renders for administrators when `shrink` is present and
no operation is `running` or `waiting`. Its **Shrink database** link opens the
section and starts nothing. Its close state is separate and stores `finished_at`,
so a later run can suggest again.

The database section uses the endpoint value while it is present, because the
cleanup status can be older than the end of the run. Otherwise it applies the
same limits to `reusable_bytes` from that status, so the suggestion survives a
restart. The status cache does not keep a measurement whose request was cancelled.
Its **Shrink database** action opens
a compact confirmation: an `AlertDialog` about 440px wide on desktop, and a bottom
sheet sized to its content with two equal 44px buttons on phone. The suggestion
replaces the state line of the only operation when that operation is `idle`.
Otherwise it is a block after the operations. A job this page started keeps its
status after the limits stop being met. It then calls the existing
`vacuumDatabase` job and shows the existing `JobProgressIndicator`. The free-space
rule is the one in `reviewCapacity`: the action is disabled when available bytes
are below `shrink_requirement_bytes` or either value is unknown. After success,
the section refreshes both queries, which hides the notice at once. The
**Vacuum** row in Database maintenance does not change.

## Security

The response has only operation kinds, aggregate counts, sizes, and times. It has
no paths, errors, or identifiers. The vacuum route remains admin-only. Failure
reasons remain in the existing `agent_delivery.retention.*` logs.

## Related documents

- [Requirement](../requirements/database-maintenance-progress.md)
- [Automatic delivery reclamation](../../platform/system-design/automatic-delivery-reclamation.md)
- [Application recovery notices](../../ui/system-design/application-recovery-notices.md)
- [Implementation plan](../../../plans/database-maintenance-progress/plan.md)
