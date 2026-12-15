---
id: "08-evidence-bundles"
title: "Publish local evidence per criterion"
status: in_progress
wave: 6
depends_on: ["07-qa-loop"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-008
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-008.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-008.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 08 Publish local evidence per criterion

## Summary

Deliver phase 6 of the [roadmap](plan.md). Extend the control reporter, PR capture helpers and rich output adapter. Add stable region comparisons, redaction and retention tests and comparable performance sampling.

## In scope

Implement [Publish local evidence per criterion](../../specs/platform/system-design/verification-workflows.md#publish-local-evidence-per-criterion) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Record passing and failing desktop and phone flows, introduce layout drift and a slower fixture, inject secrets, remove a capture and inspect both reports after teardown.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / bundle retention and matched baselines. Record actual results and affected inputs before marking done.

## Verification

Scenario 08 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-008.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs smoke --journeys all --json
node scripts/kdev-control.mjs compare --fixture performance --json
```

## Files likely touched

apps/web/e2e/helpers/pr-asset-capture.ts, .agents/skills/qa/references/ui-review.md, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

07-qa-loop

## Risks

Screenshots and traces can contain sensitive data. Automated comparisons cannot judge usability.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The first maintenance sweep retained screenshots but revealed that the custom context bypassed default Playwright video capture. The fixture now attaches recordings explicitly, and the runner checks for both formats. The synthetic report test preserved a failed attempt and success media with digests after cleanup and withheld private error detail. Performance fixtures distinguish mismatches and slowdowns. Local Chromium compared two equal capture regions. Automated results leave both UX judgments unverified for review.

The full Linux sweep at 5fe2dce75180 passed nine cases without retries. The report verified all nine screenshot and video pairs. Regression cases reject missing captures and modified proof files.
