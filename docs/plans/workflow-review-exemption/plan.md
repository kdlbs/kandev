---
created: 2026-12-27
status: implemented
requirements: [REQ-CI-VERIFY-002]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Let a sole maintainer merge workflow changes

## Overview

Full CI Gate required another member's approval for any workflow change. A
sole maintainer cannot supply one. See
[requirements](../../specs/ci/requirements/review-first-verification.md) and
[design](../../specs/ci/system-design/review-first-verification.md).

## Scope

Waive the missing approval for a person's PR from a repository branch. Keep it
for forks and bots. Exclude workflow files, rulesets and other gate checks.
Nonvisual.

## Technical approach

In `.github/scripts/full-ci-gate.py`, `workflow_definition_review_decision`
reads change requests across all commits and approvals on the current head
only. `repository_branch_exemption` waives a missing approval for a user's
repository-branch PR that is the only open PR at that head.

## Work orders

- [x] [01 Exempt repository branches](task-01-exemption.md)

## Tests

AC-CI-VERIFY-002.3 is covered by these `FullCiGateTests` methods in
`.github/scripts/full-ci-gate_test.py`. No E2E test applies.

- `test_only_a_persons_repository_branch_needs_no_workflow_approval`
- `test_change_request_outlives_a_new_push`
- `test_shared_head_is_not_exempt_from_workflow_approval`

## Risks and rollback

Workflow changes written by an agent and opened under a maintainer's account
merge without a second reviewer. Revert to restore the requirement.

## Decisions

On 2026-12-27 the user chose this exemption over removing the requirement,
which would also have trusted workflow changes from forks.

## Verification results

The order passes its local checks. The gate runs main code, so the exemption
takes effect after merge.
