---
created: '2026-12-16'
status: implemented
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
legacy_specs: []
---

# Correct duplicated Codex usage

## Overview

The [installed scale run](../usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) credited 103,333,673 excess input tokens across 171 valid targets. The reader dropped Tokscale keys before aggregation. Independent reader processes cannot see sibling replays on other pages. A two-file probe reproduced 2,402 input tokens instead of 1,201 even within one process.

## Scope

Repair REQ-COSTS-USAGE-HISTORY-004 in Kandev and the separate Session Cost repository. No new UI or automatic full-history scans. Keep original eligibility, activation and erasure rules. Preserve the [original failed acceptance gate](../usage-import-reporting/task-04-scale.md).

## Technical approach

Follow the [ownership decision](../../decisions/2026-12-16-codex-usage-ownership.md). Preserve source identity, stage bounded claims, publish transfers, then switch all retained entry points. Treat an unreadable old owner and a newly authorized earlier sibling as the highest-risk combination. Keep last confirmed results until the complete correction is safe.

## Tests

Use synthetic parent replay, unkeyed messages, equal independent vectors, zero priced usage and unknown prices. Verify exact costs, category breakdowns, ownership and missingness by date and model. Compare a cold build, a single changed source, concurrent writes and a forced restart. Capture index bytes, WAL, peak memory, payload reads and elapsed time.

## E2E tests

After these orders, resume the original scale order on the paired installed builds. Preserve its initial failed evidence. Require source, saved API and visible Stats parity on the same authorized subset, including sibling replay across pages. Recheck existing desktop and phone layouts. No new rendered state is introduced.

## Work orders

- [x] [Task 01: Preserve replay identities before aggregation](task-01-reader.md)
- [x] [Task 02: Stage authorized ownership claims in retained storage](task-02-retain.md)
- [x] [Task 03: Publish old and new owners together](task-03-publish.md)
- [x] [Task 04: Use the same ownership rules for every saved write](task-04-integrate.md)

## Verification

Run from the core root with PLUGIN_ROOT pointing at the plugin checkout. Use a disposable PostgreSQL database through KANDEV_TEST_POSTGRES_DSN for the cross-database pass and an unset DSN for SQLite. Use an isolated HOME, a pinned offline Tokscale 4.23.0 oracle, synthetic fixtures and a private build cache. Verify the SDK and package against the same tested core revision. Record both checkout revisions, dirty file hashes, package hashes and sanitized receipts. Keep source records and raw parse errors out of logs. Keep the earlier work and this repair on separate local comparison baselines. Validate each implementation handoff against its own declared inputs. Recheck affected earlier evidence after protocol changes, including the reader, collection, backfill and reconciliation orders. Require the installed scale test on the combined revision before publication.

## Verification results

The paired development builds passed the eight-session installed control. All token categories matched the offline oracle. Missing costs stayed unavailable in the API and Stats. The ownership tests cover late transfers, failed publication, permission changes and cleanup across collectors on SQLite and PostgreSQL. See the individual work orders for first failures, rechecks and limitations. The separate installed scale order remains the publication gate.

## Risks

A new Host capability requires coordinated SDK and plugin compatibility. Measure additional claim storage and cache churn before rollout. If attribution cannot be established, leave the prior generation intact and report incomplete coverage. Never discard forks from the oracle to obtain a pass.
