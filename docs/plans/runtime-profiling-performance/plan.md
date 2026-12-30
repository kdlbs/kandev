---
created: 2026-12-29
status: draft
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-001
  - REQ-PLATFORM-RUNTIME-PROFILING-002
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
legacy_specs: []
---

# Implementation Plan: Runtime profiling and performance

## Overview

Make agentctl profiling usable through Kandev, then remove redundant work without
trading runtime speed for lower memory. Platform owns diagnostics and shared
operational efficiency; existing domain contracts remain authoritative.

## Scope

### In scope

Authenticated debug-only heap/allocation/memory proxy; sleep existence queries;
narrow/batched background reads; benchmark-gated compression and installation trials.
Orders 07-12 add the measured checkpoint, file-list, event-read and startup-hash costs.

### Out of scope

Stream queue capacity changes; new application caches; GC tuning; slower
polling; automatic profiling; CPU/trace proxy endpoints; UI changes; new transports.
Publication is deferred to the assigned PR step.

## Decisions and evidence

The user explicitly prioritizes speed. Memory-only gains cannot justify a slowdown.
The user requested adding the profiling bridge to this package, not implementation.
The prior discussion had no durable plan; this is its first recorded package.
Backend heap and macOS memory summaries exist only in temporary local files;
agentctl capture has not succeeded. Its launch token is absent and the queried
control-server credential record was empty. The bridge reuses runtime credentials;
it must not extract them from process environments, core dumps or logs.

## Related package

[Runtime efficiency under contention](../runtime-efficiency/plan.md) owns Git
scan demand, writer lifetime, discovery and usage maintenance. Its statuses and
accepted gaps are unchanged. This package adds diagnostics and separate query/
compression/installation scope; it does not rerun or close that package. Shared
performance evidence must identify the baseline and cannot inherit an old latency
exception.

## Technical approach

Follow the [design](../../specs/platform/system-design/runtime-profiling-performance.md).
Implement order 01 first for operator value. Order 06 (the comparison driver) was cancelled at the user's request, so no comparison tool ships in this change.
Orders 02-05 can start local correctness/fixture work independently but finish
after verified order 06 tooling and their own required measurement evidence.
None depends on the profiling proxy. No numerical margin has been selected. The user will check stability with a multi-day run of the merged build on their Linux machine.
A no-change exit for 04/05 requires evidence, not merely an unavailable environment.

The proxy captures into a private bounded temporary file while holding a short
upstream lease, releases the lease, and only then serves the caller. Single-request
admission and nonblocking lease acquisition keep diagnostics from queuing behind
session lifecycle work. Session operations never wait for downstream download.
No subagents are authorized. No database migration or UI preview is needed.

| Runtime/auth shape | Behavior | Proof/fallback |
| --- | --- | --- |
| Local/worktree, scoped credential | Existing instance client and lease | Real bridge capture plus scoped-auth test |
| Legacy unscoped instance credential | Existing client credential | Simulated compatibility case |
| Remote with already configured client | Same typed request on existing transport | Simulated transport; unavailable if unsupported |
| Missing/stale instance | No spawn or fallback target | Sanitized unavailable response |

## Tests and measurement ownership

[measurement.md](measurement.md) defines the shorter paired workload, resource budgets and reporting limits. The user has not selected a non-inferiority margin; short-run measurements do not establish one. Production changes must not trade speed for memory. Existing tests and unfinished fixtures are identified in the work orders.

- Order 01: actual backend/router/client integration, clean gate/error mappings,
  bounded staging and deterministic stop/replacement versus slow-reader tests.
- Order 02: sleep service outcomes, short consumer cost and SQLite/PostgreSQL
  existence-query parity.
- Order 03: real watch creation and stall sweep consumers with query counters,
  full ActiveSessionSweep/branch/watch regressions and SQLite/PostgreSQL projections.
- Order 04: compression discovery first; concrete candidate only if justified.
- Order 05: full service installation against bounded disk staging, not tar-only cost.
- Order 06: cancelled. The short measurement driver, its tests and its E2E workload were removed from this change.

All timing fixtures use the explicit `runtimeperf` build tag with exact names.
They do not run in ordinary Go or race suites. Broad CI is not a performance gate.
The old `runtime-efficiency.py` neither runs on this Mac nor rejects all 1/3-task
regressions, so this package does not use its verdict. No Linux comparison runner ships in this change. Linux stability is checked by the user's multi-day run after merge.
The user need not stop their running instance; use isolated owned fixtures only.

Orders 02/03 explicitly own PostgreSQL fixtures and commands. The prerequisite is
a disposable DSN with schema creation rights. A missing DSN or skipped test blocks
that obligation. No unverified CI job substitutes for it.

## E2E tests

No rendered UI changes. Order 01 owns real helper profiles through an isolated
backend and validates their bytes with pprof. The managed Chromium comparison workload was removed with order 06, so this change adds no E2E test.
The other orders reuse that evidence only on unchanged integrated inputs and add
their operation-specific opt-in fixtures.

## Work orders

