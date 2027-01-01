---
created: 2027-01-01
status: in_progress
requirements:
  - REQ-PLATFORM-CI-MOBILE-E2E-SELECTION-001
system_design:
  - ../../specs/platform/system-design/ci-mobile-e2e-selection.md
legacy_specs: []
---

# Implementation Plan: Mobile E2E selection

## Overview

Skip duplicated mobile browser cases on backend-only pull requests.

## Scope

E2E project selection on pull requests. Specs and other events are unchanged.

## Technical approach

Classify the cumulative diff in the change job and filter the planner and
catalog in the build job.

## Tests

`AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.1` to `.4`: the scenarios in Task 01.

## Verification results

Recorded in Task 01.

## Risks

A mobile-only regression from a backend change would be found after merge.

## Work orders

- [ ] [Task 01: Skip mobile E2E on backend-only pull requests](task-01-skip-mobile-e2e.md)
