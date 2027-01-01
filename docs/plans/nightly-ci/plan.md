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

Reuse the full-suite workflows. Check projects and packages against the lists CI
already reads.

## Tests

`AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1` to `002.2`: the scenarios in Task 01.

## Verification results

Recorded in Task 01.

## Risks

The scheduled path can only run after the workflow reaches `main`.

## Work orders

- [ ] [Task 01: Nightly run and coverage check](task-01-nightly-and-coverage.md)
