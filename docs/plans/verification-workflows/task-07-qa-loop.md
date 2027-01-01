---
id: "07-qa-loop"
title: "Select risk probes and recover"
status: in_progress
wave: 5
depends_on: ["02-dependency-gates","06-feature-map"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-007
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-007.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-007.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 07 Select risk probes and recover

## Summary

Deliver phase 5 of the [roadmap](plan.md). Wire diff selection and bounded retries into control-kandev, qa, verify and SDD. Reuse lifecycle and visual review guides.

## In scope

Implement [Select risk probes and recover](../../specs/platform/system-design/verification-workflows.md#select-risk-probes-and-recover) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Simulate duplicate delivery, a broken fixture and a product regression. Verify selection reasons, a stopped repeat failure, fresh evidence after a correction and a blocked permission case.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / risk selection and retry budget. Record actual results and affected inputs before marking done.

## Verification

Scenario 07 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-007.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs select --base HEAD^ --json
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.agents/skills/{qa,verify,spec-driven-development}/SKILL.md, .agents/skills/tdd/references/lifecycle-evidence.md, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

02-dependency-gates, 06-feature-map

## Risks

A passing retry without a diagnosis must not erase flakiness.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

Selection against HEAD^ identified all three pilot paths and listed unknown changes for review. Unit checks cover adjacent journeys, missing permission and a repeated cause. A repeated timeout returned pause.
