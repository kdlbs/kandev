---
created: 2026-12-26
status: in_progress
requirements: [REQ-CI-VERIFY-001, REQ-CI-VERIFY-002, REQ-CI-VERIFY-003, REQ-CI-VERIFY-004]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Implementation Plan: Review-first CI reliability follow-up

## Overview

Orders 07–10 continue the [parent package](../review-first-ci/plan.md) outside
[PR #6239](https://github.com/kdlbs/kandev/pull/6239). The initial child base is
`8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba`, the parent head at Analysis.
The parent subsequently merged and the child was rebased onto `origin/main`
at `2d07ee808dc921f337e3140f275a9f67c0155d0a`.

## Scope

Establish current browser and failure dispositions, observe the gate on
deployed workflows, and defer tuning until there is comparable evidence.
No new product UI or verification contract: reuse the existing
[requirements](../../specs/ci/requirements/review-first-verification.md) and
[design](../../specs/ci/system-design/review-first-verification.md), owned
by CI because they govern evidence and admission. No layout preview is needed.

Order 01, health tracking, disposable GitHub repos/forks, synthetic PRs, forced
reviews or failures, and live settings, ruleset or flag changes are excluded.
No publication, workflow dispatch, or merge is authorized by this package.

## Technical approach

07 and 08 can investigate independently; run resource-heavy local checks
sequentially. 10 starts only once the parent workflows are on `main`; 09
may audit historical data now but must wait for 10 and matching samples
before a tuning decision. A missing hosted case stays open. Do not copy
older checkout edits or treat its receipts as current proof.

## Tests

- 07 owns first attempts, exact shard context, and mobile adoption correlation.
- 08 owns original-path proof, with local prerequisites reported separately.
- 10 owns real PR publisher, fork relay, ordering, enforcement and recovery.
- 09 owns per-attempt and placement comparisons with identical coverage.

## Work orders

- [ ] [07: Recurring browser cases](task-07-flakes.md)
- [ ] [08: Persistent CI failures](task-08-failures.md)
- [ ] [09: Retry and runner evidence](task-09-tuning.md)
- [ ] [10: Post-merge live evidence](task-10-cutover.md)

## Verification results

Implementation started on the rebased child. Analysis receipts remain
historical; see the work orders for new results and remaining proof.
