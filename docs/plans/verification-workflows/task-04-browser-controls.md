---
id: "04-browser-controls"
title: "Drive and inspect user actions"
status: in_progress
wave: 2
depends_on: ["03-control-runtime"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-004
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-004.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-004.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 04 Drive and inspect user actions

## Summary

Deliver phase 3 of the [roadmap](plan.md). Build control subcommands on workspace Playwright and existing page objects. Document JSON, help, session identity, timeout and diagnostic behavior.

## In scope

Implement [Drive and inspect user actions](../../specs/platform/system-design/verification-workflows.md#drive-and-inspect-user-actions) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Create a task through the UI and send a follow-up in separate invocations. Check exactly one correlated reply and exercise a timeout, lost connection and unsupported capability.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / control round trip. Record actual results and affected inputs before marking done.

## Verification

Scenario 04 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-004.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs smoke --journeys controls --json
```

## Files likely touched

apps/web/e2e/pages/, apps/web/e2e/helpers/, .agents/skills/control-kandev/SKILL.md, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

03-control-runtime

## Risks

Generic DOM mutation or seeding the result would bypass the behavior under review.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The Linux controls smoke created a task with the mock profile, sent a follow-up, waited for its reply and collected a private screenshot, event timeline, video and paint timings. The browser and services were closed. An initial run exposed Office and real-provider defaults. The fixture now sets regular task creation and selects the mock profile before submission.

After the concurrency fixes, `node scripts/kdev-control.mjs smoke --journeys controls --json --instance fixup` passed on Linux. An exclusive client lease serializes requests, and an outstanding request remains visible through action completion if its caller exits.
