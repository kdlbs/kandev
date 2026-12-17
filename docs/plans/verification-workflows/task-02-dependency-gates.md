---
id: "02-dependency-gates"
title: "Compute eligibility consistently"
status: done
wave: 2
depends_on: ["01-scenario-records"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-002
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-002.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-002.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 02 Compute eligibility consistently

## Summary

Deliver phase 2 of the [roadmap](plan.md). Extend the CLI and orchestration skill with machine-readable reason codes, eligible order IDs and a versioned set of shared conformance examples.

## In scope

Implement [Compute eligibility consistently](../../specs/platform/system-design/verification-workflows.md#compute-eligibility-consistently) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Resolve a diamond with a paused predecessor and a sibling finish wait. Introduce a cycle, symlink escape and inconsistent checklist. Compare all files before and after each query.
- Demonstrate both criteria through scripts/plan.test.py / test_transitive_gates. Record actual results and affected inputs before marking done.

## Verification

Scenario 02 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-002.1 and .2. Use temporary package fixtures. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
python3 scripts/plan.test.py
python3 scripts/plan.py validate docs/plans/verification-workflows
python3 scripts/plan.py next docs/plans/verification-workflows --json
```

## Files likely touched

scripts/plan.py, .agents/skills/planner-orchestration/SKILL.md, scripts/fixtures/repository-work-orders/, scripts/plan.test.py

## Dependencies

01-scenario-records

## Risks

Skills must use the CLI result so readiness rules stay consistent.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The Python suite checks cycles, paused and cancelled prerequisites, finish waits, linked checklist disagreement, a symlink escape and unchanged fixture contents after a query. The original pilot remains readable.
