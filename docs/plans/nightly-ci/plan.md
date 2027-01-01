---
created: 2027-01-01
status: in_progress
requirements:
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-001
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-002
system_design:
  - ../../specs/platform/system-design/ci-nightly-coverage.md
legacy_specs: []
---

# Implementation Plan: Nightly CI

## Overview

Run the full suites on `main` every night and make CI coverage gaps explicit.

## Scope

A nightly workflow, its failure issue and a coverage check.

## Technical approach

`.github/workflows/nightly-ci.yml` calls `backend-tests.yml`,
`frontend-tests.yml`, `e2e-tests.yml` and
`sso-account-lifecycle-validation.yml`. The base selectors are the "Resolve base
SHA", "Check formatting" and ratchet steps. `.github/scripts/nightly-report.py`
reports. `.github/scripts/ci-coverage-check.py` reads `plan-shards.ts`
(`allowedProjects`), `native-catalog.ts` and `POSTGRES_PACKAGES`.

## Tests

`AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1` to `002.2`: the scenarios in Task 01.

## Verification results

Local checks passed. Backend lint against the 48-hour base was not run.

## Risks

The scheduled path can only run after the workflow reaches `main`.

## Work orders

- [ ] [Task 01: Nightly run and coverage check](task-01-nightly-and-coverage.md)
