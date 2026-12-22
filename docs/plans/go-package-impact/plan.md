---
created: 2026-12-22
status: implemented
requirements:
  - REQ-PLATFORM-GO-IMPACT-001
system_design:
  - ../../specs/platform/system-design/go-package-impact.md
legacy_specs: []
---

# Offline Go package impact evaluation

## Overview

A5 evaluates the [parent pilot](../change-aware-ci/plan.md) against recorded
backend execution. Inventory historical inputs first, then replay verified
samples and measure the evaluator. See the [requirements](../../specs/platform/requirements/go-package-impact.md)
and [design](../../specs/platform/system-design/go-package-impact.md).

## Scope

### In scope

Read-only historical evidence, paired package discovery, four ordinary shards,
dedicated SQLite, existing specialized job outcomes, retry history and evaluator cost.

### Out of scope

No live integration, new instrumentation, scheduling, activation, lint, cache,
profiling, package or capacity changes. A4 and B1 remain independent.
Publication is deferred to the assigned PR step. No merge.

## Historical inputs checked on 2026-12-22

Both runs predate #6058. Each tested diff changed four backend Go files plus
exempt Markdown. Apply the pilot retrospectively. Neither run demonstrates
live pilot behavior. An evaluator or workflow PR would fail the Go-only filter.

| Historical PR and backend run | Base parent | Head parent | Tested merge |
| --- | --- | --- | --- |
| #5959 [attempt 1](https://github.com/kdlbs/kandev/actions/runs/49837532060/attempts/1) | 5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 | 1f7ec4569e35eee79b9708dea3d6221f812b1765 | 98e7048cdae0b288cda3949438ad78cffc74accd |
| #5996 [attempt 2](https://github.com/kdlbs/kandev/actions/runs/50331437165/attempts/2) | 4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f | f8623cd3527d042c94e054f98f554feae44248b7 | 230569026b69ef5a06ece1e12cb8d6651789a04a |

Checkout logs for jobs 153561937237 and 155545567269 match GitHub commit
parents, PR heads and all three SQLite selection sources per run. Both runs
exposed four nonempty ordinary JSON entries and three SQLite archives with
complete selections and result streams. Job lists showed successful Windows,
ambient, PostgreSQL, static and SDK jobs and skipped sidebar jobs. Verify the
skip predicate during replay. #5996 attempt 1 was action_required with zero
jobs. Use a seeded test failure to prove recovery.

## Technical approach

Use one local entry point in scripts/go-package-impact.py. Reuse
ci-dependencies.py graph logic without changing live invocation. Prepare
verified snapshots and private evidence before offline replay. Run once per
sample and share graphs across all partitions. Retain a gap report if
acquisition fails. Replace unavailable samples with comparable verified
Go-only runs and repeat the same checks before claiming coverage.

## Tests

In scripts/go-package-impact_test.py cover paired discovery with test_paired_graph,
inventory and attempt identity with test_full_inventory and retry behavior with
test_recovered_miss. The historical replay owns actual cost evidence.

## Work orders

- [x] [Task 01 · Replay backend evidence offline](task-01-compare.md)

## Verification results

Both verified samples replayed offline with complete, clean evidence and no
gaps or misses: run 49837532060 proposed 230 of 470 ordinary packages and run
50331437165 proposed 166 of 471, retaining the dedicated SQLite cohorts and all
27 workflow job expectations. Each replay used 12 graph calls and measured
about 31 seconds, 35-36 seconds total CPU, 178-180 MB peak RSS and 425-433 MB
input volume; the missing-archive negative fixture returned incomplete with one
gap and one unavailable input. Resource accounting is in each private
`resources.txt` because GNU `/usr/bin/time` was unavailable. Focused tests and
the historical replay commands passed; see the work order for evidence hashes.

## Risks

The shallow checkout lacks both tested merge objects. Archives were inspected
in memory and may expire (SQLite after 14 days, ordinary after 30). Toolchain
parity, exact producer attribution, full stream integrity and dependency
availability remain unverified. Missing proof cannot support narrowing.

## Decisions

2026-12-22 · Parent A5 design review requested offline evaluation to avoid
merge delays. Criteria 1–4 retain coverage and retry requirements. Replace
advisory-workflow with historical-replay and use recorded jobs in full-inventory.
Repeat paired-graph, seeded-miss, full-inventory and historical-replay before
considering integration. No earlier implementation attempts exist.
