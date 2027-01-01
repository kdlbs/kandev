---
id: "09-executors-list"
specification_version: 1
title: "Show profiles as rows with status"
status: in_progress
wave: 3
depends_on:
  - "08-profile-tabs"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-PROFILE-LAYOUT-002
  - REQ-EXECUTORS-PROFILE-LAYOUT-003
acceptance_criteria:
  - AC-EXECUTORS-PROFILE-LAYOUT-002.1
  - AC-EXECUTORS-PROFILE-LAYOUT-002.2
  - AC-EXECUTORS-PROFILE-LAYOUT-002.3
  - AC-EXECUTORS-PROFILE-LAYOUT-002.4
  - AC-EXECUTORS-PROFILE-LAYOUT-003.1
  - AC-EXECUTORS-PROFILE-LAYOUT-003.2
system_design:
  - ../../specs/executors/system-design/profile-layout.md
---

# Task 09: Show profiles as rows with status

## Summary

The executors page lists existing profiles first. Creation moves into New profile.

## In scope

- Profile rows, status, New profile menu and shared settings rows.

## Out of scope

- Creation forms.

## Acceptance

- Every executor type can still be created under its current limits.
- A profile with a failed setup is identifiable, and an unknown status is not shown as ready.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview). Order and grouping are required; spacing is illustrative.

```text
UI-06: Executors list
| Executors                            [New profile v] |
| Local        Runs in the repository folder         > |
| spritesv2    Sprites.dev       ! Needs attention   > |
| Shared settings                                      |
| SSH connections                                    > |
| Executor policy                                    > |
Phone: same rows; New profile opens a bottom drawer.
```

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/app/settings/executors/page.tsx",
  "apps/web/app/settings/executors/page.test.tsx",
  "apps/web/components/settings/executor-profiles-card.tsx",
  "apps/web/src/locales/en/executors.json",
  "apps/web/e2e/tests/settings/executors-list.spec.ts",
  "apps/web/e2e/tests/settings/mobile-executors-list.spec.ts",
  "apps/web/components/settings/executor-profile-setup-status.test.ts",
  "apps/web/components/settings/executor-profile-setup-status.ts",
  "apps/web/components/settings/settings-status-dot.tsx",
  "apps/web/lib/settings/executor-profile-summary.test.ts",
  "apps/web/lib/settings/executor-profile-summary.ts"
 ],
 "scenarios": [
  {
   "id": "list",
   "ac": [
    "AC-EXECUTORS-PROFILE-LAYOUT-002.1",
    "AC-EXECUTORS-PROFILE-LAYOUT-002.3",
    "AC-EXECUTORS-PROFILE-LAYOUT-002.4",
    "AC-EXECUTORS-PROFILE-LAYOUT-003.1",
    "AC-EXECUTORS-PROFILE-LAYOUT-003.2"
   ],
   "owner": "09-executors-list",
   "setup": "local profile, remote profile with failed setup",
   "action": "open by keyboard, delete another, open shared settings",
   "expected": "status only where known, open and delete stay separate",
   "check": "managed Playwright",
   "surfaces": [
    "desktop/list",
    "phone/list"
   ]
  },
  {
   "id": "create",
   "ac": [
    "AC-EXECUTORS-PROFILE-LAYOUT-002.2"
   ],
   "owner": "09-executors-list",
   "setup": "administrator and member with a disabled type",
   "action": "open New profile",
   "expected": "all types listed with the same limits and routes",
   "check": "managed Playwright",
   "surfaces": [
    "desktop/new-profile",
    "phone/new-profile"
   ]
  }
 ]
}
```

## Verification

Run the block from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/settings/executors components/settings/executor-profiles-card.test.tsx)
(cd apps/web && pnpm e2e:run tests/settings/executors-list.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/settings/mobile-executors-list.spec.ts)
```

## Files likely touched

- `apps/web/app/settings/executors/page.tsx`
- `apps/web/app/settings/executors/page.test.tsx`
- `apps/web/components/settings/executor-profiles-card.tsx`
- `apps/web/src/locales/en/executors.json`
- `apps/web/e2e/tests/settings/executors-list.spec.ts`
- `apps/web/e2e/tests/settings/mobile-executors-list.spec.ts`

## Dependencies

Task 08.

## Risks

