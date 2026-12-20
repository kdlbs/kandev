---
created: 2026-12-13
status: in_progress
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-001
  - REQ-TASKS-INTERACTION-LATENCY-002
  - REQ-TASKS-INTERACTION-LATENCY-003
  - REQ-TASKS-INTERACTION-LATENCY-004
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
legacy_specs: []
---

# Fix plan for slow task interactions

## Overview

Start with the demonstrated cost shared by Kanban and the current task sidebar.
Measure the separate WebSocket stalls before choosing the transport or client
fix. Reduce writer occupancy and archive latency independently. Each change can
ship or be reverted separately. [Requirements](../../specs/tasks/requirements/task-interaction-latency.md)
and [design](../../specs/tasks/system-design/task-interaction-latency.md)
define the observable outcomes and safeguards.

## Evidence and limits

The incident was on build `820d50abf357`. Planning began at `9e6a848cfb49`.
The HTTP sample spans 2026-12-12 12:13 to 2026-12-13 19:30 UTC. Backend
files were read directly after the combined export truncated older entries.
Browser evidence comes from one bounded follow-up capture. These observations
guide reproduction and are not release thresholds.

| Successful server requests | Count | Median | Maximum |
| --- | ---: | ---: | ---: |
| Sidebar query | 653 | 287 ms | 9,936 ms |
| Workflow snapshot | 8 | 134 ms | 597 ms |
| Create | 12 | 38 ms | 1,121 ms |
| Move | 11 | 22 ms | 102 ms |
| Archive | 11 | 5,675 ms | 14,774 ms |

- Another 28 sidebar requests ended with 499. A temporary read-only comparison across 79 sessions gave identical ranks in five pairs and a median of 526 ms versus 46 ms for unread evaluation alone. The timings came from a separate workload. They cannot be subtracted from the HTTP median.
- From 19:26:30 to 19:30:25 UTC on Dec 13, 126 of 467 matched browser responses took over five seconds. The p95 was 12,248 ms. Seven file reads started within 1 ms during a reconnect burst. Periodic events queued five seconds apart reached browser dispatch in a cluster. Logs cannot attribute that gap to a particular producer, proxy, network or browser stage. Across the longer window, 100 of 123 closed sockets lasted about 60 seconds. Connection age is neither request latency nor proof of a missed pong.
- A 12-second window covering retention accounted for 6.08 of 11.49 cumulative writer wait seconds in a two-minute sample. Of 2,799 logged passes, 2,425 removed nothing. Some advanced past protected evidence. This correlation warrants a controlled comparison. Slow sidebar reads also occurred outside maintenance.
- Eighteen paired Git snapshot logs took 1.81 s median. Seven environments had two captures each. Matching environments do not establish matching session histories.

## Scope

### In scope

List enrichment, task switching and recovery, foreground contention during
retention, and capture before task archive. Keep the existing desktop and
phone layout, user settings and API shapes.

### Out of scope

No live instance experiments during implementation, production data copies,
schema migration, additional writer connections, new retries, timeout
increases, provider changes, blanket poll removal or relaxed durability.
No claims about time spent inside GitHub or the user's network.

## Technical approach

1. Reduce candidate decoding in `session_unread_state.go`. Use the existing paged fallback. Compare both list endpoints and the [unread contract](../task-unread-dot/plan.md).
2. Add bounded probes around `Client.WritePump`, browser dispatch and the [navigation profile](../../../apps/web/e2e/tests/task/task-navigation-profile.spec.ts). Record a baseline with synthetic slow readers and unchanged browser settings.
3. Use those traces to remove competing work at its owner. Maintain [cached entry](../cached-task-reopen/plan.md) and existing subscription and lane priorities. Do not equate repeated actions with duplicate requests.
4. Shorten protected-page processing in `runAgentDeliveryRetentionBatch`. Retain [idle detection](../delivery-foreground-idle-retention/plan.md), [fair progress](../delivery-retention-protected-sweep/plan.md) and immediate productive continuation.
5. Measure the phases of `CaptureArchiveSnapshot`. Overlap only safe independent reads inside one capture. Keep archive inventory and cleanup ordered.

## Work orders

Recommended order is 01 through 05. Only 03 depends on 02. If the delivery
trace is inconclusive, 04 and 05 can proceed while 03 stays open.

- [x] [01 Reduce unread lookup work](task-01-unread.md)
- [x] [02 Locate WebSocket stalls](task-02-delivery-timing.md)
- [ ] [03 Improve task switching under mixed traffic](task-03-navigation.md)
- [x] [04 Shorten retention writer occupancy](task-04-retention.md)
- [x] [05 Reduce archive capture latency](task-05-archive.md)

