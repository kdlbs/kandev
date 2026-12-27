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

## Work orders

- [x] [01 Exempt repository branches](task-01-exemption.md)

## Tests

Extend full-ci-gate_test.py. No E2E test applies.

## Risks and rollback

Workflow changes written by an agent and opened under a maintainer's account
merge without a second reviewer. Revert to restore the requirement.

## Decisions

On 2026-12-27 the user chose this exemption over removing the requirement,
which would also have trusted workflow changes from forks.

## Verification results

The order passes its local checks. The gate runs main code, so the exemption
takes effect after merge.
