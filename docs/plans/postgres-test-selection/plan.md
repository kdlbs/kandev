---
created: 2027-01-01
status: in_progress
requirements:
  - REQ-PLATFORM-CI-POSTGRES-TEST-SELECTION-001
system_design:
  - ../../specs/platform/system-design/ci-postgres-test-selection.md
legacy_specs: []
---

# Implementation Plan: PostgreSQL test selection

## Overview

The PostgreSQL 16 jobs run whole packages, repeating tests that never use the
database. Run only the tests that can reach it.

## Scope

Test selection in the four `postgres-boot` cohorts and a backstop job. The
package list, the PostgreSQL 18 job and test code are unchanged.

## Technical approach

A type-aware selector reads the test source. The packages cohort filters with
`-run`, the repository cohorts partition the selected names, and a separate job
rejects unselected PostgreSQL skips.

## Tests

`AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1` to `.3`: the scenarios in Task 01.

## Verification results

Recorded in Task 01.

## Risks

A test that reaches PostgreSQL through dynamic dispatch or a variable name built
at run time is not selected. The backstop catches it only when it skips without
the database.

## Work orders

- [ ] [Task 01: Select PostgreSQL tests](task-01-select-postgres-tests.md)
