---
created: 2026-12-15
status: implemented
requirements:
  - REQ-PLATFORM-GIT-FIXTURE-ISOLATION-001
system_design:
  - ../../specs/platform/system-design/git-fixture-isolation.md
legacy_specs: []
---

# Implementation Plan: Isolate Git fixtures during validation

## Overview

Reproduce the leaked Git settings in disposable repositories, isolate the
affected tests, then document safe merge checks in the same work order.

## Scope

### In scope

Python harness, spec and architecture lint fixtures, their CLI children,
tooling guidance and the synthetic merge procedure.

### Out of scope

Changes to Kandev runtime sync, production hook semantics and other test suites.

## Technical approach

Follow the [fixture design](../../specs/platform/system-design/git-fixture-isolation.md).
Give each suite the same environment builder and exercise real Git commands.
Keep intentional caller settings intact outside the child process.

## Tests

Extend the existing harness test entry point to check outer repository state
on success and failure. Run all three suites normally. This is nonvisual
repository tooling with no browser or runtime E2E changes.

## Work orders

- [x] [Task 01: Protect caller repositories](task-01-protect-callers.md)

## Verification results

All three suites passed with 159 tests. See [verification](verification.md)
for the initial failures, caller snapshots and guidance checks.

## Risks

A CLI subprocess can reintroduce the caller environment after setup succeeds.
Use different tracked files in the caller and fixture to expose wrong reads.
