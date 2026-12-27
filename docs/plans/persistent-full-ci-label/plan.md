---
created: 2026-12-26
status: implemented
requirements: [REQ-CI-VERIFY-001, REQ-CI-VERIFY-002]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Keep run-full-ci active across commits

## Overview

Add the label once. Every later commit gets Full CI after its six quick
checks pass. See [requirements](../../specs/ci/requirements/review-first-verification.md)
and [design](../../specs/ci/system-design/review-first-verification.md#quick-prerequisites-and-checkout).

## Scope

Triggers, admission, the trusted starter, status text and guidance. Exclude
suite contents, required contexts, fork approval, review policy, rulesets,
timeouts and fork matching in Full CI Gate. Nonvisual.

## Work orders

- [x] [01 Start ready runs from the trusted gate](task-01-starter.md)
- [x] [02 Keep the label active across commits](task-02-caller.md)

## Delivery sequence

1. PR 1 carries order 01. With the current caller it can only
   re-run an earlier refused request.
2. PR 2 carries order 02 once PR 1 is on main. Rework #6286 for it instead
   of merging #6286 as it stands.

Admission scripts run from the test merge's first parent. One combined PR
would run the old scripts for its own Full CI and be refused.

## Tests

Extend full-ci-gate_test.py, full-ci-admission.test.cjs and ci-gates_test.py.
No E2E test applies.

## Risks and rollback

- Each push to a labeled PR can cost a full set, before renewed review. The
  existing cleanup cancels sets for superseded commits.
- GitHub can recompute the test merge after main moves. The passed checks then
  cover an older merge and nothing starts until the branch is updated. All 8
  open PRs with recorded revisions still matched on 2026-12-26.
- A new write-capable job. It only re-runs an exact run chosen by main code.
- A bot re-run of an approved fork run is unproven. Observe the first one.
  If GitHub holds it, a maintainer approves or re-runs it.
- Rollback: revert PR 2 to restore label-only starts. PR 1 is then inert.

## Decisions

On 2026-12-26 the user replaced the one-shot label with a persistent one and
chose event-driven re-runs over a waiting job. This supersedes the denial
and relabel rule in [quick prerequisites](../quick-ci-prerequisites/plan.md).
Keep that package's checkout order. Order 02 closes its admission order.

GitHub fires workflow_run when a GITHUB_TOKEN re-run completes. All 14 bot
re-runs of PR Walkthrough sampled had a recovery run within 13 seconds, and
0 of 14 control windows did. None of 150 re-runs sampled began as a skipped
run, so the design does not rely on re-running one.

## Verification results

Both orders pass their local checks. A live labeled PR receiving two pushes is
still to be observed.
