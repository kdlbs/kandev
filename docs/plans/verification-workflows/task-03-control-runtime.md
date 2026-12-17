---
id: "03-control-runtime"
title: "Operate disposable verification instances"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-003
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-003.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-003.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 03 Operate disposable verification instances

## Summary

Deliver phase 3 of the [roadmap](plan.md). Extend scripts/kdev-control.mjs, dev-isolated and dev-isolated.ps1 using isolated-instance.psm1. Add native host tests and setup instructions.

## In scope

Implement [Operate disposable verification instances](../../specs/platform/system-design/verification-workflows.md#operate-disposable-verification-instances) and its positive and negative checks. Preserve the working pilot and current skill entry points.

## Out of scope

Changing product behavior to satisfy a test or publishing local evidence externally.

## Acceptance

- On each host launch two named instances, seed each recipe, reset one with dry-run then apply, interrupt startup and prove the other instance and original settings survive.
- Demonstrate both criteria through scripts/kdev-control.test.mjs / host ownership and recovery. Record actual results and affected inputs before marking done.

## Verification

Scenario 03 covers AC-PLATFORM-VERIFICATION-WORKFLOWS-003.1 and .2. Use a disposable checkout with synthetic data and mock providers. Perform the acceptance sequence above and compare observations with the linked contract.

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs doctor --capabilities --json
node scripts/kdev-control.mjs smoke --journeys setup --json
```

## Files likely touched

scripts/dev-isolated, scripts/dev-isolated.ps1, scripts/isolated-instance.psm1, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs

## Dependencies

None

## Risks

Linux process inspection cannot provide Windows or macOS ownership.

## Parallelism

Sequential by default.

## Inputs

[Requirements](../../specs/platform/requirements/verification-workflows.md), [technical design](../../specs/platform/system-design/verification-workflows.md) and [pilot](../agent-verification/plan.md).

## Results

The Linux setup smoke started Chromium, checked a live socket, seeded an additional workspace and previewed reset. Two named instances started on separate ports. Applying reset to the first replaced its workspace while the second kept its ID. Both stopped. The launcher interruption and unrelated process tests passed. Windows guard fixtures cover owner, paths, ports and creation times. Windows and macOS execution remain unverified on this Linux host.

Review follow-up uses the backend browser origin on Windows. The controller now requests cancellation through the private directory so the launcher can unwind both supervisors. The Windows suite includes cancellation during listener discovery. The original Windows launcher checks passed before this new case was added.
