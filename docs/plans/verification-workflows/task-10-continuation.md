---
id: "10-continuation"
title: "Continue authorized work"
status: in_progress
wave: 8
depends_on: ["02-dependency-gates", "07-qa-loop", "08-evidence-bundles", "09-maintenance"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-010
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-010.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-010.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 10 Continue authorized work

## Summary

Deliver phase 8 of the [roadmap](plan.md). Teach the current session to continue through authorized work using fresh readiness and evidence.

## In scope

Implement [Continue authorized work](../../specs/platform/system-design/verification-workflows.md#continue-authorized-work) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Follow the skill in a fixture with two dependent orders. Interrupt after verification, resume without repeating completed work and finish the second order. Exercise stale evidence, repeated failure, a review boundary and an unauthorized successor. Confirm explicit stop reasons.
- Demonstrate both criteria through scripts/plan.test.py / test_continuation. Record actual results and affected inputs before marking done.

## Verification

Scenario 10 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-010.1 and .2. Use temporary package fixtures. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
python3 scripts/plan.test.py
python3 scripts/plan.py validate docs/plans/verification-workflows
python3 scripts/plan.py next docs/plans/verification-workflows --json
```

## Files likely touched

scripts/plan.py, .agents/skills/planner-orchestration/SKILL.md, .agents/skills/spec-driven-development/SKILL.md, scripts/plan.test.py

## Dependencies

02-dependency-gates, 07-qa-loop, 08-evidence-bundles, 09-maintenance

## Risks

Skills must use the CLI result so readiness rules stay consistent.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The continuation fixture completed two dependent orders across a pause, resumed the second order and stopped at a restricted scope. An unknown ID returned invalid. Readiness is an advisory result for the current agent.
