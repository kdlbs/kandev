---
id: "09-maintenance"
title: "Maintain coverage as the application changes"
status: in_progress
wave: 7
depends_on: ["08-evidence-bundles"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-009
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-009.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-009.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 09 Maintain coverage as the application changes

## Summary

Deliver phase 7 of the [roadmap](plan.md). Extend maintain-verification and the control CLI with diff and full modes, scheduled invocation, overlap protection and history summaries.

## In scope

Implement [Maintain coverage as the application changes](../../specs/platform/system-design/verification-workflows.md#maintain-coverage-as-the-application-changes) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- Run two scheduled ticks against a fixture clock, skip overlap, restart, disable, then compare manual and scheduled classifications after introducing a missing feature and a broken route.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / schedule overlap and cursor recovery. Record actual results and affected inputs before marking done.

## Verification

Scenario 09 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-009.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.
Map restart, ownership, replay and concurrency cases through the [lifecycle checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md). Explain exclusions.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs maintain --full --json
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.agents/skills/maintain-verification/SKILL.md, .agents/skills/control-kandev/references/features/README.md, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

08-evidence-bundles

## Risks

Scheduled checks must never run untrusted repository code with privileged credentials.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The maintenance test refused an overlapping lease and retained the previous cursor on a blocked fixture. The scheduled entry returned disabled without explicit opt-in. No scheduler was installed.

The full sweep passed on a clean checkout. Regression tests exercise the SQLite exclusive lease, refusal before launching on a dirty checkout and refusal to advance the cursor after a mid-run edit.