- Documentation screenshots and existing tests use the creation cards.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "list",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "191c77abf1f6719a320dd2f7d0baf83a6561cfc9f407e20e4b89e48be39c1903",
    "observed": "Desktop and phone tests show status only when known and keep open/delete actions separate.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-list-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-list-phone.png"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log": "9a7541dd44dcd3e995f0aa7f398eb8597b07b03d96a89049fd1997ddca43c649",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log": "3cd051ce3947d35983de53db4caa87e7414183621e68c6731a2f4e05750399ee",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-list-desktop.png": "491b269b0660bedfcf435d01ae316ade13cf58d8b8451ce60e6d988514cc36c9",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-list-phone.png": "15b8a5aeee2e5965c529e338b7fb8919349048fae9ad155bb87ea2d11dadb894",
      "tmp/executor-ui/order-09-list-desktop.png": "491b269b0660bedfcf435d01ae316ade13cf58d8b8451ce60e6d988514cc36c9",
      "tmp/executor-ui/order-09-list-phone.png": "15b8a5aeee2e5965c529e338b7fb8919349048fae9ad155bb87ea2d11dadb894"
    },
    "verdict": "pass",
    "review": {
      "desktop/list": {
        "capture": "tmp/executor-ui/order-09-list-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "phone/list": {
        "capture": "tmp/executor-ui/order-09-list-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured phone surface is legible with the expected responsive layout."
      }
    },
    "command": "TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=0 pnpm -s e2e:run --host --no-build --project chromium -- tests/settings/environment-failure.spec.ts tests/settings/environment-setup-agent.spec.ts tests/settings/executor-profile-tabs.spec.ts tests/settings/executor-profile-routing.spec.ts tests/settings/executors-list.spec.ts tests/settings/environment-repair-journey.spec.ts; TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=15 pnpm -s e2e:run --host --no-build --project mobile-chrome -- tests/settings/mobile-environment-failure.spec.ts tests/settings/mobile-environment-setup-agent.spec.ts tests/settings/mobile-executor-profile-tabs.spec.ts tests/settings/mobile-executor-profile-routing.spec.ts tests/settings/mobile-executors-list.spec.ts tests/settings/mobile-environment-repair-journey.spec.ts"
  },
  {
    "id": "create",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "191c77abf1f6719a320dd2f7d0baf83a6561cfc9f407e20e4b89e48be39c1903",
    "observed": "Administrator and member flows list the same available profile types/limits; the phone uses the drawer route.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-new-profile-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-new-profile-phone.png"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log": "9a7541dd44dcd3e995f0aa7f398eb8597b07b03d96a89049fd1997ddca43c649",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log": "3cd051ce3947d35983de53db4caa87e7414183621e68c6731a2f4e05750399ee",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-new-profile-desktop.png": "99c304573df2ff6f5a688db56e7ade8d002ed719642889e564ef3f1570822fbf",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-09-new-profile-phone.png": "c934cf3c541eaf024eed29645b25db5d9dc688b797127c3975b05880d5589ed3",
      "tmp/executor-ui/order-09-new-profile-desktop.png": "99c304573df2ff6f5a688db56e7ade8d002ed719642889e564ef3f1570822fbf",
      "tmp/executor-ui/order-09-new-profile-phone.png": "c934cf3c541eaf024eed29645b25db5d9dc688b797127c3975b05880d5589ed3"
    },
    "verdict": "pass",
    "review": {
      "desktop/new-profile": {
        "capture": "tmp/executor-ui/order-09-new-profile-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "phone/new-profile": {
        "capture": "tmp/executor-ui/order-09-new-profile-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured phone surface is legible with the expected responsive layout."
      }
    },
    "command": "TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=0 pnpm -s e2e:run --host --no-build --project chromium -- tests/settings/environment-failure.spec.ts tests/settings/environment-setup-agent.spec.ts tests/settings/executor-profile-tabs.spec.ts tests/settings/executor-profile-routing.spec.ts tests/settings/executors-list.spec.ts tests/settings/environment-repair-journey.spec.ts; TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=15 pnpm -s e2e:run --host --no-build --project mobile-chrome -- tests/settings/mobile-environment-failure.spec.ts tests/settings/mobile-environment-setup-agent.spec.ts tests/settings/mobile-executor-profile-tabs.spec.ts tests/settings/mobile-executor-profile-routing.spec.ts tests/settings/mobile-executors-list.spec.ts tests/settings/mobile-environment-repair-journey.spec.ts"
  }
]
```
