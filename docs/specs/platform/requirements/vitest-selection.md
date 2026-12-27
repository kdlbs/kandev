---
status: draft
system: platform
created: 2026-12-26
owners:
  - kandev
---

# Vitest selection experiments

## Overview

Platform owns the evidence maintainers use to decide whether frontend unit
verification can safely cost less. These experiments extend the
[offline comparison](ci-performance.md#req-platform-ci-performance-013-change-aware-pr-verification)
with controlled failures and paired measurements. A candidate is the reviewed
source tested against its exact base. A raw match is a runner suggestion
before mandatory coverage or safety checks.

## Requirements

### REQ-PLATFORM-VITEST-SELECTION-001: Candidate comparison

- **AC-PLATFORM-VITEST-SELECTION-001.1:** For the same draft or ready candidate, maintainers shall see the separate raw changed and related matches, changed tests, dependents and mandatory tests by project against full discovery. Every independent fallback cause shall remain visible, distinguishing intentional exclusions from missing unit tests. Unverified inputs, moves, deletions, unexplained empty sets or unbounded dependencies shall retain full verification.
- **AC-PLATFORM-VITEST-SELECTION-001.2:** The comparison shall expose missed runtime, transitive and collection failures and retry recoveries even when full fallback masks them. A runtime trigger shall retain existing protections and expose the seeded failure across full coverage. Any miss or incomplete attempt shall block recommendation until a fresh complete comparison resolves it.
- **AC-PLATFORM-VITEST-SELECTION-001.3:** Before paired selection benchmarks, maintainers shall receive a feasibility decision. A go requires a real candidate with a proven nonempty strict subset after trusted mandatory coverage and complete attribution. Otherwise the decision shall identify the blocking proof, retain full verification and skip selection benchmarks. Independent full-suite profiling remains possible.

### REQ-PLATFORM-VITEST-SELECTION-002: Performance decision

- **AC-PLATFORM-VITEST-SELECTION-002.1:** Maintainers shall see queue delay, execution, selection overhead and net runner-minutes separately for real changes and controls. Incomplete evidence shall yield unknown savings. A recommendation requires repeatable positive net savings without slower median feedback or loss of mandatory coverage, reports, isolation or retry behavior.
- **AC-PLATFORM-VITEST-SELECTION-002.2:** Maintainers shall see uninstrumented full timings separately from phase and import diagnostics. Changes that shift cost without a net benefit, leak state, depend on order or alter full outcomes or coverage shall be rejected.

## Exclusions

This observation grants no authority to admit work, skip tests, change runner
capacity or alter trusted checks. Missing full evidence keeps current execution
in place. There is no rendered surface.

## Implementation plans

[Vitest selection](../../../plans/vitest-selection/plan.md)