## Tests

All commands in work orders start at the repository root. In a fresh checkout
run `(cd apps && pnpm install --frozen-lockfile)` once before web checks.
Use disposable databases and mock agents. Set `KANDEV_TEST_POSTGRES_DSN`
to an isolated test database for PostgreSQL evidence. Record any skip as a
gap. Keep required database parity open until both engines pass.

| Acceptance suffix | Evidence owned by work order |
| --- | --- |
| 001.1–2 | 01 compares full ranks, fallback work and isolated list timings, then exercises unread and move journeys |
| 002.1 | 02 distinguishes slow writes from delayed dispatch, missing pongs and absent observations |
| 002.2–3 | 03 replays the baseline and verifies held optional reads, re-entry and reconnect on desktop and phone |
| 003.1–2 | 04 measures contention and proves fair progress, restart, replay and cancellation |
| 004.1–2 | 05 measures archive with delayed dependencies and tests partial capture and cleanup order |

### Measurement protocol

Add the test harness before changing behavior. On the same machine and
build settings run five baseline and five candidate repetitions against
fresh equivalent synthetic fixtures. Record revision, engine, fixture sizes,
debug mode, CPU load, errors and skipped cases. Exclude fixture setup and
one warm-up. Compare medians across repetitions. For p95 use nearest rank
within each run with at least 100 matched interactive operations. Count
timeouts, errors and missing responses separately so losing slow replies
cannot count as a win. Require the direction of improvement in at least
four of five pairs and meet the specified aggregate targets. Keep
inconclusive measurements open. Use causal assertions in CI and record
comparative timings in the work order, avoiding machine-specific wall-clock
assertions. Roll back the individual change on lost evidence, incorrect
results or an unexplained regression in a control journey.

## Verification results

Implemented 2026-12-13 on `9e6a848cfb49` plus the working-tree changes. Each work
order records its commands and paired numbers in its Results section.

- 01: one-candidate probe with paged fallback. The 79-session lookup fell from
  169.3 ms to 17.7 ms median; both real list handlers fell by 78–80%. Rank maps
  match an independent full scan across qualifying, excluded, hidden,
  deleted-cursor and same-microsecond cases.
- 02: opt-in bounded backend and browser delivery diagnostics with request-key
  correlation, a test-only snapshot endpoint, timeout/abnormal/normal close
  classification and reverse-completion tests. The profile passes with mixed
  traffic, held replies, matched history/queue markers, both rings collected
  before rollover and a diagnostics-off control.
- 03: PR-file reads carry host, account, workspace and reactive connection
  generation through flight identity, cache, publication and invalidation;
  host-only switches, account denial and reconnect are covered. The visible
  restored file is loaded before inactive tabs; stale visits stop starting
  reads. Unit, typecheck and desktop/phone responsiveness E2E pass. The
  profile now runs with a measured candidate p95; the paired before/after p95
  and a dedicated held-response A-to-B-to-A journey remain open.
- 04: protected pages persist discovery progress in a short writer transaction
  after re-verifying the locked vector, phase, ordered identities and wrap
  state; changed observations fall back to the full proof. On the 9,000-row
  workload, sweep median fell from 758.8 ms to 507.4 ms and foreground
  connection acquisition from 304.3 ms to 79.5 ms with equal coverage.
- 05: archive diff and detailed status overlap under the existing per-session
  context with a verified execution/client pin and compatibility checks. The
  two-session delayed benchmark fell from 9.48 ms to 5.00 ms median; all
  failure, cancellation and replacement tests pass.

Open gaps: PostgreSQL was not exercised without `KANDEV_TEST_POSTGRES_DSN`;
the 02/03 profile produces candidate samples and a working held control but no
paired before-change baseline. One kanban menu-alignment E2E case fails with a
detached menu item in both the changed and HEAD-frontend builds and is recorded
as pre-existing. Cross-host clocks remain unusable for one-way network latency.

## Next phase

- [ ] Run the listed E2E and PostgreSQL evidence, then close 03's interactive
  p95 criterion.

## Risks

Small unread batches can increase fallback reads. Slow proxies or browser
work may dominate server improvements. Incorrectly shared requests can cross
authorization boundaries. Stale retention observations can strand work.
Parallel Git reads can disagree during a checkout change. Each order includes
a fallback and a correctness check for its risk.

