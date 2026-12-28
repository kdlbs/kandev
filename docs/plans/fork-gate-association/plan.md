---
created: 2026-12-27
status: implemented
requirements: [REQ-CI-VERIFY-002]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Let Full CI Gate see fork pull request runs

## Overview

GitHub links no PR to a fork's runs or open head commit, so the gate dropped
their evidence and could not turn green. See
[requirements](../../specs/ci/requirements/review-first-verification.md) and
[design](../../specs/ci/system-design/review-first-verification.md).

## Scope

Match fork runs to their PR for gate verdicts and for publishing after a run
completes. Exclude cancellation and observation of obsolete fork runs, fork
approval, workflow review and workflow files. Nonvisual.

## Technical approach

In `.github/scripts/full-ci-gate.py`, `pulls_for_run_head` falls back from the
commit lookup to open PRs with the run's head owner and branch at that commit.
`run_matches_pull` and `find_pull_numbers` use it. It replaces the
admission-only `admission_head` fallback.

## Work orders

- [x] [01 Match fork runs by head branch](task-01-match.md)

## Tests

AC-CI-VERIFY-002.4 is covered by `test_fork_runs_link_through_the_open_head_branch`
and `test_fork_pull_request_reaches_a_green_gate` in
`.github/scripts/full-ci-gate_test.py`. No E2E test applies.

## Risks and rollback

Fork PRs can now pass the gate on their own runs. Workflow changes from forks
still need a member's approval. Revert to restore the fail-closed result.

## Decisions

On 2026-12-27 the user asked for this fix. It replaces the earlier choice in
[quick prerequisites](../quick-ci-prerequisites/plan.md) to leave the gate
without fork matching.

## Verification results

The order passes its local checks. A read-only run on open fork PR 6276 counted
its three passed quick checks and found the PR from each run. No fork PR has
reached a green gate on GitHub yet.
