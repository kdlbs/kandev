---
created: 2027-01-01
status: done
requirements:
  - REQ-PLATFORM-GO-PRE-COMMIT-LINT-001
system_design:
  - ../../specs/platform/system-design/go-pre-commit-lint.md
legacy_specs: []
---

# Implementation Plan: Scope pull-request Go lint

## Overview

Shorten Backend Static Checks by analyzing only the packages a pull request changes.

## Scope

The hosted lint step's package selection. Linter rules, limits, caches, the
plugin SDK step and local lint commands are unchanged.

## Technical approach

Select the changed packages in the workflow step, add the `e2e`-tagged
packages, and keep `./...` for other events and for lint configuration or
module changes.

## Tests

`AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7`: the scenarios in Task 01.

## Verification results

Recorded in Task 01.

## Risks

A new build tag that only lint compiles would need the same inclusion as `e2e`.

## Work orders

- [x] [Task 01: Lint changed packages on pull requests](task-01-lint-changed-packages.md)
