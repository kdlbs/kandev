---
created: 2026-12-28
status: implemented
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-005
system_design:
  - ../../specs/platform/system-design/backend-agent-delivery-retention-throughput.md
legacy_specs: []
---

# Fix plan for delivery receipt discovery

## Overview

Let receipt discovery stop at its row limit on SQLite databases that have planner
statistics. [GitHub issue #6389](https://github.com/kdlbs/kandev/issues/6389)
reports that every retention pass on a 54 GB database ends in a deadline error.

The code violates `AC-PLATFORM-DELIVERY-RETENTION-005.1` and
`AC-PLATFORM-DELIVERY-RETENTION-005.5`. The requirements stay unchanged.

## Root cause

`agentDeliveryReceiptDiscoveryQuery` joins the inbox to the cursors and orders by
`i.stream_id, i.sequence`. With `sqlite_stat1` present, SQLite makes the cursors
the outer loop and adds `USE TEMP B-TREE FOR ORDER BY`. It must then read the
matching receipts of every remaining stream before `LIMIT` applies. Kandev runs
`PRAGMA optimize` on shutdown, so normal use can create the statistics.

The worker halves its row limit after a deadline, but a lower limit does not
reduce this work. A failed batch saves no progress, so each pass repeats it.

## Evidence

A temporary Go test on `ffdf4224e2` used the real schema and the bundled SQLite
3.51.1, with 18,000 streams, 20 expired receipts each, and a limit of 50. The
times are single warm in-memory runs:

| Statistics | Scan start | Current query | Planned query |
| --- | --- | --- | --- |
| None | beginning | 0.26 ms, no sort | 0.18 ms, no sort |
| None | saved position | 0.16 ms, no sort | 0.17 ms, no sort |
| `ANALYZE` | beginning | 7.5 ms, sort | 0.16 ms, no sort |
| `ANALYZE` | saved position | 11.3 ms, sort | 0.20 ms, no sort |

Both queries returned the same rows in the same order. The test was removed.

A reduced-schema prototype on SQLite 3.46.1 compared the join forms after
`ANALYZE`, in thousands of virtual machine steps:

| Data | Current | Inbox first (issue proposal) | Planned |
| --- | --- | --- | --- |
| 18,000 streams, all receipts expired | 451 | 1 | 1 |
| 18,000 streams, nothing after the retired sequence | 180 | 13,679 | 180 |
| 18,000 streams, all receipts inside the replay window | 10,979 | 17,998 | 10,979 |

The reporter's database and its cold-cache timing were not reproduced.

## Scope

### In scope

- The SQLite form of the receipt discovery query.
- A regression test that runs with planner statistics.

### Out of scope

- PostgreSQL SQL, schema, indexes, eligibility rules, time limits and settings.
- The cost of a scan that finds nothing to retire. It still reads every receipt
  inside the replay window, as it does now.
- Publication is deferred to the assigned PR step.

## Technical approach

In `agent_delivery_retention_discovery.go`, pass the driver name to
`agentDeliveryReceiptCandidateQuery` and `agentDeliveryReceiptDiscoveryQuery`, as
`unboundWorkflowCountQuery` does. For `dialect.SQLite3`, use:

```sql
FROM agent_delivery_cursors c
CROSS JOIN agent_delivery_inbox i ON c.stream_id = i.stream_id
...
ORDER BY c.stream_id, c.rowid, i.sequence LIMIT ?
```

Filters and arguments stay the same. `c.rowid` is required: without it SQLite
sorts all matching receipts of a stream, which is slow for long streams.

This changes only the join form and the sort key. The inbox-first form from the
issue is slower than the current query when nothing can be retired. The
[design](../../specs/platform/system-design/backend-agent-delivery-retention-throughput.md#replay-expiry-receipt-pre-filtering-and-read-only-idle-preflight)
records the rule.

## Tests

| Criteria | Evidence |
| --- | --- |
| `AC-PLATFORM-DELIVERY-RETENTION-005.1` | `TestReceiptDiscoveryStopsAtLimitWithStatistics` in `agent_delivery_receipt_discovery_plan_test.go` |
| `AC-PLATFORM-DELIVERY-RETENTION-005.5` | The same test pages through all receipts; the existing `TestRetentionScanProgress` covers protected pages |

No E2E test: this is a background query with no visible change.

## Work orders

- [x] [Task 01: Stop receipt discovery at its row limit](task-01-stop-receipt-discovery-at-limit.md)

## Verification results

The regression test failed before the change because of the sort, and passed after
it. The retention tests, `sqlguard` and store conformance passed on SQLite. The
PostgreSQL cases were skipped locally and must be confirmed in CI.

## Risks

- On a very large database, a scan with nothing to retire can still exceed 250 ms.
  The fix ends the reported failure only while retirable receipts are found early
  in the scan, as in the reporter's timings.
- A pass with nothing expired reads every receipt inside the replay window up to
  three times. In a temporary local test it took 54 ms for 100,000 receipts, 233 ms
  for 200,000, and passed the 250 ms limit at 400,000. The previous query costs
  about the same. Bounding that scan needs a separate design.
- When few receipts remain, SQLite still visits every cursor to fill a page. A
  temporary local test with one receipt took 1.7 ms for 18,000 streams and 5.7 ms
  for 100,000. This is accepted: reading the inbox first would slow scans where
  no receipt has expired.
- The reporter could confirm the result on the original database with a nightly.
