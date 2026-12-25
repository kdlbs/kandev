---
created: 2026-12-23
status: in_progress
requirements:
  - REQ-CI-VERIFY-001
  - REQ-CI-VERIFY-002
  - REQ-CI-VERIFY-003
system_design:
  - ../../specs/ci/system-design/review-first-verification.md
legacy_specs: []
---

# Implementation Plan: Review-first CI

## Overview

Aim for one full verification set per reviewed candidate, not per push.
Relieve independent bottlenecks
without waiting for rollout. Never treat the December 23 six-hour snapshot
as the savings forecast: cancelled work is exposure, not recoverable time.

## Scope

### In scope

Proposals 1-7, including the feature skill and operator instructions
for the configured Kandev workflow. [Requirements](../../specs/ci/requirements/review-first-verification.md),
[design](../../specs/ci/system-design/review-first-verification.md) and
[decision](../../decisions/2026-12-23-review-first-ci.md) define the contract.

### Out of scope

Live PR observation and reliability work (#8-11) is tracked separately and is
not part of this package. CI health tracking (#12) is deferred.
No delay, application UI, provider changes, paid fleet, automatic merging,
live workflow edits or production ruleset mutation in this package.
Publication is deferred to the assigned PR step.

## Technical approach

1. **Two stages (#1), contributor access (#7):** preserve quick checks on
   open and push. A maintainer adds `run-full-ci` once per reviewed head.
   A fork author can request help but cannot self-approve. Keep existing
   automatic verification as the default until the protected rollout.
2. **Gate (#2), retries (#6):** publish a trusted pending status with a
   recovery link. Require positive revision-specific evidence, including
   merge groups. Retry failed jobs only on unchanged inputs.
3. **Feature workflow (#3):** implement -> open -> lightweight checks and
   independent review -> batch fixes -> renew approval -> request -> wait
   -> deliver. No wait for an unrequested matrix.
4. **Docs (#4), stale review (#5):** narrow serialization without dropping
   exception updates. Suppress confirmed obsolete work, not real errors.
5. **Rollout:** ship with automatic CI still enabled. Observe real PRs
   after merge as described in [GitHub operations](../../../GITHUB-OPERATIONS.md#review-first-rollout-on-kandev-prs).

## Tests

The linked orders own the exact commands and scenarios. Extend existing
contracts where possible. New test method names below are proposed.

| AC suffix | Evidence |
| --- | --- |
| 003.1 | `pr-docs-workflow-contract_test.py::test_concurrent_publication` |
| 003.2 | `automatic-review-inputs_test.py::test_head_moves_during_fetch` |
| 001.1-2 | `ci-gates_test.py::test_review_first_events` |
| 002.1 | `full-ci-gate_test.py::test_delayed_old_writer_does_not_publish_under_a_new_head_sha_group` |
| 002.2, 001.3 | `scripts/plan.test.py::test_parent_attempt_recovery`, shell wait fixtures |

For each Actions edit run its order's syntax and contract checks plus
`python3 .github/scripts/lint-action-pinning_test.py`, `zizmor .github/workflows`
and `git diff --check`. For fresh web worktrees run
`(cd apps && pnpm install --frozen-lockfile)` before package commands.
Record sanitized evidence outside Git. No approval to trigger hosted experiments
is implied; missing prerequisites block those scenarios, not independent work.

## E2E tests

No Kandev layout or application tests change here. Real PR observations are
post-merge work, not a substitute for local workflow contracts.

## Work orders

- [x] [02: Documentation concurrency (#4)](task-02-docs.md)
- [x] [03: Stale fork review (#5)](task-03-review.md)
- [x] [04: Quick and requested suites (#1, #7)](task-04-admission.md)
- [x] [05: Trusted full gate (#2)](task-05-gate.md)
- [x] [06: Feature handoff and targeted recovery (#3, #6)](task-06-delivery.md)

Wave 1 covers 02-04. Wave 2 builds 05 and completes 06 against 04.
Existing order IDs are retained; 01 is deferred.

## Verification results

[Current-base receipts](evidence/02-docs-validation-attempt-16.md) record
Task 02 validation after rebasing onto
`c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f`; see also the [Task 03](evidence/03-review-validation-attempt-20.md),
[Task 04](evidence/04-admission-validation-attempt-21.md), [Task 05](evidence/05-gate-validation-attempt-23.md),
and [Task 06](evidence/06-delivery-validation-attempt-16.md) receipts. The earlier
[rebase verification](evidence/rebase-53e9dcc.md) remains historical. The
installed zizmor 1.33.1 reports four low-severity reusable-workflow syntax
recommendations; its medium-and-higher scan is clean, and the CI-pinned 1.25.2
scan passed on the unchanged Full CI workflow definitions. The broader
workflow scan remains non-green. Hosted fork transfer, queue ordering, and
live enforcement remain outstanding.

## Risks

The observed main rules list six required contexts but did not confirm an
active queue. Verify live policy before cutover. Nested job names, artifacts,
fork holds, workflow policy, denied status writes and stale label events can
stall delivery. Keep an automatic fallback and rehearse it. Partial historical
records cannot support policy changes. Existing user workflow prompts require
operator inspection and explicit permission before applying changes.
