---
id: "03-mobile-drawer-settlement"
specification_version: 1
title: "Wait for the mobile shrink drawer to enter view"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
system_design:
  - ../../specs/system-page/system-design/database-maintenance-progress.md
---

# Task 03: Wait for the mobile shrink drawer to enter view

## Summary

Stabilize a mobile E2E geometry assertion after the database shrink drawer
opens. This is a CI-only test fix; product behavior and the package's existing
acceptance criteria do not change.

## In scope

- Wait for the shrink drawer to be fully in the viewport before reading its
  geometry and checking the confirmation buttons' touch targets.
- Repeat the affected mobile test with retries disabled.

## Out of scope

- Database maintenance behavior or UI changes.
- Changes to the quiet background failure acceptance criteria.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/system/mobile-database-maintenance-progress.spec.ts"
  ],
  "scenarios": [
    {
      "id": "mobile-shrink-drawer-settlement",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2"],
      "owner": "03-mobile-drawer-settlement",
      "setup": "Complete mocked database cleanup, open the settings database section, and open the mobile shrink confirmation drawer.",
      "action": "Wait until the drawer is fully in the viewport, then run its geometry, touch-target, and overflow assertions.",
      "expected": "The assertion observes the settled drawer and both confirmation buttons pass the existing touch-target checks without weakening the layout assertions.",
      "check": "Managed mobile-chrome Playwright run of the shrink-confirmation test with repeat-each and retries disabled.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the single affected test repeatedly with retries disabled:

```bash
pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome -- e2e/tests/system/mobile-database-maintenance-progress.spec.ts --grep "keeps the shrink notice, section, and confirmation usable without overflow" --repeat-each=6 --retries=0 --workers=1
```

## Files likely touched

- `apps/web/e2e/tests/system/mobile-database-maintenance-progress.spec.ts`

## Dependencies

None.

## Risks

- A short animation race can make geometry checks sample a partially visible
  drawer. Waiting for full viewport intersection preserves the existing
  geometry and touch-target assertions.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "mobile-shrink-drawer-settlement",
    "attempt": 1,
    "revision": "dae6a1d0e541faea57a26b2c9584be8d9d27cc04-dirty",
    "digest": "6dc4549335424505d93e8fa870ba2ee02880907f6579d1499e98172848b32566",
    "observed": "The affected mobile shrink-confirmation test passed six repetitions with retries disabled. The hosted failure from run 53050992998 and a local overlapping failure both stopped at the touch-target check while the drawer was entering view; the prior isolated full-spec run passed 2/2 after the wait was added.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/drawer-repeat.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/drawer-ci-triage.md",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry3/error-context.md",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry3/test-failed-1.png",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry1/trace.zip",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/focused-full-spec-pass.log",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/mobile-drawer-local-overlap.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/drawer-repeat.log": "e3d731b57d3e2d917907f06d3faee114cc21cfe3ef23a1355ff58ced1fb633af",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/drawer-ci-triage.md": "d17c857b30e38699a879dd0c40d278d9f2740f62198dad7169010b61041dae39",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry3/error-context.md": "e1db6a1a619538b27a8a6133fcb6ad2ffedfa0b6e534739ce11c5c93ac8f7438",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry3/test-failed-1.png": "c698a0e6fe3002bf2cd54b83a67c5e043ec856b400527d7295dd17a5929807c8",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/test-results/normal-22-4/system-mobile-database-mai-b7c18-ion-usable-without-overflow-mobile-chrome-retry1/trace.zip": "c52c401f0affa294487a97d57f2ec32d755983a755f0ae1272ebdefbfa8b1e60",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-delivery-20270101-shard22/focused-full-spec-pass.log": "581ec684fa4c089cadc753394199d5aea155d421cad375ade13c8db965cac79e",
      "/home/worker/.kandev/tasks/task-id03bdcafd-61c0_7dss72ov/.kandev-artifacts/runs/quiet-background-failures-fixup-20270101/mobile-drawer-local-overlap.log": "6af8d2e76dff8adaab9fec9690d3639535bebe5386b30bcfaf6fa97e00813db0"
    },
    "verdict": "pass",
    "resolution": "Wait for the drawer to be fully in the viewport before reading geometry. Kept the existing dimension, equal-button-width, touch-target, and overflow assertions unchanged."
  }
]
```
