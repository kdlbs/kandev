---
id: "01-scenario-records"
title: "Record evidence and resume safely"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-001
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-001.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-001.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 01 Record evidence and resume safely

## Summary

Deliver phase 1 of the [roadmap](plan.md). Extend plan.py, the plan and SDD skills and their templates. Add versioned fixtures for empty, legacy and interrupted packages.

## In scope

Implement [Record evidence and resume safely](../../specs/platform/system-design/verification-workflows.md#record-evidence-and-resume-safely) and its positive and negative checks. Preserve the working pilot and current skill entry points.

Include the trusted PR documentation validator and its fixtures. Teach it the optional finishes_after list, pause metadata and schema version before emitting new fields. Keep scenario records in a bounded Markdown section. Land reader support on the base branch before a dependent PR uses new frontmatter. Preserve unknown-field rejection and the existing coverage policy.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Pause after creation, edit the affected source, then attempt completion with the old capture. Recheck reload and both UI verdicts before accepting fresh evidence.
- Demonstrate both criteria through scripts/plan.test.py / test_scenario_evidence. Record actual results and affected inputs before marking done.

## Verification

Scenario 01 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-001.1 and .2. Use temporary package fixtures. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test .github/scripts/pr-docs.test.cjs
python3 scripts/plan.test.py
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.github/scripts/pr-docs.cjs, .github/scripts/pr-docs.test.cjs, scripts/plan.py, .agents/skills/{plan,spec-driven-development}/SKILL.md, docs/specs/guide/plans-and-work-orders.md, scripts/plan.test.py

## Dependencies

None

## Risks

Unversioned work orders must remain readable without inventing evidence.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

Extended `test_scenario_evidence` to change the linked requirement and
design independently while preserving IDs. Both changes initially left the
order eligible for completion. After including the linked files in the
fingerprint, both cases rejected the stale evidence and the suite passed.

Plan tests reject stale proof, an absent viewport judgment, incomplete paused checkpoints, missing inputs and duplicate attempts. The PR validation suite accepts finish waits and rejects unsupported versions and empty pause reasons.
