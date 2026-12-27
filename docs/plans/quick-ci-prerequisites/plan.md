---
created: 2026-12-26
status: implemented
requirements: [REQ-CI-VERIFY-001]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Quick checks before Full CI and bounded backend checkout

## Overview

CI owns [request eligibility and static check quality](../../specs/ci/requirements/review-first-verification.md).
Extend [admission and delivery](../../specs/ci/system-design/review-first-verification.md)
without changing the [queue relief package](../reviewed-ci-admission/plan.md).
These changes need fresh proof. Do not reuse the earlier approval.

## Scope

On #6269, [the request](https://github.com/kdlbs/kandev/actions/runs/51981595336)
was admitted during backend lint. [The quick job](https://github.com/kdlbs/kandev/actions/runs/51978110393/job/160708390564)
spent 22m12s checking out and exhausted its 35-minute budget. Full CI
checkout took 22s and lint succeeded there. This comparison motivates a
bounded history path. It cannot establish how much time that path saves.

Keep drafts, fork holds, duplicate detection, targeted retries, trusted gate,
seven required contexts and automatic main and group coverage. No SSO
changes, new reviewer policy, selectors, timeout increase, permission changes
or automatic requests. Nonvisual.

## Technical approach and tests

- 001.6 adds a final admission decision to the existing runner. Share Python
  quick evidence with the publisher. Keep the existing JS decision internal
  until verification succeeds. Exercise timing and identity in
  full-ci-gate_test.py and downstream job wiring in ci-gates_test.py.
- 001.5 limits history for the static job, including its reusable PR route.
  Test actual depth-two Git repositories and the full-history control in
  scripts/backend-lint-workflow.test.mjs. Leave detection, SDK packaging
  and test shards unchanged.

## Work orders

- [x] [01 Require six quick successes](task-01-admission.md)
- [x] [02 Bound backend static checkout](task-02-checkout.md)

## Delivery sequence

1. #6269 merged as `8439cce20`. Both changes build on it.
2. PR A carries order 02 and the trusted part of order 01: the read-only
   helper and its tests.
3. PR B carries the caller, its contract test and operator instructions.
   Open it after PR A is on main.

One PR cannot deliver both. The admission job runs the helper from the test
merge's base parent. Until PR A is on main that parent lacks the helper, so a
combined PR would deny its own Full CI request. Never run the helper from PR
code to bypass this.

## Risks and rollback

The label stays active, so a push can start a full set before renewed review.
Remove the label to prevent that. A run that still uses the earlier workflow,
such as a rerun from before PR B, performs no quick admission. Observe existing
authorized runs for early denials, exact revision markers and no duplicate
matrices. On a false rejection, retain the trusted gate and suspend requests
while restoring the previous admission step with operator approval.

A recomputed test merge after `main` advances has no quick evidence, so
admission denies it, as Full CI Gate already does under AC-CI-VERIFY-002.1.
Any change to that candidate identity must cover the shared functions.

For checkout compare the same tree and base with cold fetches. Record object
counts, transfer and checkout time, fallback rate, job execution, queue delay
and runner-minutes separately. Include fallback overhead. Reject any scope
difference. Revert the depth change independently if loaded results regress.
No hosted benchmark or settings changes are authorized by this plan.

## Decisions

On 2026-12-26 the parent CI task assigned PR preparation and asked for
alignment with work that stops reruns caused only by `main` advancing.

- The admission criterion moved from AC-CI-VERIFY-001.4 to 001.6. The
  unmerged gate guidance package already uses 001.4. Scenarios are unchanged.
- Order 01 no longer compares the live `main` tip or requires the merge's
  first parent to equal the PR base snapshot. That snapshot was older than
  the first parent on most open PRs sampled, including #6269.
- Order 02 uses the verified merge's first parent as the baseline instead of
  the event base SHA, for the same reason. The old check would have fetched
  twice on those PRs. Repeat all four scenarios.
- The user approved running only the helper from the test merge's first
  parent instead of the event base snapshot. PR B would otherwise deny every
  PR whose snapshot predates PR A. The JS decision stays on the event base.
  Add scenario `helper-source` and repeat the others.
- Independent review found that admission would deny every fork PR, because
  GitHub links neither its runs nor its open head commit to the PR. Only
  admission gained a head-branch lookup. Add scenario `fork-association`.
  Full CI Gate has the same gap; changing merge eligibility is out of scope.

- The user later made `run-full-ci` persistent. PR B also carries order 02 of
  [the persistent label package](../persistent-full-ci-label/plan.md): both
  admission scripts run from the first parent and no relabel is required.

## Verification results

Both orders pass locally on `8439cce20`. Regressions for the decisions above
failed before their fix. Hosted admission, checkout duration, fallback rate,
full builds and savings remain unmeasured. No hosted run was requested.
