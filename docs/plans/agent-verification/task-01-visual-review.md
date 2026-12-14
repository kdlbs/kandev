---
id: "01-visual-review"
title: "Review usability and visual quality"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-001
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-001.1
  - AC-PLATFORM-AGENT-VERIFICATION-001.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 01 Review usability and visual quality

## Summary

Wire both skills to one rendered review guide. Require separate judgments for clarity of the flow and visual quality, with concrete evidence and suggested simplifications.

## In scope

Review usability and visual quality under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Apply both skills to the same desktop and phone capture set. Include a clean flow, a crowded dialog with competing primary actions, a clipped phone footer and a missing viewport. Expect justified pass, friction finding, layout failure and blocked respectively. Confirm backend-only scope skips visuals with reason.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.agents/skills/{qa,verify}/SKILL.md, .agents/skills/qa/references/ui-review.md

## Dependencies

None

## Risks

A still can hide interaction cost. Inspect the action sequence and focus behavior too.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

23 harness tests and 207 files passed. Walked both policies against clean, competing action, clipped footer, missing phone and backend-only examples. The guide separates pass, failure, blocked and excluded cases. Live pilot inspection belongs to task 04.