- [ ] [Task 01: Authenticated agentctl profiling](task-01-profiling-proxy.md)
- [ ] [Task 02: Avoid full session loads for sleep checks](task-02-sleep-query.md)
- [ ] [Task 03: Reduce background session decoding](task-03-background-reads.md)
- [ ] [Task 04: Measure compression before tuning](task-04-compression-evidence.md)
- [ ] [Task 05: Measure bounded plugin installation](task-05-plugin-install-evidence.md)
- [ ] [Task 06: Build explicit performance comparison tooling](task-06-measurement-tooling.md)
- [ ] [Task 07: Make turn checkpoint capture cheaper](task-07-checkpoint-capture.md)
- [ ] [Task 08: Retain less per workspace file list](task-08-file-list-retention.md)
- [ ] [Task 09: Decode less session JSON on turn events](task-09-event-session-reads.md)
- [ ] [Task 10: Avoid the startup password hash](task-10-startup-dummy-hash.md)
- [ ] [Task 11: Reuse SQLite prepared statements](task-11-statement-reuse.md)
- [ ] [Task 12: Make agent event queues faster and smaller](task-12-queue-hand-off.md)

## Linux evidence and priority

[Evidence](evidence.md) from a disposable Linux instance attributes memory and
allocations for both processes. Priority is listed below. Orders 02-05 target smaller or unmeasured costs.
This supersedes the earlier statement that no agentctl profile exists.

The user restated the goal on 2026-12-29: reduce memory and make Kandev faster,
and do not slow the runtime to save memory. The user must choose any non-inferiority
margin; a baseline-versus-baseline pair only indicates noise and cannot select a margin.

The user offered a Linux VM for bounded analysis while its live instance is running;
tests must use the advisory lock, an isolated home and ports, and full cleanup. The
long integrated run has not been specifically authorized. The host may be busy,
so a comparison may be inconclusive.

### Queue changes and order of work

On 2026-12-29 the user asked to make queues faster and benchmark them. This
replaces the earlier exclusion of queue representation changes; capacity limits
stay. Order 12 investigates two queues with potential memory savings. Neither
prototype has established a comparable hand-off speed improvement.

Order 11 now comes first, then 07 and 09, then 12, 08 and 10. The bus publish
index is recorded in the evidence and not planned: about 0.1% of backend CPU.

## Open decisions and runtime budget

The user requested a much faster test and has not selected a slowdown margin or a
specific time limit. The revised proposal targets a 30-minute hard cap including
builds and cleanup, one baseline-versus-baseline pair and five alternating
baseline/candidate pairs. Consumer measurements have a shorter five-minute
internal cap and seven-minute Go timeout. These are engineering proposals, not
user-approved thresholds. Small differences are inconclusive; this test cannot
establish 1% non-inferiority or justify a claim of no slowdown.

The offered Linux VM runs live work; use its advisory lock, an idle window and
strict isolation and cleanup as described in [measurement.md](measurement.md).
The earlier multi-hour test and rate feasibility pilot are dropped. PostgreSQL
parity, an explicit margin and sufficient evidence remain open for the gates that
require them; no missing proof is treated as a pass.

## Review dispositions

All eleven peer findings were accepted. Slow downloads no longer own a client
lease; gates and helper 404 mapping are explicit. Read inventory is bounded to
watch creation and per-task stall classification, with full reloads for settlement
retry and immediate write guards preserved. Stale-branch refresh optimization is
explicitly excluded rather than left to implementation judgment. Test filters,
PostgreSQL proof, real wiring files and public docs have named owners. Timing is
opt-in, measured at consumers and governed by a strict decision rule. Backend
compression/installation no longer depend on the helper profiling bridge.

The earlier multi-hour calibration and comparison protocol has been superseded at the user’s request. Order 06 owns the shorter fixed-workload comparison; one baseline pair indicates noise but does not prove equivalence or select a margin.

## CI and integration

`.github/workflows/backend-tests.yml` contains Backend Static Checks and backend
suite jobs. Broad CI coverage must be verified for the eventual changed paths and
revision before relying on it; no required local performance proof is deferred.
Run the affected backend build once on stable integrated inputs before publication.
Routine full lint and broad suites belong to confirmed CI coverage. Preserve all
required focused auth, lifecycle, database and archive regressions locally.

## Risks

A helper profile spans sessions, so administrator authorization is mandatory.
An upstream capture briefly pins the client; downstream serving must never pin it.
Temporary storage can fail and remote helpers may have profiling disabled. Plugin staging may slow installation and must then be rejected.
Changing stall projections must not weaken last-moment liveness checks. Large
profiles may exceed the transfer bound; report the error rather than a false success.
No current measurements explain the whole macOS footprint or prove a memory leak.

## Documentation

Only internal docs change in this design turn. Order 01 uses `/docs-maintainer`
to add the supported debug download procedure to public troubleshooting docs when
implemented, in `docs/public/operations.md`, including no-auth local policy, administrator
access, independent gates, process scope, capture/transfer limits and failure
recovery. That file is declared in order 01 inputs and owned files.
