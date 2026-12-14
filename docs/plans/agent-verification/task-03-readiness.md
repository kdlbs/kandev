---
id: "03-readiness"
title: "Resolve execution order"
status: done
wave: 3
depends_on: ["02-work-orders"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-003
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-003.1
  - AC-PLATFORM-AGENT-VERIFICATION-003.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 03 Resolve execution order

## Summary

Provide validate and next with readable and JSON output. Integrate the read-only result into authorized execution and handoff. Keep ordinary working packages valid while reporting outstanding finish constraints.

## In scope

Resolve execution order under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Exercise test_resolution, test_cycles and test_completion against temporary manifests with local and sibling references, missing IDs, numeric legacy IDs, path escape, status drift, traceability gaps, cancelled prerequisites and finish-only waits. Check the first pending item and confirm no writes.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
python3 scripts/plan.test.py
python3 scripts/plan.py validate docs/plans/agent-verification
python3 scripts/plan.py next docs/plans/agent-verification --json
```

## Files likely touched

scripts/plan.py, scripts/plan.test.py, .agents/skills/planner-orchestration/SKILL.md

## Dependencies

02-work-orders

## Risks

Strict parsing must not reinterpret old numeric references or authorize execution.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

Five plan tests passed. Validation accepted all five orders and next reported the active third order and two blocked successors. Tests used temporary packages and covered cross-plan references and invalid output suppression.

Review verification ran all three commands above. Seven plan tests passed.
A renamed requirement document resolves by declared ID, while missing IDs
and empty Results followed by Notes are rejected for completed and cancelled
orders. The split agent-rich-output-failures design also resolved criterion
.21 in agent-rich-output.md. The package validated with all five orders done.
