---
id: "05-pilot-journeys"
title: "Prove the three pilot journeys"
status: in_progress
wave: 3
depends_on: ["04-browser-controls"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-005
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-005.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-005.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 05 Prove the three pilot journeys

## Summary

Deliver phase 4 of the [roadmap](plan.md). Extend task/create-task, chat/composer-focus-after-send and session/pause-resume-recovery cases and mobile counterparts. Update the pilot map and smoke selection.

## In scope

Implement [Prove the three pilot journeys](../../specs/platform/system-design/verification-workflows.md#prove-the-three-pilot-journeys) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Use a fresh mock workspace, interrupt streaming, replay an old event, restart the service and read back task and session IDs independently. Verify phone queue controls and one response per committed send.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / persisted journey effects. Record actual results and affected inputs before marking done.

## Verification

Scenario 05 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-005.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.
Map restart, ownership, replay and concurrency cases through the [lifecycle checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md). Explain exclusions.

```bash
node scripts/kdev-control.mjs smoke --journeys all --json
(cd apps/web && pnpm e2e:run --host tests/task/create-task.spec.ts tests/chat/composer-focus-after-send.spec.ts tests/session/pause-resume-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-creation-auto-focus.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/session/mobile-repeated-native-resume.spec.ts tests/session/mobile-pause-resume-recovery.spec.ts)
```

## Files likely touched

apps/web/e2e/tests/{task,chat,session}/, .agents/skills/control-kandev/references/features/README.md, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

04-browser-controls

## Risks

Ensure no missing or skipped case qualifies as coverage.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

Managed Playwright checks exercise reload, focus, live stream loss, durable queue state and duplicate delivery on desktop and phone. Reused the existing phone creation and composer tests.
