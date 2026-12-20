---
id: "06-feature-map"
title: "Cover all supported user surfaces"
status: in_progress
wave: 4
depends_on: ["05-pilot-journeys"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-006
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-006.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-006.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 06 Cover all supported user surfaces

## Summary

Deliver phase 4 of the [roadmap](plan.md). Expand control-kandev/references/features into a searchable index and domain recipes. Include a maintained inventory and an audit command.

## In scope

Implement [Cover all supported user surfaces](../../specs/platform/system-design/verification-workflows.md#cover-all-supported-user-surfaces) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Start cold from the index. Reach each enabled entry point, including non-route panels. Inject a renamed route, duplicated ID, disabled provider and stale selector. Verify separate outcomes.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / inventory reconciliation. Record actual results and affected inputs before marking done.

## Verification

Scenario 06 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-006.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs map audit --json
node scripts/kdev-control.mjs smoke --journeys all --json
```

## Files likely touched

.agents/skills/control-kandev/references/features/, apps/web/e2e/pages/, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

05-pilot-journeys

## Risks

Dynamic plugin surfaces and provider entitlements need declared discovery sources.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

Static reconciliation covers source pages, route literals, registered panel names, command providers and projects. The first audit exposed task-create in three contexts. Scoping by provider preserved all three. Domain recipes document manual and gated coverage. Dynamic provider behavior still requires live review.
